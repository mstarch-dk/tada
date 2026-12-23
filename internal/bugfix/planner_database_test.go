//go:build postgres

package bugfix

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/runcontrol"
)

// TestPlannerRun: how a person starts a plan, and what is left of the item after
// it. It uses the whole database, as TestReleased does.
func TestPlannerRun(t *testing.T) {
	w := newReleased(t)
	api := API{Pool: w.Pool}
	begin := func(who auth.Caller, item uuid.UUID, pipeline string) (uuid.UUID, error) {
		t.Helper()
		answer, err := api.StartRun(auth.WithCaller(t.Context(), who), connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: item.String(), Settings: &tadav1.RunSettings{
			Executor: "fake:plans", Model: "claude-sonnet-5-5", GatewayMode: "fake", FakeScript: "s", Pipeline: pipeline,
		}}))
		if err != nil {
			return uuid.Nil, err
		}
		return uuid.MustParse(answer.Msg.RunId), nil
	}
	item := w.item("Discounts", backlog.Change{Body: text("one\n\ntwo")})

	_, err := begin(w.operator, item, "promote")
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	empty := w.item("Empty", backlog.Change{Body: text("---")})
	_, err = begin(w.operator, empty, backlog.Planner)
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	require.Equal(t, backlog.Ready, w.get(empty).State)

	run, err := begin(w.operator, item, backlog.Planner)
	require.NoError(t, err)
	require.Equal(t, backlog.InProgress, w.get(item).State)
	a := &Activities{Pool: w.Pool, Definitions: shipped(t)}
	pipeline, err := a.Definition(t.Context(), run)
	require.NoError(t, err)
	require.Equal(t, backlog.Planner, pipeline.Name)
	_, err = a.Drafted(t.Context(), run)
	require.True(t, isPerson(err), "an agent that stored nothing has failed")

	w.exec("UPDATE runs SET status = 'running', base_commit = repeat('a', 40) WHERE id = $1", run)
	plan, err := w.PlanAsAgent(t.Context(), backlog.Run(run), w.repository, backlog.Plan{
		Title: "Discounts", Summary: "One step.", NotCovered: []backlog.NotCovered{{Part: 2, Reason: "unclear"}},
		Items: []backlog.PlannedItem{{Title: "Count", Description: "d", Work: "bug_fix", Lines: 5, Criteria: []string{"c"}, Covers: []int{1}}},
	})
	require.NoError(t, err)
	made, err := a.Drafted(t.Context(), run)
	require.NoError(t, err)
	require.Contains(t, made, plan.Epic)
	_, err = runcontrol.Finish(t.Context(), w.Pool, run, "succeeded", made) // as End does
	require.NoError(t, err)
	require.Equal(t, made, w.run(run).EndReason.String)
	require.Equal(t, backlog.NeedsPerson, w.get(item).State, "a person looks at the plan")
	require.Empty(t, w.start(), "tada starts nothing of it by itself")
	require.Zero(t, w.count("work_items WHERE released_at IS NOT NULL"))

	_, err = begin(w.operator, item, backlog.Planner)
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	require.ErrorContains(t, err, plan.Epic)
	require.Equal(t, 1, w.count("runs"))
}
