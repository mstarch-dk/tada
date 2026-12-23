// Package overview answers the questions of the pages in web/ that no other
// service answers: which work items and runs there are, and what a gate stored
// about its result. It changes nothing. See README.md.
package overview

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"

	"connectrpc.com/connect"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

const (
	pageSize = 50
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
func internal(err error) error {
	log.Printf("overview: %v", err)
	return connect.NewError(connect.CodeInternal, errors.New("the server has a problem; its log says more"))
}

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
	return pgtype.UUID{Bytes: parsed, Valid: true}, nil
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
