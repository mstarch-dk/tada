package runcontrol

import (
	"context"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/definition"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// The budgets of the definitions can only lower the limits that a run was
// started with. They change nothing about pauses, stops and the money of the day.

// LimitRun applies the budget of the pipeline. It can be repeated.
func LimitRun(ctx context.Context, pool *pgxpool.Pool, run uuid.UUID, budget definition.PipelineBudget) error {
	return db.New(pool).LowerLimitsOfRun(ctx, db.LowerLimitsOfRunParams{
		ID: pg.UUID(run), CostMicroeuro: micro(budget.CostEUR), Seconds: int32(budget.Minutes) * 60, //nolint:gosec // at most a day
	})
}

// LimitStep applies the budget of the agent to one of its steps, before it calls
// a model. It can be repeated. The caller limits the time, of which
// model-gateway knows nothing.
func LimitStep(ctx context.Context, pool *pgxpool.Pool, step uuid.UUID, budget definition.Budget) error {
	return db.New(pool).LowerLimitsOfStep(ctx, db.LowerLimitsOfStepParams{
		ID: pg.UUID(step), CostMicroeuro: micro(budget.CostEUR), Calls: int32(budget.ModelCalls), //nolint:gosec // at most 1000
	})
}

func micro(euro float64) int64 { return int64(math.Round(euro * 1e6)) }
