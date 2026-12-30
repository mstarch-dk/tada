package clean

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Decimal gigabytes, as Docker and make doctor count.
const GB = 1_000_000_000

// Free space on the disks of a development machine: below Low, the profiles obs
// and kind can fail, and below Least the core profile. They are estimates.
const (
	Low   = 50 * GB
	Least = 20 * GB
)

const windowsDrive = "/mnt/c"

// Free is the space on the disk of path that a user can still fill.
func Free(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil //nolint:gosec // the size of a block is above zero
}

// OnWSL2 says whether the disk of this machine is a file on a Windows drive.
func OnWSL2(osRelease string) bool {
	r := strings.TrimSpace(strings.ToLower(osRelease))
	return strings.Contains(r, "microsoft") && !strings.HasSuffix(r, "-microsoft") // WSL1 ends in -Microsoft
}

// space is how much can still be written, and what sets that limit.
type space struct {
	free  uint64
	where string
}

// left finds the disk with the least space.
func left() (space, error) {
	least := space{free: ^uint64(0)}
	home, err := os.UserHomeDir()
	if err != nil {
		return space{}, err
	}
	for _, path := range []string{home, "/var/lib/docker"} {
		free, err := Free(path)
		if err != nil {
			if path == home {
				return space{}, fmt.Errorf("free space of %s: %w", path, err)
			}
			continue // Docker is elsewhere
		}
		if free < least.free {
			least = space{free, "the Linux disk"}
		}
	}
	osRelease, _ := os.ReadFile("/proc/sys/kernel/osrelease") // absent outside Linux
	if !OnWSL2(string(osRelease)) {
		return least, nil
	}
	drive, err := Free(windowsDrive)
	if err != nil {
		return least, nil //nolint:nilerr // WSL without the Windows drive: the Linux disk is all we can see
	}
	if drive < Low { // finding the file takes seconds
		drive += unusedInFile()
	}
	if drive < least.free {
		least = space{drive, "the Windows drive C:"}
	}
	return least, nil
}

// unusedInFile is the part of the disk file of WSL that Linux does not use.
// The file never shrinks by itself, but Linux can fill that part again without
// taking more of C:. It is 0 when it is not clear which file is ours.
func unusedInFile() uint64 {
	var files []string
	for _, pattern := range []string{"wsl/*", "Packages/*/LocalState"} {
		found, _ := filepath.Glob(filepath.Join(windowsDrive, "Users/*/AppData/Local", pattern, "ext4.vhdx"))
		files = append(files, found...)
	}
	if len(files) != 1 {
		return 0
	}
	info, err := os.Stat(files[0])
	var st syscall.Statfs_t
	if err != nil || syscall.Statfs("/", &st) != nil {
		return 0
	}
	used := (st.Blocks - st.Bfree) * uint64(st.Bsize) //nolint:gosec // the size of a block is above zero
	if size := uint64(info.Size()); size > used {     //nolint:gosec // a file has no negative size
		return size - used
	}
	return 0
}

func human(bytes uint64) string { return fmt.Sprintf("%.1f GB", float64(bytes)/GB) }
