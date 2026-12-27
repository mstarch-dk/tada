//go:build bugfix

package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
	"tada/internal/runcreds"
)

// state is one of the row, as internal/promotion/row.go makes it.
type state struct{ base, commit gitclone.Commit }

// foresees makes the states of these changes on top of each other and publishes
// them, as integrations does, and puts the last of them in the row.
func (w *world) foresees(t *testing.T, runs ...uuid.UUID) state {
	t.Helper()
	ctx := t.Context()
	clone, base := w.read(t, "main")
	var s state
	for _, run := range runs {
		head, err := clone.Fetch(ctx, onForgejo(runcreds.Branch(run)), "refs/test/run")
		require.NoError(t, err)
		from, err := clone.Run(ctx, "merge-base", base.Hash, head)
		require.NoError(t, err)
		tree, conflicts, err := clone.Merge(ctx, from[:40], base.Hash, head)
		require.NoError(t, err)
		require.Empty(t, conflicts)
		made, err := clone.Write(ctx, tree, "a state of the row", base.Date, base.Date, head, base.Hash)
		require.NoError(t, err)
		commit, err := clone.Read(ctx, made)
		require.NoError(t, err)
		s = state{base, commit}
		base = commit
	}
	parents := []string{base.Hash}
	if old, err := clone.Fetch(ctx, onForgejo("candidate"), "refs/test/candidate"); err == nil {
		parents = []string{old, base.Hash}
	}
	next, err := clone.Write(ctx, base.Tree, "Candidate", base.Date, base.Date, parents...)
	require.NoError(t, err)
	require.NoError(t, clone.Push(ctx, onForgejo("candidate"), next))
	_, err = w.fixtures.Exec(ctx, `INSERT INTO row_places (run_id, repository_id, position, state, base_commit, base_tree, commit_hash, tree_hash)
		SELECT r.id, i.repository_id, 1, 'testing', $2, $3, $4, $5 FROM runs r JOIN work_items i ON i.id = r.work_item_id WHERE r.id = $1
		ON CONFLICT (run_id) DO UPDATE SET base_commit = excluded.base_commit, base_tree = excluded.base_tree, commit_hash = excluded.commit_hash, tree_hash = excluded.tree_hash`,
		runs[len(runs)-1], s.base.Hash, s.base.Tree, s.commit.Hash, s.commit.Tree)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = w.fixtures.Exec(context.Background(), "DELETE FROM row_places") })
	return s
}

// checked waits until the gates have said count things about a change in the row,
// and returns them.
func (w *world) checked(t *testing.T, run uuid.UUID, count int) []string {
	t.Helper()
	var got []string
	require.Eventually(t, func() bool {
		rows, err := w.pool.Query(t.Context(), "SELECT status || ' ' || reason FROM row_checks WHERE run_id = $1 AND status <> 'running' ORDER BY number", run)
		if err != nil {
			return false
		}
		defer rows.Close()
		got = nil
		for rows.Next() {
			var text string
			if rows.Scan(&text) != nil {
				return false
			}
			got = append(got, text)
		}
		return len(got) >= count
	}, 8*time.Minute, 200*time.Millisecond, "the gates have not answered")
	return got
}

// ofRow are the steps for the row.
func (w *world) ofRow(t *testing.T, run uuid.UUID) (steps []string) {
	t.Helper()
	for _, name := range names(w.get(t, run)) {
		if len(name) > 4 && name[:4] == "row-" {
			steps = append(steps, name)
		}
	}
	return steps
}

// TestRow: the worker tests a change on the main that is foreseen before it, after
// its run has ended. Nothing that the run delivered changes.
func TestRow(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t, "TEST_GATES=quick")
	fix, file := w.start(t, "fix", issue), w.start(t, "adds-a-file", issue)
	w.delivered(t, fix)
	before := w.delivered(t, file)

	w.foresees(t, fix, file)
	assert.Equal(t, []string{"passed "}, w.checked(t, file, 1))
	assert.ElementsMatch(t, []string{"row-baseline 1 succeeded", "row-gates 1 succeeded"}, w.ofRow(t, file))
	after := w.get(t, file)
	assert.Equal(t, []string{before.Status, before.StagingCommit, before.StagingTree}, []string{after.Status, after.StagingCommit, after.StagingTree})

	// The same tree in another order was tested already, and so was the tree that a
	// run delivered.
	w.foresees(t, file, fix)
	w.foresees(t, file)
	time.Sleep(8 * time.Second)
	assert.Equal(t, 1, w.count(t, "SELECT count(*) FROM row_checks WHERE run_id IN ($1, $2)", fix, file))
	w.nothingLeft(t, file, after)
}

// TestRowRefuses: a change that does not pass on the foreseen main is tried twice
// and not again, and a pause ends the work on the row.
func TestRowRefuses(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t, "TEST_GATES=quick")
	run := w.start(t, "adds-a-file", issue)
	w.delivered(t, run)
	clone, main := w.read(t, "main")
	tree, err := clone.Apply(t.Context(), main.Hash, []byte("diff --git a/OTHER.md b/OTHER.md\nnew file mode 100644\n--- /dev/null\n+++ b/OTHER.md\n@@ -0,0 +1 @@\n+x\n"))
	require.NoError(t, err)
	w.setMain(t, clone, tree)

	_, err = w.fixtures.Exec(t.Context(), "UPDATE repositories SET paused_at = now(), paused_reason = 'test' WHERE staging_name = $1", repository)
	require.NoError(t, err)
	s := w.foresees(t, run)
	time.Sleep(5 * time.Second)
	require.Zero(t, w.count(t, "SELECT count(*) FROM row_checks WHERE run_id = $1", run), "paused")

	// quickGates refuse what has neither the repair nor a file NOTES.md.
	bare, err := clone.Write(t.Context(), s.base.Tree, "without the change", s.base.Date, s.base.Date, s.base.Hash)
	require.NoError(t, err)
	old, err := clone.Fetch(t.Context(), onForgejo("candidate"), "refs/test/candidate")
	require.NoError(t, err)
	next, err := clone.Write(t.Context(), s.base.Tree, "Candidate", s.base.Date, s.base.Date, old, bare)
	require.NoError(t, err)
	require.NoError(t, clone.Push(t.Context(), onForgejo("candidate"), next))
	_, err = w.fixtures.Exec(t.Context(), "UPDATE row_places SET commit_hash = $2, tree_hash = $3 WHERE run_id = $1", run, bare, s.base.Tree)
	require.NoError(t, err)
	_, err = w.fixtures.Exec(t.Context(), "UPDATE repositories SET paused_at = NULL, paused_reason = NULL WHERE staging_name = $1", repository)
	require.NoError(t, err)
	refusal := "refused " + missing
	assert.Equal(t, []string{refusal, refusal}, w.checked(t, run, 2))
	time.Sleep(5 * time.Second)
	assert.Len(t, w.checked(t, run, 2), 2, "no third time")
	steps := w.ofRow(t, run)
	slices.Sort(steps)
	assert.Equal(t, []string{"row-baseline 1 succeeded", "row-baseline 2 succeeded", "row-gates 1 failed", "row-gates 2 failed"}, steps)
	assert.Equal(t, "succeeded", w.get(t, run).Status, "the run is what it was")
}

// TestRowRealGates: the same with the gates that build and test, in sandboxes.
func TestRowRealGates(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	// TestRow makes the same tree, and a tree that passed is not tested again.
	_, err := w.fixtures.Exec(t.Context(), "DELETE FROM row_checks")
	require.NoError(t, err)
	w.worker(t)
	run := w.start(t, "fix", issue)
	w.delivered(t, run)
	w.moveMain(t)
	s := w.foresees(t, run)
	assert.Equal(t, []string{"passed "}, w.checked(t, run, 1))
	assert.ElementsMatch(t, []string{"row-baseline 1 succeeded", "row-gates 1 succeeded"}, w.ofRow(t, run))
	assert.NotZero(t, w.count(t, `SELECT count(*) FROM gate_results g JOIN steps s ON s.id = g.step_id
		WHERE s.run_id = $1 AND s.name = 'row-gates' AND g.tree_hash = $2 AND g.outcome = 'passed'`, run, s.commit.Tree))
	assert.Zero(t, w.count(t, "SELECT count(*) FROM steps WHERE run_id = $1 AND status = 'running'", run))
}

// TestRowHistory writes the history of RowGates for TestReplay.
func TestRowHistory(t *testing.T) {
	dir := os.Getenv("HISTORIES")
	if dir == "" {
		t.Skip("HISTORIES is not set")
	}
	w := newWorld(t)
	w.reset(t)
	_, err := w.fixtures.Exec(t.Context(), "DELETE FROM row_checks")
	require.NoError(t, err)
	w.worker(t, "TEST_GATES=quick")
	run := w.start(t, "adds-a-file", issue)
	w.delivered(t, run)
	other := w.start(t, "fix", issue)
	w.delivered(t, other)
	w.foresees(t, other, run)
	w.checked(t, run, 1)
	w.history(t, "row-"+w.text(t, "SELECT id::text FROM row_checks WHERE run_id = $1", run), filepath.Join(dir, "row-passes.json"))
}

// TestRowAfterCrash: the worker dies when the gates have answered and nobody knows
// it yet. The next one goes on with the same check.
func TestRowAfterCrash(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	_, err := w.fixtures.Exec(t.Context(), "DELETE FROM row_checks")
	require.NoError(t, err)
	restarts := w.worker(t, "TEST_GATES=quick", "KILL_ACTIVITY=RowJudge", "KILL_WHEN=after", "KILL_MARK="+filepath.Join(t.TempDir(), "killed"))
	run := w.start(t, "adds-a-file", issue)
	w.delivered(t, run)
	other := w.start(t, "fix", issue)
	w.delivered(t, other)
	w.foresees(t, other, run)
	assert.Equal(t, []string{"passed "}, w.checked(t, run, 1))
	assert.Equal(t, 1, restarts())
	assert.Zero(t, w.count(t, "SELECT count(*) FROM steps WHERE run_id = $1 AND status = 'running'", run))
}
