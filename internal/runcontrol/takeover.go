package runcontrol

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// A person takes a run over: it waits as in a pause, and its item is theirs until
// they hand their change back. A run that works stops first, as in hold.go. The
// worker then prepares the change for the person (internal/pipeline/takeover.go).

// ForTakeover is the kind of the wait of a run that a person has (run_waits.kind).
const ForTakeover = "takeover"

// HandBackCommand is By.Command of a person who hands a change back.
const HandBackCommand = "hand back"

// Problems with a takeover.
var (
	ErrNotBegun     = errors.New("the run has not begun, so there is nothing to take over; stop it, and take its item")
	ErrJustBegan    = errors.New("the run goes on just now; try again")
	ErrJustHanded   = errors.New("a person has just handed a change back, and tada has not put it on the branch yet; try again when the run works")
	ErrNotTakenOver = errors.New("nobody has taken this run over")
	ErrOtherHolder  = errors.New("another person has this run")
	ErrNotReady     = errors.New("tada still prepares the change of this run; try again in a moment")
	ErrOtherTree    = errors.New("your change is not based on the newest work of this run; get that with tada takeover, and bring your commits to it")
)

// TakeOver gives a run and its item to a person: at once if the run waits, or else
// as soon as its work is safe. A second call of the same person changes nothing.
func TakeOver(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, by By, reason string) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		row, err := toHold(ctx, q, run)
		switch {
		case err != nil:
			return err
		case row.Plans:
			return ErrOnlyPlans
		}
		person, why := pg.UUID(by.Person), pg.Text(reason)
		begun := false
		if row.Status == "running" {
			begun, err = askTakeover(ctx, q, run, person, why)
		} else {
			begun, err = takeNow(ctx, q, run, row, person, why)
		}
		if err != nil || !begun {
			return err
		}
		return write(ctx, q, auth.RunTakenOver, by, row.RepositoryID, pg.UUID(run), aboutStep(row.StepID, map[string]any{"reason": reason}))
	})
}

func askTakeover(ctx context.Context, q *db.Queries, run uuid.UUID, person pgtype.UUID, reason pgtype.Text) (begun bool, err error) {
	count, err := q.CreateHold(ctx, db.CreateHoldParams{RunID: pg.UUID(run), AskedBy: person, Reason: reason, Takeover: true})
	if err != nil || count > 0 {
		return err == nil, err
	}
	hold, err := q.GetHold(ctx, pg.UUID(run))
	if err == nil && hold.AskedBy != person {
		err = fmt.Errorf("%w: %s", ErrOtherHolder, hold.Login)
	}
	return false, err
}

// takeNow is for a run whose workflow sleeps: it waits for a person, or for a
// place after that.
func takeNow(ctx context.Context, q *db.Queries, run uuid.UUID, row db.GetRunToHoldRow, person pgtype.UUID, reason pgtype.Text) (begun bool, err error) {
	if row.Status == "queued" {
		if !row.StepID.Valid {
			return false, ErrNotBegun
		}
		// Otherwise nobody would get the change that waits here.
		last, err := q.GetNewestWait(ctx, pg.UUID(run))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		if err == nil && last.Kind == ForTakeover && !last.ResumedAt.Valid {
			if back, err := q.GetHandedBack(ctx, pg.UUID(run)); err != nil || back.Handed != nil {
				return false, errors.Join(err, ErrJustHanded)
			}
		}
		count, err := q.LetQueuedRunWait(ctx, pg.UUID(run))
		if err == nil && count == 0 {
			err = ErrJustBegan
		}
		if err != nil {
			return false, err
		}
		if err := record(ctx, q, run, db.CreateWaitParams{StepID: row.StepID, Kind: ForTakeover, AskedBy: person, Reason: reason}); err != nil {
			return false, err
		}
	} else {
		open, err := q.GetOpenWait(ctx, pg.UUID(run))
		switch {
		case err != nil:
			return false, err
		case open.Kind == ForTakeover && open.AskedByID == person:
			return false, nil
		case open.Kind == ForTakeover:
			return false, fmt.Errorf("%w: %s", ErrOtherHolder, open.AskedBy)
		}
		if _, err := q.TurnIntoTakeover(ctx, db.TurnIntoTakeoverParams{RunID: pg.UUID(run), Number: open.Number, AskedBy: person, Reason: reason}); err != nil {
			return false, err
		}
	}
	// A pause or a takeover that did not come into effect yet is over with that.
	if _, err := q.TakeHold(ctx, pg.UUID(run)); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, err
	}
	if err := q.CreateTakeover(ctx, pg.UUID(run)); err != nil {
		return false, err
	}
	return true, lend(ctx, q, row, person)
}

// handOver lets a run that works wait for the person who takes it over.
func handOver(ctx context.Context, q *db.Queries, run uuid.UUID, row db.GetRunToHoldRow, person pgtype.UUID, reason pgtype.Text) error {
	err := wait(ctx, q, run, db.CreateWaitParams{StepID: row.StepID, Kind: ForTakeover, AskedBy: person, Reason: reason},
		func(q *db.Queries) ([]int32, error) { return nil, lend(ctx, q, row, person) })
	if err != nil {
		return err
	}
	return q.CreateTakeover(ctx, pg.UUID(run))
}

// lend makes a person the one who has the item, which keeps its release.
func lend(ctx context.Context, q *db.Queries, row db.GetRunToHoldRow, person pgtype.UUID) error {
	if err := actAs(ctx, q, row.RepositoryID, person); err != nil {
		return err
	}
	return q.LendItem(ctx, row.WorkItemID)
}

func takeItemBack(ctx context.Context, q *db.Queries, wait db.GetOpenWaitRow, person uuid.UUID) error {
	if err := actAs(ctx, q, wait.RepositoryID, pg.UUID(person)); err != nil {
		return err
	}
	return q.StartWorkItem(ctx, wait.WorkItemID)
}

func actAs(ctx context.Context, q *db.Queries, repository, person pgtype.UUID) error {
	if _, err := q.LockBacklog(ctx, repository); err != nil {
		return err
	}
	return q.ActAs(ctx, db.ActAsParams{Kind: "person", PersonID: person})
}

// TakeOverHeld lets the takeovers begin of runs that wait for something else since
// the person asked: their workflows sleep, and look for no hold.
func TakeOverHeld(ctx context.Context, pool *pgxpool.Pool) error {
	runs, err := db.New(pool).ListTakeoversInEffect(ctx)
	for _, run := range runs {
		err = errors.Join(err, locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
			row, err := toHold(ctx, q, run.Bytes)
			if errors.Is(err, ErrEnded) || err == nil && row.Status == "running" {
				return nil
			}
			if err != nil {
				return err
			}
			hold, err := q.TakeHold(ctx, run)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && !hold.Takeover {
				return nil // just taken back
			}
			if err != nil {
				return err
			}
			_, err = takeNow(ctx, q, run.Bytes, row, hold.AskedBy, hold.Reason)
			return err
		}))
	}
	return err
}

// Handed is a change that a person hands back.
type Handed struct {
	Taken   string // the tree that they got
	Tree    string
	Change  []byte // from Taken to Tree, compressed
	Message string // for the reviewer and the next agent; it can be empty
}

// HandBack gives a run back to tada, with the change of the person who has it.
func HandBack(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, by By, handed Handed) error {
	by.Command = HandBackCommand
	err := GoOn(ctx, pool, run, by, func(q *db.Queries, wait db.GetOpenWaitRow) (string, error) {
		if wait.Kind != ForTakeover {
			return "", ErrNotTakenOver
		}
		if wait.AskedByID != pg.UUID(by.Person) {
			return "", fmt.Errorf("%w: %s", ErrOtherHolder, wait.AskedBy)
		}
		taken, err := q.GetTakeover(ctx, pg.UUID(run))
		switch {
		case err != nil:
			return "", err
		case !taken.Ready:
			return "", ErrNotReady
		case taken.Tree != handed.Taken:
			return "", ErrOtherTree
		}
		if _, err := q.HandBack(ctx, db.HandBackParams{RunID: pg.UUID(run), Number: taken.Number, Handed: handed.Change, HandedTree: handed.Tree}); err != nil {
			return "", err
		}
		return handed.Message, takeItemBack(ctx, q, wait, by.Person)
	})
	if errors.Is(err, ErrNotWaiting) {
		return ErrNotTakenOver
	}
	return err
}

// GiveAgain lets a run wait for the person who had taken it over last, because
// their change was not good enough. reason is for them. It can be repeated. End
// the credentials of the run afterwards.
func GiveAgain(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, reason string) error {
	return locked(ctx, pool, func(q *db.Queries, _ db.RunControl) error {
		if last, err := q.GetNewestWait(ctx, pg.UUID(run)); err != nil || last.Kind == ForTakeover && !last.AnsweredAt.Valid {
			return err
		}
		row, err := toHold(ctx, q, run)
		if err != nil {
			return err
		}
		person, err := q.GetLastHolder(ctx, pg.UUID(run))
		if err != nil {
			return err
		}
		return handOver(ctx, q, run, row, person, pg.Text(reason))
	})
}
