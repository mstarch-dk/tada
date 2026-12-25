package gates

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"tada/internal/changelimits"
)

// Repository is the directory of a bare clone, or the .git of another one. It
// must be tada's own and never come from a sandbox (threat T19).
//
// The files are read object by object and not with git archive or git diff. Those
// read .gitattributes, with which a change could hide a file from a gate.
type Repository string

// The modes of git.
const (
	executable = "100755"
	link       = "120000"
	submodule  = "160000"
)

// file in a tree. Two files with the same value are the same.
type file struct {
	mode, object string
	size         int64
	// made is a content that git does not have, instead of an object.
	made *string
}

// files by path.
type files map[string]file

// tree of a commit.
type tree struct {
	hash  string
	files files
}

var commitPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func (r Repository) tree(ctx context.Context, commit string) (tree, error) {
	if !commitPattern.MatchString(commit) {
		return tree{}, fmt.Errorf("commit %q: want the full hash", commit)
	}
	hash, err := r.git(ctx, "rev-parse", "--verify", "--end-of-options", commit+"^{tree}")
	if err != nil {
		return tree{}, err
	}
	t := tree{hash: strings.TrimSpace(string(hash)), files: files{}}
	list, err := r.git(ctx, "ls-tree", "-r", "-z", "--long", "--full-tree", t.hash)
	if err != nil {
		return tree{}, err
	}
	for entry := range strings.SplitSeq(strings.TrimSuffix(string(list), "\x00"), "\x00") {
		if entry == "" {
			continue
		}
		about, path, _ := strings.Cut(entry, "\t")
		fields := strings.Fields(about)
		if len(fields) != 4 || !fs.ValidPath(strings.ToValidUTF8(path, "x")) || path == "." {
			return tree{}, fmt.Errorf("tree %s has a file that git would not make: %q", t.hash, entry)
		}
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil && fields[0] != submodule {
			return tree{}, err
		}
		t.files[path] = file{mode: fields[0], object: fields[2], size: size}
	}
	return t, nil
}

// date of a commit, for the times of the files.
func (r Repository) date(ctx context.Context, commit string) (time.Time, error) {
	out, err := r.git(ctx, "show", "--no-patch", "--no-show-signature", "--format=%ct", commit)
	if err != nil {
		return time.Time{}, err
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return time.Unix(seconds, 0), err
}

// changes returns the paths that differ, in order. A file that was moved has two.
func changes(before, after files) []string {
	changed := map[string]bool{}
	for path, f := range after {
		if before[path] != f {
			changed[path] = true
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			changed[path] = true
		}
	}
	return slices.Sorted(maps.Keys(changed))
}

// filter returns the files for which keep is true.
func (f files) filter(keep func(path string) bool) files {
	kept := maps.Clone(f)
	maps.DeleteFunc(kept, func(path string, _ file) bool { return !keep(path) })
	return kept
}

// with adds files, with a prefix before their paths. Where one has a file and
// the other a directory, what is added wins.
func (f files) with(other files, prefix string) files {
	added, directories := files{}, map[string]bool{}
	for name, file := range other {
		name = prefix + name
		added[name] = file
		for parent := path.Dir(name); parent != "." && !directories[parent]; parent = path.Dir(parent) {
			directories[parent] = true
		}
	}
	for name, file := range f {
		_, covered := added[name]
		covered = covered || directories[name]
		for parent := path.Dir(name); parent != "." && !covered; parent = path.Dir(parent) {
			_, covered = added[parent]
		}
		if !covered {
			added[name] = file
		}
	}
	return added
}

// read returns the contents of objects, one after the other.
func (r Repository) read(ctx context.Context, objects []string, each func(i int, size int64, content io.Reader) error) (err error) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var stderr bytes.Buffer
	cmd := r.command(ctx, "cat-file", "--batch")
	cmd.Stdin, cmd.Stderr = strings.NewReader(strings.Join(objects, "\n")+"\n"), &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		if err != nil {
			cancel() // or git waits for a reader
		}
		if ended := cmd.Wait(); ended != nil {
			err = errors.Join(err, fmt.Errorf("git cat-file: %w: %s", ended, strings.TrimSpace(stderr.String())))
		}
	}()
	out := bufio.NewReader(pipe)
	for i, object := range objects {
		header, err := out.ReadString('\n')
		if err != nil {
			return err
		}
		var size int64
		if fields := strings.Fields(header); len(fields) != 3 || fields[0] != object || fields[1] != "blob" {
			return fmt.Errorf("object %s: git answered %q", object, header)
		} else if size, err = strconv.ParseInt(fields[2], 10, 64); err != nil {
			return err
		}
		content := io.LimitReader(out, size)
		if err := each(i, size, content); err != nil {
			return err
		}
		if _, err := io.Copy(io.Discard, content); err != nil {
			return err
		}
		if _, err := out.Discard(1); err != nil {
			return err
		}
	}
	return nil
}

// tar writes files as a tar. Submodules are left out, as git archive does.
func (r Repository) tar(ctx context.Context, to io.Writer, from files, date time.Time) error {
	archive := tar.NewWriter(to)
	for _, path := range slices.Sorted(maps.Keys(from)) {
		if made := from[path].made; made != nil {
			if err := archive.WriteHeader(&tar.Header{Name: path, Mode: 0o644, Size: int64(len(*made)), ModTime: date, Typeflag: tar.TypeReg}); err != nil {
				return err
			}
			if _, err := io.WriteString(archive, *made); err != nil {
				return err
			}
		}
	}
	from = from.filter(func(path string) bool { return from[path].mode != submodule && from[path].made == nil })
	paths := slices.Sorted(maps.Keys(from))
	objects := make([]string, len(paths))
	for i, path := range paths {
		objects[i] = from[path].object
	}
	if len(paths) > 0 {
		if err := r.read(ctx, objects, func(i int, size int64, content io.Reader) error {
			header := &tar.Header{Name: paths[i], Mode: 0o644, Size: size, ModTime: date, Typeflag: tar.TypeReg}
			switch from[paths[i]].mode {
			case executable:
				header.Mode = 0o755
			case link:
				target, err := io.ReadAll(io.LimitReader(content, 4<<10))
				if err != nil {
					return err
				}
				header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, string(target), 0
			}
			if err := archive.WriteHeader(header); err != nil {
				return err
			}
			if header.Typeflag == tar.TypeSymlink {
				return nil
			}
			_, err := io.Copy(archive, content)
			return err
		}); err != nil {
			return err
		}
	}
	return archive.Close()
}

// maxRead is the largest file of a change, so that each one that passes the
// limits is also read. Only what was there before can be larger.
const maxRead = changelimits.MaxFile

// text returns the content of a file, or nothing if there is none. It is false
// for a file that is too large to be source code.
func (r Repository) text(ctx context.Context, f file) (text string, ok bool, err error) {
	if f.object == "" || f.mode == submodule {
		return "", true, nil
	}
	err = r.read(ctx, []string{f.object}, func(_ int, size int64, content io.Reader) error {
		if size > maxRead {
			return nil
		}
		data, err := io.ReadAll(content)
		text, ok = string(data), true
		return err
	})
	return text, ok, err
}

func (r Repository) git(ctx context.Context, args ...string) ([]byte, error) {
	var stdout, stderr bytes.Buffer
	cmd := r.command(ctx, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

// command is git without settings from outside.
func (r Repository) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir=" + string(r), "-c", "core.hooksPath=/dev/null", "--no-replace-objects"}, args...)...)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0",
	}
	cmd.WaitDelay = 5 * time.Second
	return cmd
}
