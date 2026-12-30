//go:build postgres

package pipeline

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
	api := API{Pool: w.Pool, Definitions: only(shipped(t))}
	begin := func(who auth.Caller, item uuid.UUID, pipeline string) (uuid.UUID, error) {
		t.Helper()
		answer, err := api.StartRun(auth.WithCaller(t.Context(), who), connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: item.String(), Settings: &tadav1.RunSettings{
			Executor: "fake:plans", GatewayMode: "fake", FakeScript: "s", Pipeline: pipeline,
		}}))
		if err != nil {
			return uuid.Nil, err
		}
		return uuid.MustParse(answer.Msg.RunId), nil
	}
	item := w.item("Discounts", backlog.Change{Body: new("one\n\ntwo")})

	_, err := begin(w.operator, item, "promote")
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	empty := w.item("Empty", backlog.Change{Body: new("---")})
	_, err = begin(w.operator, empty, backlog.Planner)
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	require.Equal(t, backlog.Ready, w.get(empty).State)

	run, err := begin(w.operator, item, backlog.Planner)
	require.NoError(t, err)
	require.Equal(t, backlog.InProgress, w.get(item).State)
	a := &Activities{Pool: w.Pool, Definitions: only(shipped(t))}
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

// TestReworkRun: how a person starts a round of a plan, and what is left of it.
func TestReworkRun(t *testing.T) {
	w := newReleased(t)
	api := API{Pool: w.Pool, Definitions: only(shipped(t))}
	begin := func(who auth.Caller, item uuid.UUID, pipeline, request string) (uuid.UUID, error) {
		t.Helper()
		answer, err := api.StartRun(auth.WithCaller(t.Context(), who), connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: item.String(), Request: request, Settings: &tadav1.RunSettings{
			Executor: "fake:plans", GatewayMode: "fake", FakeScript: "s", Pipeline: pipeline,
		}}))
		if err != nil {
			return uuid.Nil, err
		}
		run := uuid.MustParse(answer.Msg.RunId)
		w.exec("UPDATE runs SET status = 'running', base_commit = repeat('a', 40) WHERE id = $1", run)
		return run, nil
	}
	finish := func(run uuid.UUID, status, reason string) {
		t.Helper()
		_, err := runcontrol.Finish(t.Context(), w.Pool, run, status, reason)
		require.NoError(t, err)
	}
	item := w.item("Discounts", backlog.Change{Body: new("one\n\ntwo")})
	_, err := begin(w.operator, item, backlog.Rework, "Change it.")
	require.ErrorContains(t, err, "has no plan yet")
	_, err = begin(w.operator, item, backlog.Planner, "Change it.")
	require.ErrorContains(t, err, "only a rework of a plan has a request")
	run, err := begin(w.operator, item, backlog.Planner, "")
	require.NoError(t, err)
	planned, err := w.PlanAsAgent(t.Context(), backlog.Run(run), w.repository, backlog.Plan{
		Title: "Discounts", Summary: "One step.", NotCovered: []backlog.NotCovered{{Part: 2, Reason: "unclear"}},
		Items: []backlog.PlannedItem{{Title: "Count", Description: "d", Work: "bug_fix", Lines: 5, Criteria: []string{"c"}, Covers: []int{1}}},
	})
	require.NoError(t, err)
	finish(run, "succeeded", "the plan is stored")
	epic, err := w.Find(t.Context(), backlog.Person(w.operator), w.repository, planned.Epic)
	require.NoError(t, err)

	_, err = begin(w.operator, epic, backlog.Rework, " ")
	require.ErrorContains(t, err, "what should the agent change?")
	require.Equal(t, 1, w.count("runs"), "nothing is left of a refused start")

	// The epic is as good as the specification, whose run it is.
	first, err := begin(w.operator, epic, backlog.Rework, "Do part 2 too.\u202e")
	require.NoError(t, err)
	require.Equal(t, backlog.InProgress, w.get(item).State)
	require.Equal(t, 1, w.count("runs WHERE id = $1 AND work_item_id = $2", first, item))
	_, err = begin(w.operator, epic, backlog.Rework, "At the same time.")
	require.ErrorContains(t, err, "has a run already")
	a := &Activities{Pool: w.Pool, Definitions: only(shipped(t))}
	_, err = a.Drafted(t.Context(), first)
	require.ErrorContains(t, err, "without a change of the plan")
	two := []int{2}
	title := "Second"
	_, err = w.AddToPlan(t.Context(), backlog.Run(first), w.repository, backlog.Step{Title: &title, Covers: &two})
	require.NoError(t, err)
	made, err := a.Drafted(t.Context(), first)
	require.NoError(t, err)
	require.Contains(t, made, "round 1 of the plan "+planned.Epic+": 1 items added")
	finish(first, "stopped", "a person stopped it")
	require.Equal(t, backlog.NeedsPerson, w.get(item).State)

	// Any number of times, and also when only the specification is new.
	now := w.get(item)
	require.NoError(t, w.Edit(t.Context(), backlog.Person(w.operator), item, now.Version, backlog.Change{Body: new("one\n\nthree")}))
	second, err := begin(w.operator, item, backlog.Rework, "")
	require.NoError(t, err)
	finish(second, "succeeded", "done")
	view, err := w.Plan(t.Context(), backlog.Person(w.operator), item)
	require.NoError(t, err)
	require.Len(t, view.Rounds, 2)
	require.Empty(t, w.start(), "tada starts nothing of it by itself")
	require.Zero(t, w.count("work_items WHERE released_at IS NOT NULL"))

	// PlanAPI is what the pages use.
	plans := backlog.PlanAPI{API: backlog.API{Backlog: w.Backlog}}
	who := auth.WithCaller(t.Context(), w.operator)
	answer, err := plans.GetPlan(who, connect.NewRequest(&tadav1.GetPlanRequest{Repository: w.name, Number: planned.Epic}))
	require.NoError(t, err)
	plan := answer.Msg.Plan
	require.Equal(t, []string{"succeeded", "stopped"}, []string{plan.Rounds[0].Outcome, plan.Rounds[1].Outcome}, "the newest first")
	require.Equal(t, "Do part 2 too.\u202e", plan.Rounds[1].Request, "the pages show what is hidden")
	seen := []*tadav1.PlanVersion{{Number: plan.Number, Version: plan.Version}}
	for _, i := range plan.Items {
		seen = append(seen, &tadav1.PlanVersion{Number: i.Number, Version: i.Version})
	}
	_, err = plans.ApprovePlan(who, connect.NewRequest(&tadav1.ApprovePlanRequest{Repository: w.name, Seen: seen[:2]}))
	require.Equal(t, connect.CodeAborted, connect.CodeOf(err))
	approved, err := plans.ApprovePlan(who, connect.NewRequest(&tadav1.ApprovePlanRequest{Repository: w.name, Seen: seen}))
	require.NoError(t, err)
	require.Equal(t, w.operator.Login, approved.Msg.Plan.ApprovedBy)
	_, err = begin(w.operator, item, backlog.Rework, "Once more.")
	require.ErrorContains(t, err, "is approved")
}
