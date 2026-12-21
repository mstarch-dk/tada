package recordeddata

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/executor"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// maxEvents in one answer. An event has about 3000 characters at most.
const maxEvents = 5000

// API implements tada.v1.TranscriptService. internal/auth refuses people
// without a role before it is called; the rule of the repository can want more.
type API struct{ Pool *pgxpool.Pool }

// GetTranscript implements tadav1connect.TranscriptServiceHandler. The entry in
// the audit log is committed before anything is returned: nobody reads without it.
func (a API) GetTranscript(ctx context.Context, req *connect.Request[tadav1.GetTranscriptRequest]) (*connect.Response[tadav1.GetTranscriptResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := uuid.Parse(req.Msg.RunId)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the id of the run is not valid"))
	}
	answer := &tadav1.GetTranscriptResponse{}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		return read(ctx, db.New(tx), caller, pgtype.UUID{Bytes: run, Valid: true}, answer)
	})
	if err != nil {
		if connect.CodeOf(err) != connect.CodeUnknown {
			return nil, err
		}
		log.Printf("transcripts: %v", err)
		return nil, connect.NewError(connect.CodeInternal, errors.New("the server has a problem; its log says more"))
	}
	return connect.NewResponse(answer), nil
}

func read(ctx context.Context, q *db.Queries, caller auth.Caller, run pgtype.UUID, answer *tadav1.GetTranscriptResponse) error {
	rule, err := q.GetTranscriptRule(ctx, run)
	if errors.Is(err, pgx.ErrNoRows) {
		return connect.NewError(connect.CodeNotFound, errors.New("there is no such run; perhaps its time is over"))
	}
	if err != nil {
		return err
	}
	if err := caller.Needs(auth.Role(rule.TranscriptRole), "read the transcripts of this repository"); err != nil {
		return err
	}
	if rule.TranscriptDeletedAt.Valid {
		return connect.NewError(connect.CodeNotFound, fmt.Errorf("the transcript was deleted on %s, because its time was over", rule.TranscriptDeletedAt.Time.Format(time.DateOnly)))
	}
	rows, err := q.ListTranscript(ctx, db.ListTranscriptParams{RunID: run, Most: maxEvents + 1})
	if err != nil {
		return err
	}
	if len(rows) > maxEvents {
		rows, answer.Cut = rows[:maxEvents], true
	}
	for _, row := range rows {
		var event executor.Event
		if err := json.Unmarshal(row.Data, &event); err != nil {
			return err
		}
		answer.Events = append(answer.Events, &tadav1.TranscriptEvent{
			Step: row.Name, Attempt: row.Attempt, Number: row.Number, Type: row.Type,
			OccurredAt: timestamppb.New(row.OccurredAt.Time), Tool: event.Tool, Text: event.Text, Failed: event.Failed,
		})
	}
	about, err := json.Marshal(map[string]any{"events": len(rows)})
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{
		Type: "transcript.read", Service: "api", PersonID: pgtype.UUID{Bytes: caller.ID, Valid: true},
		RepositoryID: rule.RepositoryID, WorkItemID: rule.WorkItemID, RunID: run, Data: about,
	})
}
