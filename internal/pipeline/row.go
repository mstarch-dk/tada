package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/workflow"

	"tada/internal/artifact"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/gates"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// The gates for the prepared row (TASK-30.2, ADR-0010). internal/promotion/row.go
// foresees what main will be before and after each merge. Here, the gates of the
// change judge its difference between the two. The run has ended, and nothing of
// it changes: its delivery, its approval and its review stay as they are.

// The steps of a run for the row. They have the attempt of row_checks.number.
const (
	stepRowBaseline = "row-baseline"
	stepRowGates    = "row-gates"
)

// candidateBranch has every state of the row in its history.
const candidateBranch = "candidate"

const (
	// rowTries is how often the gates have to refuse a state, as in internal/promotion.
	rowTries = 2
	// rowAgain is how long a state waits after the gates could not work.
	rowAgain = time.Hour
	// rowTime is how long one state may take. Then the next one gets its turn.
	rowTime = 12 * time.Hour
	// snapshotAge is how long WatchRows believes that a snapshot is the newest one.
	snapshotAge = 5 * time.Minute
)

// The ends of a check, as in row_checks.
const (
	rowPassed  = "passed"
	rowRefused = "refused"
	rowBroken  = "broken"
	rowError   = "error"
	rowStopped = "stopped"
)

// rowChanged: the row does not need the answer any more, or something is paused.
const rowChanged = "RowChanged"

// RowResult is how a check ended. An empty status: it goes on.
type RowResult struct {
	Status string `json:",omitempty"`
	Reason string `json:",omitempty"` // it can have text from untrusted code in it
}

// RowGates tests one change on the main that is foreseen before it. check is a row
// of row_checks.
func RowGates(ctx workflow.Context, check uuid.UUID) error {
	var a *Activities
	judging := activities(ctx, 6*time.Hour, gateAttempts)
	var result RowResult
	err := workflow.ExecuteActivity(judging, a.RowBaseline, check).Get(ctx, &result)
	if err == nil && result.Status == "" {
		err = workflow.ExecuteActivity(judging, a.RowJudge, check).Get(ctx, &result)
	}
	if err != nil {
		result = RowResult{Status: rowError, Reason: reason(err)}
		var known *temporal.ApplicationError
		if errors.As(err, &known) && known.Type() == rowChanged {
			result = RowResult{Status: rowStopped, Reason: known.Message()}
		}
	}
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{
		StartToCloseTimeout: 5 * time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{MaximumInterval: 2 * time.Minute}, // until it works
	})
	return workflow.ExecuteActivity(ctx, a.EndRow, check, result).Get(ctx, nil)
}

func rowWorkflowID(check uuid.UUID) string { return "row-" + check.String() }

// WatchRows starts the gates for the states of the prepared rows, one after another
// for the whole installation, until the context ends. A worker without sandboxes
// does nothing. It is no method, because Temporal takes each exported one for an
// activity.
func WatchRows(ctx context.Context, temporal client.Client, a *Activities) {
	if a.Runner == nil {
		return
	}
	snapshots, said := newest{images: a.Images}, ""
	for {
		err := a.testRow(ctx, temporal, &snapshots)
		problem := ""
		if err != nil && ctx.Err() == nil {
			problem = err.Error()
		}
		if problem != said && problem != "" {
			log.Printf("the prepared row: %s", problem)
		}
		said = problem
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (a *Activities) testRow(ctx context.Context, temporal client.Client, snapshots *newest) error {
	q := db.New(a.Pool)
	switch running, err := q.GetRunningRowCheck(ctx); {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return err
	case time.Since(running.StartedAt.Time) > rowTime+time.Hour: // its workflow was ended by hand
		return a.endRow(ctx, running.ID.Bytes, RowResult{rowError, "it took too long"})
	case time.Since(running.StartedAt.Time) > 10*time.Second: // perhaps its workflow did not start
		return beginRow(ctx, temporal, running.ID.Bytes)
	default:
		return nil
	}
	places, err := q.ListRowPlacesToTest(ctx)
	if err != nil {
		return err
	}
	var problems error
	for _, p := range places {
		snapshot, err := snapshots.of(ctx, p.ProductHost, p.ProductName)
		if err != nil { // the other repositories go on
			problems = errors.Join(problems, fmt.Errorf("%s: %w", p.ProductName, err))
			continue
		}
		checks, err := q.ListRowChecks(ctx, db.ListRowChecksParams{RepositoryID: p.RepositoryID, Trees: []string{p.TreeHash, p.BaseTree}})
		if err != nil {
			return err
		}
		if !toTest(p, checks, snapshot.SHA256(), time.Now()) {
			continue
		}
		check, err := q.CreateRowCheck(ctx, db.CreateRowCheckParams{
			RunID: p.RunID, BaseCommit: p.BaseCommit, BaseTree: p.BaseTree, CommitHash: p.CommitHash, TreeHash: p.TreeHash, Image: snapshot.Image, Environment: snapshot.SHA256(),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return problems // another worker was faster
		}
		if err != nil {
			return err
		}
		return errors.Join(problems, beginRow(ctx, temporal, check.Bytes))
	}
	return problems
}

// toTest says whether the gates have to look at a state of the row (again).
func toTest(p db.ListRowPlacesToTestRow, checks []db.ListRowChecksRow, environment string, now time.Time) bool {
	refusals, broken := 0, 0
	for _, c := range checks {
		own := c.RunID == p.RunID && c.BaseTree == p.BaseTree && c.TreeHash == p.TreeHash
		if c.Environment != environment {
			continue
		}
		switch {
		case c.Status == rowPassed && c.TreeHash == p.TreeHash:
			return false
		case c.Status == rowRefused && own:
			refusals++
		case c.Status == rowBroken && c.BaseTree == p.BaseTree:
			broken++
		case c.Status == rowError && own && now.Sub(c.EndedAt.Time) < rowAgain:
			return false
		}
	}
	return refusals < rowTries && broken < rowTries
}

// newest remembers the snapshots of environments for a short time, because
// finding them asks a registry.
type newest struct {
	images Snapshots
	known  map[string]snapshotAt
}

type snapshotAt struct {
	environment.Snapshot
	at time.Time
}

func (n *newest) of(ctx context.Context, host, product string) (environment.Snapshot, error) {
	if known, ok := n.known[host+" "+product]; ok && time.Since(known.at) < snapshotAge {
		return known.Snapshot, nil
	}
	name, err := environmentOf(host, product)
	if err != nil {
		return environment.Snapshot{}, err
	}
	snapshot, err := n.images.Latest(ctx, name)
	if err != nil {
		return snapshot, fmt.Errorf("the newest snapshot of the environment %s: %w", name, err)
	}
	if n.known == nil {
		n.known = map[string]snapshotAt{}
	}
	n.known[host+" "+product] = snapshotAt{snapshot, time.Now()}
	return snapshot, nil
}

// beginRow starts the workflow of a check, unless it has one.
func beginRow(ctx context.Context, temporal client.Client, check uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := temporal.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID: rowWorkflowID(check), TaskQueue: TaskQueue, WorkflowExecutionTimeout: rowTime,
		WorkflowIDReusePolicy: enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,
	}, RowGates, check)
	if errors.As(err, new(*serviceerror.WorkflowExecutionAlreadyStarted)) {
		return nil
	}
	return err
}

// rowStep does work in a step of the run of the change, as long as the row needs
// the answer.
func (a *Activities) rowStep(ctx context.Context, id uuid.UUID, name string, work func(ctx context.Context, check db.RowCheck, run db.GetRunRow, change Change) error) error {
	q := db.New(a.Pool)
	wanted := func(ctx context.Context) (bool, error) { return q.IsRowCheckWanted(ctx, pg.UUID(id)) }
	stopped := temporal.NewNonRetryableApplicationError("the row changed, or something was paused", rowChanged, nil)
	return a.while(ctx, wanted, stopped, func(ctx context.Context) error {
		check, err := q.GetRowCheck(ctx, pg.UUID(id))
		if err != nil {
			return err
		}
		run, err := q.GetRun(ctx, check.RunID)
		if err != nil {
			return err
		}
		if err := q.CreateRowStep(ctx, db.CreateRowStepParams{ID: check.ID, Name: name}); err != nil {
			return err
		}
		step, err := a.find(ctx, check.RunID.Bytes, name, int(check.Number))
		if err != nil {
			return err
		}
		clone, dir, remove, err := a.clone(ctx, a.remote(run.StagingName, candidateBranch))
		if err != nil {
			return err
		}
		defer remove()
		for commit, tree := range map[string]string{check.BaseCommit: check.BaseTree, check.CommitHash: check.TreeHash} {
			if read, err := point(ctx, clone, commit); err != nil {
				return err
			} else if read.Tree != tree {
				return person("the commit %s has the tree %s, and the row expects %s", commit, read.Tree, tree)
			}
		}
		change := Change{Step: step.ID.Bytes, Clone: dir, Base: check.BaseCommit, Commit: check.CommitHash, Pull: a.pulls(run)}
		if change.Snapshot, err = a.Images.Open(ctx, check.Image); err != nil {
			return err
		}
		return hopeless(work(ctx, check, run, change))
	})
}

// RowBaseline records how the tests go on the foreseen main.
func (a *Activities) RowBaseline(ctx context.Context, id uuid.UUID) (result RowResult, err error) {
	err = a.rowStep(ctx, id, stepRowBaseline, func(ctx context.Context, _ db.RowCheck, _ db.GetRunRow, change Change) error {
		broken, err := a.Gates.Baseline(ctx, change)
		if err == nil && broken != "" {
			result = RowResult{rowBroken, shorten(broken, 1500)}
		}
		return err
	})
	return result, err
}

// RowJudge runs the gates of the change's pipeline. Its type of work, its criteria
// and the plan of its agent decide which of them apply, as in its run. What its
// approver accepted counts here too. No reviewer works: its opinion is about the
// change, which is the same.
func (a *Activities) RowJudge(ctx context.Context, id uuid.UUID) (result RowResult, err error) {
	err = a.rowStep(ctx, id, stepRowGates, func(ctx context.Context, check db.RowCheck, run db.GetRunRow, change Change) error {
		settings, err := parseSettings(run.Settings)
		if err != nil {
			return err
		}
		// The newest version, and not that of the run, which has ended: a gate that is
		// stricter now also counts for what is not merged yet.
		followed, err := a.version(ctx, 0)
		if err != nil {
			return err
		}
		flow, err := flowOf(followed, settings.pipeline(), false)
		if err != nil {
			return err
		}
		if change.Plan, err = gates.NewPlan(rowStages(flow), followed.Set.Gates); err != nil {
			return person("the gates of the pipeline %s: %v", flow.Name, err)
		}
		if change.Work, err = a.rowWork(ctx, check.RunID, run); err != nil {
			return err
		}
		accepted, err := a.accepted(ctx, check.RunID, run.StagingTree.String)
		if err != nil {
			return err
		}
		change.Tiers = flow.Tiers // for the report; the pull request keeps the tier of its own tree
		change.Last = true        // nobody repairs the change here, so all of it is worth knowing
		verdict, err := a.Gates.Judge(ctx, change)
		if err != nil {
			return err
		}
		if result = (RowResult{Status: rowPassed}); !goesOn(verdict, accepted) {
			result = RowResult{rowRefused, shorten(verdict.Summary, 1500)}
		}
		return nil
	})
	return result, err
}

// goesOn says whether a person has accepted everything that failed.
func goesOn(v Verdict, accepted []string) bool {
	return v.Passed || len(v.Open) > 0 && !slices.ContainsFunc(v.Open, func(gate string) bool { return !slices.Contains(accepted, gate) })
}

// rowStages are those of every step of gates after the last agent that can change
// something, each gate once.
func rowStages(flow Flow) (stages [][]string) {
	known := map[string]bool{}
	for _, step := range judges(flow.Steps, "", flow.Reviewers) {
		for _, stage := range step.Stages {
			var here []string
			for _, gate := range stage {
				if !known[gate] {
					known[gate], here = true, append(here, gate)
				}
			}
			if len(here) > 0 {
				stages = append(stages, here)
			}
		}
	}
	return stages
}

// rowWork is what the gates of the run knew about the work.
func (a *Activities) rowWork(ctx context.Context, id pgtype.UUID, run db.GetRunRow) (gates.Work, error) {
	work, err := a.workOf(ctx, run)
	if err != nil {
		return work, err
	}
	plan, err := db.New(a.Pool).FindPlanOfRun(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && plan.SchemaVersion < 2 { // see plan in handover.go
		return work, nil
	}
	if err != nil {
		return work, err
	}
	content, err := a.artifacts().Written(ctx, plan.StepID.Bytes, definition.Plan)
	if err != nil {
		return work, err
	}
	work.Plan = &artifact.Plan{}
	return work, json.Unmarshal(content, work.Plan)
}

// accepted are the gates that a person let fail for this change.
func (a *Activities) accepted(ctx context.Context, run pgtype.UUID, tree string) ([]string, error) {
	approval, err := db.New(a.Pool).GetApproval(ctx, db.GetApprovalParams{RunID: run, TreeHash: tree})
	if errors.Is(err, pgx.ErrNoRows) || err == nil && approval.Decision != "approved" {
		return nil, nil
	}
	return approval.InSpiteOf, err
}

// EndRow stores the end of a check, and removes what is left of its steps.
func (a *Activities) EndRow(ctx context.Context, check uuid.UUID, result RowResult) error {
	return a.endRow(ctx, check, result)
}

func (a *Activities) endRow(ctx context.Context, check uuid.UUID, result RowResult) error {
	q := db.New(a.Pool)
	if err := q.EndRowSteps(ctx, db.EndRowStepsParams{ID: pg.UUID(check), Reason: shorten(result.Status+": "+result.Reason, 2000)}); err != nil {
		return err
	}
	if _, err := q.EndRowCheck(ctx, db.EndRowCheckParams{ID: pg.UUID(check), Status: result.Status, Reason: shorten(result.Reason, 2000)}); err != nil {
		return err
	}
	a.sweep(ctx)
	return nil
}
