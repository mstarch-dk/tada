package planning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
	"tada/internal/rpc"
)

const mostTied = 50 // questions for one item

// API implements tada.v1.PlanningService in api. It stores a question and reads
// the answer; orchestrator-worker asks the model. internal/auth checks the role of
// the caller before it is called. Nothing here changes an item.
type API struct{ Backlog backlog.Backlog }

func refuse(code connect.Code, format string, args ...any) error {
	return connect.NewError(code, fmt.Errorf(format, args...))
}

// failed makes the error for the client.
func failed(err error) error {
	switch {
	case errors.Is(err, backlog.ErrNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, backlog.ErrInvalid):
		return connect.NewError(connect.CodeInvalidArgument, err)
	case errors.Is(err, backlog.ErrForbidden):
		return connect.NewError(connect.CodePermissionDenied, err)
	}
	return rpc.Internal("planning", err)
}

func (a API) in(ctx context.Context, name string) (auth.Caller, backlog.Actor, pgtype.UUID, error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return caller, backlog.Actor{}, pgtype.UUID{}, refuse(connect.CodeUnauthenticated, "who are you?")
	}
	actor := backlog.Person(caller)
	repository, err := a.Backlog.Repository(ctx, actor, name)
	if err != nil {
		return caller, actor, pgtype.UUID{}, failed(err)
	}
	return caller, actor, pg.UUID(repository.ID), nil
}

// GetCriteriaOffer implements tadav1connect.PlanningServiceHandler.
func (a API) GetCriteriaOffer(ctx context.Context, req *connect.Request[tadav1.GetCriteriaOfferRequest]) (*connect.Response[tadav1.GetCriteriaOfferResponse], error) {
	_, _, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return nil, err
	}
	o, err := offerFor(ctx, db.New(a.Backlog.Pool), repository, Role, costLimit)
	if err != nil {
		return nil, failed(err)
	}
	return connect.NewResponse(&tadav1.GetCriteriaOfferResponse{
		Obstacle: o.obstacle, Model: o.model, HighestCostMicroeuro: costLimit, SpentMicroeuro: o.spent, LimitMicroeuro: o.limit,
	}), nil
}

// ProposeCriteria implements tadav1connect.PlanningServiceHandler.
func (a API) ProposeCriteria(ctx context.Context, req *connect.Request[tadav1.ProposeCriteriaRequest]) (*connect.Response[tadav1.ProposeCriteriaResponse], error) {
	m := req.Msg
	caller, actor, repository, err := a.in(ctx, m.Repository)
	if err != nil {
		return nil, err
	}
	in, item := given{Title: m.Title, Description: m.Description, Criteria: m.Criteria}, uuid.Nil
	parent := m.Parent
	if m.Number != "" {
		d, err := a.item(ctx, actor, repository, m.Number)
		if err != nil {
			return nil, failed(err)
		}
		item, parent = d.ID, d.Parent
		in = given{Title: d.Title, Description: d.Body}
		for _, c := range d.AcceptanceCriteria {
			in.Criteria = append(in.Criteria, c.Text)
		}
	}
	if strings.TrimSpace(in.Title+in.Description) == "" {
		return nil, refuse(connect.CodeInvalidArgument, "write a title or a description first: the model reads nothing else")
	}
	if parent != "" {
		d, err := a.item(ctx, actor, repository, parent)
		if err != nil {
			return nil, failed(err)
		}
		in.Parent = d.Title + "\n\n" + d.Body
	}
	in = in.cut()
	texts, err := json.Marshal(in)
	if err != nil {
		return nil, failed(err)
	}
	var id pgtype.UUID
	err = pgx.BeginFunc(ctx, a.Backlog.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		o, err := offerFor(ctx, q, repository, Role, costLimit)
		if err != nil {
			return err
		}
		if o.obstacle != "" {
			return refuse(connect.CodeFailedPrecondition, "%s", o.obstacle)
		}
		if id, err = begin(ctx, q, repository, pg.MaybeUUID(item), kind, costLimit); err != nil {
			return err
		}
		return q.AskForCriteria(ctx, db.AskForCriteriaParams{PlanningID: id, PersonID: pg.UUID(caller.ID), Given: texts})
	})
	if refused := (*pgconn.PgError)(nil); errors.As(err, &refused) && refused.ConstraintName == "one_open_question" {
		return nil, refuse(connect.CodeResourceExhausted, "the model still works on your last question. Wait for its answer")
	}
	if err != nil {
		return nil, failed(err)
	}
	return connect.NewResponse(&tadav1.ProposeCriteriaResponse{Id: uuid.UUID(id.Bytes).String()}), nil
}

func (a API) item(ctx context.Context, actor backlog.Actor, repository pgtype.UUID, number string) (backlog.Details, error) {
	id, err := a.Backlog.Find(ctx, actor, repository.Bytes, number)
	if err != nil {
		return backlog.Details{}, err
	}
	return a.Backlog.Get(ctx, actor, id)
}

// GetCriteriaProposals implements tadav1connect.PlanningServiceHandler.
func (a API) GetCriteriaProposals(ctx context.Context, req *connect.Request[tadav1.GetCriteriaProposalsRequest]) (*connect.Response[tadav1.GetCriteriaProposalsResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	id, err := uuid.Parse(req.Msg.Id)
	if !ok || err != nil {
		return nil, refuse(connect.CodeInvalidArgument, "%q is not the id of a question", req.Msg.Id)
	}
	q := db.New(a.Backlog.Pool)
	row, err := q.GetCriteriaQuestion(ctx, db.GetCriteriaQuestionParams{PlanningID: pg.UUID(id), PersonID: pg.UUID(caller.ID)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, refuse(connect.CodeNotFound, "you have not asked this, or it was more than a day ago")
	}
	if err != nil {
		return nil, failed(err)
	}
	answer := &tadav1.GetCriteriaProposalsResponse{Done: row.EndedAt.Valid, Problem: row.Problem.String}
	if !answer.Done {
		return connect.NewResponse(answer), nil
	}
	if answer.CostMicroeuro, err = q.GetCostOfPlanning(ctx, pg.UUID(id)); err != nil {
		return nil, failed(err)
	}
	if row.Answer != nil {
		var found proposed
		if err := json.Unmarshal(row.Answer, &found); err != nil {
			return nil, failed(err)
		}
		answer.Questions, answer.Shortened = found.Questions, found.Shortened
		for _, p := range found.Proposals {
			answer.Proposals = append(answer.Proposals, &tadav1.CriterionProposal{Criterion: p.Criterion, Check: p.Check})
		}
	}
	return connect.NewResponse(answer), nil
}

// TiePlanningToItem implements tadav1connect.PlanningServiceHandler.
func (a API) TiePlanningToItem(ctx context.Context, req *connect.Request[tadav1.TiePlanningToItemRequest]) (*connect.Response[tadav1.TiePlanningToItemResponse], error) {
	caller, actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return nil, err
	}
	work, err := ids(req.Msg.Ids)
	if err != nil || len(work) > mostTied {
		return nil, refuse(connect.CodeInvalidArgument, "name up to %d questions by their ids", mostTied)
	}
	item, err := a.Backlog.Find(ctx, actor, repository.Bytes, req.Msg.Number)
	if err != nil {
		return nil, failed(err)
	}
	if err := tie(ctx, db.New(a.Backlog.Pool), caller.ID, item, work); err != nil {
		return nil, failed(err)
	}
	return connect.NewResponse(&tadav1.TiePlanningToItemResponse{}), nil
}

func ids(texts []string) (list []uuid.UUID, err error) {
	for _, text := range texts {
		id, err := uuid.Parse(text)
		if err != nil {
			return nil, err
		}
		list = append(list, id)
	}
	return list, nil
}
