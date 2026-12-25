package bugfix

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/workflow"

	"tada/internal/agentrun"
	"tada/internal/artifact"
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
		env.OnActivity(a.Definition, mock.Anything, mock.Anything).Return(pipeline, nil)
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

// TestWorkIsNotReady: the general pipeline is only a definition until this
// package can run its agents (TASK-21.23, step B).
func TestWorkIsNotReady(t *testing.T) {
	_, err := (&Activities{Definitions: shipped(t)}).definition("work")
	require.ErrorContains(t, err, "the pipeline work cannot run")
	require.True(t, isPerson(err))
}

// TestUnsupported: what this version cannot do ends the run before it begins.
func TestUnsupported(t *testing.T) {
	require.NoError(t, supported(shipped(t), shipped(t).Pipelines[pipelineName]))
	fixed := shipped(t)
	implementer := fixed.Agents["implementer"]
	implementer.Model = definition.Model{Primary: "mistral-5-flash"}
	fixed.Agents["implementer"] = implementer
	require.NoError(t, supported(fixed, fixed.Pipelines[pipelineName]), "a model in the definition")
	agent := func(change func(*definition.Agent)) func(*definition.Set, *definition.Pipeline) {
		return func(set *definition.Set, _ *definition.Pipeline) {
			a := set.Agents["implementer"]
			change(&a)
			set.Agents["implementer"] = a
		}
	}
	for want, change := range map[string]func(*definition.Set, *definition.Pipeline){
		"kind pr_followup": func(_ *definition.Set, p *definition.Pipeline) {
			p.Steps[0].Steps = append(p.Steps[0].Steps, definition.Step{ID: "follow-up", Kind: definition.PRFollowup})
		},
		"last step must be promote": func(_ *definition.Set, p *definition.Pipeline) { p.Steps = p.Steps[:2] },
		"the next one must be promote": func(_ *definition.Set, p *definition.Pipeline) {
			p.Steps = []definition.Step{p.Steps[0], p.Steps[1], p.Steps[0], p.Steps[2]}
		},
		"nothing can follow":        func(_ *definition.Set, p *definition.Pipeline) { p.Steps = append(p.Steps, p.Steps[2]) },
		"belongs to a step of tada": func(_ *definition.Set, p *definition.Pipeline) { p.Steps[0].Steps[0].ID = stepCommit },
		"there is no gate other":    func(_ *definition.Set, p *definition.Pipeline) { p.Steps[0].Steps[2].Stages = [][]string{{"other"}} },
		"needs changed_files in an": func(_ *definition.Set, p *definition.Pipeline) {
			p.Steps[0].Steps[2].Stages = [][]string{{"reproduction", "existing_tests"}}
		},
		"a diff as its output": agent(func(a *definition.Agent) { a.Outputs = []definition.Artifact{definition.Plan} }),
		"can only read":        agent(func(a *definition.Agent) { a.Inputs[definition.Questions] = definition.Optional }),
		"have the right write": agent(func(a *definition.Agent) { a.Repository = definition.WriteTests }),
		"has a fallback": agent(func(a *definition.Agent) {
			a.Model = definition.Model{Primary: "mistral-5-flash", Fallback: "zai-org/GLM-5.3"}
		}),
		"no extra addresses": agent(func(a *definition.Agent) { a.Sandbox.Egress.Addresses = []string{"example.org"} }),
	} {
		t.Run(want, func(t *testing.T) {
			set := shipped(t)
			pipeline := set.Pipelines[pipelineName]
			change(set, &pipeline)
			set.Pipelines[pipelineName] = pipeline
			_, err := (&Activities{Definitions: set}).definition(pipelineName)
			require.ErrorContains(t, err, want)
			require.True(t, isPerson(err))
		})
	}
}

// TestEndsWithoutAChange: the plan of an agent can end the run, in any round.
// Then nothing is committed, judged or delivered.
func TestEndsWithoutAChange(t *testing.T) {
	for try, want := range map[int][]string{
		1: {stepImplement},
		2: {stepImplement, stepCommit, stepGates, stepImplement},
	} {
		env := newEnvironment(t)
		var a *Activities
		var steps []string
		var ending Ending
		env.OnActivity(a.Start, mock.Anything, mock.Anything).Return(Plan{}, nil)
		env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(nil)
		env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
			steps = append(steps, stepImplement)
			outcome := agentrun.Outcome{Reason: agentrun.Finished}
			if in.Attempt == try {
				outcome.Ended = artifact.EndQuestion
			}
			return outcome, nil
		})
		env.OnActivity(a.Commit, mock.Anything, mock.Anything).Return(func(context.Context, StepInput) (Committed, error) {
			steps = append(steps, stepCommit)
			return first, nil
		}).Maybe()
		env.OnActivity(a.Judge, mock.Anything, mock.Anything).Return(func(context.Context, StepInput) (Verdict, error) {
			steps = append(steps, stepGates)
			return bad, nil
		}).Maybe()
		env.OnActivity(a.Wait, mock.Anything, mock.Anything).Return(leave, nil).Once()
		env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil }).Once()
		run := uuid.New()
		env.ExecuteWorkflow(Pipeline, PipelineInput{Run: run})
		require.NoError(t, env.GetWorkflowError())
		require.Equal(t, want, steps)
		require.Equal(t, Ending{Run: run, Status: "stopped", With: artifact.EndQuestion}, ending)
	}
}

// TestOtherPipeline: a pipeline with two agents and gates of its own. Each step
// gets its own agent or gates, and a newer staging is judged by all gates that
// judged the newest change.
func TestOtherPipeline(t *testing.T) {
	quick, slow := [][]string{{"changed_files"}, {"secrets"}}, [][]string{{"changed_files"}, {"build", "lint", "tests"}}
	agent := func(id, name string) definition.Step {
		return definition.Step{ID: id, Kind: definition.AgentStep, Agent: name}
	}
	gate := func(id string, stages [][]string) definition.Step {
		return definition.Step{ID: id, Kind: definition.GateStep, Stages: stages}
	}
	pipeline := definition.Pipeline{Name: pipelineName, Steps: []definition.Step{
		{ID: "first", Kind: definition.LoopUntil, MaxRounds: 2, Steps: []definition.Step{agent("write", "implementer"), gate("early", quick)}},
		{ID: "second", Kind: definition.LoopUntil, MaxRounds: 2, Steps: []definition.Step{agent("polish", "polisher"), gate("quick", quick), gate("slow", slow)}},
		{ID: "approve", Kind: definition.HumanApproval},
		{ID: "promote", Kind: definition.Promote},
	}}
	set := shipped(t)
	polisher := set.Agents["implementer"]
	polisher.Name, polisher.Inputs = "polisher", definition.Inputs{definition.Diff: definition.Required}
	set.Agents["polisher"] = polisher
	require.NoError(t, supported(set, pipeline))

	env := newEnvironment(t)
	var a *Activities
	var steps []string
	note := func(in StepInput) {
		text := in.Name
		if in.Onto != "" {
			text += " on " + in.Onto
		}
		if len(in.Stages) > 0 {
			text += fmt.Sprint(" ", in.Stages)
		}
		if in.Definition != "" {
			text += " by " + in.Definition
		}
		steps = append(steps, text)
	}
	env.OnActivity(a.Definition, mock.Anything, mock.Anything).Return(pipeline, nil)
	env.OnActivity(a.Start, mock.Anything, mock.Anything).Return(Plan{Typed: true}, nil)
	env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) error { note(in); return nil })
	env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
		note(in)
		return agentrun.Outcome{Reason: agentrun.Finished}, nil
	})
	env.OnActivity(a.Commit, mock.Anything, mock.Anything).Return(first, nil)
	env.OnActivity(a.Judge, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Verdict, error) { note(in); return good, nil })
	env.OnActivity(a.Deliver, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Delivery, error) {
		note(in)
		require.Equal(t, "polish", in.Agent)
		if in.Attempt == 1 {
			return Delivery{Moved: "newer"}, nil
		}
		return delivered, nil
	})
	var ending Ending
	env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil })
	env.ExecuteWorkflow(Pipeline, PipelineInput{Run: uuid.New()})
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, "succeeded", ending.Status, ending.Reason)
	require.Equal(t, []string{
		"baseline", "write by implementer", "early [[changed_files] [secrets]]",
		"polish by polisher", "quick [[changed_files] [secrets]]", "slow [[changed_files] [build lint tests]]", "deliver",
		"baseline on newer", "quick on newer [[changed_files] [secrets]]", "slow on newer [[changed_files] [build lint tests]]", "deliver on newer",
	}, steps)
}

// TestGateInputs: a step reads what one of its gates reads.
func TestGateInputs(t *testing.T) {
	all := map[string]definition.Gate{
		"a": {Inputs: definition.Inputs{definition.Diff: definition.Optional, definition.Plan: definition.Optional}},
		"b": {Inputs: definition.Inputs{definition.Diff: definition.Required}},
		"c": {Inputs: definition.Inputs{definition.Diff: definition.Optional}},
	}
	require.Equal(t, definition.Inputs{definition.Diff: definition.Required, definition.Plan: definition.Optional}, gateInputs([][]string{{"a"}, {"b", "c"}}, all))
	require.Empty(t, gateInputs(nil, all))
}
