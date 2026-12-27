//go:build postgres

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/backlog"
)

// TestReworkCommand: a person starts a round with a text or a file, with either
// number, and can change the specification with it.
func TestReworkCommand(t *testing.T) {
	c := newCLI(t)
	_, err := c.as("admin", "item", "settings", "--prefix", "MR")
	require.NoError(t, err)
	specification := c.create("--description", "one\n\ntwo", "Discounts")
	var repository uuid.UUID
	require.NoError(t, c.pool.QueryRow(t.Context(), "SELECT id FROM repositories WHERE staging_name = $1", c.repository).Scan(&repository))
	run := uuid.New()
	_, err = c.fixtures.Exec(t.Context(), `INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by, settings)
		SELECT $1, id, title, body, repeat('a', 40), 1, created_by, '{"pipeline": "planner"}' FROM work_items WHERE repository_id = $2 AND number = $3`, run, repository, specification)
	require.NoError(t, err)
	plan, err := backlog.Backlog{Pool: c.pool, Service: "test"}.PlanAsAgent(t.Context(), backlog.Run(run), repository, backlog.Plan{
		Title: "Discounts", Summary: "s", Items: []backlog.PlannedItem{{Title: "Count", Description: "d", Work: "bug_fix", Lines: 5, Criteria: []string{"c"}, Covers: []int{1, 2}}},
	})
	require.NoError(t, err)
	end := func() {
		t.Helper()
		_, err := c.fixtures.Exec(t.Context(), "UPDATE runs SET status = 'succeeded', base_commit = coalesce(base_commit, repeat('a', 40)), ended_at = now() WHERE ended_at IS NULL AND work_item_id IN (SELECT id FROM work_items WHERE repository_id = $1)", repository)
		require.NoError(t, err)
		_, err = c.fixtures.Exec(t.Context(), "UPDATE work_items SET state = 'needs_person' WHERE repository_id = $1 AND number = $2", repository, specification)
		require.NoError(t, err)
	}
	end()
	rework := func(role string, args ...string) (string, error) {
		return c.as(role, append([]string{"rework", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "s", "--detach"}, args...)...)
	}
	last := func() (request, news string) {
		t.Helper()
		require.NoError(t, c.pool.QueryRow(t.Context(), "SELECT r.request, r.changed_parts FROM plan_rounds r JOIN work_items w ON w.id = r.epic_id WHERE w.repository_id = $1 ORDER BY r.number DESC LIMIT 1", repository).Scan(&request, &news))
		return request, news
	}

	for want, args := range map[string][]string{
		"want the number of a plan":       {"--request", "x", plan.Epic, "file"},
		"what should the agent change":    {plan.Epic},
		"is not the epic|has no plan yet": {"--request", "x", c.create("--description", "x", "No plan")},
	} {
		_, err := rework("operator", args...)
		require.Error(t, err)
		require.Regexp(t, regexp.MustCompile(want), message(err))
	}
	_, err = rework("viewer", "--request", "x", plan.Epic)
	require.Error(t, err)

	out, err := rework("operator", "--request", "Smaller items.\u202e", plan.Epic)
	require.NoError(t, err, out)
	request, _ := last()
	require.Equal(t, "Smaller items.\u202e", request)
	require.Contains(t, out, "request, the specification or the plan")
	end()

	file := filepath.Join(t.TempDir(), "text.md")
	require.NoError(t, os.WriteFile(file, []byte("Rename it.\n"), 0o600))
	out, err = rework("operator", specification, file)
	require.NoError(t, err, out)
	request, _ = last()
	require.Equal(t, "Rename it.", request)
	end()

	require.NoError(t, os.WriteFile(file, []byte("# Discounts and taxes\n\none\n\nthree\n"), 0o600))
	out, err = rework("operator", "--specification", file, plan.Epic)
	require.NoError(t, err, out)
	request, news := last()
	require.Empty(t, request)
	require.Contains(t, news, "part 2")
	require.Contains(t, c.do("item", "view", specification), "Discounts and taxes")
}
