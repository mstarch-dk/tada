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
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
)

func TestGitHubContract(t *testing.T) {
	ctx := t.Context()
	setting := func(name string) string {
		value := os.Getenv(name)
		require.NotEmpty(t, value, "%s is not set; see docs/runbooks/github-app.md", name)
		return value
	}
	repository := setting("GITHUB_TEST_REPOSITORY")
	require.True(t, strings.HasSuffix(repository, "/tada-promotion-test"), "only the test repository, never a product")
	key := setting("GITHUB_APP_KEY")
	g := GitHub{API: "https://api.github.com", Git: "https://github.com", Tokens: &App{
		API: "https://api.github.com", ID: setting("GITHUB_APP_ID"), Installation: setting("GITHUB_APP_INSTALLATION"),
		Key: func() ([]byte, error) { return os.ReadFile(key) },
	}}
	remote := func(branch string) gitclone.Remote {
		r, err := g.Remote(ctx, repository, branch)
		require.NoError(t, err)
		return r
	}
	// refused wants GitHub to say no, and not to be out of reach or to know no
	// such address.
	refused := func(what string, err error) {
		t.Helper()
		var status *StatusError
		require.ErrorAs(t, err, &status, what)
		require.Contains(t, []int{http.StatusForbidden, http.StatusMethodNotAllowed, http.StatusConflict, http.StatusUnprocessableEntity}, status.Status, "%s: %v", what, err)
		t.Logf("%s: %v", what, err)
	}

	clone, err := gitclone.Open(ctx, filepath.Join(t.TempDir(), "clone"), remote("main"))
	require.NoError(t, err)
	main, err := clone.Fetch(ctx, remote("main"), "refs/test/main")
	require.NoError(t, err)
	// with makes a commit on main with one more file.
	with := func(name, content string) gitclone.Commit {
		now := time.Now().UTC().Format(time.RFC3339)
		patch := fmt.Sprintf("diff --git a/%[1]s b/%[1]s\nnew file mode 100644\n--- /dev/null\n+++ b/%[1]s\n@@ -0,0 +1 @@\n+%[2]s\n", name, content)
		tree, err := clone.Apply(ctx, main, []byte(patch))
		require.NoError(t, err)
		hash, err := clone.Write(ctx, tree, "Contract test of tada", now, now, main)
		require.NoError(t, err)
		commit, err := clone.Read(ctx, hash)
		require.NoError(t, err)
		return commit
	}

	id := uuid.New()
	branch := Branch(id)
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
	pull, err := g.OpenPull(ctx, repository, branch, "Contract test of tada", "Opened by a test. It can be closed.")
	require.NoError(t, err)
	found, err := g.FindPull(ctx, repository, branch)
	require.NoError(t, err)
	require.Equal(t, pull.Number, found.Number)
	require.Equal(t, signed, found.Head.SHA)

	merge := func() error {
		return g.call(ctx, repository, http.MethodPut, fmt.Sprintf("/pulls/%d/merge", pull.Number), map[string]any{"merge_method": "squash"}, nil)
	}
	refused("merge without an approval", merge())
	if os.Getenv("WAIT_FOR_APPROVAL") != "" {
		t.Logf("approve pull request %d on GitHub now, as the owner, and wait for its check", pull.Number)
		require.Eventually(t, func() bool {
			var reviews []struct{ State string }
			return g.call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d/reviews", pull.Number), nil, &reviews) == nil &&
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
	refused("make a ruleset", g.call(ctx, repository, http.MethodPost, "/rulesets",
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
