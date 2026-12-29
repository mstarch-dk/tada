package runcontrol

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// limit is one that a person can change. Its unit is that of the person. An
// administrator can change one with a ceiling on the page Limits.
type limit struct {
	name, help string
	scale      float64 // from the unit of the person to that of the database
	get        func(*db.RunControl) int64
	set        func(*db.RunControl, int64)
	ceiling    string // the name of the limit that is its highest value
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
			return limit{name: name, help: help, scale: scale, get: get, set: set}
		}
	}
	below := func(l limit) limit {
		l.ceiling = l.name + "-ceiling"
		return l
	}
	const (
		euro, minutes = 1e6, 60
		most          = "the highest value that the page Limits accepts for "
	)
	return []limit{
		add("run-cost", "euros that one run may cost", euro)(big(func(c *db.RunControl) *int64 { return &c.RunCostMicroeuro })),
		add("unusual-cost", "euros of one run after which it begins no other try", euro)(big(func(c *db.RunControl) *int64 { return &c.UnusualCostMicroeuro })),
		below(add("day-cost", "euros of all runs and of planning in 24 hours", euro)(big(func(c *db.RunControl) *int64 { return &c.DayCostMicroeuro }))),
		below(add("planning-cost", "of these, euros for planning: proposals of a model for the backlog", euro)(big(func(c *db.RunControl) *int64 { return &c.PlanningCostMicroeuro }))),
		below(add("runs-at-once", "runs that work at the same time", 1)(small(func(c *db.RunControl) *int32 { return &c.RunsAtOnce }))),
		below(add("open-changes", "changes of a repository that are open at the same time", 1)(small(func(c *db.RunControl) *int32 { return &c.OpenChanges }))),
		add("steps", "calls of the model in one try of the agent", 1)(small(func(c *db.RunControl) *int32 { return &c.StepLimit })),
		add("try-minutes", "of one try of the agent", minutes)(small(func(c *db.RunControl) *int32 { return &c.TrySeconds })),
		add("quiet-minutes", "without an event of the agent, which end the try", minutes)(small(func(c *db.RunControl) *int32 { return &c.QuietSeconds })),
		add("run-minutes", "of a whole run", minutes)(small(func(c *db.RunControl) *int32 { return &c.RunSeconds })),
		add("lost-minutes", "without a sign of life, which end the run", minutes)(small(func(c *db.RunControl) *int32 { return &c.LostSeconds })),
		add("failures", "runs in a row that fail, which pause the repository", 1)(small(func(c *db.RunControl) *int32 { return &c.FailuresInARow })),
		add("day-cost-ceiling", most+"day-cost", euro)(big(func(c *db.RunControl) *int64 { return &c.DayCostCeilingMicroeuro })),
		add("planning-cost-ceiling", most+"planning-cost", euro)(big(func(c *db.RunControl) *int64 { return &c.PlanningCostCeilingMicroeuro })),
		add("runs-at-once-ceiling", most+"runs-at-once", 1)(small(func(c *db.RunControl) *int32 { return &c.RunsAtOnceCeiling })),
		add("open-changes-ceiling", most+"open-changes", 1)(small(func(c *db.RunControl) *int32 { return &c.OpenChangesCeiling })),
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
		lines = append(lines, fmt.Sprintf("%-21s %8s  %s", l.name, l.show(&c), l.help))
	}
	return lines, nil
}

func (l limit) show(c *db.RunControl) string {
	return strconv.FormatFloat(l.value(c), 'f', -1, 64)
}

func (l limit) value(c *db.RunControl) float64 { return float64(l.get(c)) / l.scale }

// Change is what somebody wants to do with a limit.
type Change struct {
	Name  string
	Value float64
	// Before is the value that the person saw. Nil: they were not asked.
	Before *float64
}

// ErrLimit is what a person asked for and cannot have.
var ErrLimit = errors.New("the limits stay as they are")

func refuse(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrLimit, fmt.Sprintf(format, args...))
}

// SetLimits changes limits on the server, such as day-cost=20. Those of one run
// count for the runs that are started later. A value above its ceiling raises it
// too, unless the ceiling is named as well.
func SetLimits(ctx context.Context, pool *pgxpool.Pool, texts []string, by By, reason string) error {
	var changes []Change
	for _, text := range texts {
		name, value, _ := strings.Cut(text, "=")
		amount, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return refuse("%s: %q is not a number that can be used", name, value)
		}
		changes = append(changes, Change{Name: name, Value: amount})
	}
	return locked(ctx, pool, func(q *db.Queries, c db.RunControl) error {
		done, err := apply(&c, changes)
		if err != nil {
			return err
		}
		for _, l := range limits {
			if l.ceiling == "" {
				continue
			}
			ceiling, err := find(l.ceiling)
			if err != nil {
				return err
			}
			if l.get(&c) <= ceiling.get(&c) {
				continue
			}
			if _, named := done[l.ceiling]; named {
				return refuse("%s is %s, so %s cannot be %s", l.name, l.show(&c), l.ceiling, ceiling.show(&c))
			}
			before := ceiling.show(&c)
			ceiling.set(&c, l.get(&c))
			done[l.ceiling] = before + " to " + ceiling.show(&c)
		}
		if err := q.SetLimits(ctx, db.SetLimitsParams{
			RunCostMicroeuro: c.RunCostMicroeuro, UnusualCostMicroeuro: c.UnusualCostMicroeuro, DayCostMicroeuro: c.DayCostMicroeuro,
			RunsAtOnce: c.RunsAtOnce, StepLimit: c.StepLimit, TrySeconds: c.TrySeconds, QuietSeconds: c.QuietSeconds,
			RunSeconds: c.RunSeconds, LostSeconds: c.LostSeconds, FailuresInARow: c.FailuresInARow,
			PlanningCostMicroeuro: c.PlanningCostMicroeuro, OpenChanges: c.OpenChanges,
			DayCostCeilingMicroeuro: c.DayCostCeilingMicroeuro, PlanningCostCeilingMicroeuro: c.PlanningCostCeilingMicroeuro,
			RunsAtOnceCeiling: c.RunsAtOnceCeiling, OpenChangesCeiling: c.OpenChangesCeiling,
		}); err != nil {
			return err
		}
		return logChanges(ctx, q, done, by, reason)
	})
}

// SetLimitsBelowCeilings changes limits for a person who is not on the server:
// only those with a ceiling, and at most up to it. The database refuses the rest
// too, because api has no right to it (threat T24).
func SetLimitsBelowCeilings(ctx context.Context, pool *pgxpool.Pool, changes []Change, by By, reason string) error {
	return locked(ctx, pool, func(q *db.Queries, c db.RunControl) error {
		done, err := apply(&c, changes)
		if err != nil {
			return err
		}
		for name := range done {
			l, err := find(name)
			if err != nil {
				return err
			}
			if l.ceiling == "" {
				return refuse("only the command on the server changes %s", name)
			}
			ceiling, err := find(l.ceiling)
			if err != nil {
				return err
			}
			if l.get(&c) > ceiling.get(&c) {
				return refuse("%s can be at most %s; a server administrator can raise this ceiling", name, ceiling.show(&c))
			}
		}
		if err := q.SetLimitsBelowCeilings(ctx, db.SetLimitsBelowCeilingsParams{
			DayCostMicroeuro: c.DayCostMicroeuro, PlanningCostMicroeuro: c.PlanningCostMicroeuro, RunsAtOnce: c.RunsAtOnce, OpenChanges: c.OpenChanges,
		}); err != nil {
			return err
		}
		return logChanges(ctx, q, done, by, reason)
	})
}

// apply makes the changes in c, and says for each what it was and is.
func apply(c *db.RunControl, changes []Change) (done map[string]string, err error) {
	done = map[string]string{}
	for _, change := range changes {
		l, err := find(change.Name)
		if err != nil {
			return nil, err
		}
		if _, twice := done[l.name]; twice {
			return nil, refuse("%s is there twice", l.name)
		}
		stored := math.Round(change.Value * l.scale)
		if !(stored >= 1 && stored <= math.MaxInt32) { // also not a number
			return nil, refuse("%s: %v is not a number that can be used", l.name, change.Value)
		}
		if change.Before != nil && int64(math.Round(*change.Before*l.scale)) != l.get(c) {
			return nil, refuse("somebody has changed %s to %s since you opened the page", l.name, l.show(c))
		}
		before := l.show(c)
		l.set(c, int64(stored))
		done[l.name] = before + " to " + l.show(c)
	}
	if c.DayCostMicroeuro < c.RunCostMicroeuro {
		return nil, refuse("day-cost must allow at least one run, and run-cost is higher")
	}
	if c.PlanningCostMicroeuro > c.DayCostMicroeuro {
		return nil, refuse("planning-cost is a part of day-cost, so it cannot be higher")
	}
	return done, nil
}

func logChanges(ctx context.Context, q *db.Queries, done map[string]string, by By, reason string) error {
	data, err := json.Marshal(done)
	if err != nil {
		return err
	}
	return write(ctx, q, "limits.changed", by, pgtype.UUID{}, pgtype.UUID{}, map[string]string{"changes": string(data), "reason": reason})
}

func find(name string) (limit, error) {
	for _, l := range limits {
		if l.name == name {
			return l, nil
		}
	}
	return limit{}, refuse("there is no limit %q", name)
}

// GetLimits implements tadav1connect.ControlServiceHandler.
func (a API) GetLimits(ctx context.Context, _ *connect.Request[tadav1.GetLimitsRequest]) (*connect.Response[tadav1.GetLimitsResponse], error) {
	c, err := db.New(a.Pool).GetControls(ctx)
	if err != nil {
		return nil, failure(err)
	}
	ceilings := map[string]bool{}
	for _, l := range limits {
		ceilings[l.ceiling] = true
	}
	answer := &tadav1.GetLimitsResponse{}
	for _, l := range limits {
		if ceilings[l.name] {
			continue // it stands with its limit
		}
		shown := &tadav1.Limit{Name: l.name, About: l.help, Value: l.value(&c)}
		if l.ceiling != "" {
			ceiling, err := find(l.ceiling)
			if err != nil {
				return nil, failure(err)
			}
			shown.Ceiling = new(ceiling.value(&c))
		}
		answer.Limits = append(answer.Limits, shown)
	}
	return connect.NewResponse(answer), nil
}

// SetLimits implements tadav1connect.ControlServiceHandler.
func (a API) SetLimits(ctx context.Context, req *connect.Request[tadav1.SetLimitsRequest]) (*connect.Response[tadav1.SetLimitsResponse], error) {
	if len(req.Msg.Changes) == 0 {
		return nil, invalid("change which limit?")
	}
	by, reason, err := command(ctx, "the page Limits", req.Msg.Reason)
	if err != nil {
		return nil, err
	}
	var changes []Change
	for _, c := range req.Msg.Changes {
		changes = append(changes, Change{Name: c.Name, Value: c.Value, Before: &c.Before})
	}
	if err := SetLimitsBelowCeilings(ctx, a.Pool, changes, by, "changed "+reason); errors.Is(err, ErrLimit) {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	} else if err != nil {
		return nil, failure(err)
	}
	return connect.NewResponse(&tadav1.SetLimitsResponse{}), nil
}
