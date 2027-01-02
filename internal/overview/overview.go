// Package overview answers the questions of the pages in web/ that no other
// service answers: which work items and runs there are, and what a gate stored
// about its result. It changes only what a person has seen. See README.md.
package overview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"connectrpc.com/connect"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
	"tada/internal/promotion"
	"tada/internal/rpc"
)

const (
	pageSize = 50
	// mostWaiting is the limit of each list in ListWaiting.
	mostWaiting = 100
	// maxReport is far more than the reports of the repositories of today have.
	// api reads the whole object, so it must have a limit.
	maxReport = 32 << 20
)

// API implements tada.v1.OverviewService. internal/auth refuses people without
// the right before it is called.
type API struct {
	Pool    *pgxpool.Pool
	Objects *s3.Client
	Bucket  string // agentrun.Bucket
}

// internal hides what went wrong from the client.
func internal(err error) error { return rpc.Internal("overview", err) }

// optional reads an id that can be empty.
func optional(id string) (pgtype.UUID, error) {
	if id == "" {
		return pgtype.UUID{}, nil
	}
	return required(id)
}

func required(id string) (pgtype.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return pgtype.UUID{}, connect.NewError(connect.CodeInvalidArgument, errors.New("the id is not valid"))
	}
	return pg.UUID(parsed), nil
}

func text(id pgtype.UUID) string {
	if !id.Valid {
		return ""
	}
	return uuid.UUID(id.Bytes).String()
}

func at(t pgtype.Timestamptz) *timestamppb.Timestamp {
	if !t.Valid {
		return nil
	}
	return timestamppb.New(t.Time)
}

// ListWorkItems implements tadav1connect.OverviewServiceHandler.
func (a API) ListWorkItems(ctx context.Context, req *connect.Request[tadav1.ListWorkItemsRequest]) (*connect.Response[tadav1.ListWorkItemsResponse], error) {
	before, err := optional(req.Msg.Before)
	if err != nil {
		return nil, err
	}
	rows, err := db.New(a.Pool).ListWorkItems(ctx, db.ListWorkItemsParams{Before: before, Count: pageSize + 1})
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.ListWorkItemsResponse{More: len(rows) > pageSize}
	for _, r := range rows[:min(len(rows), pageSize)] {
		answer.WorkItems = append(answer.WorkItems, &tadav1.WorkItemSummary{
			Id: text(r.ID), Repository: r.StagingName, Number: r.Number, Title: r.Title, State: r.State, SourceUrl: r.SourceUrl.String,
			CreatedAt: at(r.CreatedAt), Runs: r.Runs, LastRunId: text(r.LastRunID), LastRunStatus: r.LastRunStatus,
		})
	}
	if before.Valid {
		return connect.NewResponse(answer), nil
	}
	repositories, err := db.New(a.Pool).ListRepositoriesWithItems(ctx)
	if err != nil {
		return nil, internal(err)
	}
	for _, r := range repositories {
		answer.Repositories = append(answer.Repositories, &tadav1.RepositorySummary{Name: r.StagingName, Product: r.ProductName, OpenItems: r.OpenItems, DoneItems: r.DoneItems})
	}
	return connect.NewResponse(answer), nil
}

// ListRuns implements tadav1connect.OverviewServiceHandler.
func (a API) ListRuns(ctx context.Context, req *connect.Request[tadav1.ListRunsRequest]) (*connect.Response[tadav1.ListRunsResponse], error) {
	before, err := optional(req.Msg.Before)
	if err != nil {
		return nil, err
	}
	item, err := optional(req.Msg.WorkItemId)
	if err != nil {
		return nil, err
	}
	rows, err := db.New(a.Pool).ListRuns(ctx, db.ListRunsParams{Before: before, WorkItemID: item, Undecided: req.Msg.Undecided, Count: pageSize + 1})
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.ListRunsResponse{More: len(rows) > pageSize}
	for _, r := range rows[:min(len(rows), pageSize)] {
		answer.Runs = append(answer.Runs, &tadav1.RunSummary{
			Id: text(r.ID), WorkItemId: text(r.WorkItemID), Repository: r.StagingName, Title: r.Title, Status: r.Status, EndReason: r.EndReason.String,
			CreatedAt: at(r.CreatedAt), EndedAt: at(r.EndedAt), CostMicroeuro: r.CostMicroeuro, Change: r.Change, MadeUp: r.MadeUp,
		})
	}
	return connect.NewResponse(answer), nil
}

// ListWaiting implements tadav1connect.OverviewServiceHandler.
func (a API) ListWaiting(ctx context.Context, _ *connect.Request[tadav1.ListWaitingRequest]) (*connect.Response[tadav1.ListWaitingResponse], error) {
	answer := &tadav1.ListWaitingResponse{}
	for _, list := range []func(context.Context, *db.Queries, *tadav1.ListWaitingResponse) error{waitingRuns, a.waitingRequests, waitingChanges, waitingItems, closedItems} {
		if err := list(ctx, db.New(a.Pool), answer); err != nil {
			return nil, internal(err)
		}
	}
	return connect.NewResponse(answer), nil
}

func waitingRuns(ctx context.Context, q *db.Queries, answer *tadav1.ListWaitingResponse) error {
	rows, err := q.ListAskingRuns(ctx)
	answer.More = answer.More || len(rows) > mostWaiting
	for _, r := range rows[:min(len(rows), mostWaiting)] {
		answer.Runs = append(answer.Runs, &tadav1.RunToAnswer{
			RunId: text(r.ID), Repository: r.StagingName, Item: r.Item, ItemVersion: r.ItemVersion, Title: r.Title, Mode: r.Mode, Kind: r.Kind, Since: at(r.Since),
		})
	}
	return err
}

func (a API) waitingRequests(ctx context.Context, q *db.Queries, answer *tadav1.ListWaitingResponse) error {
	repositories, err := q.ListRepositoriesWithRequests(ctx)
	if err != nil {
		return err
	}
	for _, repository := range repositories {
		// Everybody who may call this may see all of it: internal/auth.
		open, err := backlog.Backlog{Pool: a.Pool}.Requests(ctx, backlog.Tada(), repository.ID.Bytes, true)
		if err != nil {
			return err
		}
		for _, r := range open {
			if r.Answer != "" && len(r.Waiting) == 0 {
				continue // taken back, and nothing waits for it
			}
			if len(answer.Requests) == mostWaiting {
				answer.More = true
				return nil
			}
			answer.Requests = append(answer.Requests, &tadav1.WaitingRequest{Repository: repository.StagingName, Request: backlog.RequestMessage(r)})
		}
	}
	return nil
}

func waitingChanges(ctx context.Context, q *db.Queries, answer *tadav1.ListWaitingResponse) error {
	rows, err := q.ListRuns(ctx, db.ListRunsParams{Undecided: true, Count: mostWaiting + 1})
	if err != nil {
		return err
	}
	answer.More = answer.More || len(rows) > mostWaiting
	for _, r := range rows[:min(len(rows), mostWaiting)] {
		if r.MadeUp {
			continue
		}
		change, err := promotion.Load(ctx, q, r.ID.Bytes)
		if err != nil {
			return fmt.Errorf("change of run %s: %w", text(r.ID), err)
		}
		if change.NeedsNobody() {
			continue
		}
		answer.Changes = append(answer.Changes, &tadav1.WaitingChange{
			RunId: text(r.ID), Repository: r.StagingName, Title: r.Title, Since: at(r.EndedAt), Problems: change.Stopped(), NeedsPerson: change.NeedsPerson,
		})
	}
	return nil
}

func waitingItems(ctx context.Context, q *db.Queries, answer *tadav1.ListWaitingResponse) error {
	rows, err := q.ListItemsForPerson(ctx, mostWaiting+1)
	if err != nil {
		return err
	}
	answer.More = answer.More || len(rows) > mostWaiting
	for _, r := range rows[:min(len(rows), mostWaiting)] {
		answer.Items = append(answer.Items, &tadav1.WaitingItem{Repository: r.StagingName, Number: r.Number, Title: r.Title, State: r.State, ForPerson: r.ForPerson, OpenQuestions: r.Questions})
	}
	drafts, err := q.CountDrafts(ctx)
	for _, r := range drafts {
		answer.Drafts = append(answer.Drafts, &tadav1.WaitingDrafts{Repository: r.StagingName, Drafts: r.Drafts})
	}
	return err
}

func closedItems(ctx context.Context, q *db.Queries, answer *tadav1.ListWaitingResponse) error {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return errors.New("nobody is logged in")
	}
	rows, err := q.ListClosedItems(ctx, db.ListClosedItemsParams{PersonID: pg.UUID(caller.ID), Count: mostWaiting + 1})
	answer.More = answer.More || len(rows) > mostWaiting
	for _, r := range rows[:min(len(rows), mostWaiting)] {
		answer.Closed = append(answer.Closed, &tadav1.ClosedItem{RunId: text(r.ID), Repository: r.StagingName, Number: r.Number, Title: r.Title, Reason: r.Reason, ClosedAt: at(r.EndedAt)})
	}
	return err
}

// AgreeNothingToDo implements tadav1connect.OverviewServiceHandler.
func (a API) AgreeNothingToDo(ctx context.Context, req *connect.Request[tadav1.AgreeNothingToDoRequest]) (*connect.Response[tadav1.AgreeNothingToDoResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := required(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	count, err := db.New(a.Pool).AgreeNothingToDo(ctx, db.AgreeNothingToDoParams{RunID: run, PersonID: pg.UUID(caller.ID)})
	if err != nil {
		return nil, internal(err)
	}
	if count == 0 {
		return nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("this item does not wait for your word: you have agreed already, somebody has opened it again, or somebody else started its run"))
	}
	return connect.NewResponse(&tadav1.AgreeNothingToDoResponse{}), nil
}

// GetGateEvidence implements tadav1connect.OverviewServiceHandler.
func (a API) GetGateEvidence(ctx context.Context, req *connect.Request[tadav1.GetGateEvidenceRequest]) (*connect.Response[tadav1.GetGateEvidenceResponse], error) {
	step, err := required(req.Msg.StepId)
	if err != nil {
		return nil, err
	}
	row, err := db.New(a.Pool).GetGateEvidence(ctx, db.GetGateEvidenceParams{StepID: step, Gate: req.Msg.Gate})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("this step has no result of such a gate"))
	}
	if err != nil {
		return nil, internal(err)
	}
	if row.SizeBytes > maxReport {
		return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("the evidence is too large to show: %d MB. It is in object storage as %s", row.SizeBytes>>20, row.ObjectKey))
	}
	report, err := a.read(ctx, row.ObjectKey, row.Sha256)
	if err != nil {
		return nil, internal(err)
	}
	result, err := resultOf(report, req.Msg.Gate)
	if err != nil {
		return nil, internal(fmt.Errorf("object %s: %w", row.ObjectKey, err))
	}
	c := cutter{left: maxAnswer}
	shown, err := json.Marshal(c.cut(result))
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.GetGateEvidenceResponse{ResultJson: string(shown), Cut: c.did}), nil
}

// read gets an object and checks that it is the one that was stored.
func (a API) read(ctx context.Context, key, sum string) ([]byte, error) {
	object, err := a.Objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(a.Bucket), Key: aws.String(key)})
	if err != nil {
		return nil, fmt.Errorf("object %s: %w", key, err)
	}
	defer func() { _ = object.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(object.Body, maxReport+1))
	if err != nil {
		return nil, fmt.Errorf("object %s: %w", key, err)
	}
	if got := sha256.Sum256(data); hex.EncodeToString(got[:]) != sum {
		return nil, fmt.Errorf("the object %s is not the one that was stored", key)
	}
	return data, nil
}
