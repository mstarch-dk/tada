package pipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"

	"tada/internal/agentrun"
	"tada/internal/definition"
	"tada/internal/gen/db"
)

func TestRemarksText(t *testing.T) {
	text := remarksText(nil, []db.ListFeedbackOfRunRow{
		{Kind: "comment", Author: "dev", Text: "Why\u202e?\n"},
		{Kind: "line", Author: "dev", About: "a.go:9, at the line: x := 1", Text: "Name it"},
		{Kind: "review", Author: "dev", Text: "Not yet"},
		{Kind: "check", About: "unit\u200b tests", Text: "exit code 1"},
	})
	require.Equal(t, "1. dev wrote:\nWhy?\n\n2. dev wrote about a.go:9, at the line: x := 1:\nName it\n\n3. dev wrote in a review:\nNot yet\n\n4. The check \"unit tests\" failed on GitHub:\nexit code 1", text)

	long := db.ListFeedbackOfRunRow{Kind: "comment", Author: "dev", Text: strings.Repeat("x", 20000)}
	text = remarksText(nil, []db.ListFeedbackOfRunRow{long, long, long, {Kind: "comment", Author: "dev", Text: "short"}})
	require.Less(t, len(text), mostFeedback+200)
	require.Contains(t, text, "4. dev wrote:\nshort")
	require.Contains(t, text, "1 more did not fit here.")
}

// TestPart: a run does either the pipeline or its follow-up, and never both.
func TestPart(t *testing.T) {
	for name, pipeline := range shipped(t).Pipelines {
		step, ok := followupStep(pipeline)
		if !ok {
			require.Equal(t, pipeline, part(pipeline, false), name)
			continue
		}
		require.Equal(t, 5, step.MaxRounds, name)
		require.Equal(t, step.Steps, part(pipeline, true).Steps, name)
		rest := part(pipeline, false).Steps
		require.Len(t, rest, len(pipeline.Steps)-1, name)
		require.Equal(t, definition.Promote, rest[len(rest)-1].Kind, name)
		last := step.Steps[len(step.Steps)-1]
		require.Equal(t, definition.Promote, last.Kind, name)
	}
}

// TestFollowUpBeginsAtTheHead: the agent begins at the end of the pull request, and
// the gates compare with its base.
func TestFollowUpBeginsAtTheHead(t *testing.T) {
	env := newEnvironment(t)
	env.RegisterActivityWithOptions(func(context.Context, uuid.UUID) (Flow, error) {
		flow, err := flowOf(followed(shipped(t)), pipelineName, false)
		flow.Pipeline = part(shipped(t).Pipelines[pipelineName], true)
		return flow, err
	}, activity.RegisterOptions{Name: "Definition", DisableAlreadyRegisteredCheck: true})
	var a *Activities
	base, head := Point{"base", "t0"}, Point{"head", "t1"}
	env.OnActivity(a.Start, mock.Anything, mock.Anything, mock.Anything).Return(Plan{Base: base, Head: &head, Product: "product", Image: "sha256:i"}, nil)
	env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) error {
		require.Equal(t, base, in.Plan.Base)
		return nil
	}).Once()
	env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
		require.Equal(t, []any{"answer", base, head}, []any{in.Name, in.Plan.Base, in.Head})
		return agentrun.Outcome{Reason: agentrun.Finished}, nil
	}).Once()
	env.OnActivity(a.Commit, mock.Anything, mock.Anything).Return(second, nil).Once()
	env.OnActivity(a.Judge, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Verdict, error) {
		require.Equal(t, []any{"gates-again", base, second.Head}, []any{in.Name, in.Plan.Base, in.Head})
		return good, nil
	}).Once()
	env.OnActivity(a.Deliver, mock.Anything, mock.Anything).Return(delivered, nil).Once()
	var ending Ending
	env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil }).Once()
	workflows["Pipeline"](env)
	require.NoError(t, env.GetWorkflowError())
	require.Equal(t, "succeeded", ending.Status, ending.Reason)
}

func TestRemarksTextConflict(t *testing.T) {
	t.Parallel()
	conflict := db.ListFeedbackOfRunRow{Kind: "conflict", Text: "old.go"}
	said := db.ListFeedbackOfRunRow{Kind: "comment", Author: "dev", Text: "Keep both."}
	assert.Equal(t, "Conflict with main in these files:\n- \"a\\nb.go\"\n\n1. dev wrote:\nKeep both.", remarksText([]string{"a\nb.go"}, []db.ListFeedbackOfRunRow{conflict, said}), "what is so now counts")
	assert.Contains(t, remarksText(nil, []db.ListFeedbackOfRunRow{conflict}), "is not any more")
}

// TestRealModelInFollowUp: criterion 1 of TASK-21.35. tada starts a follow-up by
// itself, so a decision that was taken back since the first run counts.
func TestRealModelInFollowUp(t *testing.T) {
	p := db.ListPullsToAnswerRow{Settings: []byte(`{"executor": "openhands", "gateway_mode": "live", "pipeline": "work"}`), DataLevel: "standard", Roles: []string{"operator"}}
	_, err := mayFollow(shipped(t), p)
	require.ErrorContains(t, err, "tada repositories real-model")
	p.RealModelInWork = true
	rounds, err := mayFollow(shipped(t), p)
	require.NoError(t, err)
	require.Positive(t, rounds)
}
