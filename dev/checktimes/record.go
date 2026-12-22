package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// record is one run of a check, as one line of JSON.
type record struct {
	ID string `json:"id"`
	// Parent is the make check or e2e-full that started this one.
	Parent string `json:"parent,omitempty"`
	// Source is live, or transcript for a run that was imported later. Those
	// have no wait, packages, tests or steps.
	Source   string            `json:"source"`
	Check    string            `json:"check"`
	Args     map[string]string `json:"args,omitempty"`
	Task     string            `json:"task"`
	Branch   string            `json:"branch"`
	Commit   string            `json:"commit"`
	Dirty    bool              `json:"dirty"`
	Worktree string            `json:"worktree"`
	Start    time.Time         `json:"start"`
	Seconds  float64           `json:"seconds"`
	Result   string            `json:"result"`
	measured
}

const (
	live        = "live"
	passed      = "passed"
	failed      = "failed"
	interrupted = "interrupted"
)

// containers only start other checks, whose records have the details.
var containers = map[string]bool{"check": true, "e2e-full": true}

// variables change what a check does, so runs with other values do not compare.
var variables = []string{"RUN", "TESTS", "PROTECTED_PATHS", "QUICK", "STEP", "SSH", "SANDBOX_RUNTIME", "SANDBOX_PROXY"}

func arguments(check string, getenv func(string) string) map[string]string {
	names := variables
	if check == "check" {
		names = []string{"WITH"}
	}
	found := map[string]string{}
	for _, name := range names {
		if value := getenv(name); value != "" {
			found[name] = value
		}
	}
	return found
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out)), nil
}

// describe fills in what is worked on in a worktree.
func (r *record) describe(dir string) error {
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	branch, _ := git(dir, "symbolic-ref", "--short", "--quiet", "HEAD") // none when detached
	commit, err := git(dir, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	status, err := git(dir, "status", "--porcelain")
	if err != nil {
		return err
	}
	r.Worktree, r.Branch, r.Commit, r.Dirty = root, branch, commit, status != ""
	r.Task = os.Getenv("TADA_TASK")
	if r.Task == "" {
		r.Task = taskOf(cmp.Or(branch, filepath.Base(root)), func(id string) bool {
			found, _ := filepath.Glob(filepath.Join(root, "backlog", "*", "task-"+id+" - *"))
			return len(found) > 0
		})
	}
	return nil
}

var taskNumber = regexp.MustCompile(`(?i)\btask-(\d+(?:-\d+)*)\b`)

// taskOf returns the Backlog task that a branch names: claude/task-21-7-gates
// is TASK-21.7. Numbers after that can belong to the title, so the longest one
// that exists counts. A branch without a task stands for itself.
func taskOf(branch string, exists func(id string) bool) string {
	if match := taskNumber.FindStringSubmatch(branch); match != nil {
		for numbers := strings.Split(match[1], "-"); len(numbers) > 0; numbers = numbers[:len(numbers)-1] {
			if id := strings.Join(numbers, "."); exists(id) {
				return "TASK-" + id
			}
		}
	}
	return branch
}

// file is in the git directory that all worktrees share.
func file(dir string) (string, error) {
	common, err := git(dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	return filepath.Join(common, "tada-check-times", "runs.jsonl"), err
}

// save appends the record in one write, so worktrees do not disturb each other.
func (r record) save(name string) error {
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(append(line, '\n'))
	return cmp.Or(err, f.Close())
}

func load(name string) ([]record, error) {
	f, err := os.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var records []record
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 64<<20)
	for n := 1; lines.Scan(); n++ {
		var r record
		if err := json.Unmarshal(lines.Bytes(), &r); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", name, n, err)
		}
		records = append(records, r)
	}
	return records, lines.Err()
}
