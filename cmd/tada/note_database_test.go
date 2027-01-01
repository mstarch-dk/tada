//go:build postgres

package main

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestNoteCommands: criterion 5 of TASK-56.1. An approver sees each note that was
// passed on, and hides it from agents. An operator and an assistant do not.
func TestNoteCommands(t *testing.T) {
	c := newCLI(t)
	list := func() string {
		t.Helper()
		out, err := c.as("approver", "note", "list")
		require.NoError(t, err)
		return out
	}
	require.Contains(t, list(), "No closing note")
	run := uuid.New()
	_, err := c.fixtures.Exec(t.Context(), `WITH w AS (INSERT INTO work_items (id, repository_id, type, title, body, state) SELECT $1, id, 'bug', 'Rounding', 'b', 'done' FROM repositories WHERE staging_name = $2 RETURNING id)
		INSERT INTO run_notes (step_id, run_id, item_id, done, decided, not_checked, shown, passed_on_at) SELECT id, id, id, 'RAW', 'd', 'n', ARRAY[E'Rounds\x1b[2J', 'because', 'cents'], now() FROM w`, run, c.repository)
	require.NoError(t, err)

	out := list()
	for _, part := range []string{"Rounding", run.String(), "passed on by the merge of its change", "agents get it", "Rounds", "because", "cents"} {
		require.Contains(t, out, part)
	}
	require.NotContains(t, out, "\x1b")
	require.NotContains(t, out, "RAW", "only what the pull request showed")

	c.assistantOf("approver", "claude")
	for _, who := range []string{"operator", "claude"} {
		for _, args := range [][]string{{"note", "list"}, {"note", "hide", run.String()}, {"note", "unhide", run.String()}} {
			_, err := c.as(who, args...)
			require.Error(t, err, "%s %v", who, args)
		}
	}
	require.Contains(t, list(), "agents get it")

	_, err = c.as("approver", "note", "hide", run.String())
	require.NoError(t, err)
	require.Contains(t, list(), "HIDDEN from agents: approver hid it")
	_, err = c.as("approver", "note", "hide", run.String())
	require.ErrorContains(t, err, "hidden already")
	_, err = c.as("approver", "note", "unhide", run.String())
	require.NoError(t, err)
	require.Contains(t, list(), "agents get it")
	_, err = c.as("approver", "note", "hide", uuid.NewString())
	require.ErrorContains(t, err, "no closing note")
	_, err = c.as("approver", "note", "hide")
	require.ErrorContains(t, err, "usage: tada note hide")
}
