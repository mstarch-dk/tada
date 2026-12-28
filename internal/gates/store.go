package gates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/artifact"
	"tada/internal/gates/rule"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/redact"
	"tada/internal/untrusted"
)

// Store remembers reports and baselines. The workers share it.
type Store interface {
	// Begin returns the report of a step that has ended, and nothing for one that
	// runs. Any other step is an error.
	Begin(ctx context.Context, step uuid.UUID) (*Report, error)
	// End stores the report and ends the step. The first one counts, and is
	// returned.
	End(ctx context.Context, step uuid.UUID, report Report) (Report, error)
	// Findings returns what the last gates of a run found about a tree.
	Findings(ctx context.Context, run uuid.UUID, tree string) (Findings, error)
	// Baseline returns what was recorded for a tree in an environment, and its
	// key, or nothing.
	Baseline(ctx context.Context, environment, tree string) (*Baseline, string, error)
	// EndBaseline ends the step of a baseline and stores it, unless it is nil
	// because it existed already. A text in broken means that main is broken.
	EndBaseline(ctx context.Context, step uuid.UUID, baseline *Baseline, broken string) error
}

// Findings are the typed results that the approver sees one by one. Nil: no gate
// looked at it.
type Findings struct {
	Dependencies  *rule.Dependencies
	TestIntegrity *rule.TestIntegrity
	// Criteria is empty and not nil if the item has none.
	Criteria *rule.Criteria
	// Applied are the gates that ran for the change, and NotApplied the others of
	// its pipeline. The promotion asks for exactly the first ones.
	Applied    []Applied
	NotApplied []NotApplied
	// NotRun are gates that applied, and did not run because one before them failed.
	NotRun []Gate
	// Tier of the change. Nil: the gates ran before there were tiers.
	Tier *Tier
}

// Applied is a gate that ran, with the check that found what it judged: a
// definition can give a gate any name.
type Applied struct{ Gate, Check Gate }

// Types of artifacts.
const (
	typeReport   = "gate_report"
	typeBaseline = "test_baseline"
)

// maxObject is more than a report can have, with the results of a large
// repository.
const maxObject = 512 << 20

// Postgres is the Store of the service, with its objects in S3.
type Postgres struct {
	Pool    *pgxpool.Pool
	Objects *s3.Client
	Bucket  string // agentrun.Bucket
}

var _ Store = Postgres{}

// Begin implements Store.
func (p Postgres) Begin(ctx context.Context, step uuid.UUID) (*Report, error) {
	q := db.New(p.Pool)
	row, err := q.GetStep(ctx, pg.UUID(step))
	if err != nil {
		return nil, fmt.Errorf("step %s: %w", step, err)
	}
	if row.Status == "running" {
		return nil, nil
	}
	stored, err := q.GetArtifactOfStep(ctx, db.GetArtifactOfStepParams{StepID: pg.UUID(step), Type: typeReport})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("step %s has the status %s and no report", step, row.Status)
	}
	if err != nil {
		return nil, err
	}
	var report Report
	return &report, p.get(ctx, stored.ObjectKey, stored.Sha256, &report)
}

// End implements Store. The object comes first: one that nobody refers to does
// no harm.
func (p Postgres) End(ctx context.Context, step uuid.UUID, report Report) (Report, error) {
	data, err := json.Marshal(report)
	if err != nil {
		return Report{}, err
	}
	if len(data) > maxObject {
		return Report{}, fmt.Errorf("the report of step %s is too large", step)
	}
	sum := hash(data)
	key := fmt.Sprintf("%s/gates/%s.json", step, sum)
	if err := p.put(ctx, key, data); err != nil {
		return Report{}, err
	}
	if err := pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if status, err := q.LockStep(ctx, pg.UUID(step)); err != nil || status != "running" {
			return err
		}
		evidence, err := q.CreateArtifact(ctx, db.CreateArtifactParams{
			StepID: pg.UUID(step), Type: typeReport, ObjectKey: key, Sha256: sum, SizeBytes: int64(len(data)),
		})
		if err != nil {
			return err
		}
		status, reason := "succeeded", ""
		for _, result := range report.Results {
			notChecked := make([]string, len(result.NotChecked))
			for i, text := range result.NotChecked {
				notChecked[i] = fit(text)
			}
			if err := q.CreateGateResult(ctx, db.CreateGateResultParams{
				StepID: pg.UUID(step), Gate: string(result.Gate), TreeHash: report.Tree, Outcome: string(result.Outcome),
				Summary: fit(result.Summary), NotChecked: notChecked, EvidenceArtifactID: evidence, ForPerson: result.ForPerson,
			}); err != nil {
				return err
			}
			if !result.Outcome.Good() && status == "succeeded" {
				status, reason = "failed", string(result.Gate)+": "+result.Summary
			}
		}
		// Together with the end, because gates that run again after a crash can
		// say something else. A step without fixed inputs hands over nothing: an
		// evaluation, a run from before TASK-21.26, or the prepared row, whose run has ended.
		handoff := artifact.Store{Pool: p.Pool, Objects: p.Objects}
		if _, err := handoff.WriteIn(ctx, tx, step, report.Handoff()); err != nil && !errors.Is(err, artifact.ErrNotBegun) && !errors.Is(err, artifact.ErrNotActive) {
			return err
		}
		return q.EndStep(ctx, endStep(step, status, reason))
	}); err != nil {
		return Report{}, err
	}
	stored, err := p.Begin(ctx, step)
	if err != nil {
		return Report{}, err
	}
	return *stored, nil
}

// Findings implements Store.
func (p Postgres) Findings(ctx context.Context, run uuid.UUID, tree string) (Findings, error) {
	var found Findings
	stored, err := db.New(p.Pool).GetGateReportForTree(ctx, db.GetGateReportForTreeParams{RunID: pg.UUID(run), TreeHash: tree})
	if errors.Is(err, pgx.ErrNoRows) {
		return found, nil
	}
	if err != nil {
		return found, err
	}
	var report Report
	if err := p.get(ctx, stored.ObjectKey, stored.Sha256, &report); err != nil {
		return found, err
	}
	found.NotApplied, found.NotRun, found.Tier = report.NotApplied, report.NotRun, report.Tier
	for _, result := range report.Results {
		found.Applied = append(found.Applied, Applied{Gate: result.Gate, Check: result.Check})
		var err error
		switch result.Check {
		case Dependencies:
			err = json.Unmarshal(result.Judged, &found.Dependencies)
		case TestIntegrity:
			err = json.Unmarshal(result.Judged, &found.TestIntegrity)
		case Criteria:
			err = json.Unmarshal(result.Judged, &found.Criteria)
		}
		if err != nil {
			return Findings{}, err
		}
	}
	if slices.ContainsFunc(report.NotApplied, func(n NotApplied) bool { return n.Gate == Criteria }) {
		found.Criteria = &rule.Criteria{}
	}
	return found, nil
}

// baselineKey says what the baseline belongs to, so that it is found again.
func baselineKey(environment, tree string) string {
	return fmt.Sprintf("baselines/%s/%s.json", environment, tree)
}

// Baseline implements Store.
func (p Postgres) Baseline(ctx context.Context, environment, tree string) (*Baseline, string, error) {
	key := baselineKey(environment, tree)
	sum, err := db.New(p.Pool).GetArtifactByKey(ctx, db.GetArtifactByKeyParams{ObjectKey: key, Type: typeBaseline})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	var baseline Baseline
	if err := p.get(ctx, key, sum, &baseline); err != nil {
		return nil, "", err
	}
	if baseline.Environment != environment || baseline.Tree != tree {
		return nil, "", fmt.Errorf("the object %s belongs to something else", key)
	}
	return &baseline, key, nil
}

// EndBaseline implements Store. The row is locked before the object is written,
// because the key does not depend on the content: two workers would otherwise
// replace each other's object.
func (p Postgres) EndBaseline(ctx context.Context, step uuid.UUID, baseline *Baseline, broken string) error {
	return pgx.BeginFunc(ctx, p.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		status, err := q.LockStep(ctx, pg.UUID(step))
		if err != nil || status != "running" {
			return err
		}
		if broken != "" {
			return q.EndStep(ctx, endStep(step, "failed", broken))
		}
		if baseline != nil {
			data, err := json.Marshal(baseline)
			if err != nil {
				return err
			}
			key := baselineKey(baseline.Environment, baseline.Tree)
			added, err := q.CreateArtifactIfNew(ctx, db.CreateArtifactIfNewParams{
				StepID: pg.UUID(step), Type: typeBaseline, ObjectKey: key, Sha256: hash(data), SizeBytes: int64(len(data)),
			})
			if err != nil {
				return err
			}
			if added > 0 {
				if err := p.put(ctx, key, data); err != nil {
					return err
				}
			}
		}
		return q.EndStep(ctx, endStep(step, "succeeded", ""))
	})
}

func endStep(step uuid.UUID, status, reason string) db.EndStepParams {
	return db.EndStepParams{ID: pg.UUID(step), Status: status, EndReason: pgtype.Text{String: fit(reason), Valid: reason != ""}}
}

func (p Postgres) put(ctx context.Context, key string, data []byte) error {
	_, err := p.Objects.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(p.Bucket), Key: aws.String(key), Body: bytes.NewReader(data), ContentType: aws.String("application/json"),
	})
	return err
}

// get reads an object and checks that it is the one that was stored.
func (p Postgres) get(ctx context.Context, key, sum string, to any) error {
	object, err := p.Objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(p.Bucket), Key: aws.String(key)})
	if err != nil {
		return fmt.Errorf("object %s: %w", key, err)
	}
	defer func() { _ = object.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(object.Body, maxObject))
	if err != nil {
		return fmt.Errorf("object %s: %w", key, err)
	}
	if hash(data) != sum {
		return fmt.Errorf("the object %s is not the one that was stored", key)
	}
	return json.Unmarshal(data, to)
}

func hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// fit makes a text fit into a column. It can have names that an agent chose.
func fit(s string) string {
	return untrusted.Shorten(pg.Clean(redact.Text(s, nil)), 2000)
}
