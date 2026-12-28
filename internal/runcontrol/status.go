package runcontrol

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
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
			reason := cmp.Or(why(c, use, r), holds(r.SideBySide, r.CanBecomePull, r.OpenChanges, nil))
			if reason == "" {
				reason = "it begins in a few seconds, if a worker runs"
			}
			s.Waiting = append(s.Waiting, Waiting{r.ID.Bytes, r.StagingName, reason})
		}
		held, err := q.ListHeldRepositories(ctx, MaxOpenChanges)
		if err != nil {
			return err
		}
		for _, r := range held {
			s.Held = append(s.Held, Held{r.StagingName, holds(r.SideBySide, true, r.OpenChanges, r.Waiting)})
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

// limit is one that a person can change. Its unit is that of the person.
type limit struct {
	name, help string
	scale      float64 // from the unit of the person to that of the database
	get        func(*db.RunControl) int64
	set        func(*db.RunControl, int64)
}

func big(field func(*db.RunControl) *int64) (get func(*db.RunControl) int64, set func(*db.RunControl, int64)) {
	return func(c *db.RunControl) int64 { return *field(c) }, func(c *db.RunControl, v int64) { *field(c) = v }
}

func small(field func(*db.RunControl) *int32) (get func(*db.RunControl) int64, set func(*db.RunControl, int64)) {
	return func(c *db.RunControl) int64 { return int64(*field(c)) },
		func(c *db.RunControl, v int64) { *field(c) = int32(v) } //nolint:gosec // parse has checked it
}

var limits = func() []limit {
	add := func(name, help string, scale float64) func(func(*db.RunControl) int64, func(*db.RunControl, int64)) limit {
		return func(get func(*db.RunControl) int64, set func(*db.RunControl, int64)) limit {
			return limit{name, help, scale, get, set}
		}
	}
	const euro, minutes = 1e6, 60
	return []limit{
		add("run-cost", "euros that one run may cost", euro)(big(func(c *db.RunControl) *int64 { return &c.RunCostMicroeuro })),
		add("unusual-cost", "euros of one run after which it begins no other try", euro)(big(func(c *db.RunControl) *int64 { return &c.UnusualCostMicroeuro })),
		add("day-cost", "euros of all runs and of planning in 24 hours", euro)(big(func(c *db.RunControl) *int64 { return &c.DayCostMicroeuro })),
		add("planning-cost", "of these, euros for planning: proposals of a model for the backlog", euro)(big(func(c *db.RunControl) *int64 { return &c.PlanningCostMicroeuro })),
		add("runs-at-once", "runs that work at the same time", 1)(small(func(c *db.RunControl) *int32 { return &c.RunsAtOnce })),
		add("steps", "calls of the model in one try of the agent", 1)(small(func(c *db.RunControl) *int32 { return &c.StepLimit })),
		add("try-minutes", "of one try of the agent", minutes)(small(func(c *db.RunControl) *int32 { return &c.TrySeconds })),
		add("quiet-minutes", "without an event of the agent, which end the try", minutes)(small(func(c *db.RunControl) *int32 { return &c.QuietSeconds })),
		add("run-minutes", "of a whole run", minutes)(small(func(c *db.RunControl) *int32 { return &c.RunSeconds })),
		add("lost-minutes", "without a sign of life, which end the run", minutes)(small(func(c *db.RunControl) *int32 { return &c.LostSeconds })),
		add("failures", "runs in a row that fail, which pause the repository", 1)(small(func(c *db.RunControl) *int32 { return &c.FailuresInARow })),
	}
}()

// Limits lists the limits, one on each line.
func Limits(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	c, err := db.New(pool).GetControls(ctx)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, l := range limits {
		lines = append(lines, fmt.Sprintf("%-14s %8s  %s", l.name, l.show(&c), l.help))
	}
	return lines, nil
}

func (l limit) show(c *db.RunControl) string {
	return strconv.FormatFloat(float64(l.get(c))/l.scale, 'f', -1, 64)
}

// SetLimits changes limits, such as day-cost=20. Those of one run count for the
// runs that are started later.
func SetLimits(ctx context.Context, pool *pgxpool.Pool, changes []string, by By, reason string) error {
	return locked(ctx, pool, func(q *db.Queries, c db.RunControl) error {
		done := map[string]string{}
		for _, change := range changes {
			name, value, _ := strings.Cut(change, "=")
			l, err := find(name)
			if err != nil {
				return err
			}
			amount, err := strconv.ParseFloat(value, 64)
			stored := math.Round(amount * l.scale)
			if err != nil || !(stored >= 1 && stored <= math.MaxInt32) { // also not a number
				return fmt.Errorf("%s: %q is not a number that can be used", name, value)
			}
			before := l.show(&c)
			l.set(&c, int64(stored))
			done[name] = before + " to " + l.show(&c)
		}
		if c.DayCostMicroeuro < c.RunCostMicroeuro {
			return errors.New("day-cost must allow at least one run: run-cost is higher")
		}
		if c.PlanningCostMicroeuro > c.DayCostMicroeuro {
			return errors.New("planning-cost is a part of day-cost, so it cannot be higher")
		}
		if err := q.SetLimits(ctx, db.SetLimitsParams{
			RunCostMicroeuro: c.RunCostMicroeuro, UnusualCostMicroeuro: c.UnusualCostMicroeuro, DayCostMicroeuro: c.DayCostMicroeuro,
			RunsAtOnce: c.RunsAtOnce, StepLimit: c.StepLimit, TrySeconds: c.TrySeconds, QuietSeconds: c.QuietSeconds,
			RunSeconds: c.RunSeconds, LostSeconds: c.LostSeconds, FailuresInARow: c.FailuresInARow,
			PlanningCostMicroeuro: c.PlanningCostMicroeuro,
		}); err != nil {
			return err
		}
		data, err := json.Marshal(done)
		if err != nil {
			return err
		}
		return write(ctx, q, "limits.changed", by, pgtype.UUID{}, pgtype.UUID{}, map[string]string{"changes": string(data), "reason": reason})
	})
}

func find(name string) (limit, error) {
	for _, l := range limits {
		if l.name == name {
			return l, nil
		}
	}
	return limit{}, fmt.Errorf("there is no limit %q", name)
}
