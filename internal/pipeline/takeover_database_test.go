//go:build postgres

package pipeline

import (
	"strings"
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

// takeovers is a run of a released item, and two operators.
type takeovers struct {
	released
	api   API
	item  uuid.UUID
	run   uuid.UUID
	other auth.Caller
}

func newTakeovers(t *testing.T) takeovers {
	w := newReleased(t)
	item := w.item("first", backlog.Change{})
	w.release(w.operator, item)
	w.start()
	return takeovers{w, API{Pool: w.Pool}, item, w.runOf(item), w.person(auth.Operator)}
}

func (w takeovers) take(who auth.Caller, reason string) error {
	_, err := w.api.TakeOverRun(auth.WithCaller(w.Context(), who), connect.NewRequest(&tadav1.TakeOverRunRequest{RunId: w.run.String(), Reason: reason}))
	return err
}

func (w takeovers) fetch(who auth.Caller) (*tadav1.GetTakeoverResponse, error) {
	answer, err := w.api.GetTakeover(auth.WithCaller(w.Context(), who), connect.NewRequest(&tadav1.GetTakeoverRequest{RunId: w.run.String()}))
	if err != nil {
		return nil, err
	}
	return answer.Msg, nil
}

func (w takeovers) back(who auth.Caller, taken, tree, patch, message string) error {
	w.Helper()
	change, err := compress([]byte(patch))
	require.NoError(w, err)
	_, err = w.api.HandBackRun(auth.WithCaller(w.Context(), who), connect.NewRequest(&tadav1.HandBackRunRequest{RunId: w.run.String(), TakenTree: taken, Tree: tree, Change: change, Message: message}))
	return err
}

func (w takeovers) resume(who auth.Caller, message string) error {
	_, err := w.api.ResumeRun(auth.WithCaller(w.Context(), who), connect.NewRequest(&tadav1.ResumeRunRequest{RunId: w.run.String(), Message: message}))
	return err
}

func (w takeovers) state() *tadav1.GetRunResponse {
	w.Helper()
	answer, err := w.api.GetRun(auth.WithCaller(w.Context(), w.operator), connect.NewRequest(&tadav1.GetRunRequest{RunId: w.run.String()}))
	require.NoError(w, err)
	return answer.Msg
}

func (w takeovers) refused(code connect.Code, err error, words string) {
	w.Helper()
	require.Error(w, err)
	require.Equal(w, code, connect.CodeOf(err), err.Error())
	require.ErrorContains(w, err, words)
}

// ready stores a change for the person, as the worker does.
func (w takeovers) ready(tree string) {
	w.Helper()
	change, err := compress([]byte("the work so far"))
	require.NoError(w, err)
	require.NoError(w, db.New(w.Pool).SetTakeoverReady(w.Context(), db.SetTakeoverReadyParams{RunID: pg.UUID(w.run), BaseCommit: strings.Repeat("a", 40), Tree: tree, Change: change}))
}

// works lets an agent of the run work.
func (w takeovers) works(attempt int) uuid.UUID {
	w.Helper()
	step := uuid.New()
	w.exec("UPDATE runs SET status = 'running', base_commit = repeat('a', 40), admitted_at = coalesce(admitted_at, now()), deadline = coalesce(deadline, now() + interval '4 hours') WHERE id = $1", w.run)
	w.exec("INSERT INTO steps (id, run_id, name, attempt) VALUES ($1, $2, 'implement', $3)", step, w.run, attempt)
	w.exec("INSERT INTO agent_runs (step_id, executor) VALUES ($1, 'fake')", step)
	return step
}

func (w takeovers) holder() string {
	w.Helper()
	return w.get(w.item).TakenBy
}

// TestSteerTakeover: criteria 2 to 4 of TASK-21.18 for the rules: who can do what,
// who has the item, and what the audit log says.
func TestSteerTakeover(t *testing.T) {
	w := newTakeovers(t)
	const failed = connect.CodeFailedPrecondition
	one, two := strings.Repeat("1", 40), strings.Repeat("2", 40)
	w.refused(connect.CodeInvalidArgument, w.take(w.operator, "a\x00b"), "zero")
	w.exec("UPDATE runs SET admitted_at = NULL, deadline = NULL WHERE id = $1", w.run)
	require.False(t, w.state().CanTakeOver)
	w.refused(failed, w.take(w.operator, ""), "has not begun")

	// While an agent works, it is told to stop, also after a pause was asked for.
	agent := w.works(1)
	require.True(t, w.state().CanTakeOver)
	_, err := w.fetch(w.operator)
	w.refused(failed, err, "nobody has taken")
	require.NoError(t, runcontrol.Hold(t.Context(), w.Pool, w.run, runcontrol.By{Service: "api", Person: w.other.ID}, "wait"))
	require.NoError(t, w.take(w.operator, "I know this part"))
	require.NoError(t, w.take(w.operator, "again"), "it can be repeated")
	w.refused(failed, w.take(w.other, ""), "another person has this run: "+w.operator.Login)
	state := w.state()
	require.Equal(t, []any{true, w.operator.Login, "I know this part", false}, []any{state.Pause.Takeover, state.Pause.AskedBy, state.Pause.Reason, state.CanTakeOver})
	count, err := db.New(w.Pool).StopForHold(t.Context(), pg.UUID(agent))
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
	before, err := w.fetch(w.operator)
	require.NoError(t, err)
	require.False(t, before.Ready)
	_, err = w.fetch(w.other)
	w.refused(failed, err, "another person has this run")

	// In effect, the item is theirs and keeps its release.
	w.exec("UPDATE steps SET status = 'stopped', ended_at = now() WHERE id = $1", agent)
	for range 2 {
		held, err := runcontrol.PauseHeld(t.Context(), w.Pool, w.run)
		require.NoError(t, err)
		require.True(t, held)
	}
	require.Equal(t, w.operator.Login, w.holder())
	require.Equal(t, backlog.InProgress, w.get(w.item).State)
	require.Equal(t, 1, w.count("work_items WHERE id = $1 AND released_at IS NOT NULL", w.item))
	require.Equal(t, 1, w.count("run_waits WHERE run_id = $1", w.run))
	require.Equal(t, 1, w.count("takeovers WHERE run_id = $1", w.run))
	state = w.state()
	require.Equal(t, []any{forTakeover, w.operator.Login, true, false, false}, []any{state.Wait.Kind, state.Wait.Pause.AskedBy, state.Wait.Pause.Takeover, state.CanTakeOver, state.CanPause})
	w.refused(failed, w.take(w.other, ""), "another person has this run")
	_, err = w.api.AnswerRun(auth.WithCaller(t.Context(), w.operator), connect.NewRequest(&tadav1.AnswerRunRequest{RunId: w.run.String(), ItemVersion: w.get(w.item).Version, Comment: "x"}))
	w.refused(failed, err, "hand-back")
	err = w.Edit(t.Context(), backlog.Person(w.operator), w.item, w.get(w.item).Version, backlog.Change{State: new(backlog.Done)})
	require.ErrorContains(t, err, "waits for a person")

	// The worker is told to prepare the change, once in a minute.
	prepare, err := db.New(w.Pool).ListTakeoversToPrepare(t.Context())
	require.NoError(t, err)
	require.Contains(t, prepare, pg.UUID(w.run))
	prepare, err = db.New(w.Pool).ListTakeoversToPrepare(t.Context())
	require.NoError(t, err)
	require.Empty(t, prepare)
	w.refused(failed, w.back(w.operator, one, two, "p", ""), "still prepares")
	w.ready(one)
	w.ready(two) // the first one counts
	got, err := w.fetch(w.operator)
	require.NoError(t, err)
	patch, err := decompress(got.Change)
	require.NoError(t, err)
	require.Equal(t, []any{true, one, "the work so far", "acme/market-radar", "first"}, []any{got.Ready, got.Tree, string(patch), got.Repository, got.Title})
	_, err = w.fetch(w.other)
	w.refused(failed, err, "another person has this run")

	// Only their own change comes back, and only for what they got.
	w.refused(failed, w.back(w.other, one, two, "p", ""), "another person has this run")
	w.refused(failed, w.back(w.operator, two, one, "p", ""), "newest work")
	w.refused(connect.CodeInvalidArgument, w.back(w.operator, one, "--help", "p", ""), "hash")
	w.refused(connect.CodeInvalidArgument, w.back(w.operator, one, two, "", ""), "does not fit")
	w.refused(connect.CodeInvalidArgument, w.back(w.operator, one, one, "p", ""), "does not fit")
	require.NoError(t, w.back(w.operator, one, two, "the patch", "Rounds\u200b up now"))
	require.Equal(t, "queued", w.run_().Status)
	require.Contains(t, w.holder(), "tada")
	w.refused(failed, w.back(w.operator, one, two, "p", ""), "nobody has taken")
	w.refused(failed, w.take(w.other, ""), "just handed a change back")
	handed, stored, err := (&Activities{Pool: w.Pool}).handedPatch(t.Context(), w.run)
	require.NoError(t, err)
	require.Equal(t, []string{"the patch", two, "Rounds up now"}, []string{string(stored), handed.HandedTree, handed.Message})

	// The next agent hears about it as soon as the change is on the branch.
	require.NoError(t, db.New(w.Pool).SetLanded(t.Context(), pg.UUID(w.run)))
	said, err := (&Activities{Pool: w.Pool}).answersText(t.Context(), w.run)
	require.NoError(t, err)
	require.Contains(t, said, "changed the code themselves")
	require.Contains(t, said, "Rounds up now")

	// It comes back with a reason, to the person who had it.
	again := w.works(2)
	w.exec("UPDATE steps SET status = 'succeeded', ended_at = now() WHERE id = $1", again)
	for range 2 {
		require.NoError(t, runcontrol.GiveAgain(t.Context(), w.Pool, w.run, "a test fails"))
	}
	state = w.state()
	require.Equal(t, []string{forTakeover, w.operator.Login, "a test fails"}, []string{state.Wait.Kind, state.Wait.Pause.AskedBy, state.Wait.Pause.Reason})
	require.Equal(t, w.operator.Login, w.holder())
	require.Equal(t, 2, w.count("takeovers WHERE run_id = $1", w.run))

	// Anybody who steers runs can give it to tada, for example if the person is ill.
	require.NoError(t, w.resume(w.other, "Go on"))
	require.Contains(t, w.holder(), "tada")
	_, stored, err = (&Activities{Pool: w.Pool}).handedPatch(t.Context(), w.run)
	require.NoError(t, err)
	require.Nil(t, stored, "nothing came back this time")

	var did []string
	for _, i := range w.state().Interventions {
		require.NotNil(t, i.At)
		did = append(did, strings.TrimSpace(strings.TrimPrefix(i.Person, "operator-")[8:]+i.What+" "+i.Step))
	}
	require.Equal(t, []string{"pause implement 1", "take over implement 1", "hand back implement 1", "resume implement 2"}, did)
	require.Equal(t, 1, w.count("events WHERE run_id = $1 AND type = $2 AND person_id = $3 AND data->>'reason' = 'I know this part'", w.run, auth.RunTakenOver, w.operator.ID))
	require.Zero(t, w.count("events WHERE run_id = $1 AND data::text LIKE '%Rounds up%'", w.run))
	w.finish(w.item, "failed")
	w.refused(failed, w.take(w.operator, ""), "ended")
}

func (w takeovers) run_() db.GetRunRow { return w.released.run(w.run) } //nolint:revive // run is the field

// TestSteerTakeoverOfAPlan: a takeover instead of a yes is no yes. Without a
// change of the person, the run asks for it again.
func TestSteerTakeoverOfAPlan(t *testing.T) {
	w := newTakeovers(t)
	w.asks(w.item, 1, question("Which size?"))
	require.True(t, w.state().CanTakeOver)
	require.NoError(t, w.take(w.operator, ""))
	require.NoError(t, w.take(w.operator, ""))
	w.refused(connect.CodeFailedPrecondition, w.take(w.other, ""), "another person")
	require.Equal(t, w.operator.Login, w.holder())
	require.Equal(t, 1, w.count("run_waits WHERE run_id = $1 AND kind = 'takeover' AND questions = '{}'", w.run))
	require.NoError(t, w.resume(w.operator, ""))
	require.Zero(t, w.count("run_waits WHERE run_id = $1 AND kind IN ('plan', 'question')", w.run))
	said, err := (&Activities{Pool: w.Pool}).answersText(t.Context(), w.run)
	require.NoError(t, err)
	require.Empty(t, said, "nobody said anything")

	// Before it has a place again, its workflow still sleeps.
	require.True(t, w.state().CanTakeOver)
	require.NoError(t, w.take(w.other, ""))
	require.Equal(t, w.other.Login, w.holder())
	require.Equal(t, 2, w.count("run_waits WHERE run_id = $1", w.run))
	require.Equal(t, 1, w.count("runs WHERE id = $1 AND status = 'waiting'", w.run))
}

// TestSteerTakeoverRaces: the run begins to wait for a plan just after a person
// asked for it. They have it all the same.
func TestSteerTakeoverRaces(t *testing.T) {
	w := newTakeovers(t)
	step := w.works(5)
	require.NoError(t, w.take(w.operator, "mine"))
	w.exec("UPDATE steps SET status = 'succeeded', ended_at = now() WHERE id = $1", step)
	require.NoError(t, runcontrol.TakeOverHeld(t.Context(), w.Pool))
	require.Equal(t, "running", w.run_().Status, "it stops by itself")
	w.asks(w.item, 6, question("Which size?"))
	require.NoError(t, runcontrol.TakeOverHeld(t.Context(), w.Pool))
	state := w.state()
	require.Nil(t, state.Pause)
	require.Equal(t, []string{forTakeover, "mine"}, []string{state.Wait.Kind, state.Wait.Pause.Reason})
	require.Equal(t, w.operator.Login, w.holder())

	// A stop ends it like every other run, and the item waits for a person.
	_, err := runcontrol.Stop(t.Context(), w.Pool, runcontrol.Target{Run: w.run}, runcontrol.By{Service: "api", Person: w.other.ID}, "not needed")
	require.NoError(t, err)
	require.Equal(t, backlog.NeedsPerson, w.get(w.item).State)
	require.Empty(t, w.holder())
}
