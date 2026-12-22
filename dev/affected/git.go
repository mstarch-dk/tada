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
func (r repository) since(commit string) (changes, error) { return r.diff(commit, "") }

// diff returns what differs between two commits, or between a commit and the
// working tree when to is "". With paths, only those files count.
func (r repository) diff(from, to string, paths ...string) (changes, error) {
	sides := []string{from}
	if to != "" {
		sides = append(sides, to)
	}
	only := []string{"--"}
	for _, name := range paths {
		only = append(only, ":(literal)"+name)
	}
	// Without renames, a moved file counts at its old and its new place.
	diff, err := r.git(slices.Concat([]string{"diff", "--name-only", "--no-renames", "-z"}, sides, only)...)
	if err != nil {
		return changes{}, err
	}
	if to == "" && len(paths) == 0 {
		untracked, err := r.git("ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return changes{}, err
		}
		diff += "\x00" + untracked
	}
	names := strings.FieldsFunc(diff, func(r rune) bool { return r == 0 })
	if len(names) == 0 {
		return changes{}, nil
	}
	if len(paths) == 0 {
		only = append(only, ".")
	}
	only = append(only, ":!*.md", ":!*_test.go")
	lines, err := r.git(slices.Concat([]string{"-c", "core.quotePath=false", "diff", "--no-renames", "--no-ext-diff", "--no-color", "--unified=0",
		"--src-prefix=a/", "--dst-prefix=b/"}, sides, only)...)
	if err != nil {
		return changes{}, err
	}
	found := changes{files: names, images: images(lines)}
	if slices.Contains(names, makefile) {
		before, _ := r.git("show", from+":"+makefile) // none when it is new
		after, err := r.file(to, makefile)
		if err != nil {
			return changes{}, err
		}
		found.targets = makeTargets(lines, before, after)
	}
	return found, nil
}

// file returns a file in a commit, or in the working tree when commit is "".
// It is empty when the file does not exist.
func (r repository) file(commit, name string) (string, error) {
	if commit != "" {
		content, _ := r.git("show", commit+":"+name)
		return content, nil
	}
	content, err := os.ReadFile(filepath.Join(r.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	return string(content), err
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
// or on every commit when of is "", the latest first.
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
		if _, err := r.git("merge-base", "--is-ancestor", commit, cmp.Or(of, commit)); err == nil {
			found = append(found, record{commit, at})
		}
	}
	slices.Reverse(found)
	return found, nil
}

// reminder names the merges that skipped a required check, and says when the
// last full run is too long ago. It is "" when there is nothing to say.
func (r repository) reminder(now time.Time, s selector) (string, error) {
	// Not only when a full run is due: that has the end-to-end suites alone.
	since, err := r.firstRecord(s)
	if err != nil {
		return "", err
	}
	if start := now.Add(-covering); since.Before(start) {
		since = start
	}
	skipped, err := r.skipped(s, required, "--since="+since.Format(time.RFC3339), mainBranch)
	if err != nil {
		return "", err
	}
	full, err := r.fullReminder(now, s)
	if len(skipped) == 0 {
		return full, err
	}
	text := "REMINDER: these merges skipped required checks, and no run on this machine covers them:\n" + strings.Join(skipped, "\n") +
		"\nA run of the check on a commit that contains the merge ends this."
	if full != "" {
		text += "\n\n" + full
	}
	return text, err
}

// fullReminder says when the last full run on main was, or "" when it is not
// due, and which merges since then skipped a recommended check.
func (r repository) fullReminder(now time.Time, s selector) (string, error) {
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
	text := fmt.Sprintf("REMINDER: the last full end-to-end run on main was on %s, %d commits ago.\n",
		runs[0].time.Local().Format("2006-01-02 15:04"), merges)
	skipped, err := r.skipped(s, recommended, runs[0].commit+".."+mainBranch)
	if len(skipped) > 0 {
		text += "These merges skipped recommended checks, and no run on this machine covers them:\n" + strings.Join(skipped, "\n") + "\n"
	}
	return text + how, err
}

// covering is how long before a merge a run on its branch can be, and how long
// a merge that skipped a required check is named.
const covering = 14 * 24 * time.Hour

// skipped lists the commits that git log finds for revisions, by first parent,
// with the checks of their change at this level that no recorded run covers. A
// run covers a commit when the files of its change that matter to the check are
// the same. A required check is covered by a later run with the commit in it too.
func (r repository) skipped(s selector, want level, revisions ...string) ([]string, error) {
	out, err := r.git(append([]string{"log", "--first-parent", "--min-parents=1", "--reverse", "--format=%H %ct %s"}, revisions...)...)
	if err != nil || out == "" {
		return nil, err
	}
	passed := map[string][]record{}
	var lines []string
	for line := range strings.Lines(out) {
		fields := strings.SplitN(strings.TrimSpace(line), " ", 3)
		commit, subject := fields[0], fields[2]
		seconds, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			return nil, err
		}
		merged := time.Unix(seconds, 0)
		own, err := r.diff(commit+"^", commit)
		if err != nil {
			return nil, err
		}
		var missing []string
		for _, c := range s.checks {
			if s.reason(c, own).level != want {
				continue
			}
			runs, known := passed[c.name]
			if !known {
				if runs, err = r.records(c.name, ""); err != nil {
					return nil, err
				}
				passed[c.name] = runs
			}
			if want == required && r.repeated(runs, commit) {
				continue
			}
			if !r.covered(s, c, runs, commit, merged, own) {
				missing = append(missing, c.name)
			}
		}
		if len(missing) > 0 {
			lines = append(lines, fmt.Sprintf("  %.7s %s: %s", commit, subject, strings.Join(missing, ", ")))
		}
	}
	return lines, nil
}

// covered says whether one of the runs of a check was on the branch of a merge.
func (r repository) covered(s selector, c check, runs []record, commit string, merged time.Time, own changes) bool {
	for _, run := range runs {
		if run.time.After(merged) || merged.Sub(run.time) > covering {
			continue
		}
		later, err := r.diff(run.commit, commit, own.files...)
		if err != nil {
			continue // the commit is gone
		}
		if s.reason(c, later.only(own)).level == unaffected {
			return true
		}
	}
	return false
}

// repeated says whether one of the runs was on something that contains the commit.
func (r repository) repeated(runs []record, commit string) bool {
	return slices.ContainsFunc(runs, func(run record) bool {
		_, err := r.git("merge-base", "--is-ancestor", commit, run.commit)
		return err == nil
	})
}

// firstRecord is when this machine first noted a run, or now when it never
// did. What was merged before that may well have been checked.
func (r repository) firstRecord(s selector) (time.Time, error) {
	first := time.Now()
	for _, c := range append([]check{{name: fullRun}}, s.checks...) {
		runs, err := r.records(c.name, "")
		if err != nil {
			return first, err
		}
		// The latest is first.
		if len(runs) > 0 && runs[len(runs)-1].time.Before(first) {
			first = runs[len(runs)-1].time
		}
	}
	return first, nil
}
