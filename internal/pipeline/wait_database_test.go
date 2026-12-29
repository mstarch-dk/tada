//go:build postgres

package pipeline

import (
	"encoding/json"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// asks lets the run of an item wait after a step, as Activities.Wait does.
func (w released) asks(item uuid.UUID, attempt int, plan artifact.Plan) uuid.UUID {
	w.Helper()
	run, step := w.runOf(item), uuid.New()
	w.exec("UPDATE runs SET status = 'running', base_commit = repeat('a', 40) WHERE id = $1", run)
	w.exec("INSERT INTO steps (id, run_id, name, attempt, status, ended_at) VALUES ($1, $2, 'implement', $3, 'succeeded', now())", step, run, attempt)
	content, err := json.Marshal(plan)
	require.NoError(w, err)
	w.exec("INSERT INTO plan_versions (step_id, number, sha256, content) VALUES ($1, 1, repeat('a', 64), $2)", step, content)
	kind := forPlan
	if plan.End == artifact.EndQuestion {
		kind = forQuestion
	}
	require.NoError(w, runcontrol.Wait(w.Context(), w.Pool, run, step, kind, func(q *db.Queries) ([]int32, error) {
		return backlog.Ask(w.Context(), q, run, plan)
	}))
	return run
}

func question(texts ...string) artifact.Plan {
	p := artifact.Plan{Summary: "s", End: artifact.EndQuestion}
	for _, text := range texts {
		p.Questions = append(p.Questions, artifact.Question{ID: "q", Text: text, Reason: "r"})
	}
	return p
}

// TestWaiting: a run that waits takes no place and keeps its item and the release
// of it, until a person has answered what they read.
func TestWaiting(t *testing.T) {
	w := newReleased(t)
	w.exec("UPDATE run_controls SET runs_at_once = 1")
	first, second := w.item("first", backlog.Change{Priority: new("high")}), w.item("second", backlog.Change{})
	w.release(w.operator, first, second)
	require.Equal(t, []string{"first"}, w.start(), "there is one place")
	run := w.asks(first, 1, question("Which size?", "Which color?"))

	require.Equal(t, []string{"second"}, w.start(), "the place is free")
	item := w.get(first)
	require.Equal(t, []any{backlog.NeedsInfo, true, 2}, []any{item.State, item.Released, len(item.Questions)})
	status, err := runcontrol.GetStatus(t.Context(), w.Pool)
	require.NoError(t, err)
	require.Len(t, status.Asking, 1)
	require.Equal(t, []any{run, forQuestion}, []any{status.Asking[0].Run, status.Asking[0].Kind})
	lost, err := db.New(w.Pool).ListLostRuns(t.Context())
	require.NoError(t, err)
	require.Empty(t, lost)

	// Nobody gets the item away from the run by the backlog.
	person := backlog.Person(w.operator)
	for name, err := range map[string]error{
		"state":   w.Edit(t.Context(), person, first, item.Version, backlog.Change{State: new(backlog.Ready)}),
		"take":    w.Take(t.Context(), person, first, item.Version, true),
		"release": w.Release(t.Context(), person, first, item.Version, "bug_fix", ""),
	} {
		require.ErrorContains(t, err, "waits for a person", name)
	}

	// An assistant can also write an answer on the item only. Then the run still waits.
	helper := w.operator
	helper.Assistant = "claude"
	require.NoError(t, w.Edit(t.Context(), backlog.Person(helper), first, item.Version, backlog.Change{Answers: map[int32]string{1: "Ten"}}))
	require.True(t, w.get(first).Released)
	api := API{Pool: w.Pool, Definitions: only(shipped(t))}
	answer := func(who auth.Caller, version int32, answers map[int32]string, comment string) error {
		_, err := api.AnswerRun(auth.WithCaller(t.Context(), who), connect.NewRequest(&tadav1.AnswerRunRequest{RunId: run.String(), ItemVersion: version, Answers: answers, Comment: comment}))
		return err
	}
	blue := map[int32]string{2: "Blue\u200B"}
	require.Equal(t, connect.CodeAborted, connect.CodeOf(answer(w.operator, item.Version, blue, "")), "the person has not read the answer of the assistant")
	version := w.get(first).Version
	require.ErrorContains(t, answer(w.operator, version, nil, ""), "these have none: 2")
	require.ErrorContains(t, answer(w.operator, version, map[int32]string{3: "x"}, ""), "question 3")
	require.Equal(t, "waiting", w.run(run).Status)
	require.Empty(t, w.get(first).Questions[1].Answer, "nothing of a refused answer stays")

	require.NoError(t, answer(w.operator, version, blue, "Soon, please."))
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(answer(w.operator, version, blue, "")), "it does not wait any more")
	require.Equal(t, "queued", w.run(run).Status)
	require.Equal(t, backlog.InProgress, w.get(first).State)
	said, err := (&Activities{Pool: w.Pool}).answersText(t.Context(), run)
	require.NoError(t, err)
	require.Equal(t, "Question 1 was: Which size?\n\nWhat depends on it: r\n\nThe answer is: Ten\n\nQuestion 2 was: Which color?\n\nWhat depends on it: r\n\nThe answer is: Blue\n\nThey added: Soon, please.", said)
	require.Equal(t, 1, w.count("events WHERE run_id = $1 AND type = 'run.steered' AND data::text NOT LIKE '%Blue%'", run))

	// It waits for a place like every other run.
	admitted, err := runcontrol.Admit(t.Context(), w.Pool)
	require.NoError(t, err)
	require.Empty(t, admitted)
	w.finish(second, "succeeded")
	admitted, err = runcontrol.Admit(t.Context(), w.Pool)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{run}, admitted)

	// A plain yes to a plan steers nothing. A stop ends a run that waits.
	w.asks(first, 2, artifact.Plan{Summary: "s", End: artifact.EndChange})
	refused := answer(helper, w.get(first).Version, nil, "")
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(refused))
	require.ErrorContains(t, refused, "only a person may steer a run", "the go is for a person")
	require.NoError(t, answer(w.operator, w.get(first).Version, nil, ""))
	require.Equal(t, 1, w.count("events WHERE run_id = $1 AND type = 'run.steered'", run))
	w.exec("UPDATE runs SET admitted_at = now(), deadline = now() + interval '1 hour' WHERE id = $1", run)
	w.asks(first, 3, question("Which file?"))

	// An assistant passes on the answer of its person, and the history says so.
	require.NoError(t, answer(helper, w.get(first).Version, map[int32]string{3: "The second"}, ""))
	require.Equal(t, "queued", w.run(run).Status)
	require.Equal(t, "claude, the assistant of "+w.operator.Login, w.get(first).Questions[2].AnsweredBy)
	require.Equal(t, 1, w.count("events WHERE run_id = $1 AND type = 'run.steered' AND person_id = $2 AND data->>'assistant' = 'claude'", run, w.operator.ID), "a steered run, by the person")
	w.exec("UPDATE runs SET status = 'running', admitted_at = now(), deadline = now() + interval '1 hour' WHERE id = $1", run)
	w.asks(first, 4, question("Which font?"))
	_, err = runcontrol.Stop(t.Context(), w.Pool, runcontrol.Target{Run: run}, by, "stopped")
	require.NoError(t, err)
	require.Equal(t, []any{backlog.NeedsPerson, true}, []any{w.get(first).State, !w.get(first).Released})
	toBegin, err := db.New(w.Pool).ListRunsToBegin(t.Context())
	require.NoError(t, err)
	require.Contains(t, toBegin, pg.UUID(run), "its workflow still sleeps")
	require.NoError(t, db.New(w.Pool).SetResumed(t.Context(), pg.UUID(run)))
	toBegin, err = db.New(w.Pool).ListRunsToBegin(t.Context())
	require.NoError(t, err)
	require.NotContains(t, toBegin, pg.UUID(run))
}

// TestWaitingAnswersForTheNextRun: in a run that may not wait, the question ends
// it, and the next run reads the answer. A release does not outlive an answer that
// no person has read.
func TestWaitingAnswersForTheNextRun(t *testing.T) {
	w := newReleased(t)
	id := w.item("one", backlog.Change{})
	w.release(w.operator, id)
	w.start()
	run := w.runOf(id)
	_, err := runcontrol.FinishWith(t.Context(), w.Pool, run, runcontrol.Question, func(q *db.Queries) (string, error) {
		return backlog.Settle(t.Context(), q, run, question("Which size?"))
	})
	require.NoError(t, err)
	require.False(t, w.get(id).Released)
	require.NoError(t, w.Edit(t.Context(), backlog.Person(w.operator), id, w.get(id).Version, backlog.Change{Answers: map[int32]string{1: "Ten"}}))
	w.release(w.operator, id)
	helper := w.operator
	helper.Assistant = "claude"
	require.NoError(t, w.Edit(t.Context(), backlog.Person(helper), id, w.get(id).Version, backlog.Change{Answers: map[int32]string{1: "Twelve"}}))
	require.False(t, w.get(id).Released)
	w.release(w.operator, id)
	w.start()
	require.Contains(t, w.run(w.runOf(id)).Backlog, "Question 1 was: Which size?\n\nWhat depends on it: r\n\nThe answer is: Twelve")
}
