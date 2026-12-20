package stagingsync

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The scenarios of TASK-12.11. They run here on plain git repositories, and
// with `make staging-test` on two Forgejos.
func TestLocal(t *testing.T) { scenarios(t, localWorld) }

func scenarios(t *testing.T, newWorld func(*testing.T) *world) {
	t.Run("a person commits while a change waits", func(t *testing.T) { t.Parallel(); personCommits(t, newWorld(t)) })
	t.Run("a person commits while the pull request is open", func(t *testing.T) { t.Parallel(); personCommitsLate(t, newWorld(t)) })
	for _, how := range []style{mergeCommit, squash, rebase} {
		t.Run("merged with "+string(how), func(t *testing.T) { t.Parallel(); merged(t, newWorld(t), how) })
		t.Run("merged with "+string(how)+" after edits by a person", func(t *testing.T) { t.Parallel(); mergedWithEdits(t, newWorld(t), how) })
	}
	t.Run("a conflict", func(t *testing.T) { t.Parallel(); conflict(t, newWorld(t)) })
	t.Run("a pull request is closed", func(t *testing.T) { t.Parallel(); closed(t, newWorld(t)) })
}

func personCommits(t *testing.T, w *world) {
	tested := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	_, err := w.sync.Ready(t.Context(), "a", tested.Tree)
	require.NoError(t, err)

	// Also a protected path, which no agent could change (ADR-0016).
	commit := w.product.commit(t, files{"prices.txt": prices("seven", "SEVEN"), ".github/workflows/ci.yml": "by a person\n"})
	_, err = w.sync.Ready(t.Context(), "a", tested.Tree)
	require.ErrorIs(t, err, ErrStale, "noticed before any synchronisation")

	result := w.resync(t)
	require.Equal(t, commit, result.After.Product)
	require.Equal(t, []string{"a"}, ids(result.After.Changes))
	require.Equal(t, prices("one", "ONE", "seven", "SEVEN"), w.file(t, result.After.Tip, "prices.txt"), "both changes are there")
	require.Equal(t, "by a person\n", w.file(t, result.After.Tip, ".github/workflows/ci.yml"))

	again := result.After.Changes[0]
	require.NotEqual(t, tested.Tree, again.Tree)
	_, err = w.sync.Ready(t.Context(), "a", tested.Tree)
	require.ErrorIs(t, err, ErrStale, "the old results do not count")
	_, err = w.sync.Ready(t.Context(), "a", again.Tree)
	require.NoError(t, err)
	lost, err := w.sync.git.IsAncestor(t.Context(), tested.Commit, result.After.Tip)
	require.NoError(t, err)
	require.True(t, lost, "the old staging is still in the history")

	repeated := w.resync(t)
	require.Equal(t, result.After, repeated.After, "nothing to do the second time")
}

// personCommitsLate is the case that Ready cannot prevent: the pull request was
// right when it was opened.
func personCommitsLate(t *testing.T, w *world) {
	tested := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.promote(t, tested)
	w.product.commit(t, files{"prices.txt": prices("seven", "SEVEN")})
	stale := w.resync(t)
	require.Equal(t, []string{"a"}, ids(stale.After.Changes), "an open pull request is not merged")
	require.NotEqual(t, tested.Tree, stale.After.Changes[0].Tree)

	// Somebody merges the old pull request anyway.
	w.product.merge(t, "a", squash)
	result := w.resync(t)
	require.Equal(t, []string{"a"}, ids(result.Merged))
	require.Empty(t, result.After.Changes)
	require.Equal(t, prices("one", "ONE", "seven", "SEVEN"), w.file(t, result.After.Tip, "prices.txt"))
	// The merged tree is the one that Sync calculated, so the gates could have
	// tested it. It is not the one that was approved.
	require.Equal(t, stale.After.Changes[0].Tree, w.tree(t, result.After.Product))
}

func merged(t *testing.T, w *world, how style) {
	first := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	second := w.add(t, "b", files{"prices.txt": prices("one", "ONE", "thirteen", "THIRTEEN")})
	_, err := w.sync.Ready(t.Context(), "b", second.Tree)
	require.ErrorIs(t, err, ErrNotFirst)

	w.promote(t, first)
	w.product.merge(t, "a", how)
	result := w.resync(t)
	require.Equal(t, []Change{first}, result.Merged)
	require.Equal(t, first.Tree, w.tree(t, result.After.Product), "the tested tree is on the product")
	require.Equal(t, []string{"b"}, ids(result.After.Changes), "a is not applied twice, b is kept")
	require.Equal(t, second.Tree, result.After.Changes[0].Tree, "nothing else happened, so the results of b still count")
	_, err = w.sync.Ready(t.Context(), "b", second.Tree)
	require.NoError(t, err)

	w.promote(t, result.After.Changes[0])
	w.product.merge(t, "b", how)
	result = w.resync(t)
	require.Empty(t, result.After.Changes)
	require.Equal(t, w.tree(t, result.After.Product), w.tree(t, result.After.Tip))
}

// mergedWithEdits has several commits in the pull request, another commit on
// main before the merge, and content that no tree in staging ever had.
func mergedWithEdits(t *testing.T, w *world, how style) {
	first := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	second := w.add(t, "b", files{"prices.txt": prices("one", "ONE", "thirteen", "THIRTEEN")})
	w.promote(t, first)
	w.product.edit(t, "a", files{"prices.txt": prices("one", "UNO")})
	w.product.commit(t, files{"notes.txt": "first\nsecond\n"})
	w.product.merge(t, "a", how)

	result := w.resync(t)
	require.Equal(t, []Change{first}, result.Merged)
	require.Equal(t, []string{"b"}, ids(result.After.Changes))
	require.Equal(t, prices("one", "UNO", "thirteen", "THIRTEEN"), w.file(t, result.After.Tip, "prices.txt"))
	require.Equal(t, "first\nsecond\n", w.file(t, result.After.Tip, "notes.txt"))
	_, err := w.sync.Ready(t.Context(), "b", second.Tree)
	require.ErrorIs(t, err, ErrStale)
}

func conflict(t *testing.T, w *world) {
	first := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.add(t, "b", files{"other.txt": "new\n"})
	w.product.commit(t, files{"prices.txt": prices("one", "eins")})

	result := w.resync(t)
	require.Equal(t, []string{"b"}, ids(result.After.Changes), "the others go on")
	require.Equal(t, prices("one", "eins"), w.file(t, result.After.Tip, "prices.txt"), "the person's side is in staging")
	require.Len(t, result.Conflicts, 1)
	found := result.Conflicts[0]
	require.Equal(t, "a", found.ID)
	require.Equal(t, []string{"prices.txt"}, found.Files)

	// What a person sees on the host, without access to our clone.
	dir := t.TempDir()
	gitIn(t, dir, "clone", "--quiet", "--branch", found.Branch, w.url(), ".")
	require.Equal(t, found.Commit, gitIn(t, dir, "rev-parse", "HEAD"))
	require.Equal(t, strings.TrimSpace(prices("one", "eins")), gitIn(t, dir, "show", "HEAD^1:prices.txt"))
	require.Equal(t, strings.TrimSpace(prices("one", "ONE")), gitIn(t, dir, "show", "HEAD^2:prices.txt"))
	require.Equal(t, first.Commit, gitIn(t, dir, "rev-parse", "HEAD^2"))
	marked := gitIn(t, dir, "show", "HEAD:prices.txt")
	for _, part := range []string{"<<<<<<<", "eins\n", "|||||||", "one\n", "=======", "ONE\n", ">>>>>>>"} {
		require.Contains(t, marked, part)
	}
	repeated := w.resync(t)
	require.Equal(t, result.After, repeated.After)
}

func closed(t *testing.T, w *world) {
	first := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	second := w.add(t, "b", files{"prices.txt": prices("one", "ONE", "thirteen", "THIRTEEN")})
	w.promote(t, first)
	w.product.close(t, "a")

	result := w.resync(t)
	require.Equal(t, []Change{first}, result.Closed)
	require.Equal(t, []string{"b"}, ids(result.After.Changes))
	require.Equal(t, prices("thirteen", "THIRTEEN"), w.file(t, result.After.Tip, "prices.txt"), "b goes on without a")
	_, err := w.sync.Ready(t.Context(), "b", second.Tree)
	require.ErrorIs(t, err, ErrStale, "b was tested together with a")
}
