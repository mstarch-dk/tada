package agentrun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/executor"
	"tada/internal/gen/db"
	"tada/internal/modelgateway"
)

// Bucket has the patches.
const Bucket = "artifacts"

// Store remembers attempts. The workers share it.
type Store interface {
	// Begin returns what is known about a step, and creates it if it is new.
	// The step must be running or already ended by End.
	Begin(ctx context.Context, step uuid.UUID, executor string) (Record, error)
	Get(ctx context.Context, step uuid.UUID) (Record, error)
	// Created remembers that the sandbox was made, and returns the first time
	// that it was called.
	Created(ctx context.Context, step uuid.UUID) (time.Time, error)
	// Manifest keeps the first one.
	Manifest(ctx context.Context, step uuid.UUID, m Manifest) error
	// Append stores events together with the new position. It fails with
	// ErrMoved if the position is no longer after.
	Append(ctx context.Context, step uuid.UUID, after string, batch executor.Batch) error
	// LastCall is that of model-gateway and not of the agent.
	LastCall(ctx context.Context, step uuid.UUID) (Call, error)
	// Interrupt fails with ErrNotRunning if the attempt has ended.
	Interrupt(ctx context.Context, step uuid.UUID) error
	// Messages returns those from people that the agent has not got, oldest
	// first. api stores them.
	Messages(ctx context.Context, step uuid.UUID) ([]Message, error)
	// Delivered remembers that the agent has got a message.
	Delivered(ctx context.Context, message uuid.UUID) error
	// End stores the result and ends the step. The first one counts, and is
	// returned.
	End(ctx context.Context, step uuid.UUID, result Result) (Outcome, error)
	// Active says whether the step may have a sandbox.
	Active(ctx context.Context, step uuid.UUID) (bool, error)
}

// ErrMoved means that another worker follows the same agent.
var ErrMoved = errors.New("another worker has stored these events")

// Record is what the store knows about an attempt.
type Record struct {
	Executor  string
	Position  string    // of the last event that was stored; empty for none
	Created   time.Time // of the sandbox; zero for none
	Progress  time.Time // when the last event was stored
	Interrupt bool      // a person wants it to stop
	Ended     bool
	Outcome   Outcome // if it ended
}

// Manifest is what decided how an agent behaved.
type Manifest struct {
	Tada, Executor, ExecutorVersion, Model, GatewayMode, DataLevel string
	Image, Environment, Prompt, Agents                             string // hashes; Agents is empty without AGENTS.md
	Tools                                                          map[string]string
	Definitions                                                    []Definition
}

// Definition is one that a run used. Its text is that with the hash.
type Definition struct {
	Kind   string `json:"kind"` // agent, gate, pipeline or prompt
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
	// Version of platform-config that has it; 0 if none does, so that only the
	// version of tada says where it comes from.
	Version int `json:"version,omitempty"`
}

// Message is what a person tells an agent while it works.
type Message struct {
	ID   uuid.UUID
	Text string
}

// Call is the end of a model call.
type Call struct{ Stop string }

// Result is an outcome with its patch.
type Result struct {
	Outcome Outcome
	Patch   []byte
	File    string // of an Output, whose agent has no patch
	Tool    string // Attempt.OutputTool, the same
}

// Postgres is the Store of the service, with its objects in S3.
type Postgres struct {
	Pool    *pgxpool.Pool
	Objects *s3.Client
}

var _ Store = Postgres{}

// Begin implements Store.
func (p Postgres) Begin(ctx context.Context, step uuid.UUID, name string) (Record, error) {
	if err := db.New(p.Pool).CreateAgentRun(ctx, db.CreateAgentRunParams{StepID: pgUUID(step), Executor: name}); err != nil {
		return Record{}, fmt.Errorf("step %s: %w", step, err)
	}
	row, record, err := p.get(ctx, step)
	if err == nil && !record.Ended && row.StepStatus != "running" {
		err = fmt.Errorf("the step %s has the status %s", step, row.StepStatus)
	}
	return record, err
}

// Get implements Store.
func (p Postgres) Get(ctx context.Context, step uuid.UUID) (Record, error) {
	_, record, err := p.get(ctx, step)
	return record, err
}

func (p Postgres) get(ctx context.Context, step uuid.UUID) (db.GetAgentRunRow, Record, error) {
	row, err := db.New(p.Pool).GetAgentRun(ctx, pgUUID(step))
	if errors.Is(err, pgx.ErrNoRows) {
		return row, Record{}, ErrNotRunning
	}
	return row, Record{
		Executor: row.Executor, Position: row.Position, Created: row.SandboxCreatedAt.Time, Progress: row.ProgressAt.Time,
		Interrupt: row.InterruptRequestedAt.Valid, Ended: row.Reason.Valid,
		Outcome: Outcome{Reason: Reason(row.Reason.String), Detail: row.Detail.String, Patch: row.PatchKey.String, Ended: row.EndedWith.String},
	}, err
}

// Created implements Store.
func (p Postgres) Created(ctx context.Context, step uuid.UUID) (time.Time, error) {
	if err := db.New(p.Pool).SetSandboxCreated(ctx, pgUUID(step)); err != nil {
		return time.Time{}, err
	}
	record, err := p.Get(ctx, step)
	return record.Created, err
}

// Manifest implements Store.
func (p Postgres) Manifest(ctx context.Context, step uuid.UUID, m Manifest) error {
	tools, err := json.Marshal(m.Tools)
	if err != nil {
		return err
	}
	definitions, err := json.Marshal(append([]Definition{}, m.Definitions...)) // never null
	if err != nil {
		return err
	}
	return db.New(p.Pool).CreateRunManifest(ctx, db.CreateRunManifestParams{
		StepID: pgUUID(step), TadaVersion: m.Tada, Executor: m.Executor, ExecutorVersion: m.ExecutorVersion,
		Model: m.Model, GatewayMode: m.GatewayMode, DataLevel: m.DataLevel,
		ImageDigest: m.Image, EnvironmentSha256: m.Environment, PromptSha256: m.Prompt,
		AgentsMdSha256: pgtype.Text{String: m.Agents, Valid: m.Agents != ""}, ToolVersions: tools, Definitions: definitions,
	})
}

// Append implements Store. The object comes first: one that nobody refers to
// does no harm, and the next try writes the same one.
func (p Postgres) Append(ctx context.Context, step uuid.UUID, after string, batch executor.Batch) error {
	var lines bytes.Buffer
	for _, raw := range batch.Raw {
		lines.Write(raw)
		lines.WriteByte('\n')
	}
	sum := hash(lines.Bytes())
	key := fmt.Sprintf("%s/agent-events/%s.jsonl", step, hash([]byte(after+"\n"+sum)))
	if err := p.put(ctx, modelgateway.Bucket, key, "application/jsonl", lines.Bytes()); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.AdvanceAgentRun(ctx, db.AdvanceAgentRunParams{
			Next: batch.Next, Added: int64(len(batch.Events)), StepID: pgUUID(step), After: after,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMoved
		}
		if err != nil {
			return err
		}
		rows := make([]db.CreateAgentEventsParams, len(batch.Events))
		for i, event := range batch.Events {
			data, err := json.Marshal(event)
			if err != nil {
				return err
			}
			rows[i] = db.CreateAgentEventsParams{
				StepID: pgUUID(step), Number: count - int64(len(batch.Events)) + int64(i) + 1, Type: string(event.Type),
				OccurredAt: pgtype.Timestamptz{Time: event.Time, Valid: true}, Data: data,
			}
		}
		if _, err := q.CreateAgentEvents(ctx, rows); err != nil {
			return err
		}
		return q.CreateRecordedActivity(ctx, db.CreateRecordedActivityParams{
			StepID: pgUUID(step), Kind: "agent_events", ObjectKey: key, Sha256: sum, SizeBytes: int64(lines.Len()),
		})
	})
}

// LastCall implements Store.
func (p Postgres) LastCall(ctx context.Context, step uuid.UUID) (Call, error) {
	row, err := db.New(p.Pool).GetLastModelCall(ctx, pgUUID(step))
	if errors.Is(err, pgx.ErrNoRows) {
		return Call{}, nil
	}
	return Call{Stop: row.StopReason.String}, err
}

// Interrupt implements Store.
func (p Postgres) Interrupt(ctx context.Context, step uuid.UUID) error {
	count, err := db.New(p.Pool).RequestInterrupt(ctx, pgUUID(step))
	if err == nil && count == 0 {
		err = ErrNotRunning
	}
	return err
}

// Messages implements Store.
func (p Postgres) Messages(ctx context.Context, step uuid.UUID) ([]Message, error) {
	rows, err := db.New(p.Pool).ListUndeliveredMessages(ctx, pgUUID(step))
	messages := make([]Message, len(rows))
	for i, row := range rows {
		messages[i] = Message{ID: row.ID.Bytes, Text: row.Text}
	}
	return messages, err
}

// Delivered implements Store.
func (p Postgres) Delivered(ctx context.Context, message uuid.UUID) error {
	return db.New(p.Pool).SetMessageDelivered(ctx, pgUUID(message))
}

// End implements Store.
func (p Postgres) End(ctx context.Context, step uuid.UUID, result Result) (Outcome, error) {
	sum := hash(result.Patch)
	key := fmt.Sprintf("%s/patch/%s.patch", step, sum)
	if len(result.Patch) > 0 {
		if err := p.put(ctx, Bucket, key, "text/x-diff", result.Patch); err != nil {
			return Outcome{}, err
		}
	}
	detail := shorten(result.Outcome.Detail)
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// Holds the row, so that only one worker makes an artifact.
		if reason, err := q.LockAgentRun(ctx, pgUUID(step)); err != nil || reason.Valid {
			return err
		}
		var patch pgtype.UUID
		if len(result.Patch) > 0 {
			var err error
			if patch, err = q.CreateArtifact(ctx, db.CreateArtifactParams{
				StepID: pgUUID(step), Type: "patch", ObjectKey: key, Sha256: sum, SizeBytes: int64(len(result.Patch)),
			}); err != nil {
				return err
			}
		}
		if err := q.EndAgentRun(ctx, db.EndAgentRunParams{
			StepID: pgUUID(step), Reason: pgtype.Text{String: string(result.Outcome.Reason), Valid: true}, Detail: detail, PatchArtifactID: patch,
			OutputFile: pgtype.Text{String: result.File, Valid: result.File != ""}, OutputTool: pgtype.Text{String: result.Tool, Valid: result.Tool != ""},
			EndedWith: pgtype.Text{String: result.Outcome.Ended, Valid: result.Outcome.Ended != ""},
		}); err != nil {
			return err
		}
		status := "failed"
		switch result.Outcome.Reason {
		case Finished:
			status = "succeeded"
		case Interrupted:
			status = "stopped"
		}
		reason := detail
		if reason.Valid {
			reason = shorten(string(result.Outcome.Reason) + ": " + detail.String)
		}
		return q.EndStep(ctx, db.EndStepParams{ID: pgUUID(step), Status: status, EndReason: reason})
	})
	if err != nil {
		return Outcome{}, err
	}
	record, err := p.Get(ctx, step)
	return record.Outcome, err
}

// Active implements Store.
func (p Postgres) Active(ctx context.Context, step uuid.UUID) (bool, error) {
	return db.New(p.Pool).IsStepRunning(ctx, pgUUID(step))
}

func (p Postgres) put(ctx context.Context, bucket, key, kind string, data []byte) error {
	_, err := p.Objects.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket), Key: aws.String(key), Body: bytes.NewReader(data), ContentType: aws.String(kind),
	})
	return err
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// shorten fits a text that can come from an agent into a column.
func shorten(s string) pgtype.Text {
	s = strings.ReplaceAll(strings.ToValidUTF8(modelgateway.Redact(s, nil), "\uFFFD"), "\x00", "")
	if runes := []rune(s); len(runes) > 2000 {
		s = string(runes[:1999]) + "…"
	}
	return pgtype.Text{String: s, Valid: s != ""}
}
