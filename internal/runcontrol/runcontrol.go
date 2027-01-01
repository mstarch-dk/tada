// Package runcontrol decides from outside about runs: when one may begin, when
// one is stopped or found dead, and when a repository or everything pauses
// (TASK-12.14, ADR-0026). What a run does itself is in internal/pipeline.
//
// Each change here holds the only row of run_controls until it is stored. So of
// two runs that want the last free place, one gets it, and no run begins after a
// stop of everything has answered.
package runcontrol

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/untrusted"
)

// Problems with what somebody asked for.
var (
	ErrNoRepository = errors.New("tada does not know this repository")
	ErrNoRun        = errors.New("there is no such run")
	ErrEnded        = errors.New("the run has ended already")
	ErrNotPaused    = errors.New("it is not paused")
	ErrNotWaiting   = errors.New("the run does not wait for an answer")
)

// Target is a run, a repository by its name in staging, or everything if both
// are empty.
type Target struct {
	Run        uuid.UUID
	Repository string
}

func (t Target) String() string {
	switch {
	case t.Run != uuid.Nil:
		return "the run " + t.Run.String()
	case t.Repository != "":
		return "the repository " + t.Repository
	}
	return "everything"
}

// By is who gave a command, for the audit log.
type By struct {
	Service string
	Person  uuid.UUID // zero if tada does not know it, as on the server
	Command string
	// Assistant is the name of the one that acts for the person, if one does.
	Assistant string
}

// locked does work while no other change of this package can happen.
func locked(ctx context.Context, pool *pgxpool.Pool, work func(q *db.Queries, c db.RunControl) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		c, err := q.LockControls(ctx)
		if err != nil {
			return err
		}
		return work(q, c)
	})
}

// Alone does work while no other change of this package can happen, for a change
// that is about items and their runs together.
func Alone(ctx context.Context, pool *pgxpool.Pool, work func(q *db.Queries) error) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error { return work(q) })
}

// Admit lets the runs begin that may, the oldest first, and returns them.
// Everybody else waits: Status says why.
func Admit(ctx context.Context, pool *pgxpool.Pool) (admitted []uuid.UUID, err error) {
	err = locked(ctx, pool, func(q *db.Queries, c db.RunControl) error {
		use, err := q.GetUse(ctx)
		if err != nil {
			return err
		}
		waiting, err := q.ListWaitingRuns(ctx)
		if err != nil {
			return err
		}
		begun := map[pgtype.UUID]int64{} // since the list was read
		for _, run := range waiting {
			if why(c, use, run) != "" || holds(c, run.SideBySide, run.CanBecomePull, run.OpenChanges+begun[run.RepositoryID], nil) != "" {
				continue
			}
			count, err := admit(ctx, q, c, run.ID)
			if err != nil {
				return err
			}
			if count == 0 {
				continue
			}
			admitted = append(admitted, run.ID.Bytes)
			if run.CanBecomePull {
				begun[run.RepositoryID]++
			}
			if use.Active++; run.Paid {
				use.ReservedMicroeuro += run.CostLimitMicroeuro
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return admitted, nil
}

func admit(ctx context.Context, q *db.Queries, c db.RunControl, run pgtype.UUID) (int64, error) {
	return q.AdmitRun(ctx, db.AdmitRunParams{ID: run, RunSeconds: c.RunSeconds, Pullers: auth.RolesFor(auth.PullPackages)})
}

// Next lets the most important released item begin, if the limits and the pauses
// allow it. begin makes its run, or returns none if the item cannot start any
// more. That run is admitted in the same transaction, so it never waits: until
// there is a free place, the items are the queue, and the one that is most
// important then goes first. Next returns no item if there is none to look at.
// Those in skip are left out.
func Next(ctx context.Context, pool *pgxpool.Pool, skip []uuid.UUID, begin func(ctx context.Context, q *db.Queries, item db.ListStartableItemsRow) (run uuid.UUID, err error)) (item, run uuid.UUID, err error) {
	left := make([]pgtype.UUID, len(skip))
	for i, id := range skip {
		left[i] = pg.UUID(id)
	}
	err = locked(ctx, pool, func(q *db.Queries, c db.RunControl) error {
		rows, err := q.ListStartableItems(ctx, left)
		if err != nil || len(rows) == 0 {
			return err
		}
		use, err := q.GetUse(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if why(c, use, db.ListWaitingRunsRow{Paid: row.Paid, CostLimitMicroeuro: c.RunCostMicroeuro}) != "" || holds(c, row.SideBySide, row.CanBecomePull, row.OpenChanges, nil) != "" {
				continue
			}
			item = row.ID.Bytes
			if run, err = begin(ctx, q, row); err != nil || run == uuid.Nil {
				return err
			}
			count, err := admit(ctx, q, c, pg.UUID(run))
			if err == nil && count != 1 {
				err = errors.New("the new run cannot begin")
			}
			return err
		}
		return nil
	})
	if err != nil {
		return item, uuid.Nil, err
	}
	return item, run, nil
}

// GiveBack ends an active run that needs an answer of a person, and makes its
// item ready again. ask stores the question, and returns why the run ends, or
// nothing if it can go on. The run counts as stopped, so it is no failure of the
// repository, and a release of the item stays.
func GiveBack(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, by By, ask func(q *db.Queries) (reason string, err error)) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		active, err := q.IsRunActive(ctx, pg.UUID(run))
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoRun
		}
		if err != nil {
			return err
		}
		if !active {
			return ErrEnded
		}
		reason, err := ask(q)
		if err != nil || reason == "" {
			return err
		}
		if _, err := q.EndRun(ctx, db.EndRunParams{ID: pg.UUID(run), Status: "stopped", EndReason: pgtype.Text{String: reason, Valid: true}, EndKind: pgtype.Text{String: string(Question), Valid: true}}); err != nil {
			return err
		}
		if err := q.EndStepsOfRun(ctx, pg.UUID(run)); err != nil {
			return err
		}
		if _, err := q.GiveItemBack(ctx, pg.UUID(run)); err != nil {
			return err
		}
		return write(ctx, q, "run.stopped", by, pgtype.UUID{}, pg.UUID(run), map[string]string{"reason": reason, "command": by.Command})
	})
}

// Wait lets a run wait for a person after a step of its agent. It gives its place
// among the runs back, and no limit on time counts. move changes its work item,
// and returns the numbers of the questions on it. A second call for the same step
// is an error of the caller. End the credentials of the run afterwards.
func Wait(ctx context.Context, pool *pgxpool.Pool, run, step uuid.UUID, kind string, move func(q *db.Queries) (questions []int32, err error)) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		return wait(ctx, q, run, db.CreateWaitParams{StepID: pg.UUID(step), Kind: kind}, move)
	})
}

func wait(ctx context.Context, q *db.Queries, run uuid.UUID, about db.CreateWaitParams, move func(q *db.Queries) (questions []int32, err error)) error {
	count, err := q.LetRunWait(ctx, pg.UUID(run))
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrEnded
	}
	if about.Questions, err = move(q); err != nil {
		return err
	}
	return record(ctx, q, run, about)
}

// record stores a wait that begins.
func record(ctx context.Context, q *db.Queries, run uuid.UUID, about db.CreateWaitParams) error {
	if about.RunID = pg.UUID(run); about.Questions == nil {
		about.Questions = []int32{} // NULL is not an empty list
	}
	if err := q.CreateWait(ctx, about); err != nil {
		return err
	}
	return write(ctx, q, "run.waits", By{Service: "orchestrator-worker"}, pgtype.UUID{}, about.RunID, map[string]any{"for": about.Kind, "questions": about.Questions})
}

// GoOn lets a run that waits for a person join those that wait for a place.
// Admit then decides like for a new run, with the pauses, limits and rights of
// that moment. answer checks what the person said, changes the work item, and
// returns the text for the agent.
func GoOn(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, by By, answer func(q *db.Queries, wait db.GetOpenWaitRow) (text string, err error)) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error { return GoOnIn(ctx, q, run, by, answer) })
}

// GoOnIn is GoOn in a transaction that holds run_controls already, such as that of
// ChangeRepository.
func GoOnIn(ctx context.Context, q *db.Queries, run uuid.UUID, by By, answer func(q *db.Queries, wait db.GetOpenWaitRow) (text string, err error)) error {
	wait, err := q.GetOpenWait(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := q.IsRunActive(ctx, pg.UUID(run)); errors.Is(err, pgx.ErrNoRows) {
			return ErrNoRun
		}
		return ErrNotWaiting
	}
	if err != nil {
		return err
	}
	text, err := answer(q, wait)
	if err != nil {
		return err
	}
	if _, err := q.AnswerWait(ctx, db.AnswerWaitParams{RunID: pg.UUID(run), Number: wait.Number, Answer: text, PersonID: pg.UUID(by.Person)}); err != nil {
		return err
	}
	if _, err := q.QueueRunAgain(ctx, pg.UUID(run)); err != nil {
		return err
	}
	// Without the text: the audit log outlives transcripts (ADR-0027).
	kind := "run.answered"
	switch {
	case by.Command == HandBackCommand:
		kind = "run.handed_back" // whoever took it over has steered it already
	case text != "":
		kind = auth.RunSteered
	case wait.Kind == ForPause || wait.Kind == ForTakeover:
		kind = "run.resumed"
	}
	about := aboutStep(wait.StepID, map[string]any{"how": cmp.Or(by.Command, "answer"), "to": wait.Kind, "number": wait.Number, "characters": len([]rune(text))})
	if by.Assistant != "" {
		about["assistant"] = by.Assistant
	}
	return write(ctx, q, kind, by, wait.RepositoryID, pg.UUID(run), about)
}

// why a run has to wait, or nothing if it may begin.
func why(c db.RunControl, use db.GetUseRow, run db.ListWaitingRunsRow) string {
	switch {
	case run.Held:
		return "a person has paused it: tada resume run lets it go on"
	case c.PausedAt.Valid:
		return "everything is paused: " + c.PausedReason.String
	case run.PausedAt.Valid:
		return "the repository is paused: " + run.PausedReason.String
	case use.Active >= int64(c.RunsAtOnce):
		return fmt.Sprintf("%d runs work already, and the limit is %d", use.Active, c.RunsAtOnce)
	case run.Paid && use.SpentMicroeuro+use.ReservedMicroeuro+run.CostLimitMicroeuro > c.DayCostMicroeuro:
		return fmt.Sprintf("the limit of %s for 24 hours: %s are spent, active runs may still spend %s, and this one %s",
			Euro(c.DayCostMicroeuro), Euro(use.SpentMicroeuro), Euro(use.ReservedMicroeuro), Euro(run.CostLimitMicroeuro))
	}
	return ""
}

// holds says why no run begins in a repository although nothing is paused, or
// nothing if one may. Runs that work and changes that wait for a decision count as
// open too, so that an approval never has to wait for a place. waiting are the items whose changes are in staging/main.
func holds(c db.RunControl, sideBySide, canBecomePull bool, open int64, waiting []string) string {
	switch {
	case !sideBySide && len(waiting) > 0:
		return fmt.Sprintf("changes of %s still wait in staging/main: merge or reject them first (docs/runbooks/changes-side-by-side.md)", strings.Join(waiting, ", "))
	case !sideBySide:
		return "integrations has not looked yet whether changes still wait in staging/main (docs/runbooks/changes-side-by-side.md)"
	case canBecomePull && open >= int64(c.OpenChanges):
		return fmt.Sprintf("%d changes are open: runs that work, changes that wait for a decision, and pull requests. The limit is %d, so merge, close or reject some", open, c.OpenChanges)
	}
	return ""
}

// Room says why a small paid question that is no run of a repository has to wait,
// or nothing. It takes no place from the runs, but the pause of everything and
// the limit for 24 hours hold for it too.
func Room(ctx context.Context, q *db.Queries, costMicroeuro int64) (string, error) {
	c, err := q.GetControls(ctx)
	if err != nil {
		return "", err
	}
	use, err := q.GetUse(ctx)
	if err != nil {
		return "", err
	}
	use.Active = 0
	return why(c, use, db.ListWaitingRunsRow{Paid: costMicroeuro > 0, CostLimitMicroeuro: costMicroeuro}), nil
}

// Euro shows an amount in millionths of a euro.
func Euro(micro int64) string { return fmt.Sprintf("€%.2f", float64(micro)/1e6) }

// Stop ends the active runs of the target in the database. From then on
// model-gateway refuses their tokens. The worker removes the sandboxes and the
// Forgejo users; whoever cannot rely on it does that too. A repository, or
// everything, is paused as well, so that no other run takes the place.
func Stop(ctx context.Context, pool *pgxpool.Pool, target Target, by By, reason string) (stopped []uuid.UUID, err error) {
	err = locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		params := db.StopRunsParams{Reason: reason, Service: by.Service, PersonID: pg.MaybeUUID(by.Person), Command: by.Command}
		switch {
		case target.Run != uuid.Nil:
			params.RunID = pg.UUID(target.Run)
		default:
			repository, err := pause(ctx, q, target, by, reason)
			if err != nil {
				return err
			}
			params.RepositoryID = repository
		}
		if by.Person != uuid.Nil { // for the history of the work items
			if err := q.ActAs(ctx, db.ActAsParams{Kind: "person", PersonID: pg.UUID(by.Person)}); err != nil {
				return err
			}
		}
		ids, err := q.StopRuns(ctx, params)
		if err != nil {
			return err
		}
		for _, id := range ids {
			stopped = append(stopped, id.Bytes)
		}
		if target.Run != uuid.Nil && len(ids) == 0 {
			if _, err := q.GetRun(ctx, pg.UUID(target.Run)); errors.Is(err, pgx.ErrNoRows) {
				return ErrNoRun
			} else if err != nil {
				return err
			}
			return ErrEnded
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return stopped, nil
}

// StopRound ends the round of a review that works on the change of a run, because a
// person decides about that change. It belongs to the transaction of the decision,
// which has to hold the controls (LockControls) before it locks the change.
func StopRound(ctx context.Context, q *db.Queries, of uuid.UUID, by By, reason string) error {
	round, err := q.GetWorkingRound(ctx, pg.UUID(of))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = q.StopRuns(ctx, db.StopRunsParams{Reason: reason, Service: by.Service, PersonID: pg.MaybeUUID(by.Person), Command: by.Command, RunID: round})
	return err
}

// pause returns the id of the repository, or none for everything. What is paused
// already keeps its first reason.
func pause(ctx context.Context, q *db.Queries, target Target, by By, reason string) (id pgtype.UUID, err error) {
	var changed int64
	event := "everything.paused"
	if target.Repository == "" {
		changed, err = q.PauseEverything(ctx, reason)
	} else {
		event = "repository.paused"
		if id, err = repositoryID(ctx, q, target.Repository); err == nil {
			changed, err = q.PauseRepository(ctx, db.PauseRepositoryParams{ID: id, Reason: reason})
		}
	}
	if err != nil || changed == 0 {
		return id, err
	}
	return id, write(ctx, q, event, by, id, pgtype.UUID{}, map[string]string{"reason": reason, "command": by.Command})
}

func repositoryID(ctx context.Context, q *db.Queries, name string) (pgtype.UUID, error) {
	row, err := q.GetRepositoryByName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNoRepository
	}
	return row.ID, err
}

// Resume ends the pause of a repository or of everything. Failures from before
// do not count any more.
func Resume(ctx context.Context, pool *pgxpool.Pool, target Target, by By, reason string) error {
	if target.Run != uuid.Nil {
		return errors.New("a run that was stopped cannot go on; start a new one on its work item")
	}
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) (err error) {
		var id pgtype.UUID
		var changed int64
		event := "everything.resumed"
		if target.Repository == "" {
			changed, err = q.ResumeEverything(ctx)
		} else {
			event = "repository.resumed"
			if id, err = repositoryID(ctx, q, target.Repository); err == nil {
				changed, err = q.ResumeRepository(ctx, id)
			}
		}
		if err != nil {
			return err
		}
		if changed == 0 {
			return ErrNotPaused
		}
		return write(ctx, q, event, by, id, pgtype.UUID{}, map[string]string{"reason": reason, "command": by.Command})
	})
}

// End is why a run ended without a change although nothing failed. The database
// refuses it for a run that failed (runs.end_kind).
type End string

const (
	Question  End = "question"   // it needs an answer of a person
	Split     End = "split"      // the item should become several
	NotNeeded End = "not_needed" // there is nothing to do
	Draft     End = "draft"      // a change that tada could not finish, and a person can
	// TooHard is the end of a run that failed: its agents worked, and the result
	// was not good enough or cost too much. It says nothing against the repository,
	// so it does not count for a pause. It is runs.too_hard and no end_kind.
	TooHard End = "too_hard"
)

// Finish ends a run that was not stopped, with its steps, and gives its work
// item to a person if it failed. It can be repeated. If the repository should
// not go on like this, Finish pauses it and returns why.
func Finish(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, status, reason string) (paused string, err error) {
	return FinishAs(ctx, pool, run, status, "", reason)
}

// FinishAs is Finish for a run with an end that is no failure. The status is
// succeeded or stopped, and failed for TooHard. An empty end is Finish.
func FinishAs(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, status string, end End, reason string) (paused string, err error) {
	return finish(ctx, pool, run, status, end, func(*db.Queries) (string, error) { return reason, nil })
}

// FinishWith is FinishAs for a run that its agent ends without a change. settle
// changes the work item and returns the reason. It is not called if the run has
// ended before. The run counts as stopped.
func FinishWith(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, end End, settle func(q *db.Queries) (reason string, err error)) (paused string, err error) {
	return finish(ctx, pool, run, "stopped", end, settle)
}

func finish(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, status string, end End, settle func(q *db.Queries) (reason string, err error)) (paused string, err error) {
	tooHard := end == TooHard
	if tooHard && status != "failed" || end != "" && !tooHard && status != "succeeded" && status != "stopped" {
		return "", fmt.Errorf("a run with the end %q cannot be %q", end, status)
	}
	by := By{Service: "orchestrator-worker"}
	err = locked(ctx, pool, func(q *db.Queries, c db.RunControl) error {
		reason := ""
		if active, err := q.IsRunActive(ctx, pg.UUID(run)); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		} else if active {
			if reason, err = settle(q); err != nil {
				return err
			}
		}
		if status == "succeeded" {
			overtaken, err := endRound(ctx, q, run)
			if err != nil {
				return err
			}
			if overtaken {
				status, reason, end = "stopped", "the change that this round began with does not wait for a decision any more", ""
			}
		}
		count, err := q.EndRun(ctx, db.EndRunParams{ID: pg.UUID(run), Status: status, EndReason: pg.Text(reason), EndKind: pgtype.Text{String: string(end), Valid: end != "" && !tooHard}, TooHard: tooHard})
		if err != nil {
			return err
		}
		if err := errors.Join(q.EndStepsOfRun(ctx, pg.UUID(run)), q.ReleaseWorkItem(ctx, pg.UUID(run))); err != nil {
			return err
		}
		if count == 0 { // it has ended before, perhaps because somebody stopped it
			return nil
		}
		if err := write(ctx, q, "run."+status, by, pgtype.UUID{}, pg.UUID(run), about(reason, end)); err != nil {
			return err
		}
		cost, err := q.GetRunCost(ctx, pg.UUID(run))
		if err != nil {
			return err
		}
		kind, problem, err := unusual(ctx, q, c, run, cost, reason)
		if err != nil || problem == "" {
			return err
		}
		changed, err := q.PauseRepository(ctx, db.PauseRepositoryParams{ID: cost.RepositoryID, Reason: problem})
		if err != nil || changed == 0 {
			return err
		}
		paused = cost.StagingName + ": " + problem
		return write(ctx, q, "repository.paused", by, cost.RepositoryID, pg.UUID(run), map[string]string{"reason": problem, "kind": kind})
	})
	if err != nil {
		return "", err
	}
	return paused, nil
}

// endRound is for a run that ends with a change. If it is a round of a review, the
// change takes the place of the one that the round began with, unless somebody has
// decided about that one. A run that has ended before changes nothing.
func endRound(ctx context.Context, q *db.Queries, run uuid.UUID) (overtaken bool, err error) {
	if active, err := q.IsRunActive(ctx, pg.UUID(run)); err != nil || !active {
		return false, err
	}
	before, err := q.LockChangeOfRound(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // most runs are none
	}
	if err != nil || !before.Undecided {
		return true, err
	}
	return false, q.ReplaceByRound(ctx, db.ReplaceByRoundParams{RunID: pg.UUID(run), Reason: "A review was asked for, and the run " + run.String() + " has the change now."})
}

func about(reason string, end End) map[string]string {
	data := map[string]string{"reason": untrusted.Shorten(reason, 1000)}
	if end != "" {
		data["end_kind"] = string(end)
	}
	return data
}

// The kinds of a pause that tada makes itself. The reason next to it is for a
// person who looks, and can have text of an agent; the kind can go into a mail.
const (
	pauseFailures = "failures"
	pauseCost     = "cost" // only from before TASK-30.3 [Drafts and night overview]; it lasts until somebody ends it
)

// Expensive says why a run begins no other try of an agent, or nothing if it may.
// The limit is below that of the run, which cuts the model off in the middle of
// its work. An unusual cost ends only this run (ADR-0040).
func Expensive(ctx context.Context, q *db.Queries, costMicroeuro int64) (string, error) {
	c, err := q.GetControls(ctx)
	if err != nil || costMicroeuro < c.UnusualCostMicroeuro {
		return "", err
	}
	return fmt.Sprintf("the run has cost %s, and from %s on it begins no other try", Euro(costMicroeuro), Euro(c.UnusualCostMicroeuro)), nil
}

// unusual says why the repository of a run that has just ended needs a look.
func unusual(ctx context.Context, q *db.Queries, c db.RunControl, run uuid.UUID, about db.GetRunCostRow, reason string) (kind, problem string, err error) {
	last, err := q.ListLastEndings(ctx, db.ListLastEndingsParams{RepositoryID: about.RepositoryID, Since: about.FailuresCountFrom, Count: c.FailuresInARow})
	if err != nil || len(last) < int(c.FailuresInARow) {
		return "", "", err
	}
	for _, status := range last {
		if status != "failed" {
			return "", "", nil
		}
	}
	return pauseFailures, fmt.Sprintf("%d runs in a row failed, the last one %s: %s", len(last), run, untrusted.Shorten(reason, 1000)), nil
}

// Watch ends the runs that should have ended themselves, or that show no sign
// of life, and returns what it did for the log. The limits of a step end most of
// them earlier.
func Watch(ctx context.Context, pool *pgxpool.Pool) (done []string, err error) {
	q := db.New(pool)
	c, err := q.GetControls(ctx)
	if err != nil {
		return nil, err
	}
	lost, err := q.ListLostRuns(ctx)
	for _, run := range lost {
		id := uuid.UUID(run.ID.Bytes)
		reason := fmt.Sprintf("no sign of life for %s", seconds(c.LostSeconds))
		if run.Late {
			reason = "it did not end within the time for a whole run"
		}
		reason += "; if an agent has left a change, `orchestrator-worker patch " + id.String() + "` shows it"
		paused, failed := Finish(ctx, pool, id, "failed", reason)
		if err = errors.Join(err, failed); failed != nil {
			continue
		}
		if done = append(done, "ended the run "+id.String()+": "+reason); paused != "" {
			done = append(done, "PAUSED "+paused)
		}
	}
	return done, err
}

// ChangeEverything is ChangeRepository for a setting of all repositories.
func ChangeEverything(ctx context.Context, pool *pgxpool.Pool, event string, by By, change func(*db.Queries) (map[string]any, error)) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		about, err := change(q)
		if err != nil {
			return err
		}
		return write(ctx, q, event, by, pgtype.UUID{}, pgtype.UUID{}, about)
	})
}

// ChangeRepository changes a setting of a repository about how its runs begin,
// with an entry in the audit log. change returns what the entry says.
func ChangeRepository(ctx context.Context, pool *pgxpool.Pool, name, event string, by By, change func(*db.Queries, db.GetRepositoryByNameRow) (map[string]any, error)) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		row, err := q.GetRepositoryByName(ctx, name)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNoRepository
		}
		if err != nil {
			return err
		}
		about, err := change(q, row)
		if err != nil {
			return err
		}
		return write(ctx, q, event, by, row.ID, pgtype.UUID{}, about)
	})
}

func seconds(n int32) time.Duration { return time.Duration(n) * time.Second }

func write(ctx context.Context, q *db.Queries, kind string, by By, repository, run pgtype.UUID, about any) error {
	data, err := json.Marshal(about)
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{
		Type: kind, Service: by.Service, PersonID: pg.MaybeUUID(by.Person), RepositoryID: repository, RunID: run, Data: data,
	})
}
