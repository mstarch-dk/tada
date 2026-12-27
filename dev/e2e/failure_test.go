//go:build e2e

package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestFailureClass: a run failed, no rule knows why, and the worker of the stack
// asks a model from a sandbox, through model-gateway. A script answers. The run
// is only in the database, because a real one would take three tries.
func TestFailureClass(t *testing.T) {
	t.Parallel()
	tada := newClient(t)
	conn, err := pgx.Connect(t.Context(), env(t, "ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	_, err = tada("login", "--dev", "admin")
	require.NoError(t, err)
	const repository, model = "acme/go-stockroom", "mistral-5-flash"
	_, err = tada("models", "set", "classifier", model, repository)
	require.NoError(t, err)

	run := uuid.New()
	defer func() {
		_, err := tada("models", "unset", "classifier", repository)
		assert.NoError(t, err)
		// It must not count as a failure of the repository.
		for _, sql := range []string{"DELETE FROM agent_runs WHERE step_id = $1", "DELETE FROM steps WHERE id = $1", "DELETE FROM runs WHERE id = $1"} {
			_, err := conn.Exec(context.Background(), sql, run)
			assert.NoError(t, err, sql)
		}
	}()
	tx, err := conn.Begin(t.Context())
	require.NoError(t, err)
	for _, sql := range []string{
		`INSERT INTO work_items (id, repository_id, type, state, title, body) SELECT $1, id, 'bug', 'done', 'The last page is missing', 'b' FROM repositories WHERE staging_name = 'acme/go-stockroom'`,
		`INSERT INTO runs (id, work_item_id, title, body, started_by, cost_limit_microeuro, settings, status, end_reason, ended_at)
			SELECT $1, $1, 'The last page is missing', 'b', id, 1, '{"gateway_mode": "fake"}', 'failed', 'the change was not good enough after 3 tries of the agent: tests', now() FROM people ORDER BY created_at LIMIT 1`,
		"INSERT INTO steps (id, run_id, name, status, ended_at) VALUES ($1, $1, 'implement', 'succeeded', now())",
		"INSERT INTO agent_runs (step_id, executor, reason, output_tool, ended_at) VALUES ($1, 'x', 'finished', 'x', now())",
	} {
		_, err := tx.Exec(t.Context(), sql, run)
		require.NoError(t, err, sql)
	}
	require.NoError(t, tx.Commit(t.Context()))

	var class, problem, asked string
	require.Eventually(t, func() bool {
		err := conn.QueryRow(t.Context(), `SELECT coalesce(k.class || ' ' || k.source || ' ' || k.model, ''), coalesce(c.problem, ''), coalesce(c.question_run_id::text, '')
			FROM failure_checks c LEFT JOIN run_classes k ON k.run_id = c.run_id WHERE c.run_id = $1`, run).Scan(&class, &problem, &asked)
		return err == nil && class+problem != ""
	}, 3*time.Minute, time.Second)
	assert.Equal(t, "wrong_approach model "+model, class, problem)
	var providers string
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT string_agg(c.provider || ' ' || c.status, ',') FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = $1`, asked).Scan(&providers))
	assert.Equal(t, "fake succeeded", providers)

	text, err := tada("failures", "--made-up", repository)
	require.NoError(t, err)
	assert.Regexp(t, `wrong_approach +model +`, text)
	_, err = tada("failures", "classify", run.String(), "spec_ambiguity", "only a test")
	require.NoError(t, err)
}
