//go:build postgres

package backlog

import (
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// TestWorkOfItem: a page shows the runs, pull requests and cost of an item, also
// when only people worked on it.
func TestWorkOfItem(t *testing.T) {
	w := newWorld(t)
	work := func(number string) *tadav1.ItemWork {
		t.Helper()
		answer, err := w.api(w.viewer).GetItem(t.Context(), connect.NewRequest(&tadav1.GetItemRequest{Repository: w.name(), Number: number}))
		require.NoError(t, err)
		return answer.Msg.Details.Work
	}
	byTada, byPeople := w.get(w.item("by tada", Change{})), w.get(w.item("by people", Change{}))

	failed := w.run(byTada.ID)
	w.exec("UPDATE runs SET status = 'failed', ended_at = now(), end_reason = 'the tests failed', settings = '{\"gateway_mode\": \"fake\"}' WHERE id = $1", failed)
	merged := w.run(byTada.ID) // one at a time
	w.exec(`UPDATE runs SET status = 'succeeded', ended_at = now(), staging_commit = repeat('a', 40), staging_tree = repeat('a', 40) WHERE id = $1`, merged)
	for _, run := range []any{failed, merged} {
		w.exec("INSERT INTO steps (id, run_id, name, status, ended_at) VALUES ($1, $1, 'implement', 'succeeded', now())", run)
		w.exec("INSERT INTO model_calls (step_id, provider, endpoint, model, status, ended_at, cost_microeuro) VALUES ($1, 'p', 'e', 'm', 'succeeded', now(), 1000)", run)
	}
	w.exec("INSERT INTO approvals (id, run_id, tree_hash, decision, reason, is_exception, decided_by) VALUES ($1, $1, repeat('a', 40), 'approved', 'why', true, $2)", merged, w.operator.caller.ID)
	w.exec(`INSERT INTO promotions (id, run_id, approval_id, tree_hash, staging_commit, repository_id, status, pull_request_number, merge_commits, merged_at)
		VALUES ($1, $1, $1, repeat('a', 40), repeat('c', 40), $2, 'merged', 7, ARRAY[repeat('d', 40)], now())`, merged, w.repository)

	got := work(byTada.Number)
	require.EqualValues(t, 2000, got.CostMicroeuro)
	require.Len(t, got.Runs, 2)
	runs := map[string]*tadav1.ItemRun{}
	for _, r := range got.Runs {
		require.EqualValues(t, 1000, r.CostMicroeuro)
		require.Equal(t, w.operator.caller.Login, r.StartedBy)
		runs[r.Id] = r
	}
	require.Equal(t, []any{"failed", "the tests failed", "", true}, []any{runs[failed.String()].Status, runs[failed.String()].EndReason, runs[failed.String()].Change, runs[failed.String()].MadeUp})
	require.Equal(t, []any{"succeeded", "merged", false}, []any{runs[merged.String()].Status, runs[merged.String()].Change, runs[merged.String()].MadeUp})
	require.Len(t, got.PullRequests, 1)
	require.Equal(t, []any{int32(7), "merged", "", merged.String()}, []any{got.PullRequests[0].Number, got.PullRequests[0].Status, got.PullRequests[0].Author, got.PullRequests[0].RunId})

	require.Empty(t, work(byPeople.Number).Runs)
	pull := MergedPull{Number: 8, Address: "https://github.com/acme/x/pull/8", Author: "dev", CanWrite: true, MergedAt: time.Now(), Item: byPeople.Number, Completes: true}
	require.NoError(t, w.RecordPull(t.Context(), Tada(), w.repository, pull))
	pull.Number, pull.CanWrite = 9, false
	require.NoError(t, w.RecordPull(t.Context(), Tada(), w.repository, pull))
	got = work(byPeople.Number)
	require.Zero(t, got.CostMicroeuro)
	require.Len(t, got.PullRequests, 1, "somebody without write access did nothing")
	require.Equal(t, []any{int32(8), "merged", "dev", "", true}, []any{got.PullRequests[0].Number, got.PullRequests[0].Status, got.PullRequests[0].Author, got.PullRequests[0].RunId, got.PullRequests[0].Completes})
}

// TestFinishedBlockers: the map can draw a dependency also when it is met.
func TestFinishedBlockers(t *testing.T) {
	w := newWorld(t)
	first := w.item("first", Change{})
	second := w.item("second", Change{BlockedBy: List{Add: []string{"MR-1"}}})
	require.Equal(t, []string{"MR-1"}, w.get(second).Blockers)
	require.Empty(t, w.get(second).Finished)
	require.NoError(t, w.edit(w.operator, first, Change{State: ptr(Done)}))
	require.Empty(t, w.get(second).Blockers)
	require.Equal(t, []string{"MR-1"}, w.get(second).Finished)
}
