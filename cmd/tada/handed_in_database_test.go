//go:build postgres

package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestHandInReview is TASK-21.37: what an assistant found stands next to exactly the
// tree that it saw, and changes nothing about the change.
func TestHandInReview(t *testing.T) {
	c := newCLI(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := c.fixtures.Exec(t.Context(), sql, args...)
		require.NoError(t, err)
	}
	tree, later := strings.Repeat("c", 40), strings.Repeat("d", 40)
	waiting := func() string {
		t.Helper()
		id := uuid.New()
		exec(`INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by, settings, status, ended_at, staging_commit, staging_tree)
			SELECT $1, w.id, w.title, w.body, repeat('a', 40), 1, w.created_by, '{"gateway_mode": "live", "executor": "openhands"}', 'succeeded', now(), repeat('b', 40), $4
			FROM work_items w JOIN repositories r ON r.id = w.repository_id WHERE r.staging_name = $2 AND w.number = $3`, id, c.repository, c.create("Totals are wrong"), tree)
		return id.String()
	}
	stored := func(run string) (n int) {
		t.Helper()
		require.NoError(t, c.pool.QueryRow(t.Context(), "SELECT count(*) FROM handed_in_reviews WHERE run_id = $1", run).Scan(&n))
		return n
	}
	run := waiting()
	c.assistantOf("operator", "claude")
	c.assistantOf("viewer", "reader")
	before := c.use("read_change", m{"run_id": run})
	require.NotContains(t, before, "handedIn")

	review := func(change m) m {
		r := m{"run_id": run, "tree": tree, "summary": "One fault", "not_checked": []string{"the migration"}, "findings": []m{
			{"severity": "low", "title": "A name", "explanation": "It is long"},
			{"severity": "high", "title": "Wrong sum", "explanation": "It rounds", "file": "a.go", "line": 3},
		}}
		maps.Copy(r, change)
		return r
	}
	id, secret := secretOf()
	for name, one := range map[string]struct {
		who, want string
		with      m
	}{
		"a viewer":         {"reader", "operator", nil},
		"another tree":     {"claude", "look at it again", m{"tree": later}},
		"another run":      {"claude", "no such run", m{"run_id": uuid.NewString()}},
		"no summary":       {"claude", "the summary is missing", m{"summary": " "}},
		"a severity":       {"claude", "severity", m{"findings": []m{{"severity": "blocks", "title": "a", "explanation": "b"}}}},
		"a long finding":   {"claude", "at most 2000", m{"findings": []m{{"severity": "low", "title": "a", "explanation": strings.Repeat("x", 2001)}}}},
		"too many":         {"claude", "at most 30", m{"findings": make([]m, 31)}},
		"a planted secret": {"claude", "Nothing was stored", m{"findings": []m{{"severity": "low", "title": "a", "explanation": "It has " + secret}}}},
		"a yes":            {"claude", "", m{"findings": []m{{"severity": "low", "title": "a", "explanation": "b", "blocks": true}}}},
	} {
		if name == "too many" {
			all := one.with["findings"].([]m)
			for i := range all {
				all[i] = m{"severity": "low", "title": "a", "explanation": "b"}
			}
		}
		_, text, failed := c.tool(one.who, "hand_in_review", review(one.with))
		require.True(t, failed, name)
		require.Contains(t, text, one.want, name)
		require.NotContains(t, text, id, name)
	}
	require.Zero(t, stored(run))
	require.Empty(t, c.inDatabase(id))

	c.use("hand_in_review", review(nil))
	after := c.use("read_change", m{"run_id": run})
	handed := after["handedIn"].([]any)
	require.Len(t, handed, 1)
	require.Equal(t, []any{"operator", "claude", "One fault", "Wrong sum", "A name", "the migration"}, []any{
		at(handed[0], "person"), at(handed[0], "assistant"), at(handed[0], "summary"), at(handed[0], "findings", 0, "title"), at(handed[0], "findings", 1, "title"), at(handed[0], "notChecked", 0)})
	// Everything else is as before: the problems, the review and the decision.
	delete(after, "handedIn")
	require.Equal(t, before, after)
	require.Equal(t, "claude", c.inEvent(run))

	// A later one of the same assistant takes its place, and both stay in the record.
	c.use("hand_in_review", review(m{"summary": "No fault after all", "findings": []m{}}))
	file := filepath.Join(t.TempDir(), "review.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"tree": "`+tree+`", "summary": "By hand\u001b[2J"}`), 0o600))
	require.Contains(t, c.do("review", "--hand-in", file, run), "does not count as reviewed")
	require.Equal(t, 3, stored(run))
	out := c.do("review", run)
	require.Contains(t, out, "No fault after all")
	require.Contains(t, out, "(no name given)")
	require.Contains(t, out, "tada did not check which model wrote it")
	require.NotContains(t, out, "One fault")
	require.NotContains(t, out, "\x1b[2J")

	// Exactly this tree: a later one does not have them.
	exec("UPDATE runs SET staging_tree = $2 WHERE id = $1", run, later)
	require.NotContains(t, c.use("read_change", m{"run_id": run}), "handedIn")
	_, text, failed := c.tool("claude", "hand_in_review", review(nil))
	require.True(t, failed)
	require.Contains(t, text, "look at it again")

	// Nobody reads advice about a change that somebody has decided.
	decided := waiting()
	exec("INSERT INTO approvals (run_id, tree_hash, decision, reason, is_exception, decided_by) SELECT id, staging_tree, 'rejected', 'why', false, started_by FROM runs WHERE id = $1", decided)
	_, text, failed = c.tool("claude", "hand_in_review", review(m{"run_id": decided}))
	require.True(t, failed)
	require.Contains(t, text, "no change that waits for a decision")
	require.Zero(t, stored(decided))
}

// inEvent returns the assistant that the audit log names for a review of a run.
func (c *cli) inEvent(run string) (assistant string) {
	c.Helper()
	require.NoError(c, c.pool.QueryRow(c.Context(), "SELECT data->>'assistant' FROM events WHERE run_id = $1 AND type = 'change.review_handed_in'", run).Scan(&assistant))
	return assistant
}
