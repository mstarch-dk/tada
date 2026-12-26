package scoreboard

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

const (
	defaultDays = 180 // how long tada keeps a run after its last use (ADR-0027)
	maxDays     = 3650
)

// API implements tada.v1.ScoreboardService. internal/auth checks the role of the
// caller before it is called.
type API struct{ Pool *pgxpool.Pool }

// GetScoreboard implements tadav1connect.ScoreboardServiceHandler.
func (a API) GetScoreboard(ctx context.Context, req *connect.Request[tadav1.GetScoreboardRequest]) (*connect.Response[tadav1.GetScoreboardResponse], error) {
	days := req.Msg.Days
	switch {
	case days == 0:
		days = defaultDays
	case days < 0 || days > maxDays:
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("the number of days is between 1 and %d", maxDays))
	}
	q, since := db.New(a.Pool), pgtype.Timestamptz{Time: time.Now().AddDate(0, 0, -int(days)), Valid: true}
	rows, err := q.ListWorkOfModels(ctx, db.ListWorkOfModelsParams{Since: since, Repository: req.Msg.Repository})
	var use []db.ListUseOfProvidersRow
	if err == nil {
		use, err = q.ListUseOfProviders(ctx, db.ListUseOfProvidersParams{Since: since, Repository: req.Msg.Repository})
	}
	if err != nil {
		log.Printf("scoreboard: %v", err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("the server has a problem; its log says more"))
	}
	answer := &tadav1.GetScoreboardResponse{Days: days, LeastItems: leastItems, Providers: providers(use)}
	answer.Scores, answer.Rankings = score(rows)
	return connect.NewResponse(answer), nil
}
