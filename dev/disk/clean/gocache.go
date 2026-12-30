package clean

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// inUse is how long an entry stays after its last use, whatever the size. Go
// writes down a use at most once an hour, and a running command relies on what
// it has just looked up.
const inUse = 3 * time.Hour

type entry struct {
	path string
	size uint64
	used time.Time
}

// trimGo deletes the least recently used entries of the build cache of Go when
// it is over the limit, until a quarter of the limit is free again. Go deletes
// entries in the same way, but only by age.
func (m *Machine) trimGo(limit uint64) (string, error) {
	if m.goCache == "" || m.goCache == "off" {
		return "no Go here", nil
	}
	entries, err := goEntries(m.goCache)
	if err != nil {
		return "", err
	}
	var total uint64
	for _, one := range entries {
		total += one.size
	}
	if total <= limit {
		return fmt.Sprintf("%s, under the limit of %s", human(total), human(limit)), nil
	}
	slices.SortFunc(entries, func(a, b entry) int { return a.used.Compare(b.used) })
	was, target, cutoff := total, limit/4*3, m.now().Add(-inUse)
	for _, one := range entries {
		if total <= target || one.used.After(cutoff) {
			break
		}
		if !m.Dry {
			if err := os.RemoveAll(one.path); err != nil {
				return "", err
			}
		}
		total -= one.size
	}
	said := fmt.Sprintf("%s -> %s", human(was), human(total))
	if total > limit {
		said += ", the rest was used in the last 3 hours"
	}
	return said, nil
}

// goEntries lists the entries: files, and directories with a program in them,
// that end in -a or -d in one of 256 directories.
func goEntries(cache string) ([]entry, error) {
	var entries []entry
	for i := range 256 {
		dir := filepath.Join(cache, fmt.Sprintf("%02x", i))
		found, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, one := range found {
			if !strings.HasSuffix(one.Name(), "-a") && !strings.HasSuffix(one.Name(), "-d") {
				continue
			}
			info, err := one.Info()
			if err != nil {
				continue // Go deleted it meanwhile
			}
			path := filepath.Join(dir, one.Name())
			size := onDisk(info)
			if info.IsDir() {
				_ = filepath.WalkDir(path, func(_ string, inner fs.DirEntry, err error) error {
					if err != nil || inner.IsDir() {
						return nil //nolint:nilerr // Go deleted it meanwhile
					}
					if info, err := inner.Info(); err == nil {
						size += onDisk(info)
					}
					return nil
				})
			}
			entries = append(entries, entry{path, size, info.ModTime()})
		}
	}
	return entries, nil
}

func onDisk(info fs.FileInfo) uint64 {
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return uint64(st.Blocks) * 512 //nolint:gosec // never negative
	}
	return uint64(info.Size()) //nolint:gosec // never negative
}
