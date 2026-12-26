package bugfix

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
)

// The longest message to an agent and reason for an interrupt.
const (
	messageBytes = 64 << 10
	reasonBytes  = 2000
)

// SendMessage implements tadav1connect.RunServiceHandler. api cannot reach the
// sandbox, so it stores the message, and the worker that follows the agent
// gives it to it. The agent gets it without what a person cannot see.
func (a API) SendMessage(ctx context.Context, req *connect.Request[tadav1.SendMessageRequest]) (*connect.Response[tadav1.SendMessageResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := parseID(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	text := req.Msg.Text
	switch {
	case strings.TrimSpace(text) == "" || len(text) > messageBytes:
		return nil, invalid("a message needs a text of at most 64 KB")
	case strings.ContainsRune(text, 0):
		return nil, invalid("the text contains a zero byte")
	}
	cleaned, hidden := clean(text)
	if strings.TrimSpace(cleaned) == "" {
		return nil, invalid("the message has nothing that a person can see")
	}
	var step uuid.UUID
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		agent, err := workingAgent(ctx, q, run)
		if err != nil {
			return err
		}
		if agent.InterruptRequested {
			return connect.NewError(connect.CodeFailedPrecondition, errors.New("the agent of this run has been told to stop, so it gets no message"))
		}
		step = agent.ID.Bytes
		if err := q.CreateRunMessage(ctx, db.CreateRunMessageParams{StepID: agent.ID, PersonID: pg.UUID(caller.ID), Text: cleaned}); err != nil {
			return err
		}
		// Without the text: the audit log outlives transcripts (ADR-0027).
		return event(ctx, q, auth.RunSteered, caller.ID, run, agent, map[string]any{
			"step_id": step, "how": "message", "characters": len([]rune(cleaned)), "hidden_characters": hidden.Count,
		})
	})
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.SendMessageResponse{StepId: step.String(), HiddenText: hiddenIn("", text)}), nil
}

// InterruptRun implements tadav1connect.RunServiceHandler. The worker that
// follows the agent reads the request and stops it.
func (a API) InterruptRun(ctx context.Context, req *connect.Request[tadav1.InterruptRunRequest]) (*connect.Response[tadav1.InterruptRunResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := parseID(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(req.Msg.Reason)
	if len(reason) > reasonBytes || strings.ContainsRune(reason, 0) {
		return nil, invalid("the reason can have at most 2000 bytes and no zero byte")
	}
	var step uuid.UUID
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		agent, err := workingAgent(ctx, q, run)
		if err != nil {
			return err
		}
		step = agent.ID.Bytes
		if agent.InterruptRequested {
			return nil // asked already, and recorded then
		}
		if count, err := q.RequestInterrupt(ctx, agent.ID); err != nil {
			return err
		} else if count == 0 {
			return connect.NewError(connect.CodeFailedPrecondition, errors.New("the agent of this run has just ended"))
		}
		return event(ctx, q, "run.interrupted", caller.ID, run, agent, map[string]any{"step_id": step, "reason": shorten(reason, reasonBytes)})
	})
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.InterruptRunResponse{StepId: step.String()}), nil
}

func workingAgent(ctx context.Context, q *db.Queries, run uuid.UUID) (db.FindWorkingAgentRow, error) {
	agent, err := q.FindWorkingAgent(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		if _, err := q.IsRunActive(ctx, pg.UUID(run)); errors.Is(err, pgx.ErrNoRows) {
			return agent, connect.NewError(connect.CodeNotFound, errors.New("there is no such run"))
		}
		return agent, connect.NewError(connect.CodeFailedPrecondition,
			errors.New("no agent works in this run now: the run waits, a gate works, or it has ended"))
	}
	return agent, err
}

func event(ctx context.Context, q *db.Queries, kind string, person, run uuid.UUID, agent db.FindWorkingAgentRow, data map[string]any) error {
	about, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{
		Type: kind, Service: "api", PersonID: pg.UUID(person), RepositoryID: agent.RepositoryID,
		WorkItemID: agent.WorkItemID, RunID: pg.UUID(run), Data: about,
	})
}
