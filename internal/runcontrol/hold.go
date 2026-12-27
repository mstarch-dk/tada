package runcontrol

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// A pause of one run. It has two halves, because only the workflow of a run knows
// when its work is safe: Hold stores what a person asked for, and the worker
// calls PauseHeld as soon as the run can stop. From then on it is a wait like
// that for an answer.

// ForPause is the kind of the wait of a paused run (run_waits.kind).
const ForPause = "pause"

// Problems with a pause.
var (
	ErrWaits     = errors.New("the run waits for a person already, so there is nothing to pause: it holds no sandbox")
	ErrOnlyPlans = errors.New("a run that only plans cannot be paused or taken over; stop it, or let it end")
	ErrNotHeld   = errors.New("nobody has paused this run")
	ErrNoWaitYet = errors.New("the pause is not in effect yet, so there is no new agent that could get a message. Resume without one, and then send the agent a message")
)

// Hold asks for a pause of a run. A second call changes nothing.
func Hold(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, by By, reason string) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		row, err := toHold(ctx, q, run)
		switch {
		case err != nil:
			return err
		case row.Status == "waiting":
			return ErrWaits
		case row.Plans:
			return ErrOnlyPlans
		}
		// Nothing happens if somebody takes the run over already: it stops then too.
		count, err := q.CreateHold(ctx, db.CreateHoldParams{RunID: pg.UUID(run), AskedBy: pg.UUID(by.Person), Reason: pg.Text(reason)})
		if err != nil || count == 0 {
			return err
		}
		return write(ctx, q, "run.paused", by, row.RepositoryID, pg.UUID(run), aboutStep(row.StepID, map[string]any{"reason": reason}))
	})
}

func toHold(ctx context.Context, q *db.Queries, run uuid.UUID) (db.GetRunToHoldRow, error) {
	row, err := q.GetRunToHold(ctx, pg.UUID(run))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return row, ErrNoRun
	case err != nil:
		return row, err
	case row.Status != "queued" && row.Status != "running" && row.Status != "waiting":
		return row, ErrEnded
	}
	return row, nil
}

// aboutStep adds the step at which a person did something, if there is one.
func aboutStep(step pgtype.UUID, about map[string]any) map[string]any {
	if step.Valid {
		about["step_id"] = uuid.UUID(step.Bytes)
	}
	return about
}

// PauseHeld lets a run wait if a person asked for a pause or a takeover, and says
// whether it waits. It can be repeated. End the credentials of the run afterwards.
func PauseHeld(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID) (paused bool, err error) {
	err = locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		hold, err := q.TakeHold(ctx, pg.UUID(run))
		if errors.Is(err, pgx.ErrNoRows) {
			// By an earlier call, or the person has taken the pause back.
			wait, err := q.GetNewestWait(ctx, pg.UUID(run))
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			paused = err == nil && (wait.Kind == ForPause || wait.Kind == ForTakeover) && !wait.ResumedAt.Valid
			return err
		}
		if err != nil {
			return err
		}
		row, err := toHold(ctx, q, run)
		if err != nil {
			return err
		}
		paused = true
		if hold.Takeover {
			return handOver(ctx, q, run, row, hold.AskedBy, hold.Reason)
		}
		return wait(ctx, q, run, db.CreateWaitParams{StepID: row.StepID, Kind: ForPause, AskedBy: hold.AskedBy, Reason: hold.Reason},
			func(*db.Queries) ([]int32, error) { return nil, nil }) // the item stays with tada
	})
	return paused && err == nil, err
}

// GoOnHeld ends the pause of a run, or a takeover without a change of the person.
// message is for the next agent, and can be empty. If it was not in effect yet, it
// is taken back.
func GoOnHeld(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, by By, message string) (takenBack bool, err error) {
	err = locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		row, err := toHold(ctx, q, run)
		if err != nil {
			return err
		}
		if _, err := q.TakeHold(ctx, pg.UUID(run)); err == nil {
			if takenBack = true; message != "" {
				return ErrNoWaitYet
			}
			return write(ctx, q, "run.resumed", by, row.RepositoryID, pg.UUID(run), aboutStep(row.StepID, map[string]any{"taken_back": true}))
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		err = GoOnIn(ctx, q, run, by, func(_ *db.Queries, wait db.GetOpenWaitRow) (string, error) {
			switch wait.Kind {
			case ForPause:
				return message, nil
			case ForTakeover:
				return message, takeItemBack(ctx, q, wait, by.Person)
			}
			return "", ErrNotHeld
		})
		if errors.Is(err, ErrNotWaiting) {
			return ErrNotHeld
		}
		return err
	})
	return takenBack && err == nil, err
}
