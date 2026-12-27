//go:build postgres

package main

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestScoreboard: criterion 8 of TASK-21.25, with the command.
func TestScoreboard(t *testing.T) {
	c := newCLI(t)
	require.Contains(t, c.do("scoreboard", c.repository), "No model has worked on an item in the last 180 days.")
	run := uuid.New()
	exec := func(sql string, args ...any) {
		_, err := c.fixtures.Exec(t.Context(), sql, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO work_items (id, repository_id, type, title, body, state) SELECT $1, id, 'bug', 't', 'b', 'needs_person' FROM repositories WHERE staging_name = $2`, run, c.repository)
	exec(`INSERT INTO runs (id, work_item_id, title, body, started_by, cost_limit_microeuro, settings, status, work_type, end_reason, ended_at)
		SELECT $1, $1, 't', 'b', id, 1, '{"gateway_mode": "live"}', 'failed', 'bug_fix', 'x', now() FROM people LIMIT 1`, run)
	exec("INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')", run)
	exec("INSERT INTO agent_runs (step_id, executor, reason, ended_at) VALUES ($1, 'x', 'over_limit', now())", run)
	exec(`INSERT INTO run_manifests (step_id, tada_version, executor, executor_version, model, gateway_mode, data_level, image_digest, environment_sha256, prompt_sha256)
		VALUES ($1, 'abc', 'x', '1', E'model-a\x1b[2J', 'live', 'eu', 'x', repeat('a', 64), repeat('a', 64))`, run)
	exec("INSERT INTO run_classifications (run_id, class, source, step_id, rule) VALUES ($1, 'budget_timeout', 'rule', $1, 'over-limit')", run)

	out, err := c.as("viewer", "scoreboard", "--days", "7", c.repository)
	require.NoError(t, err)
	require.Contains(t, out, "implementer, bug fix:")
	require.Contains(t, out, "1 not finished\n")
	require.Contains(t, out, "accepted: 0 % (0 to 79 %) of 1\n")
	require.NotContains(t, out, "\x1b")
	_, err = c.as("viewer", "scoreboard", c.repository, "--days", "7")
	require.ErrorContains(t, err, "after the flags")
}
