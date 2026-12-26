package modelgateway

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
)

// Run is what the database says about the run that calls.
type Run struct {
	Active       bool
	Level        string
	Limit, Spent int64 // millionths of a euro
	// The same for the step, whose limit is never above that of the run.
	StepCostLimit, SpentByStep int64
	// Calls that the step has made, and how many an agent may make in one.
	Calls, StepLimit int64
}

// Call is a model call before it is sent.
type Call struct {
	Provider, Endpoint, Model string
	Version                   string // of the model, or empty if the provider does not say
	Settings                  []byte // as sent, in JSON
	Highest                   int64  // counts as spent until the call has ended
}

// Result is how a call ended.
type Result struct {
	Err     string // empty if it succeeded
	Retries int
	Usage   Usage
	Cost    int64
	// Stop says why the model ended its answer, such as StopCutOff.
	Stop string
}

// Values of model_calls.stop_reason that tada acts on.
const (
	// StopCutOff means that the answer reached its limit on tokens. The agent
	// notices only if a call of a tool was cut off, see checkCalls.
	StopCutOff = "max_tokens"
	// StopBudget means that the call was refused, because the run has no money
	// left for it.
	StopBudget = "over_budget"
	// StopStepBudget is the same for the money of the step.
	StopStepBudget = "over_step_budget"
	// StopSteps means that the call was refused, because the agent did not stop
	// at its limit on steps.
	StopSteps = "over_steps"
	// StopRepeated means that the request was not sent, because it got the answer
	// of an equal call that was already paid for.
	StopRepeated = "repeated"
)

var errUnknownRun = errors.New("the run or the step does not exist")

// Store keeps the calls.
type Store interface {
	// Begin asks decide whether the run may make a call, and records it. With an
	// error from decide, it records a refused call and returns that error. No
	// other call of the same run is decided at the same time.
	Begin(ctx context.Context, runID, stepID uuid.UUID, decide func(Run) (Call, error)) (uuid.UUID, error)
	Finish(ctx context.Context, id uuid.UUID, r Result) error
	// Record notes where a request or an answer is stored.
	Record(ctx context.Context, stepID, callID uuid.UUID, o Object) error
	// Recorded finds the answer to a request with this hash in recordedRun, if
	// that run is of the same repository as runID. Otherwise: errNotRecorded.
	Recorded(ctx context.Context, runID, recordedRun uuid.UUID, match string) (Object, error)
}

// Object is a recorded request or answer in object storage.
type Object struct {
	Kind, Key string
	SHA256    string
	Size      int64
	Match     string // only for a request: what it is found by, see matchHash
}

// Postgres is the Store of the service.
type Postgres struct{ Pool *pgxpool.Pool }

// Begin implements Store.
func (p Postgres) Begin(ctx context.Context, runID, stepID uuid.UUID, decide func(Run) (Call, error)) (uuid.UUID, error) {
	var id pgtype.UUID
	var refused error
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.LockRunForModelCall(ctx, db.LockRunForModelCallParams{StepID: pgUUID(stepID), RunID: pgUUID(runID)})
		if errors.Is(err, pgx.ErrNoRows) {
			return errUnknownRun
		}
		if err != nil {
			return err
		}
		// A statement of its own after the lock, so that it sees the calls of
		// whoever had the lock before.
		spent, err := q.GetSpentByRun(ctx, db.GetSpentByRunParams{StepID: pgUUID(stepID), RunID: pgUUID(runID)})
		if err != nil {
			return err
		}
		var call Call
		call, refused = decide(Run{
			Active: row.Active, Level: row.DataLevel, Limit: row.CostLimitMicroeuro, Spent: spent.Microeuro,
			StepCostLimit: row.StepCostLimitMicroeuro, SpentByStep: spent.MicroeuroOfStep,
			Calls: spent.CallsOfStep, StepLimit: int64(row.StepLimit),
		})
		params := db.CreateModelCallParams{
			StepID: pgUUID(stepID), Provider: call.Provider, Endpoint: call.Endpoint, Model: call.Model, ModelVersion: call.Version,
			Status: "pending", CostMicroeuro: call.Highest, Settings: call.Settings,
		}
		if refused != nil {
			params.Status, params.CostMicroeuro, params.Error = "refused", 0, pgText(refused.Error())
			if r := (refusal{}); errors.As(refused, &r) && r.stop != "" {
				params.StopReason = pgText(r.stop)
			}
		}
		if params.Settings == nil {
			params.Settings = []byte("{}")
		}
		id, err = q.CreateModelCall(ctx, params)
		return err
	})
	if err != nil {
		return uuid.Nil, err
	}
	return id.Bytes, refused
}

// Finish implements Store.
func (p Postgres) Finish(ctx context.Context, id uuid.UUID, r Result) error {
	params := db.FinishModelCallParams{
		ID: pgUUID(id), Status: "succeeded", Retries: int32(r.Retries),
		InputTokens: r.Usage.Input, OutputTokens: r.Usage.Output,
		CacheReadTokens: r.Usage.CacheRead, CacheWriteTokens: r.Usage.CacheWrite, CostMicroeuro: r.Cost,
		StopReason: pgtype.Text{String: shortReason(r.Stop), Valid: r.Stop != ""},
	}
	if r.Err != "" {
		params.Status, params.Error = "failed", pgText(r.Err)
	}
	rows, err := db.New(p.Pool).FinishModelCall(ctx, params)
	if err == nil && rows != 1 {
		return errors.New("the call is not pending")
	}
	return err
}

// shortReason fits the column; the text comes from the provider.
func shortReason(s string) string {
	s = clean(s)
	return strings.ToValidUTF8(s[:min(len(s), 100)], "")
}

// Record implements Store.
func (p Postgres) Record(ctx context.Context, stepID, callID uuid.UUID, o Object) error {
	return db.New(p.Pool).CreateRecordedActivity(ctx, db.CreateRecordedActivityParams{
		StepID: pgUUID(stepID), ModelCallID: pgUUID(callID), Kind: o.Kind, ObjectKey: o.Key, Sha256: o.SHA256, SizeBytes: o.Size,
		MatchSha256: pgtype.Text{String: o.Match, Valid: o.Match != ""},
	})
}

// Recorded implements Store.
func (p Postgres) Recorded(ctx context.Context, runID, recordedRun uuid.UUID, match string) (Object, error) {
	row, err := db.New(p.Pool).GetRecordedAnswer(ctx, db.GetRecordedAnswerParams{
		RunID: pgUUID(runID), RecordedRunID: pgUUID(recordedRun), MatchSha256: match,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Object{}, errNotRecorded
	}
	return Object{Kind: kindAnswer, Key: row.ObjectKey, SHA256: row.Sha256}, err
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func pgText(s string) pgtype.Text { return pgtype.Text{String: clean(s), Valid: true} }
