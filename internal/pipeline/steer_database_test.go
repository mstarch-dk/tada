//go:build postgres

package pipeline

import (
	"context"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// TestSteer: a message and an interrupt reach only an agent that works, and the
// audit log says who did it, without the text.
func TestSteer(t *testing.T) {
	w := newReleased(t)
	item := w.item("first", backlog.Change{})
	w.release(w.operator, item)
	w.start()
	run, step := w.runOf(item), uuid.New()
	ctx, a := auth.WithCaller(t.Context(), w.operator), API{Pool: w.Pool}
	say := func(ctx context.Context, run, text string) error {
		_, err := a.SendMessage(ctx, connect.NewRequest(&tadav1.SendMessageRequest{RunId: run, Text: text}))
		return err
	}
	stop := func(ctx context.Context, run, reason string) error {
		_, err := a.InterruptRun(ctx, connect.NewRequest(&tadav1.InterruptRunRequest{RunId: run, Reason: reason}))
		return err
	}
	refused := func(code connect.Code, err error) {
		t.Helper()
		require.Error(t, err)
		require.Equal(t, code, connect.CodeOf(err), err.Error())
	}
	for _, do := range []func(context.Context, string, string) error{say, stop} {
		refused(connect.CodeUnauthenticated, do(t.Context(), run.String(), "x"))
		refused(connect.CodeInvalidArgument, do(ctx, "run-1", "x"))
		refused(connect.CodeInvalidArgument, do(ctx, run.String(), "a\x00b"))
		refused(connect.CodeInvalidArgument, do(ctx, run.String(), strings.Repeat("x", messageBytes+1)))
		refused(connect.CodeNotFound, do(ctx, uuid.NewString(), "x"))
		refused(connect.CodeFailedPrecondition, do(ctx, run.String(), "x")) // no agent works yet
	}
	refused(connect.CodeInvalidArgument, say(ctx, run.String(), " \n"))
	refused(connect.CodeInvalidArgument, say(ctx, run.String(), "\u200b\u200b")) // nobody sees it

	w.exec("UPDATE runs SET status = 'running', base_commit = repeat('a', 40) WHERE id = $1", run)
	w.exec("INSERT INTO steps (id, run_id, name, attempt) VALUES ($1, $2, 'implement', 1)", step, run)
	w.exec("INSERT INTO agent_runs (step_id, executor) VALUES ($1, 'fake')", step)
	require.NoError(t, say(ctx, run.String(), "Look at\u200b the totals"))
	require.Equal(t, 1, w.count("run_messages WHERE step_id = $1 AND person_id = $2 AND text = 'Look at the totals'", step, w.operator.ID))
	require.Equal(t, 1, w.count("events WHERE run_id = $1 AND type = $2 AND person_id = $3 AND data->>'hidden_characters' = '1'", run, auth.RunSteered, w.operator.ID))
	require.Zero(t, w.count("events WHERE data::text LIKE '%totals%' AND run_id = $1", run))

	// The agent ends while a person interrupts it: nothing was interrupted.
	tx, err := w.Pool.Begin(t.Context())
	require.NoError(t, err)
	_, err = tx.Exec(t.Context(), "UPDATE agent_runs SET reason = 'failed', ended_at = now() WHERE step_id = $1", step)
	require.NoError(t, err)
	late := make(chan error, 1)
	go func() { late <- stop(ctx, run.String(), "x") }()
	require.Eventually(t, func() bool { return w.count("pg_locks WHERE NOT granted") > 0 }, 10*time.Second, 20*time.Millisecond)
	require.NoError(t, tx.Commit(t.Context()))
	refused(connect.CodeFailedPrecondition, <-late)
	require.Zero(t, w.count("events WHERE run_id = $1 AND type = 'run.interrupted'", run))

	w.exec("UPDATE agent_runs SET reason = NULL, ended_at = NULL WHERE step_id = $1", step)
	require.NoError(t, stop(ctx, run.String(), "wrong way"))
	require.NoError(t, stop(ctx, run.String(), "again"), "asked already")
	require.Equal(t, 1, w.count("events WHERE run_id = $1 AND type = 'run.interrupted' AND data->>'reason' = 'wrong way'", run))
	refused(connect.CodeFailedPrecondition, say(ctx, run.String(), "one more"))
}
