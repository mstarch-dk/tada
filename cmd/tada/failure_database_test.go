//go:build postgres

package main

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	classes "tada/internal/failures"
)

// TestFailures: criterion 4 of TASK-21.22, with the commands.
func TestFailures(t *testing.T) {
	c := newCLI(t)
	require.Contains(t, c.do("failures", c.repository), "No run ended in the last 30 days.")
	require.Contains(t, c.do("failures", "check", c.repository), "There is nothing to check.")
	require.Regexp(t, `provider_outage +provider `, c.do("failures", "classes"))

	run := uuid.New()
	exec := func(sql string, args ...any) {
		_, err := c.fixtures.Exec(t.Context(), sql, args...)
		require.NoError(t, err)
	}
	exec(`INSERT INTO work_items (id, repository_id, type, title, body, state) SELECT $1, id, 'bug', E'A title\x1b[2J', 'b', 'needs_person' FROM repositories WHERE staging_name = $2`, run, c.repository)
	exec(`INSERT INTO runs (id, work_item_id, title, body, started_by, cost_limit_microeuro, settings, status, end_reason, ended_at)
		SELECT $1, $1, E'A title\x1b[2J', 'b', id, 1, '{"gateway_mode": "live"}', 'failed', 'the gates refused the change: x', now() FROM people LIMIT 1`, run)
	exec("INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')", run)
	exec("INSERT INTO agent_runs (step_id, executor, reason, output_tool, ended_at) VALUES ($1, 'x', 'finished', 'x', now())", run)
	exec(`INSERT INTO run_manifests (step_id, tada_version, executor, executor_version, model, gateway_mode, data_level, image_digest, environment_sha256, prompt_sha256, definitions)
		VALUES ($1, 'abc', 'x', '1', 'mistral-5-flash', 'live', 'eu', 'x', repeat('a', 64), repeat('a', 64), '[{"kind": "pipeline", "name": "bugfix", "version": 3}]')`, run)
	require.NoError(t, (&classes.Keeper{Pool: c.pool}).Classify(t.Context()))

	out := c.do("failures", "check", c.repository)
	require.Contains(t, out, run.String())
	require.Contains(t, out, "no rule knows this failure")
	require.NotContains(t, out, "\x1b")
	_, err := c.as("viewer", "failures", "classify", run.String(), "wrong_approach")
	require.ErrorContains(t, err, "you need the role operator")
	c.do("failures", "classify", run.String(), "wrong_approach", "it", "guessed")
	require.Contains(t, c.do("failures", "check", c.repository), "There is nothing to check.")
	out = c.do("failures", "--days", "7", c.repository)
	require.Regexp(t, `1 failed\n(?s).*1 wrong_approach +model +1 said by a person\n`, out)
	require.Contains(t, out, "mistral-5-flash: 1 runs, 1 failed, 1 of them because of the model\n")
	require.Contains(t, out, "bugfix v3: 1 runs, 1 failed")
	_, err = c.as("operator", "failures", c.repository, "--days", "7")
	require.ErrorContains(t, err, "after the flags")
}
