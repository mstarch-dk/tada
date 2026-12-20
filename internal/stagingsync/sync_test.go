package stagingsync

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// strayCommit puts something on staging that the synchronisation did not make.
func strayCommit(t *testing.T, w *world, message string) string {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "clone", "--quiet", "--branch", w.staging.Branch, w.url(), ".")
	hash := writeFiles(t, dir, message, files{"stray.txt": "stray\n"})
	gitIn(t, dir, "push", "--quiet", "origin", "HEAD")
	return hash
}

func TestDamage(t *testing.T) {
	for name, message := range map[string]string{
		"a commit by hand":        "quick fix",
		"a reset with a tree":     resetMessage,
		"an invalid id":           changePrefix + "A b",
		"an id that exists":       changePrefix + "a",
		"a change with more text": changePrefix + "b\n\n" + resetMessage,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := localWorld(t)
			good := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
			damage := strayCommit(t, w, message)
			w.product.commit(t, files{"notes.txt": "second\n"})

			_, err := w.sync.Sync(t.Context(), w.product.lookup)
			require.ErrorIs(t, err, ErrDamaged)
			_, err = w.sync.Ready(t.Context(), "a", good.Tree)
			require.ErrorIs(t, err, ErrDamaged, "nothing is promoted from a damaged staging")
			_, _, err = w.sync.Add(t.Context(), "c", "run/a", good.Commit)
			require.ErrorIs(t, err, ErrDamaged)
			require.Equal(t, damage, gitIn(t, w.staging.URL, "rev-parse", w.staging.Branch), "left as it was, for a person")
		})
	}
}

func TestMissingStagingIsNotMadeAgain(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	gitIn(t, w.staging.URL, "update-ref", "-d", w.staging.ref())
	_, err := w.sync.Sync(t.Context(), w.product.lookup)
	require.ErrorIs(t, err, ErrNoBranch)
}

func TestProductRewritten(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	w.product.commit(t, files{"notes.txt": "second\n"})
	before := w.resync(t).After
	gitIn(t, w.main.URL, "update-ref", "refs/heads/main", "main~1")
	_, err := w.sync.Sync(t.Context(), w.product.lookup)
	require.ErrorIs(t, err, ErrProductRewritten)
	now, err := w.sync.Read(t.Context())
	require.NoError(t, err)
	require.Equal(t, before, now)
}

// A person made the same change on the product.
func TestChangeThatTheProductHasAlready(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	change := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.product.commit(t, files{"prices.txt": prices("one", "ONE"), "notes.txt": "second\n"})
	result := w.resync(t)
	require.Equal(t, []Change{change}, result.Empty)
	require.Empty(t, result.After.Changes)
}

func TestConflictWithADeletedFile(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	change := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.product.commit(t, files{"prices.txt": ""})
	result := w.resync(t)
	require.Len(t, result.Conflicts, 1)
	require.Equal(t, []string{"prices.txt"}, result.Conflicts[0].Files)
	require.Equal(t, prices("one", "ONE"), w.file(t, change.Commit, "prices.txt"))
	_, err := w.sync.git.run(t.Context(), "cat-file", "-e", result.After.Tip+":prices.txt")
	require.Error(t, err, "the person's deletion is in staging")
}

func TestAddWithAConflictChangesNothing(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	base, err := w.sync.Read(t.Context())
	require.NoError(t, err)
	w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	before, err := w.sync.Read(t.Context())
	require.NoError(t, err)
	w.branch(t, "run/b", base.Tip, files{"prices.txt": prices("one", "eins")})
	_, conflicts, err := w.sync.Add(t.Context(), "b", "run/b", base.Tip)
	require.NoError(t, err)
	require.Equal(t, []string{"prices.txt"}, conflicts)
	now, err := w.sync.Read(t.Context())
	require.NoError(t, err)
	require.Equal(t, before, now)
}

// Another change enters staging while Sync calculates.
func TestStagingMovesDuringSync(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.product.commit(t, files{"notes.txt": "second\n"})
	other, err := Open(t.Context(), filepath.Join(t.TempDir(), "clone"), w.staging, w.main)
	require.NoError(t, err)
	times := 0
	w.sync.pushing = func() {
		if times++; times == 1 {
			(&world{sync: other, staging: w.staging}).add(t, "b", files{"other.txt": "new\n"})
		}
	}
	result := w.resync(t)
	require.Equal(t, []string{"a", "b"}, ids(result.After.Changes))
	require.Equal(t, 2, times)
}

// The pull request is merged after Sync has read the product's main.
func TestMergeDuringSync(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	change := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.promote(t, change)
	w.product.commit(t, files{"notes.txt": "second\n"})
	asked := 0
	result, err := w.sync.Sync(t.Context(), func(ctx context.Context, id string) (Promotion, error) {
		if asked++; asked == 1 {
			w.product.merge(t, "a", squash)
		}
		return w.product.lookup(ctx, id)
	})
	require.NoError(t, err)
	w.check(t, result.After)
	require.Equal(t, []Change{change}, result.Merged)
	require.Empty(t, result.After.Changes)
	require.Equal(t, 2, asked)
}

// A worker that dies before the push has changed nothing, and the next one
// makes the same commits.
func TestRepeatAfterACrash(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.add(t, "b", files{"other.txt": "new\n"})
	w.product.commit(t, files{"prices.txt": prices("one", "eins")})
	before, err := w.sync.Read(t.Context())
	require.NoError(t, err)

	calculate := func(prevent bool) Result {
		syncer, err := Open(t.Context(), filepath.Join(t.TempDir(), "clone"), w.staging, w.main)
		require.NoError(t, err)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		if prevent {
			syncer.pushing = cancel
		}
		result, err := syncer.Sync(ctx, w.product.lookup)
		if prevent {
			require.Error(t, err)
			now, err := w.sync.Read(t.Context())
			require.NoError(t, err)
			require.Equal(t, before, now)
			return result
		}
		require.NoError(t, err)
		return result
	}
	calculate(true)
	first := calculate(false)
	// Put the branch back, to calculate the same again at a later time.
	gitIn(t, w.staging.URL, "update-ref", w.staging.ref(), before.Tip)
	require.Equal(t, first, calculate(false))

	// After the push, the result is gone but the state says the same.
	late := calculate(false)
	require.Empty(t, late.Conflicts)
	require.Equal(t, []string{"b"}, ids(late.After.Changes))
	require.Contains(t, gitIn(t, w.staging.URL, "branch", "--list", "conflict/a/*"), "conflict/a/")
}

// Git data of a repository must not decide what our git does (threat T19).
func TestHostileRepository(t *testing.T) {
	t.Parallel()
	w := localWorld(t)
	w.product.commit(t, files{
		".gitattributes": "*.txt merge=union\n",
		".gitmodules":    "[submodule \"x\"]\n\tpath = x\n\turl = ./x\n",
	})
	w.resync(t)
	w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.product.commit(t, files{"prices.txt": prices("one", "eins")})
	result := w.resync(t)
	require.Len(t, result.Conflicts, 1, "merge=union would keep both lines without a conflict")

	marker := filepath.Join(t.TempDir(), "started")
	hostile := w.staging
	hostile.URL = "ext::touch " + marker
	syncer, err := Open(t.Context(), filepath.Join(t.TempDir(), "clone"), hostile, w.main)
	require.NoError(t, err)
	_, err = syncer.Read(t.Context())
	require.Error(t, err)
	_, _, err = w.sync.Add(t.Context(), "b", "--upload-pack=touch "+marker, result.After.Tip)
	require.Error(t, err)
	_, err = os.Stat(marker)
	require.ErrorIs(t, err, os.ErrNotExist)
}
