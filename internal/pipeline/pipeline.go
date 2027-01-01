package pipeline

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/workflow"

	"tada/internal/agentrun"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gates"
	"tada/internal/gen/db"
	"tada/internal/interpreter"
	"tada/internal/pg"
	"tada/internal/platformconfig"
)

// pipelineName is the older pipeline, only for bug fixes. The pipelines
// backlog.Planner and backlog.Rework change no code.
const pipelineName = "bugfix"

// workName is the pipeline for every type of work, with a reviewer. A run only
// has it if a person chooses it (TASK-21.23 [General pipeline]).
const workName = backlog.General

// planTool stores what a planner makes.
const planTool = "backlog/plan"

// askTool asks a yes or a no of a person, and ends the run.
const askTool = "backlog/ask"

// stepTools change a plan in small steps. An agent needs all of them for a rework.
var stepTools = []string{"backlog/plan_change", "backlog/plan_add", "backlog/plan_remove", "backlog/plan_about", "backlog/plan_show"}

// roundsAtOnce is how many rounds of loops one execution of Pipeline does,
// before it continues as new.
const roundsAtOnce = 5

// PipelineInput starts a run, or goes on with it.
type PipelineInput struct {
	Run uuid.UUID
	// Progress is nil at the start.
	Progress *Progress `json:",omitempty"`
}

// Progress is what a workflow takes along when it continues as new.
type Progress struct {
	// Pipeline is the one that the run began with.
	Pipeline definition.Pipeline
	Position interpreter.Position
	// Next has what the next step gets, except its name and attempt.
	Next StepInput
	// Count says how often each step ran. The attempt of a step is its number in
	// the run.
	Count map[string]int
	// Lost sandboxes.
	Lost int
	// Made is what a planner has made, for the end of the run.
	Made string `json:",omitempty"`
	// Ended is how an agent ended the run, or its last try, without a change.
	Ended string `json:",omitempty"`
	// Reviewers are those of Flow.
	Reviewers []string `json:",omitempty"`
	// OptionalReview is that of Flow.
	OptionalReview bool `json:",omitempty"`
	// Skip: a person has just handed the work back, so the next agent has nothing
	// to do, and the gates judge it.
	Skip bool `json:",omitempty"`
	// Lent: a person had the run. It goes back to them when no try is left.
	Lent bool `json:",omitempty"`
	// Shown is the tree of Next.Head if the gates found nothing in it that must not
	// be on GitHub. Empty: they did, or have not judged it.
	Shown string `json:",omitempty"`
	// Draft says what is missing in the change with which the run ends.
	Draft string `json:",omitempty"`
	// AnotherReview: the tier of the tree that the gates judged last asks for a
	// second review.
	AnotherReview bool `json:",omitempty"`
	// Repeated: tada has repeated the gates of this run by itself (gate).
	Repeated bool `json:",omitempty"`
}

// Flow is a pipeline with what the workflow has to know about its agents.
type Flow struct {
	definition.Pipeline
	// Reviewers are the steps whose agent judges the change and leaves none.
	Reviewers []string `json:",omitempty"`
	// OptionalReview: the review policy decides whether the reviewer works. False in
	// one from before TASK-21.38.
	OptionalReview bool `json:",omitempty"`
	// Version of the definitions, which the run follows to its end. 0 in one from
	// before TASK-21.34.
	Version int `json:",omitempty"`
}

// Pipeline leads a run through the steps of its definition, to a change
// or to a person. A change of it, of AgentStep, of ReviewStep or of internal/interpreter must still
// replay the recorded histories in testdata.
func Pipeline(ctx workflow.Context, in PipelineInput) error {
	progress, more, err := interpret(ctx, in)
	if more {
		return workflow.NewContinueAsNewError(ctx, Pipeline, PipelineInput{Run: in.Run, Progress: progress})
	}
	ending := Ending{Run: in.Run}
	if progress != nil {
		ending.Reason, ending.With = progress.Made, progress.Ended
		if progress.Draft != "" {
			ending.Reason, ending.Draft = progress.Draft, true
		}
	}
	return end(ctx, ending, err)
}

// interpret returns true if the workflow must continue as new.
func interpret(ctx workflow.Context, in PipelineInput) (*Progress, bool, error) {
	r := pipelineRun{Progress: in.Progress}
	// Hostile code can end its own sandbox, which looks like a gate that broke.
	r.short, r.judging = activities(ctx, 15*time.Minute, 15), activities(ctx, 6*time.Hour, gateAttempts)
	if r.Progress == nil {
		r.Progress = &Progress{Next: StepInput{Run: in.Run}, Count: map[string]int{}}
		if err := r.begin(); err != nil {
			return nil, false, err
		}
	}
	next, err := interpreter.Interpreter{
		Handlers: map[definition.StepKind]interpreter.Handler{
			definition.AgentStep:     r.agent,
			definition.GateStep:      r.gate,
			definition.HumanApproval: r.approval,
			definition.Promote:       promote,
			definition.AwaitInput:    r.await,
			// PRFollowup is the part of another run: Definition.
		},
		Rounds:    roundsAtOnce,
		Exhausted: r.exhausted,
	}.Run(ctx, r.Pipeline.Steps, r.Position)
	if problem, ok := errors.AsType[*interpreter.Problem](err); ok {
		if problem.Kind == definition.LoopUntil {
			err = hard("the change was not good enough after %d tries of the agent: %s", problem.Rounds, problem.Text)
		} else {
			err = person("%v", problem)
		}
	}
	if isTooHard(err) && r.draft(reason(err)) {
		err = nil
	}
	r.Position = next
	return r.Progress, next != nil, err
}

// draft delivers a change that is not good enough after the last try, if it is
// safe to show and nobody has to approve it (ADR-0040). Without that, the run ends
// as it would have.
func (r *pipelineRun) draft(why string) bool {
	if r.Shown == "" || r.Next.Plan.Head != nil || r.Next.Plan.Change != nil { // an open pull request stays as it was, and so does a change that waits
		return false
	}
	var a *Activities
	var delivery Delivery
	r.Next.Tree, r.Next.Unready = r.Shown, why
	err := r.do(r.short, stepDeliver, a.Deliver, &delivery)
	r.Next.Unready, r.Draft = "", delivery.Draft
	return err == nil && r.Draft != ""
}

// pipelineRun does the steps of one run in the workflow.
type pipelineRun struct {
	*Progress
	short, judging workflow.Context
	// asked is the last agent that made no change, for the await_input after it.
	asked string
}

// begin does what comes before the first step of every pipeline.
func (r *pipelineRun) begin() error {
	var a *Activities
	// Once for the whole run, so that a newer worker cannot change its steps.
	var flow Flow
	if err := workflow.ExecuteActivity(r.short, a.Definition, r.Next.Run).Get(r.short, &flow); err != nil {
		return err
	}
	r.Pipeline, r.Reviewers, r.OptionalReview = flow.Pipeline, flow.Reviewers, flow.OptionalReview
	if err := workflow.ExecuteActivity(r.short, a.Start, r.Next.Run, flow.Version).Get(r.short, &r.Next.Plan); err != nil {
		return err
	}
	r.Next.Head = r.Next.Plan.Base
	if plans(r.Pipeline.Name) { // no change, so nothing to compare
		return nil
	}
	err := r.do(r.judging, stepBaseline, a.Baseline, nil)
	r.Next.Head = r.Next.Plan.begins()
	if err == nil && r.Next.Plan.Change != nil {
		err = r.takeUp()
	}
	return err
}

func (r *pipelineRun) do(ctx workflow.Context, name string, activity, result any) error {
	r.Count[name]++
	in := r.Next
	in.Name, in.Attempt = name, r.Count[name]
	return workflow.ExecuteActivity(ctx, activity, in).Get(ctx, result)
}

// judge runs the gates of a step. After the last try, a change also goes on if a
// person can approve it in spite of what failed (ADR-0046).
func (r *pipelineRun) judge(step definition.Step, last bool) (Verdict, error) {
	var a *Activities
	var verdict Verdict
	r.Next.Stages, r.Next.Last, r.Next.Tiers = step.Stages, last, r.Pipeline.Tiers
	err := r.do(r.judging, step.ID, a.Judge, &verdict)
	r.Next.Stages, r.Next.Last, r.Next.Tiers = nil, false, nil
	r.AnotherReview = verdict.AnotherReview // of this tree only
	verdict.Passed = verdict.Passed || last && len(verdict.Open) > 0
	if r.Shown = ""; err == nil && verdict.Safe && !verdict.Stop {
		r.Shown = verdict.Tree
	}
	if err == nil && verdict.Passed {
		r.Next.Tree = verdict.Tree
	}
	return verdict, err
}

// again ends a round. The next agent gets what the last attempt of a step says.
func (r *pipelineRun) again(step, problem string) interpreter.Result {
	r.Next.From, r.Next.Source = step, r.Count[step]
	return interpreter.Result{Next: interpreter.Again, Problem: problem}
}

func (r *pipelineRun) agent(ctx workflow.Context, step definition.Step, round int) (interpreter.Result, error) {
	if slices.Contains(r.Reviewers, step.ID) {
		if handed, err := r.hold(ctx); err != nil || handed {
			return interpreter.Result{Next: interpreter.Restart}, err
		}
		return r.review(ctx, step, round)
	}
	if r.Skip {
		r.Skip = false
		return interpreter.Result{}, nil
	}
	var in AgentInput
	var done AgentResult
	for { // a pause lets another agent go on, and that is not another try
		if handed, err := r.hold(ctx); err != nil || handed {
			return interpreter.Result{Next: interpreter.Restart}, err
		}
		in = AgentInput{Step: r.Next, Commit: r.Count[stepCommit] + 1, Lost: r.Lost, Drafts: plans(r.Pipeline.Name)}
		in.Step.Name, in.Step.Attempt, in.Step.Definition = step.ID, r.Count[step.ID]+1, step.Agent
		in.Step.Handed = false // what this agent leaves is its own work
		in.Step.Awaits = awaited(r.Pipeline.Steps, step.ID)
		child := workflow.WithChildOptions(ctx, workflow.ChildWorkflowOptions{
			WorkflowID: fmt.Sprintf("%s-%s-%d", WorkflowID(r.Next.Run), step.ID, in.Step.Attempt),
		})
		done = AgentResult{}
		if err := workflow.ExecuteChildWorkflow(child, AgentStep, in).Get(ctx, &done); err != nil {
			return interpreter.Result{}, err
		}
		if !done.Paused {
			break
		}
		r.keepPaused(in, step.ID, done)
		if handed, err := r.pause(ctx); err != nil || handed {
			return interpreter.Result{Next: interpreter.Restart}, err
		}
	}
	if in.Drafts {
		r.Count[step.ID], r.Lost, r.Made = done.Attempt, done.Lost, done.Made
		return interpreter.Result{}, nil
	}
	if done.Ended == endUnchanged { // the gates and the reviewer look at the same change again
		r.Count[step.ID], r.Lost = done.Attempt, done.Lost
		r.Next.From, r.Next.Source = "", 0
		if r.Next.Unfinished { // not the same: an agent before the pause has changed it
			r.Next.Unfinished, r.Next.Handed, r.Next.Agent, r.Next.Review = false, false, step.ID, nil
			r.Next.TimedOut = nil
		}
		return interpreter.Result{}, nil
	}
	if done.Ended != "" { // nothing was committed, and no gate has anything to judge
		r.Count[step.ID], r.Lost, r.Ended = done.Attempt, done.Lost, done.Ended
		if in.Step.Awaits {
			r.asked = step.ID
			return interpreter.Result{}, nil // await decides
		}
		return interpreter.Result{Next: interpreter.End}, nil
	}
	r.Count[step.ID], r.Count[stepCommit], r.Lost = done.Attempt, in.Commit, done.Lost
	r.Shown = "" // also if the commit was refused: then nothing of the run is shown
	if done.Committed.Refused != "" {
		return r.again(stepCommit, done.Committed.Refused), nil
	}
	r.Next.Head, r.Next.Agent = done.Committed.Head, step.ID
	r.Next.From, r.Next.Source = "", 0
	r.Next.Review, r.Next.Unfinished, r.Next.Handed, r.Next.TimedOut = nil, false, false, nil
	return interpreter.Result{}, nil
}

func (r *pipelineRun) gate(ctx workflow.Context, step definition.Step, round int) (interpreter.Result, error) {
	if handed, err := r.hold(ctx); err != nil || handed {
		return interpreter.Result{Next: interpreter.Restart}, err
	}
	last := round >= rounds(r.Pipeline.Steps, step.ID)
	verdict, err := r.judge(step, last)
	if err == nil && len(verdict.TimedOut) > 0 && !r.Repeated {
		// No agent can do anything about tests that hang by chance. Once in a run,
		// because each time can take as long as the limit. A step of its own has its
		// own report and sign of life. Older histories have no such verdict.
		r.Repeated, r.Next.TimedOut = true, verdict.TimedOut
		if handed, err := r.hold(ctx); err != nil || handed {
			return interpreter.Result{Next: interpreter.Restart}, err
		}
		verdict, err = r.judge(step, last)
	}
	if err == nil && (!verdict.Passed || len(verdict.TimedOut) > 0) {
		r.Next.TimedOut = verdict.TimedOut // after a pass, the reason of the repeat stays
	}
	switch {
	case err != nil:
		return interpreter.Result{}, err
	case verdict.Passed:
		return interpreter.Result{}, nil
	case verdict.Stop && r.Lent: // no agent may repair it, but the person can
		r.again(step.ID, verdict.Summary)
		return interpreter.Result{Next: interpreter.Restart}, r.lend(ctx, "The gates refuse the change, and no agent may repair that: "+verdict.Summary)
	case verdict.Stop:
		return interpreter.Result{}, hard("the gates refused the change: %s", verdict.Summary)
	}
	return r.again(step.ID, verdict.Summary), nil
}

// rounds is how often the loop around a step can run; 0 without one.
func rounds(steps []definition.Step, id string) int {
	for _, step := range steps {
		if slices.ContainsFunc(step.Steps, func(s definition.Step) bool { return s.ID == id }) {
			return step.MaxRounds
		}
		if most := rounds(step.Steps, id); most > 0 {
			return most
		}
	}
	return 0
}

// approval makes the tree that passed the change of the run, which a person can
// approve. Nobody waits here: the decision is in the database, and the next step
// is always promote. The loop is only for histories from before every change
// stood alone, in which staging could move: Deliver never says so any more.
func (r *pipelineRun) approval(ctx workflow.Context, approval definition.Step, _ int) (interpreter.Result, error) {
	if handed, err := r.hold(ctx); err != nil || handed {
		return interpreter.Result{Next: interpreter.Restart}, err
	}
	var a *Activities
	for updates := 0; ; updates++ {
		var delivery Delivery
		if err := r.do(r.short, stepDeliver, a.Deliver, &delivery); err != nil || delivery.Moved == "" {
			r.Draft = delivery.Draft
			return interpreter.Result{}, err
		}
		// Staging would get another tree than the one that was judged. So the
		// gates judge the change again, on the newer staging.
		if updates >= maxUpdates {
			return interpreter.Result{}, person("staging moved %d times while the gates ran", updates+1)
		}
		r.Next.Onto = delivery.Moved
		if err := r.do(r.judging, stepBaseline, a.Baseline, nil); err != nil {
			return interpreter.Result{}, err
		}
		for _, step := range judges(r.Pipeline.Steps, approval.ID, r.Reviewers) {
			verdict, err := r.judge(step, true) // the agent does not work again
			if err != nil {
				return interpreter.Result{}, err
			}
			if !verdict.Passed {
				// The agent has not seen the newer staging, so it cannot repair this.
				return interpreter.Result{}, person("the change passed the gates, but not together with a newer change in staging: %s", verdict.Summary)
			}
		}
	}
}

// judges returns the gate steps between the last agent before a step and that
// step: all that judged the newest change. A reviewer changes nothing, so its step
// does not count.
func judges(steps []definition.Step, before string, reviewers []string) (found []definition.Step) {
	var walk func([]definition.Step) bool
	walk = func(steps []definition.Step) bool {
		for _, step := range steps {
			switch {
			case step.ID == before:
				return true
			case step.Kind == definition.AgentStep && !slices.Contains(reviewers, step.ID):
				found = nil
			case step.Kind == definition.GateStep:
				found = append(found, step)
			}
			if walk(step.Steps) {
				return true
			}
		}
		return false
	}
	walk(steps)
	return found
}

// promote ends the run. internal/promotion waits for the approval and opens the
// pull request, without a workflow.
func promote(workflow.Context, definition.Step, int) (interpreter.Result, error) {
	return interpreter.Result{Next: interpreter.End}, nil
}

// AgentInput is what a step of an agent begins with.
type AgentInput struct {
	Step StepInput
	// Commit is the attempt of the commit.
	Commit int
	// Lost sandboxes of the run before this step.
	Lost int
	// Drafts: the agent leaves items of the backlog, and no change to commit.
	Drafts bool `json:",omitempty"`
}

// AgentResult is what a step of an agent leaves.
type AgentResult struct {
	Attempt   int // the last one
	Lost      int // of the run, with those of this step
	Committed Committed
	Made      string `json:",omitempty"` // with Drafts, for a person
	Ended     string `json:",omitempty"` // how the agent ended the run without a change
	Paused    bool   `json:",omitempty"` // stopped by a pause, and Committed has its work, if it left any
}

// AgentStep lets an agent work, in a new sandbox if one is lost, and commits
// its change, or looks for its drafts. It is a workflow of its own for each step of an agent.
func AgentStep(ctx workflow.Context, in AgentInput) (AgentResult, error) {
	var a *Activities
	short, long := activities(ctx, 15*time.Minute, 15), activities(ctx, 6*time.Hour, 15)
	step, lost := in.Step, in.Lost
	ended := ""
	for ; ; step.Attempt++ {
		var outcome agentrun.Outcome
		if err := workflow.ExecuteActivity(long, a.Implement, step).Get(ctx, &outcome); err != nil {
			return AgentResult{}, err
		}
		if outcome.Reason == agentrun.Finished {
			ended = outcome.Ended
			break
		}
		if outcome.Paused {
			result := AgentResult{Attempt: step.Attempt, Lost: lost, Paused: true}
			if outcome.Patch == "" {
				return result, nil
			}
			err := commit(ctx, short, step, in.Commit, true, &result.Committed)
			return result, err
		}
		if lost++; outcome.Reason != agentrun.SandboxLost || lost > maxLost {
			problem := fmt.Sprintf("the agent did not finish (%s): %s", outcome.Reason, outcome.Detail)
			if in.Drafts { // what it had stored stays, and a person should know where
				var made string
				if err := workflow.ExecuteActivity(short, a.Drafted, step.Run).Get(ctx, &made); err == nil {
					problem += ". What it had stored until then stays: " + made
				}
			}
			// Not a limit that ended an agent of which nothing was heard.
			if outcome.Reason == agentrun.OverLimit && !strings.HasPrefix(outcome.Detail, agentrun.NoProgress) {
				return AgentResult{}, hard("%s", problem)
			}
			return AgentResult{}, person("%s", problem)
		}
	}
	result := AgentResult{Attempt: step.Attempt, Lost: lost, Ended: ended}
	if ended != "" {
		return result, nil
	}
	if in.Drafts {
		err := workflow.ExecuteActivity(short, a.Drafted, step.Run).Get(ctx, &result.Made)
		return result, err
	}
	err := commit(ctx, short, step, in.Commit, false, &result.Committed)
	return result, err
}

// commit puts the work of the agent of a step on the branch of the run.
func commit(ctx, short workflow.Context, step StepInput, attempt int, unfinished bool, committed *Committed) error {
	var a *Activities
	step.From, step.Source = step.Name, step.Attempt
	step.Name, step.Attempt, step.Unfinished = stepCommit, attempt, unfinished
	return workflow.ExecuteActivity(short, a.Commit, step).Get(ctx, committed)
}

// Drafted says which plan the agent of a run has stored. A run without one has
// failed, whatever its agent says.
func (a *Activities) Drafted(ctx context.Context, run uuid.UUID) (string, error) {
	q := db.New(a.Pool)
	plan, err := backlog.PlanOf(ctx, q, run)
	if err != nil {
		return "", err
	}
	if plan == "" {
		_, err := q.GetPlanRound(ctx, pg.UUID(run))
		if err == nil {
			return "", person("the agent ended without a change of the plan. Its transcript says why. If it could not use the tools for that, an administrator has to approve them: tada tools show backlog/plan_change")
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		return "", person("the agent ended without a plan, so there are no drafts. Its transcript says why. If it could not use backlog/plan, an administrator has to approve that tool: tada tools show backlog/plan")
	}
	return plan, nil
}

// Definition returns the pipeline for a new run, from the newest version of the
// definitions, which the run then follows. Its steps are data of tada, and
// small, so they can be in the history (ADR-0032). A follow-up has only the steps
// for that, and every other run all but those.
func (a *Activities) Definition(ctx context.Context, run uuid.UUID) (Flow, error) {
	if run == uuid.Nil { // from a workflow of an older worker, which had only this one
		followed, err := a.version(ctx, 0)
		if err != nil {
			return Flow{}, err
		}
		return flowOf(followed, pipelineName, false)
	}
	row, err := db.New(a.Pool).GetRun(ctx, pg.UUID(run))
	if err != nil {
		return Flow{}, err
	}
	settings, err := parseSettings(row.Settings)
	if err != nil {
		return Flow{}, err
	}
	f, err := followupOf(ctx, db.New(a.Pool), run)
	if err != nil {
		return Flow{}, err
	}
	followed, err := a.version(ctx, 0)
	if err != nil {
		return Flow{}, err
	}
	return flowOf(followed, settings.pipeline(), f != nil)
}

func flowOf(followed platformconfig.Loaded, name string, followup bool) (Flow, error) {
	pipeline, err := pipelineOf(followed.Set, name)
	if err != nil {
		return Flow{}, err
	}
	if _, ok := followupStep(pipeline); followup && !ok {
		return Flow{}, person("the pipeline %s has no step for what is said about a pull request", name)
	}
	flow := Flow{Pipeline: part(pipeline, followup), Version: followed.Number}
	for _, step := range flat(flow.Steps) {
		if step.Kind == definition.AgentStep && reviews(followed.Set.Agents[step.Agent]) {
			flow.Reviewers = append(flow.Reviewers, step.ID)
			flow.OptionalReview = step.Optional // supportedReview: there is only one
		}
	}
	return flow, nil
}

// supported refuses what the language allows and this version cannot do, so that
// no part of a definition is ignored without a word.
func supported(set *definition.Set, pipeline definition.Pipeline) error {
	if plans(pipeline.Name) {
		if len(pipeline.Steps) != 1 || pipeline.Steps[0].Kind != definition.AgentStep {
			return errors.New("it must have one step, with an agent")
		}
		agent := set.Agents[pipeline.Steps[0].Agent]
		if reworks(agent) != (pipeline.Name == backlog.Rework) {
			return fmt.Errorf("the agent %s is for the other pipeline that plans: only %s reads drafts", agent.Name, backlog.Rework)
		}
		return supportedPlanner(agent)
	}
	if err := supportedPart(set, part(pipeline, false).Steps); err != nil {
		return err
	}
	step, ok := followupStep(pipeline)
	if !ok {
		return nil
	}
	if slices.ContainsFunc(flat(step.Steps), func(s definition.Step) bool { return s.Kind == definition.AwaitInput }) {
		return fmt.Errorf("the step %s cannot wait for a person: they answer on the pull request", step.ID)
	}
	if err := supportedPart(set, step.Steps); err != nil {
		return fmt.Errorf("in the step %s: %w", step.ID, err)
	}
	return nil
}

// supportedPart is for the steps of one run.
func supportedPart(set *definition.Set, steps []definition.Step) error {
	if n := len(steps); n == 0 || steps[n-1].Kind != definition.Promote {
		return errors.New("its last step must be promote, or its change stays where nobody sees it")
	}
	if err := supportedSteps(set, steps); err != nil {
		return err
	}
	return supportedReview(set, steps)
}

func supportedSteps(set *definition.Set, steps []definition.Step) error {
	for i, step := range steps {
		if slices.Contains([]string{stepBaseline, stepCommit, stepDeliver, stepResume, stepTakeUp}, step.ID) {
			return fmt.Errorf("the name %s belongs to a step of tada", step.ID)
		}
		var err error
		switch step.Kind {
		case definition.LoopUntil:
			err = supportedSteps(set, step.Steps)
		case definition.AgentStep:
			if agent := set.Agents[step.Agent]; reviews(agent) {
				err = supportedReviewer(agent)
			} else {
				err = supportedAgent(agent)
			}
		case definition.GateStep:
			if _, wrong := gates.NewPlan(step.Stages, set.Gates); wrong != nil {
				err = fmt.Errorf("the gates of the step %s: %w", step.ID, wrong)
			}
		case definition.HumanApproval:
			// internal/promotion promotes every change that is approved.
			if i+1 == len(steps) || steps[i+1].Kind != definition.Promote {
				err = fmt.Errorf("after the step %s, the next one must be promote", step.ID)
			}
		case definition.AwaitInput: // the check of the definitions looks at the step before
		case definition.Promote:
			if i+1 < len(steps) {
				err = fmt.Errorf("nothing can follow the step %s yet", step.ID)
			}
		default:
			err = fmt.Errorf("the step %s is of the kind %s, which tada cannot do yet", step.ID, step.Kind)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// readable are the inputs that text has words for.
var readable = []definition.Artifact{definition.WorkItem, definition.GateResults, definition.Diff, definition.Plan, definition.Answers, definition.ReviewFindings, definition.PRFeedback}

// supportedAgent: a run takes a patch from an agent, and what the agent says
// about it in a plan.
func supportedAgent(agent definition.Agent) error {
	unknown := func(name definition.Artifact) bool { return !slices.Contains(readable, name) }
	switch {
	case !slices.Equal(slices.Sorted(slices.Values(agent.Outputs)), []definition.Artifact{definition.Diff, definition.Plan}) && !slices.Equal(agent.Outputs, []definition.Artifact{definition.Diff}):
		return fmt.Errorf("the agent %s must have a diff as its output, and can have a plan next to it", agent.Name)
	case slices.ContainsFunc(slices.Sorted(maps.Keys(agent.Inputs)), unknown):
		return fmt.Errorf("the agent %s can only read %v", agent.Name, readable)
	case agent.Repository != definition.Write: // nothing holds an agent to the tests yet
		return fmt.Errorf("the agent %s must have the right write on the repository", agent.Name)
	}
	return supportedStart(agent)
}

// reworks says that the agent changes a plan that exists.
func reworks(agent definition.Agent) bool {
	_, reads := agent.Inputs[definition.Drafts]
	return reads
}

// supportedPlanner: the agent reads a specification, and for a rework also the
// request and the plan. It leaves drafts, with the tools for them. tada takes no
// change of the repository from it.
func supportedPlanner(agent definition.Agent) error {
	reads, tools := []definition.Artifact{definition.WorkItem}, []string{planTool}
	if reworks(agent) {
		reads, tools = []definition.Artifact{definition.Drafts, definition.Request, definition.WorkItem}, stepTools
	}
	missing := slices.IndexFunc(tools, func(tool string) bool { return !slices.Contains(agent.Tools, tool) })
	switch {
	case !slices.Equal(agent.Outputs, []definition.Artifact{definition.Drafts}):
		return fmt.Errorf("the agent %s must have drafts as its only output", agent.Name)
	case !slices.Equal(slices.Sorted(maps.Keys(agent.Inputs)), reads):
		return fmt.Errorf("the agent %s must read %v, and nothing else", agent.Name, reads)
	case agent.Repository != definition.Read:
		return fmt.Errorf("the agent %s must have the right read on the repository", agent.Name)
	case missing >= 0:
		return fmt.Errorf("the agent %s needs the tool %s", agent.Name, tools[missing])
	}
	return supportedStart(agent)
}

// supportedStart: the settings of the run choose the executor, and have the model
// of each role.
func supportedStart(agent definition.Agent) error {
	switch {
	case agent.Model.Fallback != "":
		return fmt.Errorf("the agent %s has a fallback for its model, which tada cannot use yet", agent.Name)
	case len(agent.Sandbox.Egress.Addresses) > 0:
		return fmt.Errorf("the agent %s can have no extra addresses", agent.Name)
	}
	return nil
}
