package evals

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/environment"
	"tada/internal/gates"
	"tada/internal/gen/db"
	"tada/internal/modelgateway"
)

// Postgres is the Store. Its role is tada_migrator, because the services of tada
// may not read these tables (ADR-0031).
type Postgres struct{ Pool *pgxpool.Pool }

var _ Store = Postgres{}

// noModel is eval_runs.mode of a reviewer without a model.
const noModel = "none"

// Begin implements Store.
func (p Postgres) Begin(ctx context.Context, suite Suite, snapshots map[string]environment.Snapshot, e Evaluation) (uuid.UUID, error) {
	var id pgtype.UUID
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		suiteID, err := q.CreateEvalSuite(ctx, db.CreateEvalSuiteParams{Name: suite.Name, Sha256: suite.Hash(snapshots)})
		if err != nil {
			return err
		}
		for _, c := range suite.Cases {
			type guard struct {
				Run         string `json:"run"`
				PatchSHA256 string `json:"patch_sha256"`
			}
			guards := []guard{}
			for _, g := range c.Guards {
				guards = append(guards, guard{Run: g.Run, PatchSHA256: hash(g.Patch)})
			}
			checks, err := json.Marshal(guards)
			if err != nil {
				return err
			}
			if err := q.CreateEvalCase(ctx, db.CreateEvalCaseParams{
				SuiteID: suiteID, Name: c.Name, Title: c.Title, Body: c.Body, BaseCommit: c.Commit, Environment: c.Environment,
				SnapshotSha256: snapshots[c.Name].SHA256(), Patch: string(c.Patch), GuardChecks: checks, Verdict: string(c.Verdict),
			}); err != nil {
				return fmt.Errorf("case %s: %w", c.Name, err)
			}
		}
		id, err = q.CreateEvalRun(ctx, db.CreateEvalRunParams{
			SuiteID: suiteID, Reviewer: e.Reviewer.Name(), ReviewerSha256: e.Reviewer.SHA256(), Mode: cmp.Or(e.Mode, noModel),
			ReplayOf: pgtype.UUID{Bytes: e.ReplayOf, Valid: e.ReplayOf != uuid.Nil}, Repeats: int32(e.Repeats), TadaVersion: e.Version, //nolint:gosec // at most 99
		})
		return err
	})
	return id.Bytes, err
}

// Attempt implements Store.
func (p Postgres) Attempt(ctx context.Context, c Case, mode string, costLimit int64) (uuid.UUID, error) {
	var id pgtype.UUID
	err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		person, err := q.CreateEvalPerson(ctx)
		if err != nil {
			return err
		}
		repository, err := q.CreateEvalRepository(ctx, "eval:"+c.Environment)
		if err != nil {
			return err
		}
		item, err := q.CreateEvalWorkItem(ctx, db.CreateEvalWorkItemParams{RepositoryID: repository, Title: c.Title, Body: c.Body, CreatedBy: person})
		if err != nil {
			return err
		}
		settings, err := json.Marshal(map[string]string{"gateway_mode": mode})
		if err != nil {
			return err
		}
		id, err = q.CreateEvalTadaRun(ctx, db.CreateEvalTadaRunParams{
			WorkItemID: item, Title: c.Title, Body: c.Body, BaseCommit: c.Commit, CostLimitMicroeuro: costLimit, StartedBy: person, Settings: settings,
		})
		return err
	})
	return id.Bytes, err
}

// Step implements Store.
func (p Postgres) Step(ctx context.Context, run uuid.UUID, name string) (uuid.UUID, error) {
	id, err := db.New(p.Pool).CreateEvalStep(ctx, db.CreateEvalStepParams{RunID: pgUUID(run), Name: name})
	return id.Bytes, err
}

// EndAttempt implements Store.
func (p Postgres) EndAttempt(ctx context.Context, run uuid.UUID, failed error) error {
	q := db.New(p.Pool)
	if failed != nil {
		_, err := q.EndRun(ctx, db.EndRunParams{ID: pgUUID(run), Status: "failed", EndReason: pgtype.Text{String: "the reviewer could not work", Valid: true}})
		return errors.Join(err, q.EndStepsOfRun(ctx, pgUUID(run)))
	}
	if err := q.EndEvalSteps(ctx, pgUUID(run)); err != nil {
		return err
	}
	_, err := q.EndRun(ctx, db.EndRunParams{ID: pgUUID(run), Status: "succeeded"})
	return err
}

// Answer implements Store.
func (p Postgres) Answer(ctx context.Context, evaluation uuid.UUID, a Repeat) error {
	return db.New(p.Pool).CreateEvalRepeat(ctx, db.CreateEvalRepeatParams{
		EvalRunID: pgUUID(evaluation), CaseName: a.Case, Repeat: int32(a.Number), RunID: pgUUID(a.Run), //nolint:gosec // at most 99
		Answer: string(a.Answer), Reason: a.Reason, Seconds: a.Elapsed.Seconds(),
	})
}

// Recorded implements Store.
func (p Postgres) Recorded(ctx context.Context, evaluation uuid.UUID, name string, repeat int) (uuid.UUID, error) {
	run, err := db.New(p.Pool).GetEvalRepeatRun(ctx, db.GetEvalRepeatRunParams{EvalRunID: pgUUID(evaluation), CaseName: name, Repeat: int32(repeat)}) //nolint:gosec // at most 99
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !run.Valid {
		return uuid.Nil, fmt.Errorf("evaluation %s has no recording for a repeat, or it was deleted", evaluation)
	}
	return run.Bytes, err
}

// Cost implements Store.
func (p Postgres) Cost(ctx context.Context, evaluation uuid.UUID) (int64, error) {
	return db.New(p.Pool).GetEvalCost(ctx, pgUUID(evaluation))
}

// End implements Store.
func (p Postgres) End(ctx context.Context, evaluation uuid.UUID, report *Report) error {
	params := db.EndEvalRunParams{ID: pgUUID(evaluation), Status: "failed"}
	if report != nil {
		data, err := json.Marshal(report)
		if err != nil {
			return err
		}
		params.Status, params.Report = "succeeded", data
	}
	return db.New(p.Pool).EndEvalRun(ctx, params)
}

// About is AgentReview.About.
func (p Postgres) About(ctx context.Context, run uuid.UUID) (string, error) {
	row, err := db.New(p.Pool).GetRun(ctx, pgUUID(run))
	return row.DataLevel, err
}

// Broken is AgentReview.Broken. A call that was refused because of a limit is
// not broken: the reviewer used too much.
func (p Postgres) Broken(ctx context.Context, step uuid.UUID) (string, error) {
	row, err := db.New(p.Pool).GetLastModelCall(ctx, pgUUID(step))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "it was never asked", nil
	case err != nil:
		return "", err
	case row.Status == "succeeded" || row.StopReason.String == modelgateway.StopBudget || row.StopReason.String == modelgateway.StopSteps:
		return "", nil
	}
	return "the last call has the status " + row.Status, nil
}

// GateReports returns what the gates said in an earlier evaluation of the same
// cases, by the commit of the patch, so that heavy tests run once. Use it as
// AgentReview.Gates.
func (p Postgres) GateReports(store gates.Store, evaluation uuid.UUID, suite Suite) func(context.Context, Question, Work) (gates.Report, error) {
	load := sync.OnceValues(func() (map[string]gates.Report, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		reports := map[string]gates.Report{}
		for _, c := range suite.Cases {
			// Only one of the repeats has them.
			for repeat := 1; ; repeat++ {
				run, err := p.Recorded(ctx, evaluation, c.Name, repeat)
				if err != nil {
					return nil, fmt.Errorf("no results of the gates: %w", err)
				}
				step, err := db.New(p.Pool).FindStep(ctx, db.FindStepParams{RunID: pgUUID(run), Name: stepGates, Attempt: 1})
				if errors.Is(err, pgx.ErrNoRows) {
					continue
				}
				if err != nil {
					return nil, err
				}
				report, err := store.Begin(ctx, step.ID.Bytes)
				if err != nil {
					return nil, err
				}
				if report == nil {
					return nil, errors.New("the gates of the earlier evaluation still run")
				}
				reports[report.Commit] = *report
				break
			}
		}
		return reports, nil
	})
	return func(_ context.Context, q Question, _ Work) (gates.Report, error) {
		reports, err := load()
		if err != nil {
			return gates.Report{}, err
		}
		report, ok := reports[q.Commit]
		if !ok || report.Base != q.Base || report.Environment != q.Snapshot.SHA256() {
			return gates.Report{}, errors.New("the earlier evaluation judged another patch, or in another environment")
		}
		return report, nil
	}
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
