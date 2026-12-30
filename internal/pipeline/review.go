package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/workflow"

	"tada/internal/agentrun"
	"tada/internal/artifact"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gates"
	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/interpreter"
	"tada/internal/pg"
	"tada/internal/review"
	"tada/internal/runcreds"
)

// The step of an independent reviewer, after the gates (TASK-21.23 [General
// pipeline]). internal/review does the review. Here it becomes a part of a run.

// maxReviews is how often a reviewer works on one change until there is a review
// that can be used, each time in a new sandbox.
const maxReviews = 2

// Review is what a workflow knows of a review. The findings are in the artifact
// of the step and never here.
type Review struct {
	Step    string
	Attempt int
	// Tree that the reviewer saw. In old histories, staging can move, and then
	// the gates judge another one.
	Tree string `json:",omitempty"`
	// Blocks is the number of findings that block.
	Blocks int `json:",omitempty"`
	// Missing says why there is no usable review: no reviewer has looked at the
	// change. Empty if there is one.
	Missing agentrun.Reason `json:",omitempty"`
	// Another is the second review, if the tier of the change asked for one and
	// this one passed.
	Another *Review `json:",omitempty"`
	// NotDue: by the review policy, no reviewer had to look at Tree. Nothing else is
	// set then.
	NotDue bool `json:",omitempty"`
}

// notDue says that nobody had to look at a tree.
func (r *Review) notDue(tree string) bool { return r != nil && r.NotDue && r.Tree == tree }

// The values of runs.review.
const (
	reviewPassed  = "passed"
	reviewBlocked = "blocked"
	reviewNone    = "none"
)

func (r *Review) blocks() bool {
	return r != nil && (r.Missing == "" && r.Blocks > 0 || r.Another.blocks())
}

// done is the number of usable reviews of a tree.
func (r *Review) done(tree string) int {
	if r == nil {
		return 0
	}
	count := r.Another.done(tree)
	if r.Missing == "" && !r.NotDue && r.Tree == tree {
		count++
	}
	return count
}

// verdict is empty for a pipeline without a reviewer, and if no review was due. Passed does not say that a
// second review took place: the promotion counts (Requirements.Reviews).
func (r *Review) verdict() string {
	switch {
	case r == nil || r.NotDue:
		return ""
	case r.Missing != "":
		return reviewNone
	case r.blocks():
		return reviewBlocked
	}
	return reviewPassed
}

// Reviewed is one try of a reviewer.
type Reviewed struct {
	Outcome agentrun.Outcome
	// Tree and Blocks are those of Review, if the outcome is Finished.
	Tree   string `json:",omitempty"`
	Blocks int    `json:",omitempty"`
}

// review lets the reviewer look at the change that passed the gates. A finding
// that blocks is a failed try. After the last try, and without a usable review,
// the change goes on to a person, who must see that: it never counts as passed.
//
// If the tier of the change asks for it, another reviewer looks after the first one
// has passed: the same agent, in a new sandbox and without the findings of the
// first. So it costs nothing when the first one blocks.
func (r *pipelineRun) review(ctx workflow.Context, step definition.Step, round int) (interpreter.Result, error) {
	if r.OptionalReview {
		var a *Activities
		var due bool
		in := ReviewDueInput{Run: r.Next.Run, Tree: r.Next.Tree}
		if err := workflow.ExecuteActivity(r.short, a.ReviewDue, in).Get(ctx, &due); err != nil {
			return interpreter.Result{}, err
		}
		if !due {
			r.Next.Review = &Review{Tree: r.Next.Tree, NotDue: true}
			return interpreter.Result{}, nil
		}
	}
	done, err := r.look(ctx, step)
	if err != nil {
		return interpreter.Result{}, err
	}
	r.Next.Review = &done
	if r.AnotherReview && done.verdict() == reviewPassed {
		if handed, err := r.hold(ctx); err != nil || handed {
			return interpreter.Result{Next: interpreter.Restart}, err
		}
		another, err := r.look(ctx, step)
		if err != nil {
			return interpreter.Result{}, err
		}
		done.Another = &another
	}
	if done.blocks() && round < rounds(r.Pipeline.Steps, step.ID) {
		return r.again(step.ID, "the reviewer has findings that block"), nil
	}
	return interpreter.Result{}, nil
}

// ReviewDueInput is a tree that has passed the gates.
type ReviewDueInput struct {
	Run  uuid.UUID
	Tree string
}

// ReviewDue says whether the reviewer has to look at a tree, by the policy that
// counts now (ADR-0039). Whoever chooses another one afterwards is told that it
// comes too late.
func (a *Activities) ReviewDue(ctx context.Context, in ReviewDueInput) (due bool, err error) {
	err = a.guard(ctx, in.Run, func(ctx context.Context) error {
		found, err := a.Gates.Findings(ctx, in.Run, in.Tree)
		if err != nil {
			return err
		}
		return pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
			q := db.New(tx)
			policy, err := q.LockReviewOfRun(ctx, pg.UUID(in.Run))
			if err != nil {
				return err
			}
			due = reviewDue(policy, found.Tier)
			return q.SetReviewSkipped(ctx, db.SetReviewSkippedParams{ID: pg.UUID(in.Run), Skipped: !due})
		})
	})
	return due, err
}

// reviewDue: what tada cannot know, such as a change without a tier, needs a review.
func reviewDue(policy string, tier *gates.Tier) bool {
	switch policy {
	case backlog.ReviewNever, backlog.ReviewByHand:
		return false
	case backlog.ReviewHighRisk:
		return tier == nil || tier.Tier == definition.HighTier
	}
	return true
}

// look is one review.
func (r *pipelineRun) look(ctx workflow.Context, step definition.Step) (Review, error) {
	in := r.Next
	in.Review = nil // a reviewer does not get to know that there was another one
	in.Name, in.Attempt, in.Definition = step.ID, r.Count[step.ID]+1, step.Agent
	ctx = workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{
		WorkflowID: fmt.Sprintf("%s-%s-%d", WorkflowID(in.Run), step.ID, in.Attempt),
	})
	var done Review
	if err := workflow.ExecuteChildWorkflow(ctx, ReviewStep, in).Get(ctx, &done); err != nil {
		return Review{}, err
	}
	r.Count[step.ID] = done.Attempt
	return done, nil
}

// ReviewStep lets a reviewer work until there is a usable review, or it has tried
// often enough. It is a workflow of its own, like AgentStep.
func ReviewStep(ctx workflow.Context, in StepInput) (Review, error) {
	var a *Activities
	long := activities(ctx, 6*time.Hour, 15)
	for try := 1; ; try++ {
		var done Reviewed
		if err := workflow.ExecuteActivity(long, a.Review, in).Get(ctx, &done); err != nil {
			return Review{}, err
		}
		result := Review{Step: in.Name, Attempt: in.Attempt, Tree: done.Tree, Blocks: done.Blocks}
		switch reason := done.Outcome.Reason; {
		case reason == agentrun.Finished:
			return result, nil
		case reason == agentrun.Interrupted:
			return Review{}, person("the reviewer did not finish (%s): %s", reason, done.Outcome.Detail)
		case try >= maxReviews:
			result.Missing = reason
			return result, nil
		}
		in.Attempt++
	}
}

// Review runs the agent of a reviewer. What it found is in the artifact
// review-findings of the step.
func (a *Activities) Review(ctx context.Context, in StepInput) (done Reviewed, err error) {
	err = a.step(ctx, in.Name, in, func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error {
		record, err := a.Runner.Store.Get(ctx, step)
		if err != nil && !errors.Is(err, agentrun.ErrNotRunning) {
			return err
		}
		if done.Outcome = record.Outcome; !record.Ended { // by an earlier call
			if done.Outcome, err = a.lookAt(ctx, in, step, run); err != nil {
				return err
			}
		}
		done.Outcome.Detail = shorten(done.Outcome.Detail, 1500)
		if done.Outcome.Reason != agentrun.Finished {
			return nil
		}
		content, err := a.artifacts().Written(ctx, step, definition.ReviewFindings)
		if err != nil {
			return err
		}
		var findings artifact.ReviewFindings
		if err := json.Unmarshal(content, &findings); err != nil {
			return err
		}
		done.Tree = findings.Tree
		for _, f := range findings.Findings {
			if f.Blocks {
				done.Blocks++
			}
		}
		return nil
	})
	return done, err
}

func (a *Activities) lookAt(ctx context.Context, in StepInput, step uuid.UUID, run db.GetRunRow) (outcome agentrun.Outcome, err error) {
	settings, err := parseSettings(run.Settings)
	if err != nil {
		return outcome, err
	}
	followed, err := a.version(ctx, in.Plan.Definitions)
	if err != nil {
		return outcome, err
	}
	agent, ok := followed.Set.Agents[in.Definition]
	if !ok {
		return outcome, person("there is no agent %s any more", in.Definition)
	}
	if err := supportedReviewer(agent); err != nil { // this worker can be newer than the run
		return outcome, person("%v", err)
	}
	if settings, err = settings.of(agent.Role); err != nil {
		return outcome, err
	}
	agent.Executor, agent.Model = settings.Executor, definition.Model{Primary: settings.Model}
	snapshot, err := a.Images.Open(ctx, in.Plan.Image)
	if err != nil {
		return outcome, err
	}
	instructions, err := a.contextFiles(ctx, run.StagingName, in.Plan.Product)
	if err != nil {
		return outcome, err
	}
	limits, err := a.limits(ctx, in, step, run, agent)
	if err != nil {
		return outcome, err
	}
	used, err := usedBy(followed, settings, in)
	if err != nil {
		return outcome, err
	}
	c, _, remove, err := a.clone(ctx, a.remote(run.StagingName, mainBranch), a.remote(run.StagingName, runcreds.Branch(in.Run)))
	if err != nil {
		return outcome, err
	}
	defer remove()
	body := run.Body
	if run.Backlog != "" {
		body += "\n\n" + run.Backlog
	}
	runner := *a.Runner
	runner.Issuer = onlyModel{issuer{a.Keeper, settings, in.Run, limits.time + 10*time.Minute, nil}}
	reviewer := review.Reviewer{Agent: agent, Prompt: followed.Set.Prompts[agent.Prompt], Runs: &runner, Artifacts: a.artifacts()}
	result, err := reviewer.Review(ctx, review.Job{
		Run: in.Run, Step: step, Title: run.Title, Body: body, Snapshot: snapshot, Files: before(c, in.Plan.Base.Commit), Context: instructions,
		GatewayMode: settings.GatewayMode, DataLevel: run.DataLevel, Definitions: used,
		MaxSteps: limits.calls, MaxTime: limits.time, MaxQuiet: limits.quiet, Until: run.Deadline.Time,
	})
	return result.Outcome, err
}

// before returns the files of the version below the change.
func before(c *gitclone.Clone, commit string) func(context.Context, io.Writer) error {
	return func(ctx context.Context, to io.Writer) error { return c.Archive(ctx, commit, to) }
}

// onlyModel gives a step a token for its model, and none for git. The user of the
// run stays as it is.
type onlyModel struct{ issuer }

// Credentials implements agentrun.Issuer.
func (i onlyModel) Credentials(ctx context.Context, step uuid.UUID) (agentrun.Credentials, error) {
	c, err := i.keeper.Renew(ctx, i.settings.claims(i.run, step), i.lifetime)
	return agentrun.Credentials{ModelToken: c.ModelToken}, err
}

// reviews says that the agent judges a change.
func reviews(agent definition.Agent) bool {
	return slices.Contains(agent.Outputs, definition.ReviewFindings)
}

// supportedReviewer: internal/review can run the agent, with the model that the
// settings of the run have for its role.
func supportedReviewer(agent definition.Agent) error {
	if err := supportedStart(agent); err != nil {
		return err
	}
	agent.Model.Primary = cmp.Or(agent.Model.Primary, "of the run")
	if err := (&review.Reviewer{Agent: agent}).Check(); err != nil {
		return fmt.Errorf("the agent %s: %w", agent.Name, err)
	}
	return nil
}

// flat returns all steps in the order of the definition.
func flat(steps []definition.Step) (all []definition.Step) {
	for _, step := range steps {
		all = append(all, step)
		all = append(all, flat(step.Steps)...)
	}
	return all
}

// supportedReview: the one reviewer sees the results of the gates for the change
// that a person gets, so nobody changes it afterwards.
func supportedReview(set *definition.Set, steps []definition.Step) error {
	all := flat(steps)
	isReview := func(s definition.Step) bool { return s.Kind == definition.AgentStep && reviews(set.Agents[s.Agent]) }
	at := slices.IndexFunc(all, isReview)
	if at < 0 {
		return nil
	}
	switch {
	case slices.ContainsFunc(all[at+1:], isReview):
		return errors.New("it can have only one step with a reviewer")
	case at == 0 || all[at-1].Kind != definition.GateStep:
		return fmt.Errorf("the reviewer in the step %s needs a step with gates directly before it", all[at].ID)
	case slices.ContainsFunc(all[at+1:], func(s definition.Step) bool { return s.Kind == definition.AgentStep }):
		return fmt.Errorf("no agent can change the code after the reviewer in the step %s", all[at].ID)
	case !slices.ContainsFunc(all[at+1:], func(s definition.Step) bool { return s.Kind == definition.HumanApproval }):
		return fmt.Errorf("after the reviewer in the step %s, a person must decide", all[at].ID)
	}
	return nil
}
