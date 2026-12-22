package bugfix

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/workflow"

	"tada/internal/agentrun"
	"tada/internal/definition"
)

// TestLongLoopContinuesAsNew: a loop with more rounds than one execution may do
// goes on in the next one, and nothing is lost or done twice.
func TestLongLoopContinuesAsNew(t *testing.T) {
	pipeline := shipped(t).Pipelines[pipelineName]
	pipeline.Steps[0].MaxRounds = 2*roundsAtOnce + 1
	run := uuid.New()
	var steps []string
	var attempts []int
	var last StepInput
	var ending Ending
	note := func(in StepInput) {
		steps, attempts, last = append(steps, in.Name), append(attempts, in.Attempt), in
	}
	input, executions := PipelineInput{Run: run}, 0
	for {
		executions++
		env := newEnvironment(t)
		var a *Activities
		env.OnActivity(a.Definition, mock.Anything).Return(pipeline, nil)
		env.OnActivity(a.Start, mock.Anything, run).Return(Plan{Base: Point{"base", "tree"}}, nil)
		env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) error { note(in); return nil })
		env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
			note(in)
			reason := agentrun.Finished
			if in.Attempt == 1 {
				reason = agentrun.SandboxLost
			}
			return agentrun.Outcome{Reason: reason}, nil
		})
		env.OnActivity(a.Commit, mock.Anything, mock.Anything).Return(first, nil)
		env.OnActivity(a.Judge, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Verdict, error) {
			note(in)
			return Verdict{Passed: in.Attempt == 2*roundsAtOnce+1, Tree: "t", Summary: "a test fails"}, nil
		})
		env.OnActivity(a.Deliver, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Delivery, error) {
			note(in)
			return delivered, nil
		})
		env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil })
		env.ExecuteWorkflow(Pipeline, input)
		err := env.GetWorkflowError()
		if err == nil {
			break
		}
		var again *workflow.ContinueAsNewError
		require.True(t, errors.As(err, &again), "%v", err)
		require.Empty(t, ending, "the run has not ended")
		input = PipelineInput{}
		require.NoError(t, converter.GetDefaultDataConverter().FromPayloads(again.Input, &input))
		require.Equal(t, 1, input.Progress.Lost)
		require.Equal(t, []any{"gates", roundsAtOnce * executions}, []any{input.Progress.Next.From, input.Progress.Next.Source})
	}
	require.Equal(t, 3, executions)
	require.Equal(t, "succeeded", ending.Status)
	wantSteps, wantAttempts := []string{stepBaseline, stepImplement}, []int{1, 1}
	for round := 1; round <= 2*roundsAtOnce+1; round++ {
		wantSteps, wantAttempts = append(wantSteps, stepImplement, stepGates), append(wantAttempts, round+1, round)
	}
	require.Equal(t, append(wantSteps, stepDeliver), steps)
	require.Equal(t, append(wantAttempts, 1), attempts)
	require.Equal(t, []string{"t", stepImplement}, []string{last.Tree, last.Agent})
}

// TestUnsupported: what this version cannot do ends the run before it begins.
func TestUnsupported(t *testing.T) {
	require.NoError(t, supported(shipped(t), shipped(t).Pipelines[pipelineName]))
	agent := func(change func(*definition.Agent)) func(*definition.Set, *definition.Pipeline) {
		return func(set *definition.Set, _ *definition.Pipeline) {
			a := set.Agents["implementer"]
			change(&a)
			set.Agents["implementer"] = a
		}
	}
	for want, change := range map[string]func(*definition.Set, *definition.Pipeline){
		"kind await_input": func(_ *definition.Set, p *definition.Pipeline) {
			p.Steps[0].Steps = append(p.Steps[0].Steps, definition.Step{ID: "ask", Kind: definition.AwaitInput})
		},
		"last step must be promote": func(_ *definition.Set, p *definition.Pipeline) { p.Steps = p.Steps[:2] },
		"the next one must be promote": func(_ *definition.Set, p *definition.Pipeline) {
			p.Steps = []definition.Step{p.Steps[0], p.Steps[1], p.Steps[0], p.Steps[2]}
		},
		"nothing can follow":          func(_ *definition.Set, p *definition.Pipeline) { p.Steps = append(p.Steps, p.Steps[2]) },
		"belongs to a step of tada":   func(_ *definition.Set, p *definition.Pipeline) { p.Steps[0].Steps[0].ID = stepCommit },
		"all gates in their fixed":    func(_ *definition.Set, p *definition.Pipeline) { p.Steps[0].Steps[1].Stages = [][]string{{"tests"}} },
		"a diff as its only output":   agent(func(a *definition.Agent) { a.Outputs = append(a.Outputs, definition.Plan) }),
		"can only read":               agent(func(a *definition.Agent) { a.Inputs[definition.Plan] = definition.Required }),
		"have the prompt implementer": agent(func(a *definition.Agent) { a.Prompt = "other" }),
		"must be chosen at the start": agent(func(a *definition.Agent) { a.Model = definition.Model{Primary: "mistral-5-flash"} }),
		"no tools, packages":          agent(func(a *definition.Agent) { a.Tools = []string{"web/fetch"} }),
	} {
		t.Run(want, func(t *testing.T) {
			set := shipped(t)
			pipeline := set.Pipelines[pipelineName]
			change(set, &pipeline)
			set.Pipelines[pipelineName] = pipeline
			_, err := (&Activities{Definitions: set}).Definition(t.Context())
			require.ErrorContains(t, err, want)
			require.True(t, isPerson(err))
		})
	}
}
