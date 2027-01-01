//go:build bugfix

package main

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pipeline"
	"tada/internal/promotion"
)

func (w *world) preview(t *testing.T, run uuid.UUID) *tadav1.PreviewReviewResponse {
	t.Helper()
	answer, err := w.runs.PreviewReview(t.Context(), connect.NewRequest(&tadav1.PreviewReviewRequest{RunId: run.String()}))
	require.NoError(t, err)
	return answer.Msg
}

// ask starts a round of a review as a person does on the page.
func (w *world) ask(t *testing.T, run uuid.UUID) uuid.UUID {
	t.Helper()
	p := w.preview(t, run)
	require.Empty(t, p.Problem)
	answer, err := w.runs.AskForReview(t.Context(), connect.NewRequest(&tadav1.AskForReviewRequest{RunId: run.String(), Tree: p.Tree}))
	require.NoError(t, err)
	return uuid.MustParse(answer.Msg.RunId)
}

// unreviewed is a change that waits for a decision, and at which no reviewer looked.
func (w *world) unreviewed(t *testing.T, agent, reviewer string) uuid.UUID {
	t.Helper()
	run := w.startPolicy(t, agent, reviewer, "bug_fix", backlog.ReviewNever)
	w.delivered(t, run)
	return run
}

func (w *world) fate(t *testing.T, run uuid.UUID) string { t.Helper(); return w.get(t, run).Change }

// decide is what an approver says about a change, as cmd/api does it.
func (w *world) rejects(t *testing.T, run uuid.UUID) error {
	t.Helper()
	approver := auth.Caller{ID: uuid.MustParse(w.text(t, "SELECT started_by::text FROM runs WHERE id = $1", run)), Roles: []auth.Role{auth.Approver}}
	_, err := promotion.API{Pool: w.pool}.RejectChange(auth.WithCaller(t.Context(), approver), connect.NewRequest(&tadav1.RejectChangeRequest{
		RunId: run.String(), Tree: w.get(t, run).StagingTree, Reason: "no",
	}))
	return err
}

// TestReviewRound: somebody asks for a review of a change that waits (TASK-21.39).
func TestReviewRound(t *testing.T) {
	w := newWorld(t)
	w.worker(t, "TEST_GATES=quick")

	t.Run("a pass, with the work of the run before", func(t *testing.T) {
		w.reset(t)
		first := w.unreviewed(t, "fixes-after-a-review", "review-passes")
		before := w.change(t, first)
		p := w.preview(t, first)
		assert.Equal(t, []int32{1, 2}, []int32{p.Round, p.Rounds})
		assert.NotEmpty(t, p.Model)
		assert.NotEmpty(t, p.Provider)
		assert.Equal(t, []int64{2_000_000, 800_000}, []int64{p.MostMicroeuro, p.ReviewMicroeuro})
		assert.Equal(t, "person, installation", p.Askers+", "+p.AskersFrom)

		round := w.ask(t, first)
		state := w.delivered(t, round)
		assert.Equal(t, []string{"baseline 1 succeeded", "take_up 1 succeeded", "gates 1 succeeded", "review 1 succeeded", "deliver 1 succeeded"}, names(state))
		assert.Equal(t, w.get(t, first).StagingTree, state.StagingTree, "the same change")
		assert.Equal(t, []string{"replaced", "undecided", "in_progress"}, []string{w.fate(t, first), state.Change, state.WorkItemState})
		assert.Equal(t, first.String(), state.ReviewRound.GetRunId())
		assert.True(t, state.ReviewRound.GetReplaced())
		change := w.change(t, round)
		assert.Equal(t, "passed", change.Review.GetResult())
		assert.Equal(t, "asked", change.Review.Policy.GetFrom())
		assert.Equal(t, []string{before.Explanation, before.Diff}, []string{change.Explanation, change.Diff})
		assert.Equal(t, 1, w.count(t, "SELECT count(*) FROM events WHERE type = 'run.started' AND run_id = $1 AND data->>'review_of_run' = $2 AND NOT data ? 'assistant'", round, first.String()))
		require.ErrorContains(t, w.rejects(t, first), "withdrawn", "nobody decides about what was replaced")
		assert.True(t, w.preview(t, first).NotWaiting)

		second := w.ask(t, round)
		w.delivered(t, second)
		assert.Contains(t, w.preview(t, second).Problem, "there can be no more")
		_, err := w.runs.AskForReview(t.Context(), connect.NewRequest(&tadav1.AskForReviewRequest{RunId: second.String(), Tree: w.get(t, second).StagingTree}))
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	})
	t.Run("a finding goes to the agent", func(t *testing.T) {
		w.reset(t)
		first := w.unreviewed(t, "fixes-after-a-review", "review-blocks-once")
		round := w.ask(t, first)
		state := w.delivered(t, round)
		assert.Equal(t, []string{
			"baseline 1 succeeded", "take_up 1 succeeded", "gates 1 succeeded", "review 1 succeeded",
			"implement 1 succeeded", "commit 1 succeeded", "gates 2 succeeded", "review 2 succeeded", "deliver 1 succeeded",
		}, names(state))
		assert.NotEqual(t, w.get(t, first).StagingTree, state.StagingTree)
		assert.Contains(t, w.handed(t, round), "implement 1 reads review-findings of review 1")
		assert.Equal(t, []string{"replaced", "undecided"}, []string{w.fate(t, first), state.Change})
		assert.Equal(t, "passed", w.change(t, round).Review.GetResult())
	})
	t.Run("a finding that stays is for the person, in every mode", func(t *testing.T) {
		w.reset(t)
		first := w.unreviewed(t, "keeps-its-change", "review-blocks")
		w.exec(t, "UPDATE runs SET mode = 'auto' WHERE id = $1", first)
		round := w.ask(t, first)
		w.delivered(t, round)
		change := w.change(t, round)
		assert.Equal(t, "reviewer:blocked", change.Review.GetInSpiteOf())
		assert.Contains(t, change.WithoutApproval.GetNeedsPerson(), "somebody asked for a review of it, and after that a person decides")
		assert.Equal(t, 0, w.count(t, "SELECT count(*) FROM promotions WHERE run_id = $1", round))
	})
	t.Run("a round that fails leaves the change", func(t *testing.T) {
		w.reset(t)
		first := w.unreviewed(t, "fixes-after-a-review", "review-passes")
		round := w.ask(t, first)
		assert.Contains(t, w.preview(t, first).Problem, "works on it")
		w.until(t, round, "the first step", func(r *tadav1.GetRunResponse) bool { return len(r.Steps) > 0 })
		_, err := w.control.Stop(t.Context(), connect.NewRequest(&tadav1.StopRequest{Target: &tadav1.StopRequest_RunId{RunId: round.String()}, Reason: "test"}))
		require.NoError(t, err)
		w.end(t, round)
		state := w.get(t, first)
		assert.Equal(t, []string{"undecided", "in_progress"}, []string{state.Change, state.WorkItemState})
		assert.Equal(t, int32(2), w.preview(t, first).Round, "it counts")
	})
	t.Run("a decision ends the round", func(t *testing.T) {
		w.reset(t)
		first := w.unreviewed(t, "fixes-after-a-review", "review-passes")
		round := w.ask(t, first)
		require.NoError(t, w.rejects(t, first))
		state := w.get(t, round) // perhaps nothing of it had begun
		assert.Equal(t, "stopped", state.Status)
		assert.Equal(t, []string{"rejected", "needs_person"}, []string{w.fate(t, first), state.WorkItemState})
		assert.True(t, w.preview(t, first).NotWaiting)
	})
	t.Run("who may ask, and for what", func(t *testing.T) {
		w.reset(t)
		first := w.unreviewed(t, "fixes-after-a-review", "review-passes")
		tree := w.get(t, first).StagingTree
		definitions, err := newDefinitions(w.pool, w.getenv)
		require.NoError(t, err)
		api := pipeline.API{Pool: w.pool, Definitions: definitions}
		person := auth.Caller{ID: uuid.MustParse(w.text(t, "SELECT started_by::text FROM runs WHERE id = $1", first)), Roles: []auth.Role{auth.Operator}}
		robot := person
		robot.Assistant = "claude"
		ask := func(c auth.Caller, r *tadav1.AskForReviewRequest) (*connect.Response[tadav1.AskForReviewResponse], error) {
			return api.AskForReview(auth.WithCaller(t.Context(), c), connect.NewRequest(r))
		}
		_, err = ask(robot, &tadav1.AskForReviewRequest{RunId: first.String(), Tree: tree})
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		_, err = ask(person, &tadav1.AskForReviewRequest{RunId: first.String(), Tree: tree, ForAssistant: true})
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
		_, err = ask(person, &tadav1.AskForReviewRequest{RunId: first.String(), Tree: "another"})
		require.ErrorContains(t, err, "look at it again")
		w.exec(t, "UPDATE run_controls SET paused_at = now(), paused_reason = 'a test'")
		assert.Contains(t, w.preview(t, first).Problem, "paused: a test")
		w.reset(t)

		// The data level and the family of the model, before anything is sent.
		was := w.text(t, "SELECT settings::text FROM runs WHERE id = $1", first)
		w.exec(t, "UPDATE runs SET settings = (settings - 'fake_script' - 'fake_scripts' - 'executors') || '{\"gateway_mode\": \"live\", \"executor\": \"openhands\"}' WHERE id = $1", first)
		assert.Contains(t, w.preview(t, first).Problem, "its data level is none")
		_, err = ask(person, &tadav1.AskForReviewRequest{RunId: first.String(), Tree: tree})
		assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		w.exec(t, "UPDATE runs SET settings = $2::jsonb WHERE id = $1", first, was)
		w.exec(t, "INSERT INTO role_models (role, model) VALUES ('reviewer', 'mistral-5-flash')")
		assert.Contains(t, w.preview(t, first).Problem, "both of the family mistral")
		w.exec(t, "DELETE FROM role_models WHERE role = 'reviewer'")
		assert.Equal(t, 0, w.count(t, "SELECT count(*) FROM review_rounds WHERE of_run_id = $1", first))

		w.exec(t, "UPDATE work_items SET review_askers = 'assistant' WHERE id = (SELECT work_item_id FROM runs WHERE id = $1)", first)
		answer, err := ask(robot, &tadav1.AskForReviewRequest{RunId: first.String(), Tree: tree})
		require.NoError(t, err)
		round := uuid.MustParse(answer.Msg.RunId)
		assert.Equal(t, 1, w.count(t, "SELECT count(*) FROM events WHERE type = 'run.started' AND run_id = $1 AND data->>'assistant' = 'claude'", round))
		w.delivered(t, round)
		assert.Equal(t, "claude", w.get(t, round).ReviewRound.GetAssistant())

		without := w.start(t, "fix", issue)
		w.delivered(t, without)
		assert.Contains(t, w.preview(t, without).Problem, "has no reviewer")
	})
}
