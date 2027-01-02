// Package gitclone is the only way in which tada's services read git data that
// a run could have written (threat T19). They never run git in a directory that
// comes from a sandbox: they fetch into a clone of their own.
//
// The clone is bare, so nothing of a repository becomes a file here. Hooks,
// submodules, LFS and configuration from outside are off, objects are checked
// when they arrive, and sizes are limited.
package gitclone

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

var (
	// ErrNoBranch means that the branch does not exist.
	ErrNoBranch = errors.New("branch does not exist")
	// ErrRefused means that git data is not what tada accepts. Trying again
	// does not help.
	ErrRefused = errors.New("refused git data")
	// ErrMoved means that a branch has commits that a push does not contain.
	ErrMoved = errors.New("the branch has other commits")
)

const (
	maxPack   = 2 << 30  // of a file that git writes, so of what one fetch brings
	maxOutput = 64 << 20 // of one command that is read into memory
)

// Remote is one branch of a repository on a git host.
type Remote struct {
	URL    string
	Branch string // without refs/heads/
	User   string // empty: no login
	Token  string
	// Hidden: it is a ref of Upload, and no branch.
	Hidden bool
}

// Ref is the full name of the branch. It never looks like an option.
func (r Remote) Ref() string {
	if r.Hidden {
		return "refs/tada/" + r.Branch
	}
	return "refs/heads/" + r.Branch
}

var (
	branchName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*(/[A-Za-z0-9_][A-Za-z0-9_.-]*)*$`)
	commitHash = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
)

// CheckBranch refuses names that git or a shell could read as something else.
func CheckBranch(name string) error {
	if !branchName.MatchString(name) || len(name) > 200 || strings.Contains(name, "..") || strings.HasSuffix(name, ".") ||
		strings.HasSuffix(name, ".lock") || strings.Contains(name, ".lock/") || strings.Contains(name, "./") {
		return fmt.Errorf("%w: the name of the branch %q", ErrRefused, name)
	}
	return nil
}

// Clone is a bare repository of our own.
type Clone struct {
	dir     string
	env     []string
	maxPack int64
	// waitDelay is how long the output may stay open after git has ended or
	// was stopped.
	waitDelay time.Duration
}

// Open makes or opens a clone in dir, which must be ours alone. It can be
// deleted at any time. The remotes are those that need a login.
func Open(ctx context.Context, dir string, remotes ...Remote) (*Clone, error) {
	config := [][2]string{
		{"core.hooksPath", "/dev/null"},
		{"core.protectHFS", "true"}, // names that are .git on another system
		{"core.protectNTFS", "true"},
		{"fetch.fsckObjects", "true"},
		{"fetch.recurseSubmodules", "false"},
		{"gc.auto", "0"}, // nothing in the background
		{"maintenance.auto", "false"},
		{"http.followRedirects", "false"},
		{"merge.conflictStyle", "diff3"}, // the common version is readable too
		{"user.name", "tada"},
		{"user.email", "tada@example.invalid"},
	}
	for _, remote := range remotes {
		if remote.User != "" {
			login := base64.StdEncoding.EncodeToString([]byte(remote.User + ":" + remote.Token))
			config = append(config, [2]string{"http." + remote.URL + ".extraHeader", "Authorization: Basic " + login})
		}
	}
	// The logins are in the environment, because arguments can be seen by
	// other users of the machine.
	env := []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=/nonexistent",
		"LC_ALL=C", // error messages are read
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_LFS_SKIP_SMUDGE=1",
		"GIT_ALLOW_PROTOCOL=file:http:https",
		fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(config)),
	}
	for i, entry := range config {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, entry[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, entry[1]))
	}
	c := &Clone{dir: dir, env: env, maxPack: maxPack, waitDelay: 5 * time.Second}
	if _, err := c.Run(ctx, "init", "--quiet", "--bare", "--template="); err != nil {
		return nil, err
	}
	// A repository could leave files out of an archive with export-ignore,
	// which would hide them from a gate.
	if err := os.MkdirAll(filepath.Join(dir, "info"), 0o700); err != nil {
		return nil, err
	}
	return c, os.WriteFile(filepath.Join(dir, "info", "attributes"), []byte("* -export-ignore -export-subst\n"), 0o600)
}

// Error is a git command that ended with an error.
type Error struct {
	Command string
	Code    int
	Stderr  string
}

func (e *Error) Error() string {
	return fmt.Sprintf("git %s: exit code %d: %.2000s", e.Command, e.Code, strings.TrimSpace(e.Stderr))
}

// Run runs a git command and returns what it printed. Arguments that are not
// constant belong after --, or must have been checked.
func (c *Clone) Run(ctx context.Context, args ...string) (string, error) {
	return c.RunWith(ctx, nil, "", args...)
}

// RunWith is Run with more variables and an input.
func (c *Clone) RunWith(ctx context.Context, env []string, stdin string, args ...string) (string, error) {
	out := limited{left: maxOutput}
	err := c.stream(ctx, env, strings.NewReader(stdin), &out, args...)
	if err == nil && out.left < 0 {
		err = fmt.Errorf("%w: git %s printed more than %d MB", ErrRefused, args[0], maxOutput>>20)
	}
	return out.String(), err
}

func (c *Clone) stream(ctx context.Context, env []string, stdin io.Reader, stdout io.Writer, args ...string) error {
	// git has no limit on the size of a fetch, so the shell sets one on the
	// files that it writes. The unit is 512 bytes.
	cmd := exec.CommandContext(ctx, "sh", append([]string{
		"-c", `ulimit -f "$1" && shift && exec git "$@"`, "git", strconv.FormatInt(c.maxPack/512, 10), "--git-dir=" + c.dir,
	}, args...)...)
	cmd.Env = append(append([]string{}, c.env...), env...)
	// git fetches with a process of its own, which would wait on for a host that
	// never answers. So the whole group ends with the context.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Stdin, cmd.Stdout = stdin, stdout
	stderr := limited{left: 64 << 10}
	cmd.Stderr = &stderr
	if args[0] != "archive" { // whose reader may take its time after git has ended
		cmd.WaitDelay = c.waitDelay
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return &Error{Command: args[0], Code: exit.ExitCode(), Stderr: stderr.String()}
	}
	return err
}

// limited keeps the start of what is written. left is below zero if something
// is missing. The buffer is not embedded: io.Copy would use its ReadFrom, which
// knows no limit.
type limited struct {
	kept bytes.Buffer
	left int
}

func (l *limited) String() string { return l.kept.String() }

func (l *limited) Write(data []byte) (int, error) {
	if l.left >= 0 {
		l.kept.Write(data[:min(len(data), l.left)])
		l.left -= len(data)
	}
	return len(data), nil
}

// Fetch gets the branch of a remote as the ref local, and returns its commit.
func (c *Clone) Fetch(ctx context.Context, remote Remote, local string) (string, error) {
	if err := CheckBranch(remote.Branch); err != nil {
		return "", err
	}
	_, err := c.Run(ctx, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head",
		"--", remote.URL, "+"+remote.Ref()+":"+local)
	if failed, ok := errors.AsType[*Error](err); ok {
		switch {
		case strings.Contains(failed.Stderr, "couldn't find remote ref"):
			return "", fmt.Errorf("%w: %s on %s", ErrNoBranch, remote.Branch, remote.URL)
		case strings.Contains(failed.Stderr, "fsck error"), strings.Contains(failed.Stderr, "File size limit exceeded"),
			strings.Contains(failed.Stderr, "File too large"), strings.Contains(failed.Stderr, "signal 25"): // SIGXFSZ
			return "", fmt.Errorf("%w: %w", ErrRefused, err)
		}
	}
	if err != nil {
		return "", err
	}
	return c.Resolve(ctx, local)
}

// Push puts a commit on a branch of a remote. It never forces: if the branch
// has other commits, the error is ErrMoved. Pushing the same again is no error.
func (c *Clone) Push(ctx context.Context, remote Remote, commit string) error {
	if err := errors.Join(CheckBranch(remote.Branch), checkHash(commit)); err != nil {
		return err
	}
	_, err := c.Run(ctx, "push", "--quiet", "--", remote.URL, commit+":"+remote.Ref())
	var failed *Error
	if errors.As(err, &failed) && (strings.Contains(failed.Stderr, "(fetch first)") || strings.Contains(failed.Stderr, "(non-fast-forward)")) {
		return fmt.Errorf("%w: %s", ErrMoved, remote.Branch)
	}
	return err
}

// Replace makes a branch of a remote point to a commit, whatever it had before.
// Only for branches that nobody but tada writes. An empty commit deletes the
// branch, which is no error if it does not exist.
func (c *Clone) Replace(ctx context.Context, remote Remote, commit string) error {
	if err := CheckBranch(remote.Branch); err != nil {
		return err
	}
	if commit != "" {
		if err := checkHash(commit); err != nil {
			return err
		}
	}
	_, err := c.Run(ctx, "push", "--quiet", "--force", "--", remote.URL, commit+":"+remote.Ref())
	var failed *Error
	if commit == "" && errors.As(err, &failed) && strings.Contains(failed.Stderr, "remote ref does not exist") {
		return nil
	}
	return err
}

// Upload brings a commit to a remote as a ref that is no branch, so nothing there
// starts for it and nobody sees it as one. An empty commit deletes it.
func (c *Clone) Upload(ctx context.Context, remote Remote, ref, commit string) error {
	if err := CheckBranch(ref); err != nil {
		return err
	}
	if commit != "" {
		if err := checkHash(commit); err != nil {
			return err
		}
	}
	_, err := c.Run(ctx, "push", "--quiet", "--force", "--", remote.URL, commit+":refs/tada/"+ref)
	var failed *Error
	if commit == "" && errors.As(err, &failed) && strings.Contains(failed.Stderr, "remote ref does not exist") {
		return nil
	}
	return err
}

// Resolve returns the hash of a revision.
func (c *Clone) Resolve(ctx context.Context, revision string) (string, error) {
	out, err := c.Run(ctx, "rev-parse", "--verify", "--end-of-options", revision)
	return strings.TrimSpace(out), err
}

// Is tells if git answers yes (0) or no (1).
func (c *Clone) Is(ctx context.Context, args ...string) (bool, error) {
	_, err := c.Run(ctx, args...)
	var failed *Error
	if errors.As(err, &failed) && failed.Code == 1 {
		return false, nil
	}
	return err == nil, err
}

// IsAncestor tells if commit has ancestor in its history.
func (c *Clone) IsAncestor(ctx context.Context, ancestor, commit string) (bool, error) {
	return c.Is(ctx, "merge-base", "--is-ancestor", ancestor, commit)
}

// Commit is what a commit says about itself.
type Commit struct {
	Hash    string
	Tree    string
	Parents []string
	Date    string // of the committer
	Author  string // the date of the author
	Message string
}

// Read returns a commit.
func (c *Clone) Read(ctx context.Context, hash string) (Commit, error) {
	out, err := c.Run(ctx, "show", "--no-patch", "--no-show-signature", "--format=%H%n%T%n%P%n%cI%n%aI%n%B", "--end-of-options", hash)
	if err != nil {
		return Commit{}, err
	}
	lines := strings.SplitN(out, "\n", 6)
	if len(lines) != 6 {
		return Commit{}, fmt.Errorf("git show %s: unexpected answer", hash)
	}
	return Commit{
		Hash: lines[0], Tree: lines[1], Parents: strings.Fields(lines[2]),
		Date: lines[3], Author: lines[4], Message: strings.TrimSpace(lines[5]),
	}, nil
}

// Write makes a commit. The dates are given, so that the same input always
// gives the same commit, also when a step is repeated after a crash.
func (c *Clone) Write(ctx context.Context, tree, message, date, author string, parents ...string) (string, error) {
	args := []string{"commit-tree", tree}
	for _, parent := range parents {
		args = append(args, "-p", parent)
	}
	out, err := c.RunWith(ctx, []string{"GIT_COMMITTER_DATE=" + date, "GIT_AUTHOR_DATE=" + author}, message, args...)
	return strings.TrimSpace(out), err
}

// noAttributes lets git read no .gitattributes: it comes from the repository
// and can choose how files are compared and merged.
func (c *Clone) noAttributes(ctx context.Context) (string, error) {
	empty, err := c.Run(ctx, "hash-object", "-w", "-t", "tree", "--stdin")
	return "GIT_ATTR_SOURCE=" + strings.TrimSpace(empty), err
}

// Merge applies the difference between base and theirs to ours. With conflicts,
// it returns their files, and the tree has markers in them.
func (c *Clone) Merge(ctx context.Context, base, ours, theirs string) (tree string, conflicts []string, err error) {
	attributes, err := c.noAttributes(ctx)
	if err != nil {
		return "", nil, err
	}
	out, err := c.RunWith(ctx, []string{attributes}, "",
		"merge-tree", "--write-tree", "-z", "--name-only", "--no-messages", "--merge-base="+base, ours, theirs)
	var failed *Error
	conflict := errors.As(err, &failed) && failed.Code == 1
	if err != nil && !conflict {
		return "", nil, err
	}
	fields := strings.Split(strings.Trim(out, "\x00"), "\x00")
	if conflict {
		return fields[0], fields[1:], nil
	}
	return fields[0], nil, nil
}

// Apply returns the tree of a commit with a patch. The patch can come from a
// sandbox: git refuses paths that leave the repository, and nothing is written
// except objects. Check the result with Check before using it.
func (c *Clone) Apply(ctx context.Context, commit string, patch []byte) (string, error) {
	index, err := os.CreateTemp(c.dir, "apply-")
	if err != nil {
		return "", err
	}
	_ = index.Close()
	_ = os.Remove(index.Name()) // git wants a name without a file
	defer func() { _ = os.Remove(index.Name()) }()
	attributes, err := c.noAttributes(ctx)
	if err != nil {
		return "", err
	}
	env := []string{"GIT_INDEX_FILE=" + index.Name(), attributes}
	if _, err := c.RunWith(ctx, env, "", "read-tree", commit); err != nil {
		return "", err
	}
	err = c.stream(ctx, env, bytes.NewReader(patch), io.Discard, "apply", "--cached", "--whitespace=nowarn", "-")
	if _, ok := errors.AsType[*Error](err); ok {
		return "", fmt.Errorf("%w: the patch cannot be applied: %w", ErrRefused, err)
	}
	if err != nil {
		return "", err
	}
	tree, err := c.RunWith(ctx, env, "", "write-tree")
	return strings.TrimSpace(tree), err
}

// Archive writes the files of a commit as a tar, all of them. The reader can
// start late and be slow. When ctx ends, git ends too, but a write that waits
// goes on waiting: close the reader of a pipe.
func (c *Clone) Archive(ctx context.Context, commit string, to io.Writer) error {
	if err := checkHash(commit); err != nil {
		return err
	}
	return c.stream(ctx, nil, nil, to, "archive", "--format=tar", commit)
}

func checkHash(hash string) error {
	if !commitHash.MatchString(hash) {
		return fmt.Errorf("%w: %q is not a full hash", ErrRefused, hash)
	}
	return nil
}
