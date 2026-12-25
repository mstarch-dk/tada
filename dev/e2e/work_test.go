//go:build e2e

package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const workSource = "http://e2e.invalid/work"

// TestWork leads an item through the pipeline work, with OpenHands as the
// implementer and as the reviewer, each with a script of its own. It is not
// parallel: its change is the one of TestFlow, and both would not fit in staging.
func TestWork(t *testing.T) {
	tada := newClient(t)
	_, err := tada("login", "--dev", "operator")
	require.NoError(t, err)
	conn, err := pgx.Connect(t.Context(), env(t, "DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	clearEarlier(t, conn, tada)

	text, err := tada("run", "--pipeline", "work", "--type", "bug_fix", "--mode", "fake",
		"--script", "stockroom-fix-with-test", "--script", "reviewer=review-agent-pass", "--model", "mistral-5-flash", "--source", workSource,
		"acme/go-stockroom", "../fixtures/go-stockroom/bug/issue.md")
	require.NoError(t, err)
	id := runID(t, text)
	checkAccepted(t, conn, id, "succeeded", "in_progress")
	var steps, review, models string
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT r.review, (SELECT string_agg(name || ' ' || status, ', ' ORDER BY started_at) FROM steps WHERE run_id = r.id),
		(SELECT string_agg(DISTINCT s.name || ' ' || c.model, ', ') FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id)
		FROM runs r WHERE r.id = $1`, id).Scan(&review, &steps, &models))
	assert.Equal(t, "passed", review)
	assert.Equal(t, "baseline succeeded, implement succeeded, commit succeeded, gates succeeded, review succeeded, deliver succeeded", steps)
	assert.Equal(t, "implement mistral-5-flash, review claude-sonnet-5-5", models)

	_, err = tada("login", "--dev", "approver")
	require.NoError(t, err)
	var tree string
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT staging_tree FROM runs WHERE id = $1", id).Scan(&tree))
	_, err = tada("reject", id, tree, "only a test")
	require.NoError(t, err)
	waitForNone(t, conn, workSource)
}

// clearEarlier removes what a suite that was broken off has left: its runs can
// wait in the queue, begin now, and bring the same new test to staging. Only one
// suite at a time has the stack, and the parallel tests have not begun.
func clearEarlier(t *testing.T, conn *pgx.Conn, tada func(...string) (string, error)) {
	t.Helper()
	sources := []string{workSource, flowSource, stopSource, steerSource}
	active := func() []string {
		rows, err := conn.Query(t.Context(), `SELECT r.id::text FROM runs r JOIN work_items w ON w.id = r.work_item_id
			WHERE w.source_url = ANY($1) AND r.ended_at IS NULL`, sources)
		require.NoError(t, err)
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		return ids
	}
	for _, id := range active() {
		if _, err := tada("stop", "run", id, "left by an earlier end-to-end test"); err != nil {
			t.Logf("run %s: %v", id, err) // it can have ended by itself
		}
	}
	require.Eventually(t, func() bool { return len(active()) == 0 }, 2*time.Minute, time.Second, "runs of an earlier suite do not end")
	for _, source := range sources {
		takeBack(t, conn, source)
	}
}
