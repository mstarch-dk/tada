//go:build githubcontract

// What only GitHub itself can show: that the app of ADR-0025 can promote and
// can do nothing else. It needs a test repository and an app that a person has
// made with docs/runbooks/github-app.md. It never runs by itself.
//
//	GITHUB_TEST_REPOSITORY=<owner>/tada-promotion-test GITHUB_APP_ID=... \
//	GITHUB_APP_INSTALLATION=... GITHUB_APP_KEY=<file> make github-contract-test
package promotion

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/producthost"
	"tada/internal/producthost/github"
	"tada/internal/producthost/rest"
	"tada/internal/protection"
)

func setting(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	require.NotEmpty(t, value, "%s is not set; see docs/runbooks/github-app.md", name)
	return value
}

func asApp(t *testing.T) *github.Host {
	t.Helper()
	key := setting(t, "GITHUB_APP_KEY")
	return github.New("https://api.github.com", "https://github.com", &github.App{
		API: "https://api.github.com", ID: setting(t, "GITHUB_APP_ID"), Installation: setting(t, "GITHUB_APP_INSTALLATION"),
		Key: func() ([]byte, error) { return os.ReadFile(key) },
	})
}

// ownerToken is that of the owner, which no service of tada has.
type ownerToken string

func (o ownerToken) Token(context.Context, string) (string, error)  { return string(o), nil }
func (o ownerToken) Reader(context.Context, string) (string, error) { return string(o), nil }

// requireRefused wants GitHub to say no, and not to be out of reach or to know
// no such address.
func requireRefused(t *testing.T, what string, err error) {
	t.Helper()
	var status *producthost.StatusError
	require.ErrorAs(t, err, &status, what)
	require.Contains(t, []int{http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusConflict, http.StatusUnprocessableEntity}, status.Status, "%s: %v", what, err)
	t.Logf("%s: %v", what, err)
}

// requireMinimum: with its own token, the app sees that the rules hold for it. Without
// that, tada delivers nothing (ADR-0054).
func requireMinimum(t *testing.T, app *github.Host, repository string) {
	t.Helper()
	token, err := app.Token(t.Context(), repository)
	require.NoError(t, err)
	seen, err := protection.GitHub{API: app.Base, Token: token}.Enforced(t.Context(), repository)
	require.NoError(t, err)
	require.Equal(t, protection.Yes, seen.Main, "main")
	require.Equal(t, protection.Yes, seen.Tags, "tags")
}

// TestGitHubContractMinimum only reads, and needs no login of the owner.
func TestGitHubContractMinimum(t *testing.T) {
	requireMinimum(t, asApp(t), setting(t, "GITHUB_TEST_REPOSITORY"))
}

// TestGitHubProduct shows on a real product that its rules stop the app
// (criterion 3 of TASK-12.16). Its only commit changes no file, so nothing would
// be lost if GitHub accepted it, and it starts no CI. It opens a pull request
// that everybody who can read the repository sees, and closes it.
func TestGitHubProduct(t *testing.T) {
	ctx, name, g := t.Context(), setting(t, "PRODUCT"), asApp(t)
	products, err := protection.Products()
	require.NoError(t, err)
	at := slices.IndexFunc(products, func(p protection.Product) bool { return p.Name == name })
	require.GreaterOrEqual(t, at, 0, "there is no definitions/products/%s.yaml", name)
	repository := products[at].Repository

	// Without the rules, the attempts below could succeed.
	state, err := protection.GitHub{API: g.Base}.Check(ctx, products[at])
	require.NoError(t, err)
	require.Empty(t, state.Differences)
	requireMinimum(t, g, repository)

	remote := func(branch string) gitclone.Remote {
		r, err := g.Remote(ctx, repository, branch)
		require.NoError(t, err)
		return r
	}
	clone, err := gitclone.Open(ctx, filepath.Join(t.TempDir(), "clone"), remote("main"))
	require.NoError(t, err)
	main, err := clone.Fetch(ctx, remote("main"), "refs/test/main")
	require.NoError(t, err)
	base, err := clone.Read(ctx, main)
	require.NoError(t, err)
	now := time.Now().UTC().Format(time.RFC3339)
	write := func(tree string) gitclone.Commit {
		hash, err := clone.Write(ctx, tree, "Test of tada's rights, without a change [skip ci]", now, now, main)
		require.NoError(t, err)
		commit, err := clone.Read(ctx, hash)
		require.NoError(t, err)
		return commit
	}

	branch, empty := Branch(uuid.New(), "TEST-1"), write(base.Tree)
	var pull producthost.Pull
	t.Cleanup(func() {
		ctx := context.Background() // that of the test has ended
		if pull.Number != 0 {
			if err := g.ClosePull(ctx, repository, pull, "the test is finished"); err != nil {
				t.Errorf("close pull request %d by hand: %v", pull.Number, err)
			}
		}
		for _, b := range []string{branch, branch + "-workflow"} {
			r, err := g.Remote(ctx, repository, b)
			if err == nil {
				err = clone.Replace(ctx, r, "")
			}
			if err != nil {
				t.Errorf("delete %s by hand: %v", b, err)
			}
		}
	})
	require.NoError(t, clone.Replace(ctx, remote(branch), empty.Hash))
	signed, err := g.Sign(ctx, repository, empty)
	require.NoError(t, err)
	require.NoError(t, g.SetBranch(ctx, repository, branch, signed))
	pull, err = g.OpenPull(ctx, repository, branch, "Test of tada's rights, without a change",
		"Opened by a test of [tada](https://github.com/mstarch-dk/tada), which shows that its app cannot merge. It changes no file and closes itself. Do not merge it.", false)
	require.NoError(t, err)

	err = g.Call(ctx, repository, http.MethodPut, fmt.Sprintf("/pulls/%d/merge", pull.Number), map[string]any{"merge_method": "squash"}, nil)
	requireRefused(t, "merge without an approval", err)
	// Both rules must stop it: the second one also after an approval.
	require.Contains(t, err.Error(), "require approval")
	require.Contains(t, err.Error(), "Cannot update this protected ref")
	require.Error(t, clone.Push(ctx, remote("main"), empty.Hash), "a push to main")
	requireRefused(t, "move main", g.SetBranch(ctx, repository, "main", signed))

	patch := "diff --git a/.github/workflows/tada-test.yml b/.github/workflows/tada-test.yml\nnew file mode 100644\n" +
		"--- /dev/null\n+++ b/.github/workflows/tada-test.yml\n@@ -0,0 +1 @@\n+on: workflow_dispatch\n"
	tree, err := clone.Apply(ctx, main, []byte(patch))
	require.NoError(t, err)
	err = clone.Replace(ctx, remote(branch+"-workflow"), write(tree).Hash)
	require.ErrorContains(t, err, "workflow", "a push that adds a workflow")
	t.Logf("push a workflow: %v", err)

	after, err := clone.Fetch(ctx, remote("main"), "refs/test/after")
	require.NoError(t, err)
	require.Equal(t, main, after, "main did not move")
}

func TestGitHubContract(t *testing.T) {
	ctx, g := t.Context(), asApp(t)
	repository := setting(t, "GITHUB_TEST_REPOSITORY")
	require.True(t, strings.HasSuffix(repository, "/tada-promotion-test"), "only the test repository, never a product")
	remote := func(branch string) gitclone.Remote {
		r, err := g.Remote(ctx, repository, branch)
		require.NoError(t, err)
		return r
	}
	refused := func(what string, err error) {
		t.Helper()
		requireRefused(t, what, err)
	}

	clone, err := gitclone.Open(ctx, filepath.Join(t.TempDir(), "clone"), remote("main"))
	require.NoError(t, err)
	main, err := clone.Fetch(ctx, remote("main"), "refs/test/main")
	require.NoError(t, err)
	before, err := clone.Resolve(ctx, main+"~1")
	require.NoError(t, err, "main of the test repository needs two commits, so push one more")
	// with makes a commit on the main of before with one more file, as if main had
	// moved since.
	with := func(name, content string) gitclone.Commit {
		now := time.Now().UTC().Format(time.RFC3339)
		patch := fmt.Sprintf("diff --git a/%[1]s b/%[1]s\nnew file mode 100644\n--- /dev/null\n+++ b/%[1]s\n@@ -0,0 +1 @@\n+%[2]s\n", name, content)
		tree, err := clone.Apply(ctx, main, []byte(patch))
		require.NoError(t, err)
		hash, err := clone.Write(ctx, tree, "Contract test of tada", now, now, before)
		require.NoError(t, err)
		commit, err := clone.Read(ctx, hash)
		require.NoError(t, err)
		return commit
	}

	id := uuid.New()
	branch := Branch(id, "TEST-1")
	change := with("contract/"+id.String(), "x")
	require.NoError(t, clone.Replace(ctx, remote(branch), change.Hash))
	t.Cleanup(func() {
		ctx := context.Background() // that of the test has ended
		r, err := g.Remote(ctx, repository, branch)
		if err == nil {
			err = clone.Replace(ctx, r, "")
		}
		if err != nil {
			t.Logf("delete %s by hand: %v", branch, err)
		}
	})
	signed, err := g.Sign(ctx, repository, change)
	require.NoError(t, err, "GitHub signs the commit, and the tree stays the same")
	require.NoError(t, g.SetBranch(ctx, repository, branch, signed))
	pull, err := g.OpenPull(ctx, repository, branch, "Contract test of tada", "Opened by a test. It can be closed.", false)
	require.NoError(t, err)
	found, err := g.FindPull(ctx, repository, branch)
	require.NoError(t, err)
	require.Equal(t, pull.Number, found.Number)
	require.Equal(t, signed, found.Head)

	// TASK-30.2: tada brings the open pull request up to date, with a signed commit
	// and without force. The approval below then comes after a push by the app, as
	// "Require approval of the most recent push" sees it.
	now, err := clone.Read(ctx, main)
	require.NoError(t, err)
	// GitHub made the signed commit, so the clone gets it first, as members does.
	head, err := clone.Fetch(ctx, remote(branch), "refs/test/signed")
	require.NoError(t, err)
	require.Equal(t, signed, head)
	next, err := bring(ctx, clone, now, member{run: id, item: "TEST-1", head: signed, branch: branch})
	require.NoError(t, err)
	require.Empty(t, next.files)
	r := round{Keeper: &Keeper{Name: "github", Host: g}, repository: db.ListRepositoriesRow{ProductHost: "github", ProductName: repository}, clone: clone}
	require.NoError(t, r.advance(ctx, remote(branch), next.run, next.commit))
	tip, err := clone.Fetch(ctx, remote(branch), "refs/test/updated")
	require.NoError(t, err)
	updated, err := clone.Read(ctx, tip)
	require.NoError(t, err)
	require.Equal(t, []string{signed, main}, updated.Parents)
	require.Equal(t, next.commit.Tree, updated.Tree)
	require.ErrorIs(t, g.MoveBranch(ctx, repository, branch, signed), gitclone.ErrMoved, "back, which only force could do")

	merge := func() error {
		return g.Call(ctx, repository, http.MethodPut, fmt.Sprintf("/pulls/%d/merge", pull.Number), map[string]any{"merge_method": "squash"}, nil)
	}
	refused("merge without an approval", merge())
	// TASK-30.2: the app cannot help itself to a merge in another way.
	refused("approve its own pull request", g.Call(ctx, repository, http.MethodPost, fmt.Sprintf("/pulls/%d/reviews", pull.Number), map[string]any{"event": "APPROVE"}, nil))
	var state struct {
		NodeID    string `json:"node_id"`
		AutoMerge any    `json:"auto_merge"`
	}
	look := func() {
		t.Helper()
		require.NoError(t, g.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d", pull.Number), nil, &state))
		require.Nil(t, state.AutoMerge)
	}
	look()
	token, err := g.Token(ctx, repository)
	require.NoError(t, err)
	var graph struct{ Errors []struct{ Message string } }
	require.NoError(t, rest.Call(ctx, "token "+token, http.MethodPost, g.Base+"/graphql", map[string]any{
		"query":     "mutation($id: ID!) { enablePullRequestAutoMerge(input: {pullRequestId: $id}) { clientMutationId } }",
		"variables": map[string]any{"id": state.NodeID},
	}, &graph))
	require.NotEmpty(t, graph.Errors, "GitHub must refuse to merge by itself for the app")
	t.Logf("switch on auto-merge: %s", graph.Errors[0].Message)
	look()
	if os.Getenv("WAIT_FOR_APPROVAL") != "" {
		t.Logf("approve pull request %d on GitHub now, as the owner, and wait for its check", pull.Number)
		require.Eventually(t, func() bool {
			var reviews []struct{ State string }
			return g.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d/reviews", pull.Number), nil, &reviews) == nil &&
				len(reviews) > 0 && reviews[len(reviews)-1].State == "APPROVED"
		}, 10*time.Minute, 10*time.Second)
		time.Sleep(time.Minute) // for the check
		err := merge()
		refused("merge with an approval", err)
		// Otherwise another rule stopped it, and that shows nothing about
		// "Restrict updates".
		for _, other := range []string{"approving review", "status check"} {
			require.NotContains(t, strings.ToLower(err.Error()), other, "one approval and the check must be enough")
		}
	}

	require.Error(t, clone.Push(ctx, remote("main"), change.Hash), "a push to main")
	refused("move main", g.SetBranch(ctx, repository, "main", signed))
	workflow := with(".github/workflows/contract.yml", "on: push")
	err = clone.Replace(ctx, remote(branch+"-workflow"), workflow.Hash)
	require.ErrorContains(t, err, "workflow", "a push that adds a workflow")
	refused("make a ruleset", g.Call(ctx, repository, http.MethodPost, "/rulesets",
		map[string]any{"name": "contract", "target": "branch", "enforcement": "disabled"}, nil))

	// TASK-11: the app may read who may write, for Caused-by.
	owner, _, _ := strings.Cut(repository, "/")
	can, err := g.CanWrite(ctx, repository, owner)
	require.NoError(t, err)
	require.True(t, can, "the owner may write")
	can, err = g.CanWrite(ctx, repository, "tada-nobody-"+id.String()[:8])
	require.NoError(t, err)
	require.False(t, can)
	merged, err := g.MergedPulls(ctx, repository, time.Now().Add(-24*time.Hour), 1)
	require.NoError(t, err, "the app may list pull requests")
	t.Logf("%d pull requests merged in a day", len(merged))

	require.NoError(t, g.ClosePull(ctx, repository, *found, "the test is finished"))
	after, err := clone.Fetch(ctx, remote("main"), "refs/test/after")
	require.NoError(t, err)
	require.Equal(t, main, after, "main did not move")
}

// TestGitHubContractTags: criterion 2 of TASK-46. The app may push a branch, and
// only the rule for tags keeps it from pushing a tag, which can start a workflow
// that publishes. GITHUB_OWNER_TOKEN is that of the owner: it sets the rule as
// cmd/protection does on a product, and shows that the owner can still push tags.
func TestGitHubContractTags(t *testing.T) {
	ctx, app := t.Context(), asApp(t)
	repository := setting(t, "GITHUB_TEST_REPOSITORY")
	require.True(t, strings.HasSuffix(repository, "/tada-promotion-test"), "only the test repository, never a product")
	token := setting(t, "GITHUB_OWNER_TOKEN")
	owner := github.New(app.Base, app.Git, ownerToken(token))
	require.NoError(t, protection.GitHub{API: app.Base, Token: token}.ProtectTags(ctx, repository))
	requireMinimum(t, app, repository)

	remote, err := app.Remote(ctx, repository, "main")
	require.NoError(t, err)
	clone, err := gitclone.Open(ctx, filepath.Join(t.TempDir(), "clone"), remote)
	require.NoError(t, err)
	main, err := clone.Fetch(ctx, remote, "refs/test/main")
	require.NoError(t, err)
	before, err := clone.Resolve(ctx, main+"~1")
	require.NoError(t, err, "main of the test repository needs two commits, so push one more")

	name := "contract-" + uuid.New().String()
	create := func(g *github.Host, name string) error {
		return g.Call(ctx, repository, http.MethodPost, "/git/refs", map[string]any{"ref": "refs/tags/" + name, "sha": before}, nil)
	}
	move := func(g *github.Host) error {
		return g.Call(ctx, repository, http.MethodPatch, "/git/refs/tags/"+name, map[string]any{"sha": main, "force": true}, nil)
	}
	remove := func(ctx context.Context, g *github.Host, name string) error {
		return g.Call(ctx, repository, http.MethodDelete, "/git/refs/tags/"+name, nil, nil)
	}
	at := func() string {
		var ref struct{ Object struct{ SHA string } }
		require.NoError(t, owner.Call(ctx, repository, http.MethodGet, "/git/ref/tags/"+name, nil, &ref))
		return ref.Object.SHA
	}
	// The rule must stop it. The app has the right to write, so a missing right
	// would mean that this shows nothing about the rule.
	refused := func(what string, err error) {
		t.Helper()
		requireRefused(t, what, err)
		require.NotContains(t, err.Error(), "not accessible by integration", what)
	}
	push := func(what, from, name string) {
		t.Helper()
		_, err := clone.Run(ctx, "push", "--quiet", "--force", "--", remote.URL, from+":refs/tags/"+name)
		var failed *gitclone.Error
		require.ErrorAs(t, err, &failed, what)
		require.Contains(t, failed.Stderr, "rule violations", what)
		t.Logf("%s: %v", what, err)
	}
	// Whatever a failure leaves behind, only the owner can delete.
	t.Cleanup(func() {
		ctx := context.Background() // that of the test has ended
		var left []struct{ Ref string }
		if err := owner.Call(ctx, repository, http.MethodGet, "/git/matching-refs/tags/"+name, nil, &left); err != nil {
			t.Errorf("look for tags %s* by hand: %v", name, err)
		}
		for _, l := range left {
			if err := remove(ctx, owner, strings.TrimPrefix(l.Ref, "refs/tags/")); err != nil {
				t.Errorf("delete %s by hand: %v", l.Ref, err)
			}
		}
	})

	refused("the app makes a tag", create(app, name+"-app"))
	push("the app pushes a tag", main, name+"-app")
	// A release makes its tag, if there is none.
	refused("the app makes a release with a new tag", app.Call(ctx, repository, http.MethodPost, "/releases",
		map[string]any{"tag_name": name + "-release", "target_commitish": main, "name": "Contract test of tada"}, nil))

	require.NoError(t, create(owner, name), "the owner makes a tag")
	refused("the app moves a tag", move(app))
	push("the app pushes over a tag", main, name)
	refused("the app deletes a tag", remove(ctx, app, name))
	push("the app deletes a tag with git", "", name)
	require.Equal(t, before, at(), "the tag did not move")

	require.NoError(t, move(owner), "the owner moves a tag")
	require.Equal(t, main, at())
	require.NoError(t, remove(ctx, owner, name), "the owner deletes a tag")
}
