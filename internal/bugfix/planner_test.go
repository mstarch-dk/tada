package bugfix

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"tada/internal/agentrun"
	"tada/internal/backlog"
	"tada/internal/definition"
)

// TestPlannerWorkflow: a run of the planner has one step, and nothing that
// touches a branch. It succeeds only with a plan. The activities for a baseline,
// a commit, gates and staging have no answer here, so calling one fails.
func TestPlannerWorkflow(t *testing.T) {
	for name, stored := range map[string]bool{"with a plan": true, "without a plan": false} {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment(t)
			run := uuid.New()
			var a *Activities
			var steps []StepInput
			var ending Ending
			env.OnActivity(a.Definition, mock.Anything, run).Return(shipped(t).Pipelines[backlog.Planner], nil)
			env.OnActivity(a.Start, mock.Anything, run).Return(Plan{Base: Point{"base", "tree"}, Typed: true}, nil)
			env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
				steps = append(steps, in)
				if in.Attempt == 1 {
					return agentrun.Outcome{Reason: agentrun.SandboxLost}, nil
				}
				return agentrun.Outcome{Reason: agentrun.Finished}, nil
			})
			env.OnActivity(a.Drafted, mock.Anything, run).Return(func(context.Context, uuid.UUID) (string, error) {
				if !stored {
					return "", person("the agent ended without a plan")
				}
				return "the plan is MR-20", nil
			})
			env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil })
			env.ExecuteWorkflow(Pipeline, PipelineInput{Run: run})
			require.NoError(t, env.GetWorkflowError())
			want := Ending{Run: run, Status: "succeeded", Reason: "the plan is MR-20"}
			if !stored {
				want.Status, want.Reason = "failed", "the agent ended without a plan"
			}
			require.Equal(t, want, ending)
			require.Len(t, steps, 2, "a lost sandbox gets a second one")
			require.Equal(t, "planner", steps[1].Definition)
		})
	}
}

// TestUnsupportedPlanner: nothing in a definition can give a planner more than
// its drafts.
func TestUnsupportedPlanner(t *testing.T) {
	agent := func(change func(*definition.Agent)) func(*definition.Set, *definition.Pipeline) {
		return func(set *definition.Set, _ *definition.Pipeline) {
			a := set.Agents["planner"]
			change(&a)
			set.Agents["planner"] = a
		}
	}
	for want, change := range map[string]func(*definition.Set, *definition.Pipeline){
		"must have one step": func(_ *definition.Set, p *definition.Pipeline) {
			p.Steps = append(p.Steps, definition.Step{ID: "promote", Kind: definition.Promote})
		},
		"drafts as its only output": agent(func(a *definition.Agent) { a.Outputs = append(a.Outputs, definition.Diff) }),
		"and nothing else": agent(func(a *definition.Agent) {
			a.Inputs = definition.Inputs{definition.WorkItem: definition.Required, definition.Diff: definition.Optional}
		}),
		"the right read":        agent(func(a *definition.Agent) { a.Repository = definition.Write }),
		"the tool backlog/plan": agent(func(a *definition.Agent) { a.Tools = []string{"backlog/search"} }),
	} {
		t.Run(want, func(t *testing.T) {
			set := shipped(t)
			pipeline := set.Pipelines[backlog.Planner]
			change(set, &pipeline)
			set.Pipelines[backlog.Planner] = pipeline
			_, err := (&Activities{Definitions: set}).definition(backlog.Planner)
			require.ErrorContains(t, err, want)
			require.True(t, isPerson(err))
		})
	}
	_, err := (&Activities{Definitions: shipped(t)}).definition(backlog.Planner)
	require.NoError(t, err)
}
