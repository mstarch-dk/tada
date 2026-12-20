package stagingsync

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Remote is one branch of a repository on a git host.
type Remote struct {
	URL    string
	Branch string // without refs/heads/
	User   string // empty: no login
	Token  string
}

func (r Remote) ref() string { return "refs/heads/" + r.Branch }

// git is a bare repository of our own. It has no working tree, and nothing that
// a repository contains can start a program here (threat T19): no hooks, no
// configuration from outside, no submodules and only known protocols.
type git struct {
	dir string
	env []string
}

func openGit(ctx context.Context, dir string, remotes ...Remote) (*git, error) {
	config := [][2]string{
		{"core.hooksPath", "/dev/null"},
		{"fetch.fsckObjects", "true"},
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
		"LC_ALL=C", // fetch reads an error message
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_ALLOW_PROTOCOL=file:http:https",
		fmt.Sprintf("GIT_CONFIG_COUNT=%d", len(config)),
	}
	for i, entry := range config {
		env = append(env, fmt.Sprintf("GIT_CONFIG_KEY_%d=%s", i, entry[0]), fmt.Sprintf("GIT_CONFIG_VALUE_%d=%s", i, entry[1]))
	}
	g := &git{dir: dir, env: env}
	_, err := g.run(ctx, "init", "--quiet", "--bare", "--template=")
	return g, err
}

// gitError is a git command that ended with an error.
type gitError struct {
	command string
	code    int
	stderr  string
}

func (e *gitError) Error() string {
	return fmt.Sprintf("git %s: exit code %d: %s", e.command, e.code, strings.TrimSpace(e.stderr))
}

func (g *git) run(ctx context.Context, args ...string) (string, error) {
	return g.runWith(ctx, nil, "", args...)
}

func (g *git) runWith(ctx context.Context, env []string, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir=" + g.dir}, args...)...)
	cmd.Env = append(append([]string{}, g.env...), env...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return stdout.String(), &gitError{command: args[0], code: exit.ExitCode(), stderr: stderr.String()}
	}
	return stdout.String(), err
}

// fetch gets the branch of a remote and returns its commit.
func (g *git) fetch(ctx context.Context, remote Remote, local string) (string, error) {
	_, err := g.run(ctx, "fetch", "--quiet", "--no-tags", "--no-recurse-submodules", "--no-write-fetch-head",
		"--", remote.URL, "+"+remote.ref()+":"+local)
	var failed *gitError
	if errors.As(err, &failed) && strings.Contains(failed.stderr, "couldn't find remote ref") {
		return "", fmt.Errorf("%w: %s on %s", ErrNoBranch, remote.Branch, remote.URL)
	}
	if err != nil {
		return "", err
	}
	return g.resolve(ctx, local)
}

func (g *git) resolve(ctx context.Context, revision string) (string, error) {
	out, err := g.run(ctx, "rev-parse", "--verify", "--end-of-options", revision)
	return strings.TrimSpace(out), err
}

// is tells if git answers yes (0) or no (1).
func (g *git) is(ctx context.Context, args ...string) (bool, error) {
	_, err := g.run(ctx, args...)
	var failed *gitError
	if errors.As(err, &failed) && failed.code == 1 {
		return false, nil
	}
	return err == nil, err
}

func (g *git) isAncestor(ctx context.Context, ancestor, commit string) (bool, error) {
	return g.is(ctx, "merge-base", "--is-ancestor", ancestor, commit)
}

// commit is what a commit says about itself.
type commit struct {
	hash    string
	tree    string
	parents []string
	date    string // of the committer
	author  string // the date of the author
	message string
}

func (g *git) read(ctx context.Context, hash string) (commit, error) {
	out, err := g.run(ctx, "show", "--no-patch", "--no-show-signature", "--format=%H%n%T%n%P%n%cI%n%aI%n%B", "--end-of-options", hash)
	if err != nil {
		return commit{}, err
	}
	lines := strings.SplitN(out, "\n", 6)
	if len(lines) != 6 {
		return commit{}, fmt.Errorf("git show %s: unexpected answer", hash)
	}
	return commit{
		hash: lines[0], tree: lines[1], parents: strings.Fields(lines[2]),
		date: lines[3], author: lines[4], message: strings.TrimSpace(lines[5]),
	}, nil
}

// write makes a commit. The dates are given, so that the same input always
// gives the same commit, also when a step is repeated after a crash.
func (g *git) write(ctx context.Context, tree, message, date, author string, parents ...string) (string, error) {
	args := []string{"commit-tree", tree}
	for _, parent := range parents {
		args = append(args, "-p", parent)
	}
	out, err := g.runWith(ctx, []string{"GIT_COMMITTER_DATE=" + date, "GIT_AUTHOR_DATE=" + author}, message, args...)
	return strings.TrimSpace(out), err
}

// merge applies the difference between base and theirs to ours. With conflicts,
// it returns their files, and the tree has markers in them.
func (g *git) merge(ctx context.Context, base, ours, theirs string) (tree string, conflicts []string, err error) {
	// .gitattributes is not read: it comes from the repository and can choose
	// how files are merged.
	empty, err := g.run(ctx, "hash-object", "-t", "tree", "--stdin")
	if err != nil {
		return "", nil, err
	}
	out, err := g.runWith(ctx, []string{"GIT_ATTR_SOURCE=" + strings.TrimSpace(empty)}, "",
		"merge-tree", "--write-tree", "-z", "--name-only", "--no-messages", "--merge-base="+base, ours, theirs)
	var failed *gitError
	conflict := errors.As(err, &failed) && failed.code == 1
	if err != nil && !conflict {
		return "", nil, err
	}
	fields := strings.Split(strings.Trim(out, "\x00"), "\x00")
	if conflict {
		return fields[0], fields[1:], nil
	}
	return fields[0], nil, nil
}
