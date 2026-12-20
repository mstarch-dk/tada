package main

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// mainBranch is where pull requests go. As git knows it: nothing is fetched.
const mainBranch = "origin/main"

// repository is a working tree with the record of the checks that passed. All
// worktrees share the record.
type repository struct{ dir string }

func (r repository) git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// since returns what differs between a commit and the working tree, with
// files that are not committed yet.
func (r repository) since(commit string) (changes, error) {
	// Without renames, a moved file counts at its old and its new place.
	diff, err := r.git("diff", "--name-only", "--no-renames", "-z", commit, "--")
	if err != nil {
		return changes{}, err
	}
	untracked, err := r.git("ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return changes{}, err
	}
	names := strings.FieldsFunc(diff+"\x00"+untracked, func(r rune) bool { return r == 0 })
	lines, err := r.git("-c", "core.quotePath=false", "diff", "--no-renames", "--no-ext-diff", "--no-color", "--unified=0",
		"--src-prefix=a/", "--dst-prefix=b/", commit, "--", ".", ":!*.md", ":!*_test.go")
	if err != nil {
		return changes{}, err
	}
	return changes{files: names, images: images(lines)}, nil
}

var digest = regexp.MustCompile(`@sha256:[0-9a-f]{64}`)

// images returns the changed lines of a diff that have the digest of an image.
func images(diff string) map[string][]string {
	found := map[string][]string{}
	var file string
	lines := bufio.NewScanner(strings.NewReader(diff))
	lines.Buffer(nil, 64<<20)
	for lines.Scan() {
		line := lines.Text()
		if rest, ok := strings.CutPrefix(line, "diff --git a/"); ok {
			file, _, _ = strings.Cut(rest, " b/")
		} else if strings.ContainsAny(line[:min(1, len(line))], "+-") && digest.MatchString(line) {
			found[file] = append(found[file], line)
		}
	}
	return found
}

// own returns what the branch itself changed. Merged changes of main do not count.
func (r repository) own() (changes, error) {
	base, err := r.git("merge-base", mainBranch, "HEAD")
	if err != nil {
		return changes{}, err
	}
	return r.since(base)
}

// clean returns HEAD, and false when the working tree differs from it.
func (r repository) clean() (string, bool, error) {
	head, err := r.git("rev-parse", "HEAD")
	if err != nil {
		return "", false, err
	}
	status, err := r.git("status", "--porcelain")
	return head, status == "", err
}

func (r repository) recordFile(name string) (string, error) {
	dir, err := r.git("rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.Join(dir, "tada-checks", strings.ReplaceAll(name, " ", "-")), err
}

type record struct {
	commit string
	time   time.Time
}

// record notes that a check passed on a commit. One short line is written at
// once, so worktrees do not disturb each other.
func (r repository) record(name, commit string, now time.Time) error {
	file, err := r.recordFile(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(f, "%s %s\n", commit, now.UTC().Format(time.RFC3339))
	return cmp.Or(err, f.Close())
}

// records returns the runs of a check on commits that are part of another one,
// the latest first.
func (r repository) records(name, of string) ([]record, error) {
	file, err := r.recordFile(name)
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var found []record
	for line := range strings.Lines(string(content)) {
		commit, date, _ := strings.Cut(strings.TrimSpace(line), " ")
		at, err := time.Parse(time.RFC3339, date)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		// Fails too when the commit is gone, and then the run does not count.
		if _, err := r.git("merge-base", "--is-ancestor", commit, of); err == nil {
			found = append(found, record{commit, at})
		}
	}
	slices.Reverse(found)
	return found, nil
}

// reminder says when the last full run on main was, or "" when it is not due.
func (r repository) reminder(now time.Time) (string, error) {
	const how = "To run everything on main: make e2e-full. The owner decides when."
	runs, err := r.records(fullRun, mainBranch)
	if err != nil {
		return "", err
	}
	if len(runs) == 0 {
		return "REMINDER: no full end-to-end run on main is recorded yet.\n" + how, nil
	}
	count, err := r.git("rev-list", "--count", "--first-parent", runs[0].commit+".."+mainBranch)
	if err != nil {
		return "", err
	}
	merges, err := strconv.Atoi(count)
	if err != nil || merges == 0 || now.Sub(runs[0].time) < 24*time.Hour {
		return "", err
	}
	return fmt.Sprintf("REMINDER: the last full end-to-end run on main was on %s, %d commits ago.\n%s",
		runs[0].time.Local().Format("2006-01-02 15:04"), merges, how), nil
}
