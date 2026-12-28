package backlog

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// Work is what was done for an item, by tada and by people.
type Work struct {
	Runs  []WorkRun
	Pulls []WorkPull
	// Of models that worked on the item itself, outside of runs (internal/planning).
	PlanningMicroeuro int64
}

// WorkRun is a run of tada for an item, the newest first.
type WorkRun struct {
	ID                 uuid.UUID
	Status, EndReason  string
	StartedBy          string
	CreatedAt, EndedAt time.Time
	CostMicroeuro      int64
	Change             string // what became of it, as in the list of all runs
	MadeUp             bool   // a test without a model
}

// WorkPull is a pull request on the product.
type WorkPull struct {
	Number    int32
	Status    string // open, merged or closed
	Author    string // the login of a person at GitHub; empty: it is of tada
	Run       uuid.UUID
	Completes bool // it said that the item is done, and not only named it
	MergedAt  time.Time
}

func workOf(ctx context.Context, q *db.Queries, item pgtype.UUID) (w Work, err error) {
	runs, err := q.ListRunsOfItem(ctx, item)
	if err != nil {
		return w, err
	}
	for _, r := range runs {
		w.Runs = append(w.Runs, WorkRun{
			ID: r.ID.Bytes, Status: r.Status, EndReason: r.EndReason.String, StartedBy: r.StartedBy, CreatedAt: r.CreatedAt.Time, EndedAt: r.EndedAt.Time,
			CostMicroeuro: r.CostMicroeuro, Change: r.Change, MadeUp: r.MadeUp,
		})
	}
	if w.PlanningMicroeuro, err = q.GetPlanningCostOfItem(ctx, item); err != nil {
		return w, err
	}
	pulls, err := q.ListPullsOfItem(ctx, item)
	for _, p := range pulls {
		w.Pulls = append(w.Pulls, WorkPull{Number: p.Number, Status: p.Status, Author: p.Author, Run: p.RunID.Bytes, Completes: p.Completes, MergedAt: p.MergedAt.Time})
	}
	return w, err
}

func workMessage(w Work) *tadav1.ItemWork {
	message := &tadav1.ItemWork{
		PlanningCostMicroeuro: w.PlanningMicroeuro,
		Runs: each(w.Runs, func(r WorkRun) *tadav1.ItemRun {
			return &tadav1.ItemRun{
				Id: r.ID.String(), Status: r.Status, EndReason: r.EndReason, StartedBy: r.StartedBy, CreatedAt: at(r.CreatedAt), EndedAt: at(r.EndedAt),
				CostMicroeuro: r.CostMicroeuro, Change: r.Change, MadeUp: r.MadeUp,
			}
		}),
		PullRequests: each(w.Pulls, func(p WorkPull) *tadav1.ItemPull {
			pull := &tadav1.ItemPull{Number: p.Number, Status: p.Status, Author: p.Author, Completes: p.Completes, MergedAt: at(p.MergedAt)}
			if p.Run != uuid.Nil {
				pull.RunId = p.Run.String()
			}
			return pull
		}),
	}
	for _, r := range w.Runs {
		message.CostMicroeuro += r.CostMicroeuro
	}
	return message
}
