//go:build bugfix

package main

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWorkInOtherLanguages leads each type of work to the approval in C# and in
// TypeScript, as TestWork does in Go, with the real gates. tada cannot tell tests
// apart in either. One of the changes alters a line of a file with tests, and only
// that one goes to a person for it.
func TestWorkInOtherLanguages(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.repo = "acme/dotnet-node-bookings"
	// Only this test needs the snapshot. SNAPSHOT_NAMESPACE is from with-stack.sh.
	out, err := exec.CommandContext(t.Context(), "../../dev/environment/snapshot.sh", "dotnet-node-bookings").CombinedOutput()
	require.NoError(t, err, string(out))
	w.worker(t)

	always := []string{"build", "changed_files", "dependencies", "existing_tests", "lint", "secrets", "test_integrity", "tests"}
	works := map[string]struct {
		gate string // that is only for this type
		tier string
	}{
		"bug_fix":       {"reproduction", "low some_code"},
		"small_feature": {"changed_lines", "low some_code"},
		"test_addition": {"only_tests", "docs_test_only only_docs_or_tests"},
		"refactoring":   {"unchanged_tests", "low some_code"},
	}
	// tada works on two at once, and they take minutes.
	runs := map[string]uuid.UUID{}
	for work := range works {
		for _, language := range []string{"csharp", "typescript"} {
			agent := strings.ReplaceAll(work, "_", "-") + "-in-" + language
			runs[agent] = w.startWork(t, agent, "review-passes", work)
		}
	}
	for work, c := range works {
		for _, language := range []string{"csharp", "typescript"} {
			agent := strings.ReplaceAll(work, "_", "-") + "-in-" + language
			t.Run(agent, func(t *testing.T) {
				run := runs[agent]
				state := w.delivered(t, run)
				steps, tier, unread := []string{"review 1 succeeded"}, c.tier, []string(nil)
				if agent == "small-feature-in-typescript" { // it changes the line with the imports
					steps, tier, unread = append(steps, "review 2 succeeded"), "high altered_tests", []string{"web/test/table.test.ts"}
				}
				assert.Equal(t, slices.Concat([]string{"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded"}, steps, []string{"deliver 1 succeeded"}), names(state), "no try is lost")
				assert.Equal(t, "in_progress", state.WorkItemState, "a person must still approve")
				assert.Equal(t, work+" passed", w.text(t, "SELECT work_type || ' ' || review FROM runs WHERE id = $1", run))
				assert.Equal(t, strings.Join(slices.Sorted(slices.Values(append([]string{c.gate}, always...))), ","), w.text(t, `SELECT string_agg(g.gate, ',' ORDER BY g.gate COLLATE "C")
					FROM gate_results g JOIN steps s ON s.id = g.step_id WHERE s.run_id = $1 AND s.name = 'gates' AND g.outcome <> 'not_applicable'`, run))
				warned := ""
				if unread != nil {
					warned = "test_integrity"
				}
				assert.Equal(t, warned, w.text(t, `SELECT coalesce(string_agg(g.gate, ','), '') FROM gate_results g JOIN steps s ON s.id = g.step_id
					WHERE s.run_id = $1 AND s.name = 'gates' AND g.outcome NOT IN ('passed', 'not_applicable')`, run))

				change := w.change(t, run)
				assert.Equal(t, []string{"A script or a recording did a part of this work, and not a model. Such a run is only a test."}, change.Problems)
				assert.Equal(t, "passed", change.Review.GetResult())
				require.Len(t, change.Tier.GetRules(), 1)
				assert.Equal(t, tier, change.Tier.Tier+" "+change.Tier.Rules[0].Name)
				var files []string
				for _, file := range change.GetChangedTests().GetUnread() {
					files = append(files, file.File)
				}
				assert.Equal(t, unread, files)
				assert.Equal(t, unread != nil, strings.Contains(change.PullRequestBody, "**Look first at these test files of the product.**"))
			})
		}
	}
}
