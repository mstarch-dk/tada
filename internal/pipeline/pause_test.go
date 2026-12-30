package pipeline

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"tada/internal/agentrun"
	"tada/internal/artifact"
)

// TestPipelinePauses: a pause stops an agent and keeps its work, and later stops
// the run before its gates. Neither uses up a try, and the next agent goes on.
func TestPipelinePauses(t *testing.T) {
	env := newEnvironment(t)
	run := uuid.New()
	var a *Activities
	var steps []string
	var worked, committed []StepInput
	base, partly, whole := Point{"base", "tree"}, Point{"partly", "tree1"}, Point{"whole", "tree2"}
	env.OnActivity(a.Start, mock.Anything, mock.Anything, mock.Anything).Return(Plan{Base: base, Image: "old"}, nil)
	env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(nil).Once()
	env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
		steps, worked = append(steps, stepImplement), append(worked, in)
		switch in.Attempt {
		case 1:
			return agentrun.Outcome{Reason: agentrun.Interrupted, Patch: "p", Paused: true}, nil
		case 2: // before it has changed anything
			return agentrun.Outcome{Reason: agentrun.Interrupted, Paused: true}, nil
		}
		env.SignalWorkflow(holdSignal, nil) // a person is fast, and the agent is faster
		return agentrun.Outcome{Reason: agentrun.Finished}, nil
	})
	env.OnActivity(a.Commit, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Committed, error) {
		steps, committed = append(steps, stepCommit), append(committed, in)
		if in.Unfinished {
			return Committed{Head: partly}, nil
		}
		return Committed{Head: whole}, nil
	})
	pauses := 0
	env.OnActivity(a.Pause, mock.Anything, run).Return(func(context.Context, uuid.UUID) (bool, error) {
		steps = append(steps, "pause")
		if pauses++; pauses == 2 {
			return false, nil // the person has taken it back
		}
		env.SignalWorkflow(wake, nil)
		return true, nil
	})
	env.OnActivity(a.Resume, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Resumed, error) {
		steps = append(steps, stepResume)
		return Resumed{Plan: in.Plan, Head: in.Head}, nil
	})
	tries := 0
	env.OnActivity(a.Judge, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Verdict, error) {
		steps = append(steps, stepGates)
		tries++
		require.Equal(t, whole, in.Head)
		require.Equal(t, tries == 3, in.Last, "a pause is no try")
		return Verdict{Passed: tries == 3, Tree: "t", Summary: "a test fails"}, nil
	})
	env.OnActivity(a.Deliver, mock.Anything, mock.Anything).Return(delivered, nil)
	var ending Ending
	env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil }).Once()
	env.ExecuteWorkflow(Pipeline, PipelineInput{Run: run})
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, Ending{Run: run, Status: "succeeded"}, ending)
	paused := []string{"pause", stepResume}
	want := append([]string{stepImplement, stepCommit}, paused...)
	want = append(want, stepImplement, "pause") // taken back
	for range 3 {
		want = append(want, stepImplement, stepCommit, "pause", stepResume, stepGates)
	}
	require.Equal(t, want, steps)
	require.Equal(t, []any{base, false}, []any{worked[0].Head, worked[0].Unfinished})
	require.Equal(t, []any{partly, true}, []any{worked[1].Head, worked[1].Unfinished})
	require.Equal(t, []any{partly, true}, []any{worked[2].Head, worked[2].Unfinished})
	require.Equal(t, []any{whole, false, stepGates}, []any{worked[3].Head, worked[3].Unfinished, worked[3].From})
	require.Equal(t, []any{true, 1, stepImplement, 1}, []any{committed[0].Unfinished, committed[0].Attempt, committed[0].From, committed[0].Source})
	require.Equal(t, []any{false, 2, stepImplement, 3}, []any{committed[1].Unfinished, committed[1].Attempt, committed[1].From, committed[1].Source})
}

// TestPausedWorkIsDone: the agent before the pause had done everything. What the
// next one leaves as it is counts as its change, and an unusable patch is only
// told to the next agent.
func TestPausedWorkIsDone(t *testing.T) {
	for name, refused := range map[string]string{"kept": "", "refused": "it had a link"} {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment(t)
			run := uuid.New()
			var a *Activities
			var last, second StepInput
			base, whole := Point{"base", "tree"}, Point{"whole", "tree2"}
			env.OnActivity(a.Start, mock.Anything, mock.Anything, mock.Anything).Return(Plan{Base: base}, nil)
			env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(nil)
			env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
				if in.Attempt == 1 {
					return agentrun.Outcome{Reason: agentrun.Interrupted, Patch: "p", Paused: true}, nil
				}
				if second = in; refused != "" {
					return agentrun.Outcome{Reason: agentrun.Finished, Patch: "q"}, nil
				}
				return agentrun.Outcome{Reason: agentrun.Finished, Ended: endUnchanged}, nil
			})
			env.OnActivity(a.Commit, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Committed, error) {
				if in.Unfinished && refused != "" {
					return Committed{Refused: refused}, nil
				}
				return Committed{Head: whole}, nil
			})
			env.OnActivity(a.Pause, mock.Anything, run).Return(func(context.Context, uuid.UUID) (bool, error) {
				env.SignalWorkflow(wake, nil)
				return true, nil
			}).Once()
			env.OnActivity(a.Resume, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Resumed, error) {
				return Resumed{Plan: in.Plan, Head: in.Head}, nil
			})
			env.OnActivity(a.Judge, mock.Anything, mock.Anything).Return(good, nil)
			env.OnActivity(a.Deliver, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Delivery, error) {
				last = in
				return delivered, nil
			})
			env.OnActivity(a.End, mock.Anything, mock.Anything).Return(nil).Once()
			env.ExecuteWorkflow(Pipeline, PipelineInput{Run: run})
			require.NoError(t, env.GetWorkflowError())
			require.Equal(t, []any{whole, false, stepImplement}, []any{last.Head, last.Unfinished, last.Agent})
			if refused != "" {
				require.Equal(t, []any{base, false, stepCommit, 1}, []any{second.Head, second.Unfinished, second.From, second.Source})
			}
		})
	}
	// Without work from before a pause, no change is no change.
	_, failure := howEnded(artifact.Plan{End: artifact.EndChange, Summary: "s"}, false, false, "")
	require.NotEmpty(t, failure)
}
