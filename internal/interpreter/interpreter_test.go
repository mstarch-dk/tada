package interpreter

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/converter"
	"go.temporal.io/sdk/testsuite"
	"go.temporal.io/sdk/workflow"

	"tada/internal/definition"
)

func agent(id string) definition.Step { return definition.Step{ID: id, Kind: definition.AgentStep} }
func gate(id string) definition.Step  { return definition.Step{ID: id, Kind: definition.GateStep} }
func loop(id string, rounds int, steps ...definition.Step) definition.Step {
	return definition.Step{ID: id, Kind: definition.LoopUntil, MaxRounds: rounds, Steps: steps}
}

var (
	approve = definition.Step{ID: "approve", Kind: definition.HumanApproval}
	promote = definition.Step{ID: "promote", Kind: definition.Promote}
	ask     = definition.Step{ID: "ask", Kind: definition.AwaitInput, MaxRounds: 2}
)

func followup(rounds int, steps ...definition.Step) definition.Step {
	return definition.Step{ID: "followup", Kind: definition.PRFollowup, MaxRounds: rounds, Steps: steps}
}

// run does the steps. answers has what each call of a step returns; the default
// is Continue. It returns the calls as "id round", how many executions there
// were, and the error.
func run(t *testing.T, rounds int, answers map[string][]Next, steps ...definition.Step) (calls []string, executions int, problem error) {
	t.Helper()
	count := map[string]int{}
	handle := func(_ workflow.Context, step definition.Step, round int) (Result, error) {
		calls = append(calls, fmt.Sprintf("%s %d", step.ID, round))
		count[step.ID]++
		if n := count[step.ID]; n <= len(answers[step.ID]) {
			return Result{Next: answers[step.ID][n-1], Problem: fmt.Sprintf("problem %d of %s", n, step.ID)}, nil
		}
		return Result{}, nil
	}
	i := Interpreter{Rounds: rounds, Handlers: map[definition.StepKind]Handler{
		definition.AgentStep: handle, definition.GateStep: handle, definition.HumanApproval: handle,
		definition.AwaitInput: handle, definition.Promote: handle, definition.PRFollowup: handle,
	}}
	flow := func(ctx workflow.Context, from Position) error {
		var next Position
		if next, problem = i.Run(ctx, steps, from); next != nil {
			return workflow.NewContinueAsNewError(ctx, "flow", next)
		}
		return nil
	}
	var from Position
	for executions = 1; ; executions++ {
		require.Less(t, executions, 50, "it does not end")
		var suite testsuite.WorkflowTestSuite
		env := suite.NewTestWorkflowEnvironment()
		env.RegisterWorkflowWithOptions(flow, workflow.RegisterOptions{Name: "flow"})
		env.ExecuteWorkflow("flow", from)
		var again *workflow.ContinueAsNewError
		if err := env.GetWorkflowError(); !errors.As(err, &again) {
			require.NoError(t, err)
			return calls, executions, problem
		}
		from = nil
		require.NoError(t, converter.GetDefaultDataConverter().FromPayloads(again.Input, &from))
	}
}

func TestOrder(t *testing.T) {
	for name, test := range map[string]struct {
		steps   []definition.Step
		answers map[string][]Next
		calls   []string
		problem string
	}{
		"one after the other": {
			steps: []definition.Step{agent("a"), gate("g"), approve, promote},
			calls: []string{"a 1", "g 1", "approve 1", "promote 1"},
		},
		"a gate that fails begins the next round": {
			steps:   []definition.Step{loop("fix", 3, agent("a"), gate("g"), gate("h")), promote},
			answers: map[string][]Next{"g": {Again, Continue, Continue}, "h": {Again}},
			calls:   []string{"a 1", "g 1", "a 2", "g 2", "h 2", "a 3", "g 3", "h 3", "promote 1"},
		},
		"an agent can end a round too": {
			steps:   []definition.Step{loop("fix", 3, agent("a"), gate("g"))},
			answers: map[string][]Next{"a": {Again}},
			calls:   []string{"a 1", "a 2", "g 2"},
		},
		"no rounds are left": {
			steps:   []definition.Step{loop("fix", 2, agent("a"), gate("g")), promote},
			answers: map[string][]Next{"g": {Again, Again}},
			calls:   []string{"a 1", "g 1", "a 2", "g 2"},
			problem: "the step fix was not done after 2 rounds: problem 2 of g",
		},
		"a gate outside a loop": {
			steps:   []definition.Step{gate("g"), promote},
			answers: map[string][]Next{"g": {Again}},
			calls:   []string{"g 1"},
			problem: "the step g failed: problem 1 of g",
		},
		"the end comes early": {
			steps:   []definition.Step{loop("fix", 2, agent("a")), promote, agent("b")},
			answers: map[string][]Next{"promote": {End}},
			calls:   []string{"a 1", "promote 1"},
		},
		"no questions": {
			steps: []definition.Step{agent("a"), ask, agent("b")},
			calls: []string{"a 1", "ask 1", "b 1"},
		},
		"answers go to the agent that asked": {
			steps:   []definition.Step{agent("a"), agent("b"), ask, agent("c")},
			answers: map[string][]Next{"ask": {Again}},
			calls:   []string{"a 1", "b 1", "ask 1", "b 1", "ask 2", "c 1"},
		},
		"too many questions": {
			steps:   []definition.Step{agent("a"), ask},
			answers: map[string][]Next{"ask": {Again, Again}},
			calls:   []string{"a 1", "ask 1", "a 1", "ask 2"},
			problem: "the step ask was not done after 2 rounds: problem 2 of ask",
		},
		"nobody says anything about the pull request": {
			steps:   []definition.Step{promote, followup(2, agent("a")), agent("b")},
			answers: map[string][]Next{"followup": {End}},
			calls:   []string{"promote 1", "followup 1", "b 1"},
		},
		"feedback on the pull request": {
			steps:   []definition.Step{followup(2, loop("again", 2, agent("a"), gate("g")), promote)},
			answers: map[string][]Next{"followup": {Continue, Continue, End}, "g": {Again}},
			calls:   []string{"followup 1", "a 1", "g 1", "a 2", "g 2", "promote 1", "followup 2", "a 1", "g 1", "promote 2", "followup 3"},
		},
		"too much feedback": {
			steps:   []definition.Step{followup(1, agent("a"))},
			answers: map[string][]Next{},
			calls:   []string{"followup 1", "a 1", "followup 2"},
			problem: "the step followup was not done after 1 rounds: ",
		},
		"a gate that fails after feedback, outside a loop": {
			steps:   []definition.Step{followup(3, agent("a"), gate("g"))},
			answers: map[string][]Next{"g": {Again}},
			calls:   []string{"followup 1", "a 1", "g 1"},
			problem: "the step g failed: problem 1 of g",
		},
		"a round begins again, and does not count": {
			steps:   []definition.Step{loop("fix", 2, agent("a"), gate("g"), gate("h")), promote},
			answers: map[string][]Next{"g": {Again, Restart, Restart}, "a": {Restart}},
			calls:   []string{"a 1", "a 1", "g 1", "a 2", "g 2", "a 2", "g 2", "a 2", "g 2", "h 2", "promote 1"},
		},
		"the last round begins again, and is still the last": {
			steps:   []definition.Step{loop("fix", 2, agent("a"), gate("g"))},
			answers: map[string][]Next{"g": {Again, Restart, Again}},
			calls:   []string{"a 1", "g 1", "a 2", "g 2", "a 2", "g 2"},
			problem: "the step fix was not done after 2 rounds: problem 3 of g",
		},
		"after the loop, its last round begins again": {
			steps:   []definition.Step{agent("p"), loop("fix", 3, agent("a"), gate("g")), gate("h"), approve, promote},
			answers: map[string][]Next{"g": {Again, Continue, Again}, "approve": {Restart}},
			calls:   []string{"p 1", "a 1", "g 1", "a 2", "g 2", "h 1", "approve 1", "a 2", "g 2", "a 3", "g 3", "h 1", "approve 1", "promote 1"},
		},
		"a loop in a loop": {
			steps:   []definition.Step{loop("out", 2, loop("in", 2, agent("a"), gate("g")), gate("h")), promote},
			answers: map[string][]Next{"h": {Restart, Restart}, "g": {Again}},
			calls:   []string{"a 1", "g 1", "a 2", "g 2", "h 1", "a 1", "g 1", "h 1", "a 1", "g 1", "h 1", "promote 1"},
		},
		"no loop can begin again": {
			steps:   []definition.Step{agent("a"), approve},
			answers: map[string][]Next{"approve": {Restart}},
			calls:   []string{"a 1", "approve 1"},
			problem: "the step approve failed: there is no loop before it that could begin again",
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, rounds := range []int{100, 2, 1} { // the same, however often it continues as new
				calls, _, err := run(t, rounds, test.answers, test.steps...)
				require.Equal(t, test.calls, calls, "%d rounds at once", rounds)
				if test.problem == "" {
					require.NoError(t, err)
				} else {
					require.EqualError(t, err, test.problem)
				}
			}
		})
	}
}

func TestContinuesAsNew(t *testing.T) {
	failing := []Next{Again, Again, Again, Again, Again, Again}
	for rounds, want := range map[int]int{100: 1, 7: 1, 6: 2, 3: 3, 1: 7} {
		_, executions, err := run(t, rounds, map[string][]Next{"g": failing}, loop("fix", 10, agent("a"), gate("g")))
		require.NoError(t, err)
		require.Equal(t, want, executions, "%d rounds at once", rounds)
	}
}

// TestExhausted: somebody else can still do something about the last round.
func TestExhausted(t *testing.T) {
	var calls, asked []string
	handle := func(_ workflow.Context, step definition.Step, round int) (Result, error) {
		if calls = append(calls, fmt.Sprintf("%s %d", step.ID, round)); step.ID == "g" {
			return Result{Next: Again, Problem: "bad"}, nil
		}
		return Result{}, nil
	}
	i := Interpreter{Rounds: 100, Handlers: map[definition.StepKind]Handler{definition.AgentStep: handle, definition.GateStep: handle}}
	i.Exhausted = func(_ workflow.Context, step definition.Step, problem string) (bool, error) {
		asked = append(asked, step.ID+": "+problem)
		return len(asked) < 3, nil
	}
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.ExecuteWorkflow(func(ctx workflow.Context) error {
		_, err := i.Run(ctx, []definition.Step{loop("fix", 2, agent("a"), gate("g"))}, nil)
		return err
	})
	require.ErrorContains(t, env.GetWorkflowError(), "the step fix was not done after 2 rounds: bad")
	require.Equal(t, []string{"a 1", "g 1", "a 2", "g 2", "a 2", "g 2", "a 2", "g 2"}, calls)
	require.Equal(t, []string{"fix: bad", "fix: bad", "fix: bad"}, asked)
}

func TestNoHandler(t *testing.T) {
	var suite testsuite.WorkflowTestSuite
	env := suite.NewTestWorkflowEnvironment()
	env.ExecuteWorkflow(func(ctx workflow.Context) error {
		_, err := Interpreter{Rounds: 1}.Run(ctx, []definition.Step{ask}, nil)
		return err
	})
	require.ErrorContains(t, env.GetWorkflowError(), "the step ask cannot be done: tada has nothing for the kind await_input")
}
