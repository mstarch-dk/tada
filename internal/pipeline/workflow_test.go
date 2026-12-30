package pipeline

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/worker"

	"tada/definitions"
	"tada/internal/agentrun"
	"tada/internal/definition"
	"tada/internal/platformconfig"
	"tada/internal/platformconfig/platformconfigtest"
)

// shipped returns the definitions that belong to this version.
func shipped(t *testing.T) *definition.Set {
	t.Helper()
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	return set
}

// only is a set as the only version of the definitions.
func only(set *definition.Set) Versions { return platformconfigtest.Versions{set} }

// followed is that version.
func followed(set *definition.Set) platformconfig.Loaded {
	return platformconfig.Loaded{Number: 1, Set: set}
}

// workflows are the fixed flow and the one that reads the definition.
var workflows = map[string]func(*testsuite.TestWorkflowEnvironment){
	"BugFix": func(env *testsuite.TestWorkflowEnvironment) { env.ExecuteWorkflow(BugFix, uuid.New()) },
	"Pipeline": func(env *testsuite.TestWorkflowEnvironment) {
		env.ExecuteWorkflow(Pipeline, PipelineInput{Run: uuid.New()})
	},
}

func newEnvironment(t *testing.T) *testsuite.TestWorkflowEnvironment {
	t.Helper()
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.RegisterWorkflow(AgentStep)
	env.RegisterWorkflow(ReviewStep)
	env.RegisterActivityWithOptions(func(context.Context, uuid.UUID) (Flow, error) { // without a database
		return flowOf(followed(shipped(t)), pipelineName, false)
	}, activity.RegisterOptions{Name: "Definition"})
	return env
}

// play runs both workflows on activities that answer from lists, and they must
// do the same. The last answer of a list repeats. It returns the steps in their
// order, and how the run ended.
func play(t *testing.T, outcomes []agentrun.Reason, commits []Committed, verdicts []Verdict, deliveries []Delivery) ([]string, []StepInput, Ending) {
	t.Helper()
	steps, inputs, ending := playOn(t, workflows["BugFix"], outcomes, commits, verdicts, deliveries)
	same, sameInputs, sameEnding := playOn(t, workflows["Pipeline"], outcomes, commits, verdicts, deliveries)
	require.Equal(t, steps, same)
	require.Equal(t, comparison(steps, inputs), comparison(same, sameInputs))
	ending.Run, sameEnding.Run = uuid.Nil, uuid.Nil
	ending.TooHard = sameEnding.TooHard && ending.Status == "failed" // BugFix does not know it
	require.Equal(t, ending, sameEnding)
	return same, sameInputs, sameEnding
}

// comparison leaves out what differs between the workflows and has no effect.
func comparison(steps []string, inputs []StepInput) []StepInput {
	inputs = slices.Clone(inputs)
	for i := range inputs {
		inputs[i].Run, inputs[i].Name, inputs[i].Agent = uuid.Nil, "", ""
		inputs[i].Definition, inputs[i].Stages, inputs[i].Awaits, inputs[i].Last = "", nil, false, false // the same agent and gates as without them
		inputs[i].Tiers = nil                                                                            // only for the report of the gates
		if steps[i] != stepImplement && steps[i] != stepCommit {                                         // only these read it
			inputs[i].From, inputs[i].Source = "", 0
		}
	}
	return inputs
}

func playOn(t *testing.T, start func(*testsuite.TestWorkflowEnvironment), outcomes []agentrun.Reason, commits []Committed, verdicts []Verdict, deliveries []Delivery) ([]string, []StepInput, Ending) {
	t.Helper()
	env := newEnvironment(t)
	var a *Activities
	var steps []string
	var inputs []StepInput
	note := func(step string, in StepInput) {
		steps = append(steps, step)
		inputs = append(inputs, in)
	}
	env.OnActivity(a.Start, mock.Anything, mock.Anything, mock.Anything).Return(Plan{Base: Point{"base", "tree"}, Product: "product", Image: "sha256:i"}, nil)
	env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) error {
		note(stepBaseline, in)
		return nil
	})
	env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
		note(stepImplement, in)
		return agentrun.Outcome{Reason: pick(outcomes, in.Attempt), Detail: "detail"}, nil
	})
	env.OnActivity(a.Commit, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Committed, error) {
		note(stepCommit, in)
		return pick(commits, in.Attempt), nil
	})
	env.OnActivity(a.Judge, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Verdict, error) {
		note(stepGates, in)
		return pick(verdicts, in.Attempt), nil
	})
	env.OnActivity(a.Deliver, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Delivery, error) {
		note(stepDeliver, in)
		return pick(deliveries, in.Attempt), nil
	})
	var ending Ending
	env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil }).Once()
	start(env)
	require.NoError(t, env.GetWorkflowError())
	require.NotEmpty(t, ending.Status, "every run ends")
	return steps, inputs, ending
}

func pick[T any](list []T, number int) T { return list[min(number, len(list))-1] }

var (
	finished  = []agentrun.Reason{agentrun.Finished}
	first     = Committed{Head: Point{"one", "t1"}}
	second    = Committed{Head: Point{"two", "t2"}}
	good      = Verdict{Passed: true, Tree: "t"}
	bad       = Verdict{Summary: "a test fails"}
	delivered = Delivery{Staging: Point{"s", "t"}}
)

func TestStraightToStaging(t *testing.T) {
	steps, inputs, ending := play(t, finished, []Committed{first}, []Verdict{good}, []Delivery{delivered})
	assert.Equal(t, []string{stepBaseline, stepImplement, stepCommit, stepGates, stepDeliver}, steps)
	assert.Equal(t, "succeeded", ending.Status)
	assert.Equal(t, first.Head, inputs[4].Head)
	assert.Equal(t, "t", inputs[4].Tree, "only the tree that passed")
}

func TestFailedGatesGoBackToTheAgent(t *testing.T) {
	steps, inputs, ending := play(t, finished, []Committed{first, second}, []Verdict{bad, good}, []Delivery{delivered})
	assert.Equal(t, []string{stepBaseline, stepImplement, stepCommit, stepGates, stepImplement, stepCommit, stepGates, stepDeliver}, steps)
	assert.Equal(t, "succeeded", ending.Status)
	again := inputs[4]
	assert.Equal(t, []any{stepGates, 1, 2, first.Head}, []any{again.From, again.Source, again.Attempt, again.Head}, "it goes on from its commit, with the results")
}

func TestThreeTriesThenAPerson(t *testing.T) {
	steps, _, ending := play(t, finished, []Committed{first}, []Verdict{bad}, nil)
	assert.Len(t, steps, 1+3*maxTries)
	assert.Equal(t, "failed", ending.Status)
	assert.Contains(t, ending.Reason, "after 3 tries of the agent: a test fails")
	assert.True(t, ending.TooHard)
}

// TestDraft: after the last try, and only then, a change that is safe to show is
// delivered in spite of what failed.
func TestDraft(t *testing.T) {
	shown := func(tree string) Verdict { return Verdict{Tree: tree, Safe: true, Summary: "a test fails"} }
	hidden := Verdict{Tree: "t", Summary: "a secret"}
	draft := Delivery{Staging: Point{"s", "t"}, Draft: "These gates failed: `tests`."}
	refused := Committed{Refused: "No agent may change the file x."}
	limit := []agentrun.Reason{agentrun.Finished, agentrun.OverLimit}
	for name, c := range map[string]struct {
		outcomes  []agentrun.Reason
		commits   []Committed
		verdicts  []Verdict
		delivery  Delivery
		delivered string // the tree of the delivery, or empty for none
		draft     bool
	}{
		"the last try fails":                    {finished, []Committed{first}, []Verdict{shown("t")}, draft, "t", true},
		"only the last tree counts":             {finished, []Committed{first}, []Verdict{shown("a"), shown("b"), shown("c")}, draft, "c", true},
		"the limit cuts off a later try":        {limit, []Committed{first}, []Verdict{shown("a")}, draft, "a", true},
		"Deliver says no":                       {finished, []Committed{first}, []Verdict{shown("t")}, Delivery{}, "t", false},
		"a secret in the last try":              {finished, []Committed{first}, []Verdict{shown("a"), shown("b"), hidden}, draft, "", false},
		"a secret, then the limit":              {limit, []Committed{first}, []Verdict{hidden}, draft, "", false},
		"a protected path in the last try":      {finished, []Committed{first, second, refused}, []Verdict{shown("a")}, draft, "", false},
		"a refused type":                        {finished, []Committed{first}, []Verdict{{Tree: "t", Safe: true, Stop: true, Summary: "a migration"}}, draft, "", false},
		"the limit in the first try":            {[]agentrun.Reason{agentrun.OverLimit}, nil, nil, draft, "", false},
		"the agent gives up, which is no limit": {[]agentrun.Reason{agentrun.Finished, agentrun.Failed}, []Committed{first}, []Verdict{shown("a")}, draft, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			steps, inputs, ending := playOn(t, workflows["Pipeline"], c.outcomes, c.commits, c.verdicts, []Delivery{c.delivery})
			at := slices.Index(steps, stepDeliver)
			if c.delivered == "" {
				assert.Negative(t, at, "nothing is delivered")
			} else {
				require.Equal(t, len(steps)-1, at)
				assert.Equal(t, c.delivered, inputs[at].Tree)
				assert.NotEmpty(t, inputs[at].Unready)
			}
			assert.Equal(t, c.draft, ending.Draft)
			if c.draft {
				assert.Equal(t, "succeeded", ending.Status)
				assert.Equal(t, draft.Draft, ending.Reason)
				assert.False(t, ending.TooHard)
			} else {
				assert.Equal(t, "failed", ending.Status)
				assert.Equal(t, name != "the agent gives up, which is no limit", ending.TooHard)
			}
		})
	}
}

// TestOpenGates: only after the last try a change goes on with gates that failed.
func TestOpenGates(t *testing.T) {
	open := Verdict{Tree: "t", Open: []string{"lint"}, Summary: "lint: x"}
	last := func(steps []string, inputs []StepInput) (all []bool) {
		for i, step := range steps {
			if step == stepGates {
				all = append(all, inputs[i].Last)
			}
		}
		return all
	}
	start := workflows["Pipeline"]
	steps, inputs, ending := playOn(t, start, finished, []Committed{first}, []Verdict{open}, []Delivery{delivered})
	assert.Len(t, steps, 1+3*maxTries+1)
	assert.Equal(t, []bool{false, false, true}, last(steps, inputs))
	assert.Equal(t, stepDeliver, steps[len(steps)-1])
	assert.Equal(t, "t", inputs[len(inputs)-1].Tree)
	assert.Equal(t, "succeeded", ending.Status, "it waits for the approval like every other change")

	// Something else failed too.
	_, _, ending = playOn(t, start, finished, []Committed{first}, []Verdict{bad}, nil)
	assert.Equal(t, "failed", ending.Status)

	// Staging moved, and the agent does not work again.
	moved := Delivery{Moved: "newer"}
	steps, inputs, ending = playOn(t, start, finished, []Committed{first}, []Verdict{good, open}, []Delivery{moved, delivered})
	assert.Equal(t, []bool{false, true}, last(steps, inputs))
	assert.Equal(t, "succeeded", ending.Status)

	// The workflow of older runs knows nothing of it.
	_, inputs, ending = playOn(t, workflows["BugFix"], finished, []Committed{first}, []Verdict{open}, nil)
	assert.Equal(t, "failed", ending.Status)
	assert.False(t, inputs[len(inputs)-1].Last)
}

func TestProtectedFileIsATry(t *testing.T) {
	refused := Committed{Refused: "No agent may change the file x."}
	steps, inputs, ending := play(t, finished, []Committed{refused, second}, []Verdict{good}, []Delivery{delivered})
	assert.Equal(t, []string{stepBaseline, stepImplement, stepCommit, stepImplement, stepCommit, stepGates, stepDeliver}, steps)
	assert.Equal(t, []any{stepCommit, 1, "base"}, []any{inputs[3].From, inputs[3].Source, inputs[3].Head.Commit})
	assert.Equal(t, "succeeded", ending.Status)

	_, _, ending = play(t, finished, []Committed{refused}, nil, nil)
	assert.Contains(t, ending.Reason, "after 3 tries of the agent: No agent may change the file x.")
}

// TestTimedOut: gates whose tests only reached the time limit run once more on the
// same change, once in a run, and that is no try of the agent.
func TestTimedOut(t *testing.T) {
	hung := Verdict{Tree: "t", Summary: "tests: too long", TimedOut: []string{"tests"}}
	start := workflows["Pipeline"]
	steps, inputs, ending := playOn(t, start, finished, []Committed{first}, []Verdict{hung, good}, []Delivery{delivered})
	assert.Equal(t, []string{stepBaseline, stepImplement, stepCommit, stepGates, stepGates, stepDeliver}, steps)
	assert.Equal(t, "succeeded", ending.Status)
	assert.Empty(t, inputs[3].TimedOut)
	assert.Equal(t, []any{hung.TimedOut, first.Head, 2}, []any{inputs[4].TimedOut, inputs[4].Head, inputs[4].Attempt}, "the report can say why")

	// What fails in the second round is a failure, and nothing is repeated.
	steps, inputs, _ = playOn(t, start, finished, []Committed{first, second}, []Verdict{hung, bad, good}, []Delivery{delivered})
	assert.Equal(t, []string{stepBaseline, stepImplement, stepCommit, stepGates, stepGates, stepImplement, stepCommit, stepGates, stepDeliver}, steps)
	assert.Empty(t, inputs[5].TimedOut, "the agent has something to repair")

	// It always hangs: three tries, and one round of gates more than that.
	steps, inputs, ending = playOn(t, start, finished, []Committed{first, second}, []Verdict{hung}, nil)
	assert.Len(t, steps, 1+3*maxTries+1)
	assert.Equal(t, []any{hung.TimedOut, 2}, []any{inputs[5].TimedOut, inputs[5].Source}, "the agent may leave its change as it is")
	assert.Empty(t, inputs[7].TimedOut, "a new change")
	assert.Equal(t, "failed", ending.Status)
	assert.Contains(t, ending.Reason, "after 3 tries of the agent: tests: too long")

	// Also in the last try, and before a person can approve in spite of it.
	open := Verdict{Tree: "t", Open: []string{"existing_tests"}, TimedOut: []string{"existing_tests"}, Summary: "existing_tests: too long"}
	steps, inputs, ending = playOn(t, start, finished, []Committed{first}, []Verdict{bad, bad, open, good}, []Delivery{delivered})
	assert.Equal(t, []string{stepGates, stepGates, stepDeliver}, steps[len(steps)-3:])
	assert.True(t, inputs[len(inputs)-2].Last)
	assert.Equal(t, "succeeded", ending.Status)

	// The workflow of older runs knows nothing of it.
	steps, _, _ = playOn(t, workflows["BugFix"], finished, []Committed{first}, []Verdict{hung, good}, []Delivery{delivered})
	assert.Equal(t, []string{stepBaseline, stepImplement, stepCommit, stepGates, stepImplement, stepCommit, stepGates, stepDeliver}, steps)
}

func TestStopDoesNotGoBack(t *testing.T) {
	steps, _, ending := play(t, finished, []Committed{first}, []Verdict{{Stop: true, Summary: "a migration"}}, nil)
	assert.Len(t, steps, 4)
	assert.Contains(t, ending.Reason, "a migration")
}

func TestAgentThatDoesNotFinish(t *testing.T) {
	for _, reason := range []agentrun.Reason{agentrun.Failed, agentrun.OverLimit, agentrun.SandboxLimit, agentrun.Interrupted} {
		steps, _, ending := play(t, []agentrun.Reason{reason}, nil, nil, nil)
		assert.Equal(t, []string{stepBaseline, stepImplement}, steps)
		assert.Equal(t, "failed", ending.Status)
		assert.Contains(t, ending.Reason, "("+string(reason)+"): detail")
		assert.Equal(t, reason == agentrun.OverLimit, ending.TooHard, "everything else can be the fault of tada")
	}
}

func TestLostSandboxIsNotATry(t *testing.T) {
	lost := agentrun.SandboxLost
	steps, _, ending := play(t, []agentrun.Reason{lost, lost, agentrun.Finished}, []Committed{first}, []Verdict{good}, []Delivery{delivered})
	assert.Equal(t, []string{stepBaseline, stepImplement, stepImplement, stepImplement, stepCommit, stepGates, stepDeliver}, steps)
	assert.Equal(t, "succeeded", ending.Status)

	steps, _, ending = play(t, []agentrun.Reason{lost}, nil, nil, nil)
	assert.Len(t, steps, 1+maxLost+1)
	assert.Equal(t, "failed", ending.Status)
}

// TestStagingMoves: the gates judge again what staging would get.
func TestStagingMoves(t *testing.T) {
	moved := Delivery{Moved: "newer"}
	steps, inputs, ending := play(t, finished, []Committed{first}, []Verdict{good, {Passed: true, Tree: "both"}}, []Delivery{moved, delivered})
	assert.Equal(t, []string{stepBaseline, stepImplement, stepCommit, stepGates, stepDeliver, stepBaseline, stepGates, stepDeliver}, steps)
	assert.Equal(t, "newer", inputs[6].Onto)
	assert.Equal(t, "both", inputs[7].Tree)
	assert.Equal(t, "succeeded", ending.Status)

	_, _, ending = play(t, finished, []Committed{first}, []Verdict{good, bad}, []Delivery{moved})
	assert.Contains(t, ending.Reason, "not together with a newer change in staging")

	_, _, ending = play(t, finished, []Committed{first}, []Verdict{good}, []Delivery{moved})
	assert.Contains(t, ending.Reason, "staging moved 4 times")
}

func TestProblemsEndTheRun(t *testing.T) {
	for name, test := range map[string]struct {
		err    error
		reason string
	}{
		"for a person":  {person("no snapshot"), "no snapshot"},
		"stopped":       {ended(), "the run has ended"},
		"a broken gate": {errors.New("docker does not answer"), "tada could not go on"},
	} {
		for workflow, start := range workflows {
			t.Run(name+" in "+workflow, func(t *testing.T) {
				env := newEnvironment(t)
				var a *Activities
				env.OnActivity(a.Start, mock.Anything, mock.Anything, mock.Anything).Return(Plan{}, test.err)
				var ending Ending
				env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil })
				start(env)
				require.NoError(t, env.GetWorkflowError())
				assert.Equal(t, "failed", ending.Status)
				assert.Contains(t, ending.Reason, test.reason)
			})
		}
	}
}

// TestBrokenGatesAreNotRepeatedForever: hostile code can end its own sandbox.
func TestBrokenGatesAreNotRepeatedForever(t *testing.T) {
	for name, start := range workflows {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment(t)
			var a *Activities
			calls := 0
			env.OnActivity(a.Start, mock.Anything, mock.Anything, mock.Anything).Return(Plan{}, nil)
			env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(func(context.Context, StepInput) error {
				calls++
				return errors.New("the sandbox is gone")
			})
			var ending Ending
			env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil })
			start(env)
			require.NoError(t, env.GetWorkflowError())
			assert.Equal(t, gateAttempts, calls)
			assert.Equal(t, "failed", ending.Status)
			assert.Contains(t, ending.Reason, "the sandbox is gone")
		})
	}
}

// TestReplay runs the current workflow on histories of real runs. If it fails,
// this code would break runs that are active during a deploy: use
// workflow.GetVersion to keep the old behaviour. testdata/README.md says more.
func TestReplay(t *testing.T) {
	histories, err := filepath.Glob("testdata/*.json")
	require.NoError(t, err)
	require.NotEmpty(t, histories)
	for _, history := range histories {
		t.Run(filepath.Base(history), func(t *testing.T) {
			replayer := worker.NewWorkflowReplayer()
			replayer.RegisterWorkflow(BugFix)
			replayer.RegisterWorkflow(Pipeline)
			replayer.RegisterWorkflow(AgentStep)
			replayer.RegisterWorkflow(ReviewStep)
			replayer.RegisterWorkflow(RowGates)
			require.NoError(t, replayer.ReplayWorkflowHistoryFromJSONFile(nil, history))
		})
	}
}
