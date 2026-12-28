// Package planning lets a model work on the backlog itself, outside of runs: it
// helps to make items ready. The first such work proposes acceptance criteria
// (TASK-31.7). It has a budget of its own, and its cost is known for each item
// (see the README).
package planning

import (
	"context"
	"crypto/rsa"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/askmodel"
	"tada/internal/gen/db"
	"tada/internal/modelgateway"
	"tada/internal/pg"
	"tada/internal/runcontrol"
	"tada/internal/runtoken"
)

// Role is what an administrator sets a model for, so that people can ask it for
// criteria: tada models set criteria <model>. Without one, nobody can.
const Role = "criteria"

// Models are asked over a connection that is always there. Nothing is set up for
// a question: no run, no sandbox. Only orchestrator-worker has one, because only
// it can sign the tokens.
type Models struct {
	Pool    *pgxpool.Pool
	Gateway string                          // address of model-gateway
	Key     func() (*rsa.PrivateKey, error) // signs the tokens; read for each question
	Client  *http.Client
}

// Question is one call of a model for a piece of planning work.
type Question struct {
	Work   uuid.UUID // in planning_work, which has its limit and its item
	Mode   string    // runtoken.Live or runtoken.Fake
	Script string    // that answers with Fake
	Limit  time.Duration
	askmodel.Request
}

// Ask sends a question and waits for the answer. model-gateway decides whether it
// may be asked, and records what it cost.
func (m Models) Ask(ctx context.Context, in Question) (askmodel.Answer, error) {
	key, err := m.Key()
	if err != nil {
		return askmodel.Answer{}, err
	}
	claims := runtoken.Claims{PlanningID: in.Work, Models: []string{in.Model}, Mode: in.Mode}
	if in.Mode == runtoken.Fake {
		claims.Script = in.Script
	}
	token, err := runtoken.Sign(key, runtoken.ModelGateway, in.Limit+time.Minute, claims)
	if err != nil {
		return askmodel.Answer{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, in.Limit)
	defer cancel()
	return askmodel.Send(ctx, m.Client, m.Gateway, token, in.Request)
}

// offer is what a question would cost now, or why nobody can ask one.
type offer struct {
	obstacle     string
	model, mode  string
	spent, limit int64 // of all planning in 24 hours
}

// offerFor looks at what model-gateway will decide too, so that a person learns it
// before the click. highest is what the question costs at most.
func offerFor(ctx context.Context, q *db.Queries, repository pgtype.UUID, role string, highest int64) (o offer, err error) {
	room, err := q.GetPlanningRoom(ctx, repository)
	if err != nil {
		return o, err
	}
	rows, err := q.ListRoleModels(ctx, repository)
	if err != nil {
		return o, err
	}
	for _, row := range rows { // that of the repository comes first
		if row.Role == role {
			o.model = row.Model
			break
		}
	}
	o.mode, o.limit = runtoken.Live, room.PlanningCostMicroeuro
	if room.MadeUp {
		o.mode = runtoken.Fake
	}
	if o.spent, err = q.GetSpentByPlanning(ctx); err != nil {
		return o, err
	}
	var wait string
	if o.mode == runtoken.Live {
		if wait, err = runcontrol.Room(ctx, q, highest); err != nil {
			return o, err
		}
	}
	switch {
	case o.model == "":
		o.obstacle = "no model is set for this. An administrator sets one with: tada models set " + role + " <model>"
	case room.IsPaused:
		o.obstacle = "everything or this repository is paused: " + room.Paused
	case o.mode == runtoken.Live && !modelgateway.Allows(o.model, room.DataLevel):
		o.obstacle = fmt.Sprintf("the data level %s of the repository does not allow the model %s", room.DataLevel, o.model)
	case o.mode == runtoken.Live && o.spent+highest > o.limit:
		o.obstacle = fmt.Sprintf("the budget for planning is used up: %s of %s are spent in 24 hours, and a question can cost %s",
			runcontrol.Euro(o.spent), runcontrol.Euro(o.limit), runcontrol.Euro(highest))
	case wait != "":
		o.obstacle = wait
	}
	return o, nil
}

// begin stores a piece of work, before a model is asked for it.
func begin(ctx context.Context, q *db.Queries, repository, item pgtype.UUID, kind string, limit int64) (pgtype.UUID, error) {
	return q.CreatePlanningWork(ctx, db.CreatePlanningWorkParams{RepositoryID: repository, ItemID: item, Kind: kind, CostLimitMicroeuro: limit})
}

// tie says for which item earlier work of a person was.
func tie(ctx context.Context, q *db.Queries, person, item uuid.UUID, work []uuid.UUID) error {
	ids := make([]pgtype.UUID, 0, len(work))
	for _, id := range work {
		ids = append(ids, pg.UUID(id))
	}
	_, err := q.TiePlanningToItem(ctx, db.TiePlanningToItemParams{Ids: ids, PersonID: pg.UUID(person), ItemID: pg.UUID(item)})
	return err
}
