//go:build postgres

package main

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestShowSaysWhatBecameOfTheChange: TASK-12.23, from the stored state to the
// text, for tada show and for tada follow.
func TestShowSaysWhatBecameOfTheChange(t *testing.T) {
	c := newCLI(t)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := c.fixtures.Exec(t.Context(), sql, args...)
		require.NoError(t, err)
	}
	item := c.create("Totals are wrong")
	for name, one := range map[string]struct{ decision, promotion, withdrawn, want string }{
		"undecided": {want: "No person has decided about it yet"},
		"approved":  {decision: "approved", want: "A person approved it. It has no pull request yet"},
		"open":      {decision: "approved", promotion: "open", want: "A person approved it, and pull request 7 is open"},
		"merged":    {decision: "approved", promotion: "merged", want: "It was merged with pull request 7"},
		"closed":    {decision: "approved", promotion: "closed", want: "pull request 7 was closed without a merge"},
		"rejected":  {decision: "rejected", withdrawn: "rejected: too large", want: "A person rejected it: too large"},
		"withdrawn": {decision: "approved", promotion: "closed", withdrawn: "it does not fit", want: "It was withdrawn: it does not fit"},
	} {
		t.Run(name, func(t *testing.T) {
			run := uuid.New()
			exec(`INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by, settings, status, ended_at, staging_commit, staging_tree, withdrawn_at, withdrawn_reason)
				SELECT $1, w.id, w.title, w.body, repeat('a', 40), 1, w.created_by, '{"gateway_mode": "live", "executor": "openhands"}', 'succeeded', now(), repeat('b', 40), repeat('c', 40),
				       CASE WHEN $4 <> '' THEN now() END, nullif($4, '')
				FROM work_items w JOIN repositories r ON r.id = w.repository_id WHERE r.staging_name = $2 AND w.number = $3`, run, c.repository, item, one.withdrawn)
			if one.decision != "" {
				exec(`INSERT INTO approvals (id, run_id, tree_hash, decision, reason, is_exception, decided_by)
					SELECT $1, $1, repeat('c', 40), $2, 'why', true, started_by FROM runs WHERE id = $1`, run, one.decision)
			}
			if one.promotion != "" {
				exec(`INSERT INTO promotions (id, run_id, approval_id, tree_hash, staging_commit, repository_id, status, pull_request_number, merge_commits, merged_at)
					SELECT $1, $1, $1, repeat('c', 40), repeat('b', 40), id, $3, 7, CASE WHEN $3 = 'merged' THEN ARRAY[repeat('d', 40)] ELSE '{}' END, CASE WHEN $3 = 'merged' THEN now() END
					FROM repositories WHERE staging_name = $2`, run, c.repository, one.promotion)
			}
			for _, command := range []string{"show", "follow"} {
				text := c.do(command, run.String())
				require.Contains(t, text, one.want, command)
				if name == "undecided" {
					require.Contains(t, text, "An approver decides now: tada review "+run.String(), command)
				} else {
					require.NotContains(t, text, "An approver decides now", command)
				}
			}
		})
	}
}
