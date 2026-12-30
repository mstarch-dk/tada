package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/workflow"

	"tada/internal/agentrun"
	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// A run that a person pauses (TASK-21.18 [Live steering]). README.md has the
// whole way. Once it is paused, it is a run that waits, as in wait.go.

// holdSignal tells a workflow to look whether a person wants a pause. It has no
// content: the database decides.
const holdSignal = "pause"

// unfinishedText is for the agent that goes on after a pause.
const unfinishedText = `
Another agent began this work and was stopped before it had finished. What it had changed is in the repository already, as its last commit; "git show" shows it. That agent left no word about how far it was, and nothing has checked its work. Read it first, then go on with it, correct it or take it back. Your plan must be about all of the work, also the part that was there. If nothing is missing, run the tests, leave the repository as it is, and write the plan.
`

// keepPaused remembers what an agent left that a pause stopped.
func (r *pipelineRun) keepPaused(in AgentInput, step string, done AgentResult) {
	r.Count[step], r.Lost = done.Attempt, done.Lost
	switch {
	case done.Committed.Refused != "":
		r.Count[stepCommit] = in.Commit
		r.Next.From, r.Next.Source = stepCommit, in.Commit
	case done.Committed.Head.Commit != "":
		r.Count[stepCommit] = in.Commit
		// What sent the last agent back still counts, so From stays.
		r.Next.Head, r.Next.Unfinished = done.Committed.Head, true
	}
}

// hold pauses the run before its next step if a person wants that. Without the
// signal it does nothing, so older histories still replay.
// It says whether a person took the run over and has handed it back.
func (r *pipelineRun) hold(ctx workflow.Context) (handed bool, err error) {
	signals := workflow.GetSignalChannel(ctx, holdSignal)
	asked := false
	for signals.ReceiveAsync(nil) {
		asked = true
	}
	if !asked {
		return false, nil
	}
	return r.pause(ctx)
}

// pause lets the workflow sleep until a person lets the run go on. It returns at
// once if nobody wants a pause any more.
func (r *pipelineRun) pause(ctx workflow.Context) (handed bool, err error) {
	var a *Activities
	paused := false
	if err := workflow.ExecuteActivity(r.short, a.Pause, r.Next.Run).Get(ctx, &paused); err != nil || !paused {
		return false, err
	}
	return r.sleep(ctx)
}

// Pause lets the run wait if a person asked for a pause, and says whether it
// does. Then nothing of it stays but its rows and its branch. It can be repeated.
func (a *Activities) Pause(ctx context.Context, run uuid.UUID) (paused bool, err error) {
	err = a.guard(ctx, run, func(ctx context.Context) error {
		if paused, err = runcontrol.PauseHeld(ctx, a.Pool, run); err != nil || !paused {
			return err
		}
		a.sweep(ctx)
		return a.Keeper.End(ctx, run)
	})
	return paused, err
}

// stopForHold tells the agent of a step to stop as soon as a person wants a pause
// of its run, until the caller calls stop.
func (a *Activities) stopForHold(ctx context.Context, step uuid.UUID) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			// A problem with the database shows itself in the work.
			_, _ = db.New(a.Pool).StopForHold(ctx, pg.UUID(step))
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
	return func() { cancel(); <-done }
}

// markPaused says in the outcome of an agent that was interrupted whether a pause
// did it.
func (a *Activities) markPaused(ctx context.Context, step uuid.UUID, outcome *agentrun.Outcome) error {
	if outcome.Reason != agentrun.Interrupted {
		return nil
	}
	row, err := db.New(a.Pool).GetPausedStep(ctx, pg.UUID(step))
	if outcome.Paused = row.ForPause; outcome.Paused && row.OnlyPlan {
		outcome.Patch = "" // it was told to change nothing yet
	}
	return err
}

// signalHolds tells the workflows of runs that a person wants to pause or to take
// over, and those that have to prepare the change for the person.
func signalHolds(ctx context.Context, pool *pgxpool.Pool, temporal client.Client) error {
	q := db.New(pool)
	err := runcontrol.TakeOverHeld(ctx, pool)
	hold, failed := q.ListHoldsToSignal(ctx)
	prepare, missed := q.ListTakeoversToPrepare(ctx)
	for name, runs := range map[string][]pgtype.UUID{holdSignal: hold, wake: prepare} {
		for _, run := range runs {
			limited, cancel := context.WithTimeout(ctx, 10*time.Second)
			failed := temporal.SignalWorkflow(limited, WorkflowID(run.Bytes), "", name, nil)
			cancel()
			if failed != nil && !errors.As(failed, new(*serviceerror.NotFound)) { // it has just ended
				log.Printf("tell the run %s about its pause: %v", uuid.UUID(run.Bytes), failed)
			}
		}
	}
	return errors.Join(err, failed, missed)
}

// PauseRun implements tadav1connect.RunServiceHandler. The worker does the rest.
func (a API) PauseRun(ctx context.Context, req *connect.Request[tadav1.PauseRunRequest]) (*connect.Response[tadav1.PauseRunResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := parseID(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	reason, err := reasonOf(req.Msg.Reason)
	if err != nil {
		return nil, err
	}
	if err := runcontrol.Hold(ctx, a.Pool, run, runcontrol.By{Service: "api", Person: caller.ID}, reason); err != nil {
		return nil, aboutPause(err)
	}
	return connect.NewResponse(&tadav1.PauseRunResponse{}), nil
}

// ResumeRun implements tadav1connect.RunServiceHandler. The message gets to the
// next agent, as untrusted as the item. StartQueued lets the run go on.
func (a API) ResumeRun(ctx context.Context, req *connect.Request[tadav1.ResumeRunRequest]) (*connect.Response[tadav1.ResumeRunResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := parseID(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	message := req.Msg.Message
	if len(message) > messageBytes || strings.ContainsRune(message, 0) {
		return nil, invalid("the message can have at most 64 KB and no zero byte")
	}
	cleaned, _ := clean(message)
	if cleaned = strings.TrimSpace(cleaned); cleaned == "" && strings.TrimSpace(message) != "" {
		return nil, invalid("the message has nothing that a person can see")
	}
	back, err := runcontrol.GoOnHeld(ctx, a.Pool, run, runcontrol.By{Service: "api", Person: caller.ID, Command: "resume"}, cleaned)
	if err != nil {
		return nil, aboutPause(err)
	}
	return connect.NewResponse(&tadav1.ResumeRunResponse{HiddenText: hiddenIn("", message), TakenBack: back}), nil
}

func aboutPause(err error) error {
	if errors.Is(err, runcontrol.ErrNoRun) {
		return connect.NewError(connect.CodeNotFound, err)
	}
	for _, known := range []error{runcontrol.ErrEnded, runcontrol.ErrWaits, runcontrol.ErrOnlyPlans, runcontrol.ErrNotHeld, runcontrol.ErrNoWaitYet,
		runcontrol.ErrNotBegun, runcontrol.ErrJustBegan, runcontrol.ErrJustHanded, runcontrol.ErrNotTakenOver, runcontrol.ErrOtherHolder, runcontrol.ErrNotReady, runcontrol.ErrOtherTree} {
		if errors.Is(err, known) {
			return connect.NewError(connect.CodeFailedPrecondition, err)
		}
	}
	return internal(err)
}

// steered adds to a run its pause or takeover and what people did to it.
func steered(ctx context.Context, q *db.Queries, run uuid.UUID, answer *tadav1.GetRunResponse) error {
	about, err := q.GetRunToHold(ctx, pg.UUID(run))
	if err != nil {
		return err
	}
	hold, err := q.GetHold(ctx, pg.UUID(run))
	switch {
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return err
	case about.Status != "queued" && about.Status != "running" && about.Status != "waiting": // it ended before the pause
	case err == nil:
		answer.Pause = &tadav1.RunPause{AskedBy: hold.Login, Reason: hold.Reason, Since: at(hold.AskedAt), Takeover: hold.Takeover}
		answer.CanTakeOver = !about.Plans && !hold.Takeover
	default:
		answer.CanPause = about.Status != "waiting" && !about.Plans
		answer.CanTakeOver = !about.Plans && (about.Status != "queued" || about.StepID.Valid) && (answer.Wait == nil || answer.Wait.Kind != forTakeover)
	}
	rows, err := q.ListInterventions(ctx, pg.UUID(run))
	if err != nil {
		return err
	}
	for _, row := range rows {
		one, err := intervention(row)
		if err != nil {
			return err
		}
		answer.Interventions = append(answer.Interventions, one)
	}
	return nil
}

func intervention(row db.ListInterventionsRow) (*tadav1.Intervention, error) {
	var data struct{ How, To, Reason, Assistant string }
	if err := json.Unmarshal(row.Data, &data); err != nil {
		return nil, fmt.Errorf("an entry of the audit log: %w", err)
	}
	what := map[string]string{
		"run.interrupted": "interrupt", "run.paused": "pause", "run.resumed": "resume", "run.stopped": "stop",
		auth.RunTakenOver: "take over", "run.handed_back": "hand back",
		// A yes to a plan. Without a text, it has steered nothing.
		"run.answered":  "yes",
		auth.RunSteered: cmp.Or(data.How, "message"),
	}[row.Type]
	if row.Type == "run.answered" && data.To == forQuestion {
		what = "answer"
	}
	one := &tadav1.Intervention{At: at(row.OccurredAt), Person: row.Login, Assistant: data.Assistant, What: what, Reason: data.Reason}
	if row.Step != "" {
		one.Step = fmt.Sprintf("%s %d", row.Step, row.Attempt)
	}
	return one, nil
}

func reasonOf(text string) (string, error) {
	text = strings.TrimSpace(text)
	if len(text) > reasonBytes || strings.ContainsRune(text, 0) {
		return "", invalid("the reason can have at most 2000 bytes and no zero byte")
	}
	return text, nil
}
