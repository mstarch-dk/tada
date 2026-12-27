package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// A person goes on with the work of a run in their own clone of the product
// (TASK-21.18 [Live steering]). They get the change of the run as a commit on a
// new branch, and give back what they change after it. Nothing here touches the
// files that are checked out, and no login for another service is needed.

// The settings of a branch that tada takeover made: its run, and the commit after
// which the work of the person begins.
const (
	branchRun   = "tadaRun"
	branchStart = "tadaStart"
)

// mostHandBack is what api takes in one request, with room for the rest of it.
const mostHandBack = 900 << 10

// repo is the clone of the person in which the command was called.
type repo struct{ dir string }

func openRepo(ctx context.Context) (repo, error) {
	dir, err := repo{"."}.git(ctx, "rev-parse", "--show-toplevel")
	return repo{dir}, err
}

func (r repo) git(ctx context.Context, args ...string) (string, error) {
	return r.gitWith(ctx, nil, nil, args...)
}

func (r repo) gitWith(ctx context.Context, env []string, stdin io.Reader, args ...string) (string, error) {
	command := exec.CommandContext(ctx, "git", append([]string{"--no-pager", "-C", r.dir}, args...)...) //nolint:gosec // no shell, and values from the server are checked
	command.Env = append(os.Environ(), env...)
	var out, problem bytes.Buffer
	command.Stdin, command.Stdout, command.Stderr = stdin, &out, &problem
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(problem.String()))
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}

func (r repo) has(ctx context.Context, commit string) bool {
	_, err := r.git(ctx, "cat-file", "-e", commit+"^{commit}")
	return err == nil
}

// takeOver makes the person the one who has a run, and brings its change into
// their clone. It can be repeated, for example after Ctrl-C.
func takeOver(ctx context.Context, args []string) error {
	r, err := openRepo(ctx)
	if err != nil {
		return errors.New("call this in your own clone of the product, because the branch is made there. Nobody has taken the run over")
	}
	client, _, err := runs()
	if err != nil {
		return err
	}
	id := args[0]
	if _, err := client.TakeOverRun(ctx, connect.NewRequest(&tadav1.TakeOverRunRequest{RunId: id, Reason: strings.Join(args[1:], " ")})); err != nil {
		return err
	}
	say("the run is yours as soon as its work is safe: an agent stops at once, gates and a reviewer finish their step")
	taken, err := waitForChange(ctx, client, id)
	if err != nil {
		return err
	}
	branch, start, err := r.branchFor(ctx, id, taken)
	if err != nil {
		return fmt.Errorf("the run is yours, but its branch is not here yet: %w. Then call the command again", err)
	}
	if taken.Reason != "" {
		say("\n%s", indent(revealed(taken.Reason)))
	}
	say("\nThe branch %s has the work so far, for %s: %s", branch, oneLine(taken.Item), oneLine(taken.Title))
	say("  git switch %s", branch)
	if start != taken.BaseCommit {
		say("  git show %s", start[:12])
		say("An agent wrote that commit, and perhaps nobody has read it. Read it before you run it, or let your assistant work there")
	}
	say("Commit your changes after it, without a merge and without a rebase. Then, on that branch:")
	say("  tada hand-back %s [message]", id)
	say("To give the run back without a change: tada resume run %s", id)
	return nil
}

func waitForChange(ctx context.Context, client tadav1connect.RunServiceClient, id string) (*tadav1.GetTakeoverResponse, error) {
	for {
		answer, err := client.GetTakeover(ctx, connect.NewRequest(&tadav1.GetTakeoverRequest{RunId: id}))
		switch {
		case ctx.Err() != nil:
			return nil, fmt.Errorf("the run becomes yours without this command too; tada takeover %s goes on with it", id)
		case err != nil:
			return nil, err
		case answer.Msg.Ready:
			return answer.Msg, nil
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
}

var (
	hash     = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	itemName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*-[0-9]+(\.[0-9]+)*$`)
)

// branchFor returns the branch with the change of a run and the commit after which
// the person works. One from an earlier call for the same change stays as it is.
func (r repo) branchFor(ctx context.Context, id string, taken *tadav1.GetTakeoverResponse) (branch, start string, err error) {
	if !hash.MatchString(taken.BaseCommit) || !hash.MatchString(taken.Tree) || !itemName.MatchString(taken.Item) {
		return "", "", errors.New("the server sent something that is no change")
	}
	if err := r.fetch(ctx, taken); err != nil {
		return "", "", err
	}
	name := "tada/" + taken.Item
	branch = name
	for n := 2; ; n++ {
		if _, err := r.git(ctx, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch); err != nil {
			break
		}
		run, _ := r.git(ctx, "config", "--get", "branch."+branch+"."+branchRun)
		start, _ := r.git(ctx, "config", "--get", "branch."+branch+"."+branchStart)
		if run == id && hash.MatchString(start) {
			if tree, err := r.git(ctx, "rev-parse", start+"^{tree}"); err == nil && tree == taken.Tree {
				return branch, start, nil
			}
		}
		branch = fmt.Sprintf("%s-%d", name, n)
	}
	if start, err = r.commit(ctx, id, taken); err != nil {
		return "", "", err
	}
	if _, err := r.git(ctx, "update-ref", "refs/heads/"+branch, start, ""); err != nil {
		return "", "", err
	}
	_, err = r.git(ctx, "config", "branch."+branch+"."+branchRun, id)
	if err == nil {
		_, err = r.git(ctx, "config", "branch."+branch+"."+branchStart, start)
	}
	return branch, start, err
}

// fetch gets the commit on which the run works, with the rights that the person
// has at GitHub.
func (r repo) fetch(ctx context.Context, taken *tadav1.GetTakeoverResponse) error {
	if r.has(ctx, taken.BaseCommit) {
		return nil
	}
	remotes, _ := r.git(ctx, "remote")
	for remote := range strings.FieldsSeq(remotes) {
		if _, err := r.git(ctx, "fetch", "--quiet", "--no-tags", remote, taken.BaseCommit); err == nil && r.has(ctx, taken.BaseCommit) {
			return nil
		}
	}
	return fmt.Errorf("this clone has no commit %s of %s, and git fetch does not find it. Go to a clone of that repository", taken.BaseCommit[:12], oneLine(taken.Repository))
}

// commit writes the change of the run after its commit of the product, and checks
// that the files are those of the run. It uses an index of its own.
func (r repo) commit(ctx context.Context, id string, taken *tadav1.GetTakeoverResponse) (string, error) {
	patch, err := gunzip(taken.Change)
	if err != nil {
		return "", err
	}
	if len(patch) == 0 {
		return taken.BaseCommit, nil
	}
	dir, err := os.MkdirTemp("", "tada-takeover-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	env := []string{
		"GIT_INDEX_FILE=" + filepath.Join(dir, "index"),
		"GIT_AUTHOR_NAME=tada", "GIT_AUTHOR_EMAIL=tada@example.invalid", "GIT_COMMITTER_NAME=tada", "GIT_COMMITTER_EMAIL=tada@example.invalid",
	}
	if _, err := r.gitWith(ctx, env, nil, "read-tree", taken.BaseCommit); err != nil {
		return "", err
	}
	if _, err := r.gitWith(ctx, env, bytes.NewReader(patch), "apply", "--cached", "--whitespace=nowarn", "-"); err != nil {
		return "", err
	}
	tree, err := r.gitWith(ctx, env, nil, "write-tree")
	if err != nil {
		return "", err
	}
	if tree != taken.Tree {
		return "", errors.New("the change does not give the files that the run has")
	}
	return r.gitWith(ctx, env, nil, "commit-tree", tree, "-p", taken.BaseCommit, "-m", fmt.Sprintf("Work of tada so far, for %s\n\nRun %s. An agent wrote this.", taken.Item, id))
}

func gunzip(data []byte) ([]byte, error) {
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("read the change: %w", err)
	}
	const most = 256 << 20
	return io.ReadAll(io.LimitReader(reader, most))
}

// handBack gives a run back with what the person committed after the work of the
// agent.
func handBack(ctx context.Context, args []string) error {
	id := args[0]
	r, err := openRepo(ctx)
	if err != nil {
		return errors.New("call this in your clone, on the branch that tada takeover made")
	}
	message, err := wordsOrInput(args[1:])
	if err != nil {
		return err
	}
	req, err := r.change(ctx, id)
	if err != nil {
		return err
	}
	req.Message = message
	client, _, err := runs()
	if err != nil {
		return err
	}
	answer, err := client.HandBackRun(ctx, connect.NewRequest(req))
	if err != nil {
		return err
	}
	warnHidden(answer.Msg.HiddenText, "message")
	if req.Tree == req.TakenTree {
		say("you have changed nothing, so the gates judge the work as it was")
	}
	say("tada has the run again. As soon as it has a place, its gates and its reviewer judge the change; tada follow %s follows it", id)
	say("Keep your branch until the change is merged: if no agent can repair a problem, the run comes back to you")
	return nil
}

// change reads the commits of the person on the branch of the run.
func (r repo) change(ctx context.Context, id string) (*tadav1.HandBackRunRequest, error) {
	branch, err := r.git(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		return nil, errors.New("no branch is checked out here; switch to the one that tada takeover made")
	}
	if run, _ := r.git(ctx, "config", "--get", "branch."+branch+"."+branchRun); run != id {
		return nil, fmt.Errorf("the branch %s is not the one of this run; switch to the one that tada takeover made", branch)
	}
	start, err := r.git(ctx, "config", "--get", "branch."+branch+"."+branchStart)
	if err != nil {
		return nil, err
	}
	if open, err := r.git(ctx, "status", "--porcelain", "--untracked-files=no"); err != nil || open != "" {
		return nil, errors.Join(err, errors.New("some changes are not committed; commit them, or take them back"))
	}
	if _, err := r.git(ctx, "merge-base", "--is-ancestor", start, "HEAD"); err != nil {
		return nil, fmt.Errorf("the branch does not begin at %s any more, so it was rebased. tada needs your commits after that one", start[:min(len(start), 12)])
	}
	if merges, err := r.git(ctx, "rev-list", "--min-parents=2", "--max-count=1", start+"..HEAD"); err != nil || merges != "" {
		return nil, errors.Join(err, errors.New("the branch has a merge, so it has changes of others too. tada brings the change to a newer main itself. Take the merge back"))
	}
	if files, err := r.git(ctx, "ls-files", "--others", "--exclude-standard"); err == nil && files != "" {
		say("note: files that git does not know stay here: %s", oneLine(strings.ReplaceAll(files, "\n", ", ")))
	}
	req := &tadav1.HandBackRunRequest{RunId: id}
	if req.TakenTree, err = r.git(ctx, "rev-parse", start+"^{tree}"); err != nil {
		return nil, err
	}
	if req.Tree, err = r.git(ctx, "rev-parse", "HEAD^{tree}"); err != nil {
		return nil, err
	}
	// Whatever the settings of the person say, tada has to understand it.
	command := exec.CommandContext(ctx, "git", "--no-pager", "-C", r.dir, "diff", "--binary", "--full-index", "--unified=3", "--no-renames", "--no-ext-diff", "--no-textconv", //nolint:gosec // as above
		"--no-color", "--no-relative", "--submodule=short", "--ignore-submodules=none", "--src-prefix=a/", "--dst-prefix=b/", start, "HEAD", "--")
	var packed, problem bytes.Buffer
	writer := gzip.NewWriter(&packed)
	command.Stdout, command.Stderr = writer, &problem
	if err := errors.Join(command.Run(), writer.Close()); err != nil {
		return nil, fmt.Errorf("git diff: %w: %s", err, problem.String())
	}
	if packed.Len() > mostHandBack {
		return nil, fmt.Errorf("your change has %d KB when it is compressed, and tada takes at most %d. Leave out what can be built or downloaded, or make the change with a pull request of your own", packed.Len()>>10, mostHandBack>>10)
	}
	req.Change = packed.Bytes()
	return req, nil
}
