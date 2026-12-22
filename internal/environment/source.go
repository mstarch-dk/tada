package environment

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
	"strings"
	"time"
)

var commitPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// Source is a clone that knows only the default branch of a repository, so
// nothing else can become a snapshot (threat T23). It has no working tree, and
// git finds no configuration, hooks or credentials.
type Source struct {
	dir string
	tip string
	env []string // for the fetch, with a token
}

// Fetch makes a clone in an empty directory. For a fixture, address is the
// directory of its repository, or its URL on a git host; otherwise leave it
// empty.
func Fetch(ctx context.Context, dir string, spec Specification, address string) (*Source, error) {
	return FetchWithToken(ctx, dir, spec, address, "")
}

// FetchWithToken is Fetch with a token for the git host of a fixture, which
// git sends to that address and nowhere else.
func FetchWithToken(ctx context.Context, dir string, spec Specification, address, token string) (*Source, error) {
	protocol := "file"
	var env []string
	switch {
	case !strings.HasPrefix(spec.Repository, fixturePrefix):
		if address != "" || token != "" {
			return nil, errors.New("only a fixture can come from another address than that in its specification, or with a token")
		}
		protocol, address = "https", spec.Repository
	case strings.HasPrefix(address, "http://") || strings.HasPrefix(address, "https://"):
		protocol, _, _ = strings.Cut(address, ":")
		if token != "" {
			login := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
			// In the environment, because arguments can be seen by others.
			env = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http." + address + ".extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic " + login}
		}
	case token != "":
		return nil, errors.New("a token is only for a fixture on a git host")
	case !filepath.IsAbs(address):
		return nil, fmt.Errorf("%s: want the full path or the URL of its repository", spec.Repository)
	}
	s := &Source{dir: dir, env: env}
	if _, err := s.git(ctx, "init", "--quiet", "--bare", "--template=", "."); err != nil {
		return nil, err
	}
	// An archive must have every file. The repository could leave some out with
	// export-ignore, which would hide them from a gate.
	if err := os.Mkdir(filepath.Join(dir, "info"), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "info", "attributes"), []byte("* -export-ignore -export-subst\n"), 0o600); err != nil {
		return nil, err
	}
	// HEAD of the other side is its default branch.
	defer func() { s.env = nil }() // only the fetch needs the token
	if _, err := s.git(ctx, "-c", "protocol.allow=never", "-c", "protocol."+protocol+".allow=always", "-c", "transfer.fsckObjects=true",
		"fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--", address, "+HEAD:refs/heads/default"); err != nil {
		return nil, err
	}
	tip, err := s.git(ctx, "rev-parse", "--verify", "refs/heads/default")
	if err != nil {
		return nil, err
	}
	s.tip = strings.TrimSpace(string(tip))
	return s, nil
}

// Commit checks that a commit is on the default branch. Empty means its tip.
func (s *Source) Commit(ctx context.Context, commit string) (string, error) {
	if commit == "" {
		return s.tip, nil
	}
	if !commitPattern.MatchString(commit) {
		return "", fmt.Errorf("commit %q: want the full hash", commit)
	}
	if _, err := s.git(ctx, "merge-base", "--is-ancestor", commit, s.tip); err != nil {
		return "", fmt.Errorf("commit %s is not on the default branch: %w", commit, err)
	}
	return commit, nil
}

// day on which a commit was made.
func (s *Source) day(ctx context.Context, commit string) (string, error) {
	out, err := s.git(ctx, "show", "--no-patch", "--format=%ct", commit)
	if err != nil {
		return "", err
	}
	var seconds int64
	if _, err := fmt.Sscan(string(out), &seconds); err != nil {
		return "", err
	}
	return time.Unix(seconds, 0).UTC().Format(time.DateOnly), nil
}

// Archive writes the files of a commit as a tar.
func (s *Source) Archive(ctx context.Context, commit string, to io.Writer) error {
	if !commitPattern.MatchString(commit) {
		return fmt.Errorf("commit %q: want the full hash", commit)
	}
	return s.run(ctx, to, "archive", "--format=tar", commit)
}

// files of a commit below some directories.
func (s *Source) files(ctx context.Context, commit string, paths ...string) ([]string, error) {
	out, err := s.git(ctx, append([]string{"ls-tree", "-r", "-z", "--name-only", commit, "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 }), nil
}

func (s *Source) read(ctx context.Context, commit, path string) ([]byte, error) {
	return s.git(ctx, "cat-file", "blob", commit+":"+path)
}

func (s *Source) git(ctx context.Context, args ...string) ([]byte, error) {
	var out bytes.Buffer
	err := s.run(ctx, &out, args...)
	return out.Bytes(), err
}

func (s *Source) run(ctx context.Context, to io.Writer, args ...string) error {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = s.dir, to, &stderr
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_TERMINAL_PROMPT=0", "GIT_DIR=" + s.dir, "LC_ALL=C",
	}
	cmd.Env = append(cmd.Env, s.env...)
	if args[0] != "archive" { // whose reader may take its time after git has ended
		cmd.WaitDelay = 5 * time.Second
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}
