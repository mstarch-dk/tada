package pipeline

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/workflow"

	"tada/internal/artifact"
	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gitclone"
	"tada/internal/interpreter"
	"tada/internal/pg"
	"tada/internal/runcontrol"
	"tada/internal/runcreds"
)

// A run that waits for a person after a step of its agent (ADR-0040). While it
// waits, only its workflow and its rows exist: no sandbox, no credentials and no
// place among the runs. README.md has the whole way.

// endPlan is how a try ends whose agent had to leave only a plan. The other ways
// are those of artifact.Plan.
const endPlan = "plan"

// endUnchanged is how a try ends that leaves the change as it is, because its
// agent finds the reviewer wrong, or because the tests of the gates only reached
// their time limit.
const endUnchanged = "unchanged"

// The kinds of a wait: run_waits.kind.
const (
	forPlan     = "plan"
	forQuestion = "question"
	forPause    = runcontrol.ForPause
	forTakeover = runcontrol.ForTakeover
)

// stepResume brings a run that waited to the repository of now.
const stepResume = "resume"

// wake tells a workflow to look whether its run may go on. It has no content: the
// database decides, so one signal too many does no harm.
const wake = "wake"

// Decision is what a run does after an agent that made no change.
type Decision string

// Values of Decision.
const (
	stay  Decision = "wait"
	goOn  Decision = "go on" // the agent works again at once
	leave Decision = "end"
)

// WaitInput is a step of an agent that ended with a plan or with a question.
type WaitInput struct {
	Run     uuid.UUID
	Step    string
	Attempt int
	Ended   string
	// Last: the agent may not ask again, so a question ends the run.
	Last bool `json:",omitempty"`
}

// Resumed is where a run goes on after it waited.
type Resumed struct {
	Waits bool // still
	Plan  Plan
	Head  Point
	// Handed: a person had taken the run over and hands it back. Changed says that
	// there is a change to commit, and Refused why tada cannot take it.
	Handed, Changed bool   `json:",omitempty"`
	Refused         string `json:",omitempty"`
	// Moved: the base or the environment is another one, so that the tests must
	// run without the change again.
	Moved bool
}

// awaited says whether an await_input follows this step.
func awaited(steps []definition.Step, id string) bool {
	for i, step := range steps {
		if step.ID == id {
			return i+1 < len(steps) && steps[i+1].Kind == definition.AwaitInput
		}
		if awaited(step.Steps, id) {
			return true
		}
	}
	return false
}

// await lets the workflow sleep until a person has answered. No timer runs: a run
// can wait as long as it takes.
func (r *pipelineRun) await(ctx workflow.Context, step definition.Step, round int) (interpreter.Result, error) {
	if r.Ended == "" {
		return interpreter.Result{}, nil // there is a change, or a commit was refused
	}
	var a *Activities
	in := WaitInput{Run: r.Next.Run, Step: r.asked, Attempt: r.Count[r.asked], Ended: r.Ended, Last: round >= step.MaxRounds}
	var decision Decision
	if err := workflow.ExecuteActivity(r.short, a.Wait, in).Get(ctx, &decision); err != nil {
		return interpreter.Result{}, err
	}
	switch decision {
	case leave:
		return interpreter.Result{Next: interpreter.End}, nil
	case stay:
		handed, err := r.sleep(ctx)
		if err != nil {
			return interpreter.Result{}, err
		}
		if handed {
			r.Ended = ""
			return interpreter.Result{Next: interpreter.Restart}, nil
		}
	}
	r.Ended = ""
	return interpreter.Result{Next: interpreter.Again, Problem: "the agent has asked too often"}, nil
}

// sleep ends when the run goes on, and says whether a person had taken it over and
// has handed it back.
func (r *pipelineRun) sleep(ctx workflow.Context) (handed bool, err error) {
	var a *Activities
	signals := workflow.GetSignalChannel(ctx, wake)
	for {
		signals.Receive(ctx, nil)
		in := r.Next
		in.Name, in.Attempt = stepResume, r.Count[stepResume]+1
		var resumed Resumed
		if err := workflow.ExecuteActivity(r.short, a.Resume, in).Get(ctx, &resumed); err != nil {
			return false, err
		}
		if resumed.Waits {
			continue
		}
		r.Count[stepResume]++
		if resumed.Handed {
			waits, err := r.takeBack(ctx, resumed)
			if err != nil || !waits {
				return true, err
			}
			continue
		}
		r.Next.Plan, r.Next.Head = resumed.Plan, resumed.Head
		if resumed.Moved {
			r.Next.Review = nil // it was about the change on the older main
			return false, r.do(r.judging, stepBaseline, a.Baseline, nil)
		}
		return false, nil
	}
}

// Wait decides whether a run waits for a person, and lets it wait: in one
// transaction for the run and its item, and then without credentials and
// sandboxes. It can be repeated.
func (a *Activities) Wait(ctx context.Context, in WaitInput) (decision Decision, err error) {
	err = a.guard(ctx, in.Run, func(ctx context.Context) error {
		q := db.New(a.Pool)
		step, err := a.find(ctx, in.Run, in.Step, in.Attempt)
		if err != nil {
			return err
		}
		point, err := q.GetWaitingPoint(ctx, step.ID)
		if err != nil {
			return err
		}
		if decision = decide(point, in); decision != stay {
			return nil
		}
		if !point.Waited {
			content, err := q.GetEndingPlan(ctx, db.GetEndingPlanParams{RunID: pg.UUID(in.Run), EndedWith: in.Ended})
			if err != nil {
				return err
			}
			plan, err := storedPlan(content)
			if err != nil {
				return person("tada cannot read the plan of the agent: %v", err)
			}
			kind := forQuestion
			if in.Ended == endPlan {
				kind = forPlan
			}
			err = runcontrol.Wait(ctx, a.Pool, in.Run, step.ID.Bytes, kind, func(q *db.Queries) ([]int32, error) {
				return backlog.Ask(ctx, q, in.Run, plan)
			})
			if errors.Is(err, backlog.ErrRefused) {
				return person("the run cannot wait for an answer: %v", err)
			}
			if err != nil {
				return err
			}
		}
		// The database says that the run waits, so nothing can get new ones.
		a.sweep(ctx)
		return a.Keeper.End(ctx, in.Run)
	})
	return decision, err
}

// decide says what a run does after its agent. A run waits for a yes to its plan
// once. In the mode plan it also waits for a question before the work, or if the
// plan that a person accepted met another repository.
func decide(point db.GetWaitingPointRow, in WaitInput) Decision {
	switch {
	case point.Waited:
		return stay
	case in.Ended == endPlan:
		if point.Mode != backlog.ModePlan && point.Mode != backlog.ModeManual || in.Last {
			return goOn // the interpreter counts the rounds
		}
		return stay
	case in.Ended != artifact.EndQuestion || in.Last:
		return leave
	case point.Mode == backlog.ModeManual || point.Mode == backlog.ModePlan && (point.OnlyPlan || point.Moved):
		return stay
	}
	return leave
}

// Resume lets a run go on that a person has answered, on the main and the
// environment of now. It says so if the run still waits.
func (a *Activities) Resume(ctx context.Context, in StepInput) (resumed Resumed, err error) {
	resumed = Resumed{Plan: in.Plan, Head: in.Head}
	err = a.guard(ctx, in.Run, func(ctx context.Context) error {
		_, err := db.New(a.Pool).BeginRun(ctx, db.BeginRunParams{ID: pg.UUID(in.Run), BaseCommit: in.Plan.Base.Commit})
		if errors.Is(err, pgx.ErrNoRows) {
			if active, err := db.New(a.Pool).IsRunActive(ctx, pg.UUID(in.Run)); err != nil || !active {
				return errors.Join(err, errEnded) // guard makes it the end of the run
			}
			resumed.Waits = true
			return a.prepareTakeover(ctx, in)
		}
		return err
	})
	if err != nil || resumed.Waits {
		return resumed, err
	}
	err = a.step(ctx, stepResume, in, func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error {
		followed, err := a.version(ctx, in.Plan.Definitions)
		if err != nil {
			return err
		}
		pipeline, snapshot, err := a.fit(ctx, run, followed.Set)
		if err != nil {
			return err
		}
		if err := runcontrol.LimitRun(ctx, a.Pool, in.Run, pipeline.Budget); err != nil {
			return err
		}
		q := db.New(a.Pool)
		wait, err := q.GetNewestWait(ctx, pg.UUID(in.Run))
		if err != nil {
			return err
		}
		if wait.Kind == forTakeover {
			if err := a.handedBack(ctx, in, step, run, &resumed); err != nil {
				return err
			}
		}
		if wait.Kind == forPause || wait.Kind == forTakeover {
			// It goes on where it was: with the same main, and with the same
			// environment, so that no gate has to begin again.
			if err := q.SetResumed(ctx, pg.UUID(in.Run)); err != nil {
				return err
			}
			return a.endStep(ctx, step, "succeeded", "")
		}
		main, err := a.main(ctx, run.StagingName)
		if err != nil {
			return err
		}
		// main can move between two calls of this, so the first one decides.
		base, err := q.SetBase(ctx, db.SetBaseParams{ID: pg.UUID(in.Run), Before: in.Plan.Base.Commit, BaseCommit: main.Commit})
		if err != nil {
			return err
		}
		resumed.Plan.Product, resumed.Plan.Image = base.String, snapshot.Image
		resumed.Moved = base.String != in.Plan.Base.Commit || snapshot.Image != in.Plan.Image
		if base.String != in.Plan.Base.Commit {
			var files []string
			if resumed.Plan.Base, resumed.Head, files, err = a.follow(ctx, in, run, base.String); err != nil {
				return err
			}
			if err := q.SetMoved(ctx, db.SetMovedParams{RunID: pg.UUID(in.Run), Moved: movedText(files)}); err != nil {
				return err
			}
		}
		if err := q.SetResumed(ctx, pg.UUID(in.Run)); err != nil {
			return err
		}
		return a.endStep(ctx, step, "succeeded", "")
	})
	return resumed, err
}

// follow brings the branch of a run to a newer main, and returns its new base
// and head with the files that changed there. The old head stays in its history.
func (a *Activities) follow(ctx context.Context, in StepInput, run db.GetRunRow, onto string) (base, head Point, files []string, err error) {
	branch := a.remote(run.StagingName, runcreds.Branch(in.Run))
	c, _, remove, err := a.clone(ctx, branch, a.remote(run.StagingName, mainBranch))
	if err != nil {
		return base, head, nil, err
	}
	defer remove()
	if base, err = point(ctx, c, onto); err != nil {
		return base, head, nil, err
	}
	changed, err := c.Changed(ctx, in.Plan.Base.Commit, onto)
	if err != nil {
		return base, head, nil, err
	}
	for _, file := range changed {
		files = append(files, file.Path)
	}
	head = base
	if in.Head != in.Plan.Base {
		if head, err = joined(ctx, c, in, onto); err != nil {
			return base, head, nil, err
		}
	}
	tip, err := c.Resolve(ctx, "refs/tada/0")
	if err != nil {
		return base, head, nil, err
	}
	switch tip {
	case head.Commit: // by an earlier call
		return base, head, files, nil
	case in.Head.Commit:
	default:
		return base, head, nil, person("the branch of the run has commits that tada did not make")
	}
	// The newer main can have changed a protected file, which the user of a run
	// may not push. So tada-bot does it, and the next user gets the rule back.
	if err := a.Keeper.Close(ctx, in.Run, run.StagingName); err != nil {
		return base, head, nil, err
	}
	err = c.Push(ctx, branch, head.Commit)
	if errors.Is(err, gitclone.ErrMoved) {
		err = person("the branch of the run has commits that tada did not make")
	}
	return base, head, files, err
}

// joined merges a newer main into the work of a run. The same input always
// gives the same commit.
func joined(ctx context.Context, c *gitclone.Clone, in StepInput, onto string) (Point, error) {
	tree, conflicts, err := c.Merge(ctx, in.Plan.Base.Commit, onto, in.Head.Commit)
	if err != nil {
		return Point{}, err
	}
	if len(conflicts) > 0 {
		return Point{}, conflict(conflicts)
	}
	old, err := c.Read(ctx, in.Head.Commit)
	if err != nil {
		return Point{}, err
	}
	commit, err := c.Write(ctx, tree, "Newer main for run "+in.Run.String(), old.Date, old.Date, in.Head.Commit, onto)
	return Point{Commit: commit, Tree: tree}, err
}

// movedText names the files that changed while a run waited.
func movedText(files []string) string {
	const most = 100
	note := ""
	if len(files) > most {
		files, note = files[:most], fmt.Sprintf(" and %d more", len(files)-most)
	}
	return shorten(fmt.Sprintf("%q%s", files, note), 20000)
}

// answersText is what people said to a run, in the order in which it got that, or
// nothing if nobody has answered.
func (a *Activities) answersText(ctx context.Context, run uuid.UUID) (string, error) {
	rows, err := db.New(a.Pool).ListAnswers(ctx, pg.UUID(run))
	if err != nil {
		return "", err
	}
	var parts []string
	for _, r := range rows {
		text := r.Answer
		switch r.Kind {
		case forPause:
			if text == "" {
				continue
			}
			text = "A person paused this run while the work was not finished, and has let it go on. They say:\n\n" + text
		case forTakeover:
			if text = strings.TrimSpace(text); r.Handed {
				text = strings.TrimSpace("A person took this work over, changed the code themselves and gave it back. Their change is in the repository already. Keep what they did, unless a check that failed or a finding is about it.\n\n" + text)
			} else if text != "" {
				text = "A person had taken this work over, and gives it back as it is. They say:\n\n" + text
			} else {
				continue
			}
		case forPlan:
			text = "A person has read your plan and lets you do the work."
			if r.Answer != "" {
				text += " They added:\n\n" + r.Answer
			}
		}
		if r.Moved != "" {
			text += "\n\nThe repository changed while you waited for this. It is the newer one now. These files are different: " + r.Moved
		}
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n\n---\n\n"), nil
}

// fit checks that a run can work here now with its definitions, and returns what it
// works with.
func (a *Activities) fit(ctx context.Context, row db.GetRunRow, set *definition.Set) (pipeline definition.Pipeline, snapshot environment.Snapshot, err error) {
	settings, err := parseSettings(row.Settings)
	if err != nil {
		return pipeline, snapshot, err
	}
	if err = a.supports(settings); err != nil {
		return pipeline, snapshot, err
	}
	if pipeline, err = pipelineOf(set, settings.pipeline()); err != nil {
		return pipeline, snapshot, err
	}
	if err = settings.fits(set.AgentsOf(pipeline), set.OptionalRoles(pipeline)); err != nil {
		return pipeline, snapshot, err
	}
	if err = stillFits(set, pipeline, row); err != nil {
		return pipeline, snapshot, err
	}
	if err = hopeless(a.Runner.Sandboxes.Ready(ctx)); err != nil {
		return pipeline, snapshot, err
	}
	name, err := environmentOf(row.ProductName)
	if err != nil {
		return pipeline, snapshot, person("%v", err)
	}
	snapshot, err = a.Images.Latest(ctx, name)
	if errors.Is(err, environment.ErrNoSnapshot) {
		err = person("the environment %s has no snapshot; env-builder makes one", name)
	}
	if err == nil {
		err = servicesThere(ctx, a.Images, snapshot)
	}
	return pipeline, snapshot, err
}

// servicesThere: without the image of a service, every sandbox of the run would
// fail, so a person hears of it before anything costs money.
func servicesThere(ctx context.Context, images Snapshots, snapshot environment.Snapshot) error {
	missing, err := images.Missing(ctx, snapshot.Specification.Services)
	if err != nil || len(missing) == 0 {
		return err
	}
	var names, commands []string
	for _, service := range missing {
		names = append(names, fmt.Sprintf("%s (%s)", service.Name, service.Image))
		commands = append(commands, "`pilot ship "+service.Image+"`")
	}
	return person("the environment %s lacks the image of a service on the sandbox server: %s. Run %s (docs/admin/repositories.md), then start the run again",
		snapshot.Specification.Name, strings.Join(names, ", "), strings.Join(commands, " and "))
}

// stillFits: the run was made with the newest definitions of that moment, and a
// person or the promotion relied on them. The ones that it follows can be newer.
func stillFits(set *definition.Set, pipeline definition.Pipeline, row db.GetRunRow) error {
	if row.WorkType != "" && !slices.Contains(pipeline.TaskTypes, row.WorkType) {
		return person("the definitions changed after the run was made: the pipeline %s is not for the type of work %s any more. Start it again", pipeline.Name, row.WorkType)
	}
	if tools := set.ReadsElsewhere(pipeline); len(tools) > 0 && !row.ReadsElsewhere {
		return person("the definitions changed after the run was made: its agents can now read other private data, with %s. Start it again", strings.Join(tools, ", "))
	}
	return nil
}

// AnswerRun implements tadav1connect.RunServiceHandler. The text gets to the agent
// of the run, as untrusted as the item. StartQueued lets the run go on.
func (a API) AnswerRun(ctx context.Context, req *connect.Request[tadav1.AnswerRunRequest]) (*connect.Response[tadav1.AnswerRunResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := parseID(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	answer := backlog.RunAnswer{Version: req.Msg.ItemVersion, Comment: req.Msg.Comment, Answers: req.Msg.Answers}
	text := ""
	err = runcontrol.GoOn(ctx, a.Pool, run, runcontrol.By{Service: "api", Person: caller.ID, Assistant: caller.Assistant}, func(q *db.Queries, wait db.GetOpenWaitRow) (string, error) {
		switch wait.Kind { // a person ends these, and no assistant
		case forPause:
			return "", fmt.Errorf("%w: a person has paused it, and tada resume run lets it go on", runcontrol.ErrNotWaiting)
		case forTakeover:
			return "", fmt.Errorf("%w: %s has taken it over, and hands it back with tada hand-back", runcontrol.ErrNotWaiting, wait.AskedBy)
		}
		text, err = backlog.AnswerRun(ctx, q, backlog.Person(caller), wait, answer)
		cleaned, _ := clean(text)
		return cleaned, err
	})
	switch {
	case errors.Is(err, runcontrol.ErrNoRun):
		return nil, connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, runcontrol.ErrNotWaiting):
		return nil, connect.NewError(connect.CodeFailedPrecondition, err)
	case errors.Is(err, backlog.ErrInvalid):
		return nil, invalid(err.Error())
	case errors.Is(err, backlog.ErrChanged):
		return nil, connect.NewError(connect.CodeAborted, err)
	case err != nil:
		return nil, internal(precondition(err))
	}
	return connect.NewResponse(&tadav1.AnswerRunResponse{HiddenText: hiddenIn("", text)}), nil
}

// waitOf is what a person reads before they answer.
func waitOf(ctx context.Context, q *db.Queries, run uuid.UUID) (*tadav1.RunWait, error) {
	row, err := q.GetOpenWait(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // somebody has just answered
	}
	if err != nil {
		return nil, err
	}
	if row.Kind == forPause || row.Kind == forTakeover {
		return &tadav1.RunWait{Kind: row.Kind, Since: at(row.Since), Item: row.Item, ItemVersion: row.ItemVersion,
			Pause: &tadav1.RunPause{AskedBy: row.AskedBy, Reason: row.Reason, Since: at(row.Since), Takeover: row.Kind == forTakeover}}, nil
	}
	plan, err := storedPlan(row.Plan)
	if err != nil {
		return nil, err
	}
	wait := &tadav1.RunWait{Kind: row.Kind, Since: at(row.Since), Item: row.Item, ItemVersion: row.ItemVersion, Plan: planMessage(plan)}
	questions, err := q.ListQuestions(ctx, row.WorkItemID)
	if err != nil {
		return nil, err
	}
	for _, question := range questions {
		if slices.Contains(row.Questions, question.Number) {
			wait.Questions = append(wait.Questions, &tadav1.RunQuestion{
				Number: question.Number, Text: question.Text, Answer: question.Answer.String,
				AnsweredBy: backlog.Who(question.AnsweredKind, question.AnsweredLogin, question.AnsweredName, question.AnsweredRun),
			})
		}
	}
	return wait, nil
}

func planMessage(plan artifact.Plan) *tadav1.AgentPlan {
	m := &tadav1.AgentPlan{Summary: plan.Summary, Types: plan.Types, Assumptions: plan.Assumptions, NotDone: plan.NotDone, Risks: plan.Risks}
	for _, s := range plan.Steps {
		text := s.Description
		if len(s.Files) > 0 {
			text += " (" + strings.Join(s.Files, ", ") + ")"
		}
		m.Steps = append(m.Steps, text)
	}
	for _, c := range plan.Criteria {
		planned := &tadav1.PlannedCriterion{Criterion: int32(c.Criterion), NotShown: c.NotShown} //nolint:gosec // the schema limits it
		for _, t := range c.Tests {
			planned.Tests = append(planned.Tests, &tadav1.PlannedTest{File: t.File, Name: t.Name})
		}
		m.Criteria = append(m.Criteria, planned)
	}
	for _, t := range plan.ChangedTests {
		m.ChangedTests = append(m.ChangedTests, &tadav1.PlannedTest{File: t.File, Name: t.Name, Reason: t.Reason, Criterion: int32(t.Criterion)}) //nolint:gosec // as above
	}
	return m
}
