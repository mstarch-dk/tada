//go:build postgres

package pipeline

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// TestSteerPause: the rules for a pause of one run, and what the audit log says.
func TestSteerPause(t *testing.T) {
	w := newReleased(t)
	item := w.item("first", backlog.Change{})
	w.release(w.operator, item)
	w.start()
	run := w.runOf(item)
	ctx, a, q := auth.WithCaller(t.Context(), w.operator), API{Pool: w.Pool}, db.New(w.Pool)
	pause := func(id, reason string) error {
		_, err := a.PauseRun(ctx, connect.NewRequest(&tadav1.PauseRunRequest{RunId: id, Reason: reason}))
		return err
	}
	resume := func(message string) (*tadav1.ResumeRunResponse, error) {
		answer, err := a.ResumeRun(ctx, connect.NewRequest(&tadav1.ResumeRunRequest{RunId: run.String(), Message: message}))
		if err != nil {
			return nil, err
		}
		return answer.Msg, nil
	}
	get := func() *tadav1.GetRunResponse {
		t.Helper()
		answer, err := a.GetRun(ctx, connect.NewRequest(&tadav1.GetRunRequest{RunId: run.String()}))
		require.NoError(t, err)
		return answer.Msg
	}
	refused := func(code connect.Code, err error) {
		t.Helper()
		require.Error(t, err)
		require.Equal(t, code, connect.CodeOf(err), err.Error())
	}
	refused(connect.CodeUnauthenticated, func() error {
		_, err := a.PauseRun(t.Context(), connect.NewRequest(&tadav1.PauseRunRequest{RunId: run.String()}))
		return err
	}())
	refused(connect.CodeNotFound, pause(uuid.NewString(), ""))
	refused(connect.CodeInvalidArgument, pause(run.String(), "a\x00b"))
	_, err := resume("")
	refused(connect.CodeFailedPrecondition, err)

	// Before it has a place, it gets none, and nobody has to be told.
	w.exec("UPDATE runs SET admitted_at = NULL, deadline = NULL WHERE id = $1", run)
	require.True(t, get().CanPause)
	require.NoError(t, pause(run.String(), "wait for the design"))
	require.NoError(t, pause(run.String(), "again"), "asked already")
	admitted, err := runcontrol.Admit(t.Context(), w.Pool)
	require.NoError(t, err)
	require.Empty(t, admitted)
	state := get()
	require.False(t, state.CanPause)
	require.Equal(t, []string{w.operator.Login, "wait for the design"}, []string{state.Pause.AskedBy, state.Pause.Reason})
	_, err = resume("Hello")
	refused(connect.CodeFailedPrecondition, err)
	require.NotNil(t, get().Pause, "a refusal changes nothing")
	back, err := resume("")
	require.NoError(t, err)
	require.True(t, back.TakenBack)
	admitted, err = runcontrol.Admit(t.Context(), w.Pool)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{run}, admitted)

	// While an agent works, only its agent is told to stop, and only for a pause.
	agent := uuid.New()
	w.exec("UPDATE runs SET status = 'running', base_commit = repeat('a', 40) WHERE id = $1", run)
	w.exec("INSERT INTO steps (id, run_id, name, attempt) VALUES ($1, $2, 'implement', 1)", agent, run)
	w.exec("INSERT INTO agent_runs (step_id, executor) VALUES ($1, 'fake')", agent)
	count, err := q.StopForHold(t.Context(), pg.UUID(agent))
	require.NoError(t, err)
	require.Zero(t, count, "nobody wants a pause")
	held, err := runcontrol.PauseHeld(t.Context(), w.Pool, run)
	require.NoError(t, err)
	require.False(t, held)
	require.NoError(t, pause(run.String(), "wrong way"))
	signal, err := q.ListHoldsToSignal(t.Context())
	require.NoError(t, err)
	require.Contains(t, signal, pg.UUID(run))
	signal, err = q.ListHoldsToSignal(t.Context())
	require.NoError(t, err)
	require.NotContains(t, signal, pg.UUID(run), "once in a minute")
	count, err = q.StopForHold(t.Context(), pg.UUID(agent))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	require.Equal(t, 1, w.count("agent_runs WHERE step_id = $1 AND for_pause AND interrupt_requested_at IS NOT NULL", agent))

	// An interrupt of a person still ends the run, whoever was first.
	_, err = a.InterruptRun(ctx, connect.NewRequest(&tadav1.InterruptRunRequest{RunId: run.String(), Reason: "no"}))
	require.NoError(t, err)
	require.Equal(t, 1, w.count("agent_runs WHERE step_id = $1 AND NOT for_pause AND interrupt_requested_at IS NOT NULL", agent))
	count, err = q.StopForHold(t.Context(), pg.UUID(agent))
	require.NoError(t, err)
	require.Zero(t, count)

	// In effect, it takes no place, and its item stays with tada.
	w.exec("UPDATE steps SET status = 'stopped', ended_at = now() WHERE id = $1", agent)
	for range 2 {
		held, err = runcontrol.PauseHeld(t.Context(), w.Pool, run)
		require.NoError(t, err)
		require.True(t, held)
	}
	require.Equal(t, 1, w.count("run_waits WHERE run_id = $1", run))
	require.Equal(t, 1, w.count("runs WHERE id = $1 AND status = 'waiting' AND admitted_at IS NULL AND deadline IS NULL", run))
	require.Equal(t, backlog.InProgress, w.get(item).State)
	state = get()
	require.Nil(t, state.Pause)
	require.False(t, state.CanPause)
	require.Equal(t, []string{forPause, w.operator.Login, "wrong way"}, []string{state.Wait.Kind, state.Wait.Pause.AskedBy, state.Wait.Pause.Reason})
	refused(connect.CodeFailedPrecondition, pause(run.String(), ""))
	_, err = a.AnswerRun(ctx, connect.NewRequest(&tadav1.AnswerRunRequest{RunId: run.String(), ItemVersion: w.get(item).Version, Comment: "x"}))
	refused(connect.CodeFailedPrecondition, err)
	require.Equal(t, "waiting", w.run(run).Status, "an assistant may answer, and must not end a pause")

	_, err = resume("Use\u200b the second way")
	require.NoError(t, err)
	require.Equal(t, "queued", w.run(run).Status)
	said, err := (&Activities{Pool: w.Pool}).answersText(t.Context(), run)
	require.NoError(t, err)
	require.Contains(t, said, "Use the second way")
	require.Zero(t, w.count("events WHERE run_id = $1 AND data::text LIKE '%second way%'", run))

	var did []string
	for _, i := range get().Interventions {
		require.Equal(t, w.operator.Login, i.Person)
		require.NotNil(t, i.At)
		did = append(did, i.What+" "+i.Step)
	}
	require.Equal(t, []string{"pause ", "resume ", "pause implement 1", "interrupt implement 1", "resume implement 1"}, did)
	require.Equal(t, 1, w.count("events WHERE run_id = $1 AND type = $2", run, auth.RunSteered), "only the message steers the run")

	// A run that waits for an answer holds nothing already, and one that ended is over.
	w.asks(item, 2, question("Which size?"))
	refused(connect.CodeFailedPrecondition, pause(run.String(), ""))
	_, err = resume("")
	refused(connect.CodeFailedPrecondition, err)
	w.finish(item, "failed")
	refused(connect.CodeFailedPrecondition, pause(run.String(), ""))
}
