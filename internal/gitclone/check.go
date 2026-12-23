package gitclone

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"tada/internal/changelimits"
)

// TooLargeError means that a change is over changelimits. It is also ErrRefused,
// but the agent can repair it.
type TooLargeError struct {
	Problems []string // for the agent
}

func (e *TooLargeError) Error() string {
	return ErrRefused.Error() + ": " + strings.Join(e.Problems, " ")
}

// Unwrap makes it an ErrRefused.
func (e *TooLargeError) Unwrap() error { return ErrRefused }

// Modes of files in git.
const (
	modeNone      = "000000"
	modeFile      = "100644"
	modeProgram   = "100755"
	modeLink      = "120000"
	modeSubmodule = "160000"
)

// File is a file that differs between two commits, or a file of a commit.
type File struct {
	Path             string
	OldMode, NewMode string // 000000 if it does not exist
	Old, New         string // hashes of the contents
}

// Deleted says that the file is gone.
func (f File) Deleted() bool { return f.NewMode == modeNone }

// Added says that the file is new.
func (f File) Added() bool { return f.OldMode == modeNone }

// Changed returns the files that differ between two commits or trees. A file
// that was moved is there twice.
func (c *Clone) Changed(ctx context.Context, base, head string) ([]File, error) {
	out, err := c.Run(ctx, "diff-tree", "-r", "-z", "--raw", "--no-renames", "--no-commit-id", "--end-of-options", base, head)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	if out == "" {
		return nil, nil
	}
	if len(fields)%2 != 0 {
		return nil, fmt.Errorf("git diff-tree: unexpected answer")
	}
	var files []File
	for entry := range slices.Chunk(fields, 2) {
		parts := strings.Fields(strings.TrimPrefix(entry[0], ":"))
		if len(parts) != 5 {
			return nil, fmt.Errorf("git diff-tree: unexpected entry %q", entry[0])
		}
		files = append(files, File{Path: entry[1], OldMode: parts[0], NewMode: parts[1], Old: parts[2], New: parts[3]})
	}
	return files, nil
}

// Diff returns the difference between two commits as a person reads it. Nothing
// in the repository can hide a part of it. If it is longer than the limit in
// bytes, only the start comes back, and cut is true.
func (c *Clone) Diff(ctx context.Context, base, head string, limit int) (diff string, cut bool, err error) {
	return c.diff(ctx, base, head, limit, nil)
}

// DiffFile is Diff for one path. text also shows a file that git takes for
// something else, because of a single byte in it.
func (c *Clone) DiffFile(ctx context.Context, base, head, path string, text bool, limit int) (diff string, cut bool, err error) {
	options := []string{}
	if text {
		options = append(options, "--text")
	}
	return c.diff(ctx, base, head, limit, options, path)
}

func (c *Clone) diff(ctx context.Context, base, head string, limit int, options []string, paths ...string) (diff string, cut bool, err error) {
	if err := errors.Join(checkHash(base), checkHash(head)); err != nil {
		return "", false, err
	}
	attributes, err := c.noAttributes(ctx)
	if err != nil {
		return "", false, err
	}
	out := limited{left: limit}
	args := slices.Concat([]string{"diff", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--submodule=short"}, options, []string{base, head, "--"}, paths)
	err = c.stream(ctx, []string{attributes, "GIT_LITERAL_PATHSPECS=1"}, nil, &out, args...)
	return validUTF8(out.String()), out.left < 0, err
}

// Patch returns the difference between two commits as a program reads it: with
// the content of binary files, so that it can be applied, and byte for byte.
func (c *Clone) Patch(ctx context.Context, base, head string) ([]byte, error) {
	if err := errors.Join(checkHash(base), checkHash(head)); err != nil {
		return nil, err
	}
	attributes, err := c.noAttributes(ctx)
	if err != nil {
		return nil, err
	}
	patch, err := c.RunWith(ctx, []string{attributes}, "",
		"diff", "--binary", "--full-index", "--no-ext-diff", "--no-textconv", "--no-color", "--no-renames", "--submodule=short", base, head, "--")
	return []byte(patch), err
}

// validUTF8 writes each byte that is not UTF-8 as <0xFF>, so that two different
// ones do not look the same.
func validUTF8(text string) string {
	if utf8.ValidString(text) {
		return text
	}
	var b strings.Builder
	for len(text) > 0 {
		r, size := utf8.DecodeRuneInString(text)
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, "<0x%02X>", text[0])
		} else {
			b.WriteString(text[:size])
		}
		text = text[size:]
	}
	return b.String()
}

// Lines is how much of a file changed.
type Lines struct {
	Added, Removed int
	Binary         bool // the difference does not show the content
}

// CountLines returns the changed lines by the path of the file.
func (c *Clone) CountLines(ctx context.Context, base, head string) (map[string]Lines, error) {
	attributes, err := c.noAttributes(ctx)
	if err != nil {
		return nil, err
	}
	out, err := c.RunWith(ctx, []string{attributes}, "", "diff-tree", "-r", "-z", "--numstat", "--no-renames", "--no-commit-id", "--end-of-options", base, head)
	if err != nil {
		return nil, err
	}
	lines := map[string]Lines{}
	for entry := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		parts := strings.SplitN(entry, "\t", 3)
		if len(parts) != 3 {
			continue // nothing changed
		}
		if parts[0] == "-" {
			lines[parts[2]] = Lines{Binary: true}
			continue
		}
		added, err1 := strconv.Atoi(parts[0])
		removed, err2 := strconv.Atoi(parts[1])
		if err := errors.Join(err1, err2); err != nil {
			return nil, fmt.Errorf("git diff-tree: unexpected entry %q", entry)
		}
		lines[parts[2]] = Lines{Added: added, Removed: removed}
	}
	return lines, nil
}

// List returns the files of a commit.
func (c *Clone) List(ctx context.Context, commit string) ([]File, error) {
	out, err := c.Run(ctx, "ls-tree", "-r", "-z", "--full-tree", "--end-of-options", commit)
	if err != nil {
		return nil, err
	}
	var files []File
	for entry := range strings.SplitSeq(strings.TrimSuffix(out, "\x00"), "\x00") {
		about, name, ok := strings.Cut(entry, "\t")
		parts := strings.Fields(about)
		if !ok || len(parts) != 3 {
			continue // an empty tree
		}
		files = append(files, File{Path: name, OldMode: modeNone, NewMode: parts[0], New: parts[2]})
	}
	return files, nil
}

// Blob returns the size of an object, such as File.Old, and its content if that
// is not over the limit.
func (c *Clone) Blob(ctx context.Context, object string, limit int64) (content string, size int64, err error) {
	if err := checkHash(object); err != nil {
		return "", 0, err
	}
	if size, err = c.size(ctx, object); err != nil || size > limit {
		return "", size, err
	}
	content, err = c.Run(ctx, "cat-file", "blob", object)
	return content, size, err
}

// Content returns the content of a normal file from Changed or List.
func (c *Clone) Content(ctx context.Context, file File, limit int64) (string, error) {
	if file.NewMode != modeFile && file.NewMode != modeProgram {
		return "", fmt.Errorf("%w: %q is not a file", ErrRefused, file.Path)
	}
	if size, err := c.size(ctx, file.New); err != nil {
		return "", err
	} else if size > limit {
		return "", fmt.Errorf("%w: %q has %d bytes, more than %d", ErrRefused, file.Path, size, limit)
	}
	return c.Run(ctx, "cat-file", "blob", file.New)
}

func (c *Clone) size(ctx context.Context, object string) (int64, error) {
	out, err := c.Run(ctx, "cat-file", "-s", object)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(strings.TrimSpace(out), 10, 64)
}

// Check refuses a change that a later reader could not handle safely:
// submodules, links that leave the repository, names that a terminal or another
// system reads in another way, and what is over changelimits. It says
// nothing about whether the change is good: that is the job of the gates.
func (c *Clone) Check(ctx context.Context, base, head string) error {
	files, err := c.Changed(ctx, base, head)
	if err != nil {
		return err
	}
	refuse := func(f File, format string, args ...any) error {
		return fmt.Errorf("%w: %q %s", ErrRefused, f.Path, fmt.Sprintf(format, args...))
	}
	sizes := make(map[string]int64, len(files))
	for _, f := range files {
		sizes[f.Path] = 0
	}
	if len(sizes) > changelimits.MaxFiles { // before asking for each size
		return tooLarge(sizes)
	}
	for _, f := range files {
		if f.Deleted() {
			continue
		}
		if !safePath(f.Path) {
			return refuse(f, "is not an acceptable name")
		}
		if strings.EqualFold(path.Base(f.Path), ".gitmodules") {
			return refuse(f, "describes submodules, which tada does not support")
		}
		switch f.NewMode {
		case modeFile, modeProgram, modeLink:
		case modeSubmodule:
			return refuse(f, "is a submodule, which tada does not support")
		default:
			return refuse(f, "has the mode %s", f.NewMode)
		}
		size, err := c.size(ctx, f.New)
		if err != nil {
			return err
		}
		sizes[f.Path] = size
		if f.NewMode == modeLink {
			if size > 4096 {
				return refuse(f, "is a link with a very long target")
			}
			target, err := c.Run(ctx, "cat-file", "blob", f.New)
			if err != nil {
				return err
			}
			if !localLink(f.Path, target) {
				return refuse(f, "is a link to %q, outside the repository", target)
			}
		}
	}
	return tooLarge(sizes)
}

// tooLarge comes last: whatever an agent cannot repair goes first.
func tooLarge(sizes map[string]int64) error {
	if problems := changelimits.Problems(sizes); len(problems) > 0 {
		return &TooLargeError{problems}
	}
	return nil
}

// safePath repeats what git checks, because a tree can be made without it.
func safePath(name string) bool {
	if name == "" || len(name) > 1024 || !utf8.ValidString(name) || strings.ContainsRune(name, '\\') {
		return false
	}
	for _, r := range name {
		if !unicode.IsPrint(r) { // also direction marks and zero-width characters
			return false
		}
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git") || strings.EqualFold(part, "git~1") {
			return false
		}
	}
	return true
}

// localLink says whether a link stays in the repository, and out of .git.
func localLink(name, target string) bool {
	up := 0
	for strings.HasPrefix(target, "../") || target == ".." {
		up++
		target = strings.TrimPrefix(strings.TrimPrefix(target, ".."), "/")
	}
	if up > strings.Count(name, "/") {
		return false
	}
	// The rest has no "..": after another link, that could lead anywhere.
	return target == "" && up > 0 || safePath(strings.TrimSuffix(target, "/"))
}
