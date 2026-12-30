package pipeline

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"tada/internal/agentrun"
)

// takenRun leads a workflow whose activities a test answers, and notes the steps.
type takenRun struct {
	*testsuite.TestWorkflowEnvironment
	mocks  []func()
	a      *Activities
	steps  []string
	inputs map[string][]StepInput
	ending Ending
	gave   []string // the reasons with which the run went back to the person
	resume []Resumed
	heads  int
}

var takenBase = Point{"base", "tree"}

func newTakenRun(t *testing.T) *takenRun {
	t.Helper()
	r := &takenRun{inputs: map[string][]StepInput{}}
	r.on(r.a.Start, 3, Plan{Base: takenBase}, nil)
	r.on(r.a.Baseline, 2, nil)
	r.on(r.a.Pause, 2, func(context.Context, uuid.UUID) (bool, error) {
		r.steps = append(r.steps, "pause")
		r.SignalWorkflow(wake, nil)
		return true, nil
	})
	r.on(r.a.GiveAgain, 3, func(_ context.Context, _ uuid.UUID, reason string) error {
		r.steps, r.gave = append(r.steps, "give"), append(r.gave, reason)
		r.SignalWorkflow(wake, nil)
		return nil
	})
	r.on(r.a.Resume, 2, func(_ context.Context, in StepInput) (Resumed, error) {
		r.note(stepResume, in)
		next := r.resume[0]
		r.resume = r.resume[1:]
		next.Plan, next.Head = in.Plan, in.Head
		if next.Waits {
			r.SignalWorkflow(wake, nil)
		}
		return next, nil
	})
	r.on(r.a.End, 2, func(_ context.Context, e Ending) error { r.ending = e; return nil })
	return r
}

// on answers an activity in each execution of the workflow.
func (r *takenRun) on(activity any, arguments int, answer ...any) {
	r.mocks = append(r.mocks, func() {
		r.OnActivity(activity, slices.Repeat([]any{mock.Anything}, arguments)...).Return(answer...)
	})
}

func (r *takenRun) note(step string, in StepInput) {
	r.steps, r.inputs[step] = append(r.steps, step), append(r.inputs[step], in)
}

// commits answers each commit with a new head, or with a refusal.
func (r *takenRun) commits(refused ...string) {
	r.on(r.a.Commit, 2, func(_ context.Context, in StepInput) (Committed, error) {
		name := stepCommit
		if in.Handed {
			name = "commit of the person"
		}
		r.note(name, in)
		if in.Handed && len(refused) > 0 {
			reason := refused[0]
			if refused = refused[1:]; reason != "" {
				return Committed{Refused: reason}, nil
			}
		}
		r.heads++
		n := string(rune('0' + r.heads))
		return Committed{Head: Point{"head" + n, "tree" + n}}, nil
	})
}

func (r *takenRun) agents(outcomes ...agentrun.Outcome) {
	r.on(r.a.Implement, 2, func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
		r.note(stepImplement, in)
		outcome := agentrun.Outcome{Reason: agentrun.Finished}
		if len(outcomes) > 0 {
			outcome, outcomes = outcomes[0], outcomes[1:]
		}
		return outcome, nil
	})
}

func (r *takenRun) judges(verdicts ...Verdict) {
	r.on(r.a.Judge, 2, func(_ context.Context, in StepInput) (Verdict, error) {
		r.note(stepGates, in)
		verdict := good
		if len(verdicts) > 0 {
			verdict, verdicts = verdicts[0], verdicts[1:]
		}
		return verdict, nil
	})
}

func (r *takenRun) play(t *testing.T) string {
	t.Helper()
	run := uuid.New()
	r.on(r.a.Deliver, 2, func(_ context.Context, in StepInput) (Delivery, error) {
		r.note(stepDeliver, in)
		return delivered, nil
	})
	for in, going := (PipelineInput{Run: run}), true; going; {
		r.TestWorkflowEnvironment = newEnvironment(t)
		for _, on := range r.mocks {
			on()
		}
		r.ExecuteWorkflow(Pipeline, in)
		var again *workflow.ContinueAsNewError
		if going = errors.As(r.GetWorkflowError(), &again); going {
			in = PipelineInput{}
			require.NoError(t, converter.GetDefaultDataConverter().FromPayloads(again.Input, &in))
		} else {
			require.NoError(t, r.GetWorkflowError())
		}
	}
	require.Equal(t, run, r.ending.Run)
	return strings.Join(r.steps, ", ")
}

var (
	stoppedAgent = agentrun.Outcome{Reason: agentrun.Interrupted, Patch: "p", Paused: true}
	handedBack   = Resumed{Handed: true, Changed: true}
	badTries     = Verdict{Tree: "t", Summary: "a test fails"}
)

// TestTakenDuringTheAgent: criteria 2 and 3 of TASK-21.18 for the workflow. The
// person gets what the stopped agent left, and the gates judge what comes back,
// without another agent before them.
func TestTakenDuringTheAgent(t *testing.T) {
	r := newTakenRun(t)
	r.agents(stoppedAgent)
	r.commits()
	r.judges()
	r.resume = []Resumed{{Waits: true}, handedBack}
	require.Equal(t, "implement, commit, pause, resume, resume, commit of the person, gates, deliver", r.play(t))
	require.Equal(t, "succeeded", r.ending.Status)
	require.Equal(t, []any{"head1", 1}, []any{r.inputs[stepResume][0].Head.Commit, r.inputs[stepResume][1].Attempt}, "the person gets the work so far, and waiting is no attempt")
	hers := r.inputs["commit of the person"][0]
	require.Equal(t, []any{"head1", stepResume, 1, 2, false}, []any{hers.Head.Commit, hers.From, hers.Source, hers.Attempt, hers.Unfinished})
	for _, step := range []string{stepGates, stepDeliver} {
		in := r.inputs[step][0]
		require.Equal(t, []any{"head2", true, false}, []any{in.Head.Commit, in.Handed, in.Unfinished}, step)
	}
	require.False(t, r.inputs[stepGates][0].Last, "the tries of the agent are left")
}

// TestTakenAndTheAgentRepairs: the gates send the change of the person to an
// agent, and nobody but the person is asked when no try is left.
func TestTakenAndTheAgentRepairs(t *testing.T) {
	r := newTakenRun(t)
	r.agents(stoppedAgent)
	r.commits()
	r.judges(badTries, badTries, badTries, badTries, good)
	r.resume = []Resumed{handedBack, handedBack, {}} // the last time without a change
	require.Equal(t, "implement, commit, pause, resume, commit of the person, gates, implement, commit, gates, implement, commit, gates, "+
		"give, resume, commit of the person, gates, give, resume, implement, commit, gates, deliver", r.play(t))
	require.Equal(t, "succeeded", r.ending.Status)
	repairs := r.inputs[stepImplement][1]
	require.Equal(t, []any{"head2", stepGates, 1, false}, []any{repairs.Head.Commit, repairs.From, repairs.Source, repairs.Handed})
	require.False(t, r.inputs[stepGates][1].Handed, "an agent made the newest change")
	require.True(t, r.inputs[stepGates][4].Last)
	require.Len(t, r.gave, 2)
	require.Contains(t, r.gave[0], "No try of the agent is left")
	require.Contains(t, r.gave[0], "a test fails")
	require.False(t, r.inputs[stepDeliver][0].Handed)
}

// TestTakenAndRefused: no agent repairs what tada cannot take, or what the gates
// refuse for good. The person gets it back at once.
func TestTakenAndRefused(t *testing.T) {
	r := newTakenRun(t)
	r.agents(stoppedAgent)
	r.commits("No run may change the file CODEOWNERS.", "")
	r.judges(Verdict{Tree: "t", Stop: true, Summary: "a secret"}, good)
	r.resume = []Resumed{{Handed: true, Refused: "another tree"}, handedBack, handedBack, handedBack}
	require.Equal(t, "implement, commit, pause, resume, give, resume, commit of the person, give, resume, commit of the person, gates, "+
		"give, resume, commit of the person, gates, deliver", r.play(t))
	require.Equal(t, "succeeded", r.ending.Status)
	require.Equal(t, "another tree", r.gave[0])
	require.Equal(t, "No run may change the file CODEOWNERS.", r.gave[1])
	require.Contains(t, r.gave[2], "a secret")
	var heads []string
	for _, in := range r.inputs["commit of the person"] {
		heads = append(heads, in.Head.Commit)
	}
	require.Equal(t, []string{"head1", "head1", "head2"}, heads, "a refused change is not there")
}

// TestTakenWhileItPlans: the plan waits for a yes, and a person does the work
// instead. That is no yes, and the gates judge their change.
func TestTakenWhileItPlans(t *testing.T) {
	r := newTakenRun(t)
	r.agents(agentrun.Outcome{Reason: agentrun.Finished, Ended: endPlan})
	r.on(r.a.Wait, 2, func(context.Context, WaitInput) (Decision, error) {
		r.steps = append(r.steps, "wait")
		r.SignalWorkflow(wake, nil)
		return stay, nil
	})
	r.commits()
	r.judges()
	r.resume = []Resumed{{Waits: true}, handedBack}
	require.Equal(t, "implement, wait, resume, resume, commit of the person, gates, deliver", r.play(t))
	require.Equal(t, takenBase, r.inputs["commit of the person"][0].Head)
	require.Equal(t, "succeeded", r.ending.Status)
}

// TestTakenAfterTheGates: the change of a person after the gates passes them
// again, and an empty hand-back too.
func TestTakenAfterTheGates(t *testing.T) {
	for name, changed := range map[string]bool{"with a change": true, "without one": false} {
		t.Run(name, func(t *testing.T) {
			r := newTakenRun(t)
			r.agents()
			r.commits()
			asked := false
			r.on(r.a.Judge, 2, func(_ context.Context, in StepInput) (Verdict, error) {
				r.note(stepGates, in)
				if !asked {
					asked = true
					r.SignalWorkflow(holdSignal, nil)
				}
				return good, nil
			})
			r.resume = []Resumed{{Handed: true, Changed: changed}}
			steps, head := "implement, commit, gates, pause, resume, gates, deliver", "head1"
			if changed {
				steps, head = "implement, commit, gates, pause, resume, commit of the person, gates, deliver", "head2"
			}
			require.Equal(t, steps, r.play(t))
			require.Equal(t, []any{head, changed}, []any{r.inputs[stepDeliver][0].Head.Commit, r.inputs[stepDeliver][0].Handed})
		})
	}
}

// TestNotTaken: without a takeover, the end of the tries is still the end.
func TestNotTaken(t *testing.T) {
	r := newTakenRun(t)
	r.agents()
	r.commits()
	r.judges(badTries, badTries, badTries)
	r.play(t)
	require.Equal(t, "failed", r.ending.Status)
	require.Empty(t, r.gave)
}

func TestCompressed(t *testing.T) {
	small, err := compress([]byte("a patch"))
	require.NoError(t, err)
	back, err := decompress(small)
	require.NoError(t, err)
	require.Equal(t, "a patch", string(back))
	bomb, err := compress(make([]byte, mostHanded+1))
	require.NoError(t, err)
	_, err = decompress(bomb)
	require.ErrorContains(t, err, "larger than 20 MB")
	_, err = decompress([]byte("no gzip"))
	require.Error(t, err)
}
