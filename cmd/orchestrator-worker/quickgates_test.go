//go:build bugfix

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/artifact"
	"tada/internal/gates"
	"tada/internal/gates/rule"
	"tada/internal/gen/db"
	"tada/internal/pipeline"
)

func jsonInto(data []byte, to any) error { return json.Unmarshal(data, to) }

// quickGates look at one line and run nothing, so that a test of the flow does
// not wait for a minute at each step. The real ones have tests of their own.
type quickGates struct {
	pool    *pgxpool.Pool
	objects *s3.Client
}

// judged writes gate-results as the real ones do, and ends the step.
func (g quickGates) judged(ctx context.Context, change pipeline.Change, tree string, passed bool) error {
	quickCriteria.Store(tree, change.Work)
	// As the real ones: what a step has said counts, also if the worker died then.
	if step, err := db.New(g.pool).GetStep(ctx, pgtype.UUID{Bytes: change.Step, Valid: true}); err != nil || step.Status != "running" {
		return err
	}
	status, reason, results := "succeeded", "", artifact.GateResults{Tree: tree}
	for _, gate := range slices.Concat(change.Plan.Stages()...) {
		results.Results = append(results.Results, artifact.GateResult{Gate: string(gate), Outcome: "passed", Summary: "good", NotChecked: []string{}})
	}
	for i := range results.Results { // what the real gate would judge with
		if work := change.Work; results.Results[i].Gate == string(gates.TestIntegrity) && work.Plan != nil {
			results.Results[i].Summary = fmt.Sprintf("type %q, criteria %v, plan %v", work.Type, work.Criteria, work.Plan.Types)
		}
	}
	if !passed {
		status, reason = "failed", missing
		last := &results.Results[len(results.Results)-1]
		last.Outcome, last.Summary, last.Feedback = "failed", missing, fmt.Sprintf("%s (step %s)", missing, change.Step)
	}
	store := artifact.Store{Pool: g.pool, Objects: g.objects}
	if _, err := store.Write(ctx, change.Step, results); err != nil && !errors.Is(err, artifact.ErrNotBegun) && !errors.Is(err, artifact.ErrNotActive) {
		return err
	}
	return g.end(ctx, change.Step, status, reason)
}

func (g quickGates) end(ctx context.Context, step uuid.UUID, status, reason string) error {
	return db.New(g.pool).EndStep(ctx, db.EndStepParams{
		ID: pgtype.UUID{Bytes: step, Valid: true}, Status: status, EndReason: pgtype.Text{String: reason, Valid: reason != ""},
	})
}

func (g quickGates) git(ctx context.Context, change pipeline.Change, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", append([]string{"--git-dir", change.Clone}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func (g quickGates) Baseline(ctx context.Context, change pipeline.Change) (string, error) {
	if _, err := g.git(ctx, change, "cat-file", "-e", change.Base); err != nil {
		return "", err
	}
	return "", g.end(ctx, change.Step, "succeeded", "")
}

const missing = "the last page is still missing"

func (g quickGates) Judge(ctx context.Context, change pipeline.Change) (pipeline.Verdict, error) {
	tree, err := g.git(ctx, change, "rev-parse", change.Commit+"^{tree}")
	if err != nil {
		return pipeline.Verdict{}, err
	}
	select { // long enough to be killed
	case <-ctx.Done():
		return pipeline.Verdict{}, ctx.Err()
	case <-time.After(time.Second):
	}
	// Until two runs are this far, for a test in which both work at once.
	for since := os.Getenv("QUICK_GATES_BOTH_SINCE"); since != ""; time.Sleep(200 * time.Millisecond) {
		var runs int
		if err := g.pool.QueryRow(ctx, "SELECT count(DISTINCT run_id) FROM steps WHERE name = 'gates' AND started_at > $1::text::timestamptz", since).Scan(&runs); err != nil {
			return pipeline.Verdict{}, err
		}
		if runs >= 2 {
			break
		}
	}
	if most, _ := strconv.Atoi(os.Getenv("QUICK_GATES_HANG")); most > 0 { // so many steps of a run
		var attempt int
		if err := g.pool.QueryRow(ctx, "SELECT attempt FROM steps WHERE id = $1", change.Step).Scan(&attempt); err != nil {
			return pipeline.Verdict{}, err
		}
		if attempt <= most {
			return pipeline.Verdict{Tree: tree, Summary: "tests: too long", TimedOut: []string{"tests"}}, g.judged(ctx, change, tree, false)
		}
	}
	page, err := g.git(ctx, change, "show", change.Commit+":internal/page/page.go")
	if err != nil {
		return pipeline.Verdict{}, err
	}
	files, err := g.git(ctx, change, "ls-tree", "-r", "--name-only", change.Commit)
	if err != nil {
		return pipeline.Verdict{}, err
	}
	sensitive := strings.Contains(files, "internal/session/") // as the rules of the real tier say
	if !strings.Contains(page, "(total + size - 1) / size") && !strings.Contains(files, "NOTES.md") && !sensitive {
		return pipeline.Verdict{Tree: tree, Summary: missing}, g.judged(ctx, change, tree, false)
	}
	return pipeline.Verdict{Passed: true, Tree: tree, AnotherReview: sensitive}, g.judged(ctx, change, tree, true)
}

// quickCriteria has the criteria of the item that each tree was judged with.
var quickCriteria sync.Map

// Findings has the criteria of the item, none of them shown. No gate looked at
// anything else.
func (g quickGates) Findings(_ context.Context, _ uuid.UUID, tree string) (gates.Findings, error) {
	found := rule.Criteria{}
	if work, ok := quickCriteria.Load(tree); ok {
		for _, number := range work.(gates.Work).Criteria {
			found.Criteria = append(found.Criteria, rule.Criterion{Number: number, Text: work.(gates.Work).Texts[number], Why: "There is no plan."})
		}
	}
	return gates.Findings{Criteria: &found}, nil
}

// SecretsIn finds one word, as a secret in the text of an agent.
func (g quickGates) SecretsIn(_ context.Context, _ pipeline.Change, texts []string) ([]bool, error) {
	hits := make([]bool, len(texts))
	for i, text := range texts {
		hits[i] = strings.Contains(text, "QUICK-SECRET")
	}
	return hits, nil
}

// Feedback is for runs from before the artifacts, and no test has one.
func (g quickGates) Feedback(context.Context, uuid.UUID) (string, error) {
	return "", errors.New("the feedback did not come from the artifact")
}
