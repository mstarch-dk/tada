//go:build sidebyside

// The same sittings and cases on the Forgejo that stands in for GitHub, with
// the branch rules of dev/seed, and staging next to it. Run them with `make
// side-by-side-test`, which starts throwaway ones.
package sidebyside

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
)

const (
	org   = "acme"
	admin = "tada-admin" // stands for a person
	bot   = "tada-bot"
)

func TestForgejo(t *testing.T) {
	sittings(t, newForgejo)
	losses(t, newForgejo)
	t.Run("staging", func(t *testing.T) { t.Parallel(); stagingIsACopy(t) })
}

type object = map[string]any

func call(ctx context.Context, instance, user, method, path string, body, answer any) error {
	var content io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		content = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, os.Getenv(instance+"_URL")+"/api/v1"+path, content)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "token "+token(instance, user))
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	if response.StatusCode >= 400 {
		return fmt.Errorf("%s %s: %d: %s", method, path, response.StatusCode, text)
	}
	if answer != nil {
		return json.Unmarshal(text, answer)
	}
	return nil
}

func token(instance, user string) string {
	return os.Getenv(instance + "_" + strings.ToUpper(strings.TrimPrefix(user, "tada-")) + "_TOKEN")
}

func address(instance, repository, branch, user string) gitclone.Remote {
	return gitclone.Remote{
		URL: os.Getenv(instance+"_URL") + "/" + org + "/" + repository + ".git", Branch: branch, User: user, Token: token(instance, user),
	}
}

// forgejo works only through pull requests. Nobody can push to main.
type forgejo struct {
	name, path, dir string
	pulls           map[string]int
	people          int
}

var repositories atomic.Int64

func newForgejo(t *testing.T) host {
	require.NotEmpty(t, token("GITHUB_STANDIN", bot), "run this with `make side-by-side-test`")
	f := &forgejo{name: fmt.Sprintf("side-%d", repositories.Add(1)), dir: filepath.Join(t.TempDir(), "person"), pulls: map[string]int{}}
	f.path = "/repos/" + org + "/" + f.name
	f.as(t, admin, "POST", "/orgs/"+org+"/repos", object{"name": f.name, "private": true, "default_branch": "main"}, nil)
	firstCommit(t, f.dir, login(address("GITHUB_STANDIN", f.name, "main", admin)))
	var rules []object
	f.as(t, admin, "GET", "/repos/"+org+"/go-stockroom/branch_protections", nil, &rules)
	require.NotEmpty(t, rules, "the seeded repository has no rules")
	for _, rule := range rules {
		f.as(t, admin, "POST", f.path+"/branch_protections", rule, nil)
	}
	// What ADR-0025 demands on GitHub: a check, and to be up to date.
	f.as(t, admin, "PATCH", f.path+"/branch_protections/main", object{"enable_status_check": true, "status_check_contexts": []string{"ci"}}, nil)
	return f
}

func (f *forgejo) as(t *testing.T, user, method, path string, body, answer any) {
	t.Helper()
	require.NoError(t, call(t.Context(), "GITHUB_STANDIN", user, method, path, body, answer))
}

func (f *forgejo) remote(branch string) gitclone.Remote {
	return address("GITHUB_STANDIN", f.name, branch, bot)
}

func (f *forgejo) upToDate(t *testing.T, on bool) {
	f.as(t, admin, "PATCH", f.path+"/branch_protections/main", object{"block_on_outdated_branch": on}, nil)
}

func (f *forgejo) pass(t *testing.T, commit string) {
	t.Helper()
	f.as(t, bot, "POST", f.path+"/statuses/"+commit, object{"context": "ci", "state": "success"}, nil)
}

func (f *forgejo) open(t *testing.T, id string) {
	t.Helper()
	f.request(t, id, "tada/"+id)
}

func (f *forgejo) request(t *testing.T, id, branch string) {
	t.Helper()
	var pull struct{ Number int }
	// Forgejo knows a pushed branch a moment later.
	require.Eventually(t, func() bool {
		return call(t.Context(), "GITHUB_STANDIN", bot, "POST", f.path+"/pulls", object{"head": branch, "base": "main", "title": id}, &pull) == nil
	}, 30*time.Second, 200*time.Millisecond)
	f.pulls[id] = pull.Number
}

func (f *forgejo) pull(id string) string { return fmt.Sprintf("%s/pulls/%d", f.path, f.pulls[id]) }

func (f *forgejo) close(t *testing.T, id string) {
	f.as(t, admin, "PATCH", f.pull(id), object{"state": "closed"}, nil)
}

func (f *forgejo) merge(t *testing.T, id, head, how string) error {
	t.Helper()
	return f.approveAndMerge(t, id, head, how, false)
}

func (f *forgejo) approveAndMerge(t *testing.T, id, head, how string, force bool) error {
	t.Helper()
	// An approval belongs to a commit, and an update dismisses it.
	require.Eventually(t, func() bool {
		var pull struct{ Head struct{ Sha string } }
		err := call(t.Context(), "GITHUB_STANDIN", admin, "GET", f.pull(id), nil, &pull)
		return err == nil && pull.Head.Sha == head
	}, 30*time.Second, 100*time.Millisecond, "the pull request has the commit")
	approve := func() {
		f.as(t, admin, "POST", f.pull(id)+"/reviews", object{"event": "APPROVED", "body": "ok", "commit_id": head}, nil)
	}
	approve()
	// Forgejo looks for conflicts, and counts how far a branch is behind, a
	// moment after a push. So "behind" is only its answer if it stays.
	run(t, f.dir, "git", "fetch", "--quiet", "origin")
	_, behind := try(f.dir, "git", "merge-base", "--is-ancestor", "origin/main", head)
	wait := func(answer string) bool {
		return strings.Contains(answer, "try again later") || behind == nil && strings.Contains(answer, "is behind")
	}
	var err error
	for range 150 {
		err = call(t.Context(), "GITHUB_STANDIN", admin, "POST", f.pull(id)+"/merge", object{"Do": how, "head_commit_id": head, "force_merge": force}, nil)
		switch {
		case err == nil:
			return nil
		case strings.Contains(err.Error(), "enough approvals"):
			// Forgejo dismisses the approvals of older commits a moment after
			// a push, and with them one that came in between. The merge names
			// the commit, so approving again approves nothing else.
			approve()
		case !wait(err.Error()):
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

func (f *forgejo) commit(t *testing.T, branch string, edits ...edit) string {
	t.Helper()
	run(t, f.dir, "git", "fetch", "--quiet", "origin")
	run(t, f.dir, "git", "checkout", "--quiet", "-B", "work", "origin/"+branch)
	hash := write(t, f.dir, "a person's commit", edits...)
	if branch != "main" {
		run(t, f.dir, "git", "push", "--quiet", "origin", "HEAD:"+branch)
		return hash
	}
	f.people++
	id := fmt.Sprintf("person-%d", f.people)
	run(t, f.dir, "git", "push", "--quiet", "origin", "HEAD:refs/heads/"+id)
	f.request(t, id, id)
	require.NoError(t, f.approveAndMerge(t, id, hash, "merge", true))
	return hash
}

// stagingIsACopy shows the new role of staging: a copy of the product's main, a
// branch for each run that starts there, one for each foreseen state, and the
// candidate. All
// of it with the login of tada and ordinary pushes, and no row of changes in
// staging/main.
func stagingIsACopy(t *testing.T) {
	ctx := t.Context()
	h := newForgejo(t)
	f := h.(*forgejo)
	require.NoError(t, call(ctx, "FORGEJO", admin, "POST", "/orgs/"+org+"/repos", object{"name": f.name, "private": true, "default_branch": "main"}, nil))
	var rules []object
	require.NoError(t, call(ctx, "FORGEJO", admin, "GET", "/repos/"+org+"/go-stockroom/branch_protections", nil, &rules))
	for _, rule := range rules {
		require.NoError(t, call(ctx, "FORGEJO", admin, "POST", "/repos/"+org+"/"+f.name+"/branch_protections", rule, nil))
	}
	onStaging := func(branch string) gitclone.Remote { return address("FORGEJO", f.name, branch, bot) }

	git, err := gitclone.Open(ctx, filepath.Join(t.TempDir(), "clone"), f.remote("main"), onStaging("product/main"))
	require.NoError(t, err)
	fetch := func(branch string) string {
		hash, err := git.Fetch(ctx, f.remote(branch), "refs/side/"+branch)
		require.NoError(t, err)
		return hash
	}

	s := night(t, h, row, example, five...)
	copied := func() {
		require.NoError(t, git.Push(ctx, onStaging("product/main"), fetch("main")), "always forward")
	}
	copied()
	for _, change := range s.waiting {
		require.NoError(t, git.Push(ctx, onStaging("run/"+change.ID), fetch("tada/"+change.ID)))
	}
	steps, _, err := Row(ctx, git, fetch("main"), s.waiting, func(string) bool { return false })
	require.NoError(t, err)
	require.Equal(t, s.want(), steps, "another clone foresees the same commits")
	for _, step := range steps[1:] {
		require.NoError(t, git.Push(ctx, onStaging("row/"+step.Commit[:12]), step.Commit))
	}
	var tip string
	candidate := func() {
		steps, _, err := Row(ctx, git, fetch("main"), s.waiting, func(string) bool { return false })
		require.NoError(t, err)
		tip, err = Candidate(ctx, git, tip, fetch("main"), steps)
		require.NoError(t, err)
		require.NoError(t, git.Push(ctx, onStaging("candidate"), tip), "never by force")
	}
	candidate()
	s.closes(five[4])
	candidate()
	s.merges(five[0])
	copied()
	candidate()
	s.commits(work["person"]...)
	copied()
	s.merges(five[1])
	copied()
	seen, err := git.Fetch(ctx, onStaging("product/main"), "refs/side/copy")
	require.NoError(t, err)
	require.Equal(t, fetch("main"), seen, "the same commit, not only the same tree")
}
