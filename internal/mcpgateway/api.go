package mcpgateway

import (
	"context"
	"errors"
	"log"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// API implements tada.v1.ToolService in api. internal/auth checks the role before
// it is called.
type API struct{ Pool *pgxpool.Pool }

// ListTools implements tadav1connect.ToolServiceHandler.
func (a API) ListTools(ctx context.Context, _ *connect.Request[tadav1.ListToolsRequest]) (*connect.Response[tadav1.ListToolsResponse], error) {
	rows, err := db.New(a.Pool).ListTools(ctx)
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.ListToolsResponse{}
	for _, r := range rows {
		t := &tadav1.Tool{Server: r.Server, Name: r.Tool, OfferedSince: timestamppb.New(r.OfferedAt.Time), ApprovedBy: r.ApprovedBy.String}
		if r.OfferedSha256.Valid {
			t.Offered = &tadav1.ToolDefinition{Sha256: r.OfferedSha256.String, Json: string(r.Offered)}
		}
		if r.ApprovedSha256.Valid {
			t.Approved = &tadav1.ToolDefinition{Sha256: r.ApprovedSha256.String, Json: string(r.Approved)}
			t.ApprovedAt = timestamppb.New(r.ApprovedAt.Time)
		}
		answer.Tools = append(answer.Tools, t)
	}
	return connect.NewResponse(answer), nil
}

// ApproveTool implements tadav1connect.ToolServiceHandler.
func (a API) ApproveTool(ctx context.Context, req *connect.Request[tadav1.ApproveToolRequest]) (*connect.Response[tadav1.ApproveToolResponse], error) {
	m := req.Msg
	err := a.change(ctx, "tool.approved", map[string]any{"server": m.Server, "tool": m.Name, "sha256": m.Sha256}, func(q *db.Queries, person pgtype.UUID) error {
		rows, err := q.ApproveTool(ctx, db.ApproveToolParams{PersonID: person, Server: m.Server, Tool: m.Name, Sha256: m.Sha256})
		if err == nil && rows != 1 {
			return connect.NewError(connect.CodeFailedPrecondition, errors.New("the server does not offer this tool with this definition now; look at it again"))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&tadav1.ApproveToolResponse{}), nil
}

// BlockTool implements tadav1connect.ToolServiceHandler.
func (a API) BlockTool(ctx context.Context, req *connect.Request[tadav1.BlockToolRequest]) (*connect.Response[tadav1.BlockToolResponse], error) {
	m := req.Msg
	if m.Reason == "" || len(m.Reason) > 1000 {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("a reason is needed, of at most 1000 bytes"))
	}
	err := a.change(ctx, "tool.blocked", map[string]any{"server": m.Server, "tool": m.Name, "reason": m.Reason}, func(q *db.Queries, _ pgtype.UUID) error {
		rows, err := q.BlockTool(ctx, db.BlockToolParams{Server: m.Server, Tool: m.Name})
		if err == nil && rows != 1 {
			return connect.NewError(connect.CodeNotFound, errors.New("no approved tool has this name"))
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&tadav1.BlockToolResponse{}), nil
}

// change does something together with its entry in the audit log.
func (a API) change(ctx context.Context, event string, about map[string]any, do func(*db.Queries, pgtype.UUID) error) error {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	err := pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q, person := db.New(tx), pgUUID(caller.ID)
		if err := do(q, person); err != nil {
			return err
		}
		return writeEvent(ctx, q, event, "api", person, about)
	})
	if err != nil && connect.CodeOf(err) == connect.CodeUnknown {
		return internal(err)
	}
	return err
}

func internal(err error) error {
	log.Printf("tools: %v", err)
	return connect.NewError(connect.CodeInternal, errors.New("the server has a problem; its log says more"))
}
