package runcontrol

import (
	"cmp"
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
)

// Status is what runs, what waits and what is paused.
type Status struct {
	Pauses  []Pause
	Active  []Active
	Waiting []Waiting
	Asking  []Asking
	Held    []Held
	Row     []RowPlace
	// Every repository, also those that need an approval for each change.
	Unattended []Unattended
	// In millionths of a euro, for the last 24 hours.
	Spent, Reserved, DayLimit int64
	// Of that, what planning has spent and may spend: models that work on the
	// backlog itself, outside of runs.
	PlanningSpent, PlanningLimit int64
	RunsAtOnce                   int32
	// Ended are the runs of the last 24 hours, the newest first. MoreEnded: there
	// were more.
	Ended     []Ended
	MoreEnded bool
}

// Ended is a run and what became of its item, for whoever looks in the morning.
type Ended struct {
	Run                     uuid.UUID
	Repository, Item, Title string
	Result                  Result
	Pull                    int32  // 0: none
	Reason                  string // what a draft lacks, or why the item was left
	At                      time.Time
	Cost                    int64 // in millionths of a euro, without fake and replay
	MadeUp                  bool
}

// Result is what a run left.
type Result int

// The results, as in EndedRun of control.proto.
const (
	Ready   Result = iota + 1 // an open pull request
	Unready                   // a draft
	Waits                     // a change without a pull request yet
	Left                      // nothing on GitHub
	Merged
)

const maxEnded = 200

func ended(r db.ListLastRunsRow) Ended {
	e := Ended{
		Run: r.ID.Bytes, Repository: r.StagingName, Item: r.Item, Title: r.Title, Pull: r.PullRequest, Reason: r.EndReason,
		At: r.EndedAt.Time, Cost: r.CostMicroeuro, MadeUp: r.MadeUp, Result: Left,
	}
	draft := r.EndKind == string(Draft)
	switch {
	case !r.HasChange:
	case r.Promotion == "merged":
		e.Result, e.Reason = Merged, ""
	case r.Promotion == "replaced":
		e.Reason = "a later run answered what was said about its pull request"
	case r.WithdrawnReason != "":
		e.Reason = r.WithdrawnReason
	case r.Decision == "rejected":
		e.Reason = "a person rejected it"
	// A draft that a person approved in tada became a normal pull request.
	case draft && r.Decision == "":
		e.Result = Unready
	case r.Promotion == "open":
		e.Result, e.Reason = Ready, ""
	default:
		e.Result, e.Reason = Waits, ""
	}
	return e
}

// Pause of a repository, or of everything if that is empty.
type Pause struct {
	Repository string
	Since      time.Time
	Reason     string
}

// Held is a repository in which no run that changes code begins, without a pause.
type Held struct{ Repository, Reason string }

// RowPlace is an open change on the main that is foreseen after the merges before
// it (internal/promotion/row.go).
type RowPlace struct {
	Repository    string
	Position      int32
	Item          string
	Run           uuid.UUID
	Pull          int32 // 0: it waits for a decision
	State, Reason string
}

// Active is a run that has begun.
type Active struct {
	Run        uuid.UUID
	Repository string
	Since      time.Time
}

// Waiting is a run that has not begun, and why.
type Waiting struct {
	Run        uuid.UUID
	Repository string
	Reason     string
}

// Asking is a run that waits for a person. It takes no place.
type Asking struct {
	Run              uuid.UUID
	Repository, Item string
	Kind             string // plan, question or pause
	Since            time.Time
}

// GetStatus reads everything at one moment.
func GetStatus(ctx context.Context, pool *pgxpool.Pool) (s Status, err error) {
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, pool, options, func(tx pgx.Tx) error {
		q := db.New(tx)
		c, err := q.GetControls(ctx)
		if err != nil {
			return err
		}
		use, err := q.GetUse(ctx)
		if err != nil {
			return err
		}
		s = Status{Spent: use.SpentMicroeuro, Reserved: use.ReservedMicroeuro, DayLimit: c.DayCostMicroeuro, RunsAtOnce: c.RunsAtOnce}
		if s.PlanningSpent, err = q.GetSpentByPlanning(ctx); err != nil {
			return err
		}
		s.PlanningLimit = c.PlanningCostMicroeuro
		if c.PausedAt.Valid {
			s.Pauses = append(s.Pauses, Pause{Since: c.PausedAt.Time, Reason: c.PausedReason.String})
		}
		paused, err := q.ListPausedRepositories(ctx)
		if err != nil {
			return err
		}
		for _, p := range paused {
			s.Pauses = append(s.Pauses, Pause{p.StagingName, p.PausedAt.Time, p.PausedReason.String})
		}
		active, err := q.ListActiveRuns(ctx)
		if err != nil {
			return err
		}
		for _, r := range active {
			s.Active = append(s.Active, Active{r.ID.Bytes, r.StagingName, r.AdmittedAt.Time})
		}
		waiting, err := q.ListWaitingRuns(ctx)
		if err != nil {
			return err
		}
		for _, r := range waiting {
			reason := cmp.Or(why(c, use, r), holds(c, r.SideBySide, r.CanBecomePull, r.OpenChanges, nil))
			if reason == "" {
				reason = "it begins in a few seconds, if a worker runs"
			}
			s.Waiting = append(s.Waiting, Waiting{r.ID.Bytes, r.StagingName, reason})
		}
		held, err := q.ListHeldRepositories(ctx, int64(c.OpenChanges))
		if err != nil {
			return err
		}
		for _, r := range held {
			s.Held = append(s.Held, Held{r.StagingName, holds(c, r.SideBySide, true, r.OpenChanges, r.Waiting)})
		}
		row, err := q.ListRow(ctx)
		if err != nil {
			return err
		}
		for _, r := range row {
			s.Row = append(s.Row, RowPlace{r.StagingName, r.Position, r.Item, r.RunID.Bytes, r.PullRequest, r.State, r.Reason})
		}
		asking, err := q.ListAskingRuns(ctx)
		if err != nil {
			return err
		}
		for _, r := range asking {
			s.Asking = append(s.Asking, Asking{r.ID.Bytes, r.StagingName, r.Item, r.Kind, r.Since.Time})
		}
		unattended, err := q.ListUnattended(ctx)
		if err != nil {
			return err
		}
		for _, r := range unattended {
			s.Unattended = append(s.Unattended, Unattended(r))
		}
		last, err := q.ListLastRuns(ctx, db.ListLastRunsParams{Since: pgtype.Timestamptz{Time: time.Now().Add(-24 * time.Hour), Valid: true}, Count: maxEnded + 1})
		if err != nil {
			return err
		}
		if s.MoreEnded = len(last) > maxEnded; s.MoreEnded {
			last = last[:maxEnded]
		}
		for _, r := range last {
			s.Ended = append(s.Ended, ended(r))
		}
		return nil
	})
	return s, err
}
