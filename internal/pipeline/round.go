package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/agentrun"
	"tada/internal/artifact"
	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gitclone"
	"tada/internal/modelgateway"
	"tada/internal/pg"
	"tada/internal/promotion"
	"tada/internal/redact"
	"tada/internal/runcontrol"
	"tada/internal/runcreds"
	"tada/internal/runtoken"
)

// A round of a review (ADR-0039): somebody asks tada's reviewer about a change that
// waits for a decision. It is a run on the same item that begins with the change as
// it stands, as if a person had just handed it back. The change that it ends with
// takes the place of the one before (internal/runcontrol), and always waits for a
// person (internal/promotion).

// mostRounds of one change. A starting value; the database has the same limit.
const mostRounds = 2

// stepTakeUp puts the change of the run before on the branch of a round, and hands
// it to the gates and the reviewer.
const stepTakeUp = "take_up"

// asked is a round that could begin now.
type asked struct {
	change   promotion.Change
	settings Settings
	reviewer definition.Agent
	// most that the round can cost, and one review in it.
	most, review   int64
	first          uuid.UUID // the run whose change the first round began with
	number         int32
	readsElsewhere bool
	askers         backlog.Askers
}

// notNow says why there can be no round. over: nobody waits for a decision about
// this change, so nobody has to be told.
type notNow struct {
	error
	over bool
}

func notNowf(format string, args ...any) error { return notNow{error: fmt.Errorf(format, args...)} }

// roundOf looks whether a round could begin with the change of a run. Everything
// about the models and the data level of the repository is decided here, before
// anything is sent or paid.
func roundOf(ctx context.Context, q *db.Queries, set *definition.Set, run uuid.UUID) (a asked, err error) {
	if a.change, err = promotion.Load(ctx, q, run); err != nil {
		return a, err
	}
	before, err := q.GetRunOfRound(ctx, pg.UUID(run))
	if err != nil {
		return a, err
	}
	if a.askers, err = backlog.AskersOf(ctx, q, a.change.WorkItemID, before.WorkType); err != nil {
		return a, err
	}
	switch c := a.change; {
	case c.Status != "succeeded" || !c.StagingTree.Valid:
		return a, notNow{errors.New("the run has no finished change that a reviewer could look at"), true}
	case c.WithdrawnReason.Valid || c.Approval != nil:
		return a, notNow{errors.New("somebody has decided about this change, or it was replaced, so a review comes too late"), true}
	case before.IsFollowup:
		return a, notNow{errors.New("this change belongs to an open pull request: ask for a review there"), true}
	case c.Went || c.NeedsNobody():
		return a, notNow{errors.New("this change goes to GitHub without a decision here: ask for a review there"), true}
	case !c.SideBySide:
		return a, notNowf("the change stands together with others, so no run can go on with it")
	}
	working, err := q.GetWorkingRound(ctx, pg.UUID(run))
	if err == nil {
		return a, notNowf("a review was asked for, and the run %s works on it", uuid.UUID(working.Bytes))
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return a, err
	}
	if a.change.WorkItemState != "in_progress" {
		return a, notNowf("the work item is %s", a.change.WorkItemState)
	}
	count, err := q.CountRounds(ctx, pg.UUID(run))
	if err != nil {
		return a, err
	}
	if a.first, a.number = count.FirstRunID.Bytes, count.Rounds+1; count.Rounds >= mostRounds {
		return a, notNowf("there were %d reviews of this change that somebody asked for, and there can be no more: decide about it now", count.Rounds)
	}
	pause, err := q.GetPause(ctx, before.RepositoryID)
	if err != nil {
		return a, err
	}
	if pause.Paused {
		return a, notNowf("no run can begin, because tada is paused: %s", pause.Reason)
	}
	if a.settings, err = parseSettings(before.Settings); err != nil {
		return a, err
	}
	return a, a.price(ctx, q, set, before)
}

// price finds the reviewer and its model, as they are set now, and what the round
// can cost.
func (a *asked) price(ctx context.Context, q *db.Queries, set *definition.Set, before db.GetRunOfRoundRow) error {
	pipeline, ok := set.Pipelines[a.settings.pipeline()]
	agents := set.AgentsOf(pipeline)
	at := slices.IndexFunc(agents, reviews)
	if !ok || at < 0 {
		return notNowf("the pipeline %s has no reviewer", a.settings.pipeline())
	}
	a.reviewer = agents[at]
	if a.settings.GatewayMode == runtoken.Replay {
		return notNowf("the run was made from a recording, which has no review")
	}
	if _, err := workTypeOf(pipeline, before.WorkType, ""); err != nil {
		return notNowf("%w", err)
	}
	if a.settings.Models != nil { // the agent that did the work keeps its model, and the reviewer gets that of now
		a.settings.Model = ""
		models := map[string]string{}
		for role, model := range a.settings.Models {
			if role != a.reviewer.Role {
				models[role] = model
			}
		}
		a.settings.Models = models
	}
	if err := a.settings.check(before.DataLevel, before.RealModelInWork); err != nil {
		return notNowf("%w", err)
	}
	var err error
	if a.settings, err = a.settings.choose(ctx, q, set, before.RepositoryID, before.DataLevel, true); errors.As(err, new(unusable)) {
		return notNowf("%w", err)
	} else if err != nil {
		return err
	}
	controls, err := q.GetControls(ctx)
	if err != nil {
		return err
	}
	micro := func(euro float64) int64 {
		if euro <= 0 { // the definition has no limit of its own
			return controls.RunCostMicroeuro
		}
		return min(controls.RunCostMicroeuro, int64(math.Round(euro*1e6)))
	}
	a.most = micro(pipeline.Budget.CostEUR)
	a.review = min(a.most, micro(a.reviewer.Budget.CostEUR))
	a.readsElsewhere = len(set.ReadsElsewhere(pipeline)) > 0
	return nil
}

// PreviewReview implements tadav1connect.RunServiceHandler.
func (a API) PreviewReview(ctx context.Context, req *connect.Request[tadav1.PreviewReviewRequest]) (*connect.Response[tadav1.PreviewReviewResponse], error) {
	run, err := parseID(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	set, err := newestSet(ctx, a.Definitions)
	if err != nil {
		return nil, unfit(err)
	}
	round, err := roundOf(ctx, db.New(a.Pool), set, run)
	answer := &tadav1.PreviewReviewResponse{Tree: round.change.StagingTree.String, Rounds: mostRounds, Askers: round.askers.Who, AskersFrom: round.askers.From}
	if why, ok := errors.AsType[notNow](err); ok {
		answer.Problem, answer.NotWaiting = why.Error(), why.over
		return connect.NewResponse(answer), nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("there is no such run"))
	}
	if err != nil {
		return nil, internal(err)
	}
	answer.Model = round.settings.Models[round.reviewer.Role]
	answer.Provider, _ = modelgateway.About(answer.Model)
	answer.MostMicroeuro, answer.ReviewMicroeuro, answer.Round = round.most, round.review, round.number
	return connect.NewResponse(answer), nil
}

// AskForReview implements tadav1connect.RunServiceHandler. An agent in a sandbox
// cannot reach it, and an assistant only gets what the setting allows now.
func (a API) AskForReview(ctx context.Context, req *connect.Request[tadav1.AskForReviewRequest]) (*connect.Response[tadav1.AskForReviewResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	of, err := parseID(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	run, err := uuid.NewV7()
	if err != nil {
		return nil, internal(err)
	}
	set, err := newestSet(ctx, a.Definitions)
	if err != nil {
		return nil, unfit(err)
	}
	about, err := db.New(a.Pool).GetRunOfRound(ctx, pg.UUID(of))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("there is no such run"))
	}
	if err != nil {
		return nil, internal(err)
	}
	// In this order, as every other change of an item and its runs. From here on,
	// nobody decides about the change, and no other round begins.
	err = runcontrol.Alone(ctx, a.Pool, func(q *db.Queries) error {
		if _, err := q.LockBacklog(ctx, about.RepositoryID); err != nil {
			return err
		}
		if _, err := q.LockChange(ctx, pg.UUID(of)); err != nil {
			return err
		}
		round, err := roundOf(ctx, q, set, of)
		if why, ok := errors.AsType[notNow](err); ok {
			return connect.NewError(connect.CodeFailedPrecondition, why)
		}
		if err != nil {
			return err
		}
		if caller.Assistant != "" || req.Msg.ForAssistant {
			if err := round.askers.Allow(); err != nil {
				return connect.NewError(connect.CodePermissionDenied, err)
			}
		}
		if req.Msg.Tree != round.change.StagingTree.String {
			return connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("the change has the tree %s and not the one that you name; look at it again", round.change.StagingTree.String))
		}
		return round.begin(ctx, q, caller, of, run)
	})
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.AskForReviewResponse{RunId: run.String()}), nil
}

// begin makes the run. It waits for its place like every other one.
func (a asked) begin(ctx context.Context, q *db.Queries, caller auth.Caller, of, run uuid.UUID) error {
	settings, err := json.Marshal(a.settings)
	if err != nil {
		return err
	}
	if err := q.CreateRoundRun(ctx, db.CreateRoundRunParams{ID: pg.UUID(run), OfRunID: pg.UUID(of), StartedBy: pg.UUID(caller.ID), Settings: settings, ReadsElsewhere: a.readsElsewhere}); err != nil {
		return err
	}
	if err := q.CreateReviewRound(ctx, db.CreateReviewRoundParams{
		RunID: pg.UUID(run), OfRunID: pg.UUID(of), FirstRunID: pg.UUID(a.first), Number: a.number, AskedBy: pg.UUID(caller.ID), Assistant: caller.Assistant,
	}); err != nil {
		return err
	}
	data := map[string]any{"settings": a.settings, "review_of_run": of, "round": a.number, "rounds": mostRounds, "tree": a.change.StagingTree.String, "mode": a.change.Mode}
	if caller.Assistant != "" {
		data["assistant"] = caller.Assistant
	}
	about, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{
		Type: "run.started", Service: "api", PersonID: pg.UUID(caller.ID), RepositoryID: a.change.RepositoryID,
		WorkItemID: a.change.WorkItemID, RunID: pg.UUID(run), Data: about,
	})
}

// addRounds adds to a run the one whose change it began with, and those that began
// with its own.
func addRounds(ctx context.Context, q *db.Queries, run uuid.UUID, answer *tadav1.GetRunResponse) error {
	own, err := q.GetReviewRound(ctx, pg.UUID(run))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err == nil {
		answer.ReviewRound = &tadav1.ReviewRound{
			Number: own.Number, Person: own.Login, Assistant: own.Assistant.String, AskedAt: at(own.CreatedAt), Status: own.BeforeStatus, Replaced: own.ReplacedAt.Valid,
		}
		if own.OfRunID.Valid {
			answer.ReviewRound.RunId = uuid.UUID(own.OfRunID.Bytes).String()
		}
	}
	rows, err := q.ListRoundsOf(ctx, pg.UUID(run))
	for _, r := range rows {
		answer.ReviewRounds = append(answer.ReviewRounds, &tadav1.ReviewRound{
			RunId: uuid.UUID(r.RunID.Bytes).String(), Number: r.Number, Person: r.Login, Assistant: r.Assistant.String, AskedAt: at(r.CreatedAt), Status: r.Status, Replaced: r.Replaced,
		})
	}
	return err
}

// roundBefore returns the round that a run is, or nil.
func roundBefore(ctx context.Context, q *db.Queries, run uuid.UUID) (*db.GetReviewRoundRow, error) {
	d, err := q.GetReviewRound(ctx, pg.UUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // most runs are none
	}
	return &d, err
}

// startWith is where a round begins: with the change of the run before, on the main
// that it was made on.
func (a *Activities) startWith(ctx context.Context, d db.GetReviewRoundRow, run db.GetRunRow, plan *Plan) error {
	if !d.OfRunID.Valid {
		return person("the run whose change the review was for is deleted")
	}
	before, err := db.New(a.Pool).GetRunOfRound(ctx, d.OfRunID)
	if err != nil {
		return err
	}
	c, _, remove, err := a.clone(ctx, a.remote(run.StagingName, mainBranch), a.remote(run.StagingName, runcreds.Branch(d.OfRunID.Bytes)))
	if errors.Is(err, gitclone.ErrNoBranch) {
		return person("Forgejo does not have the branch of the run %s any more", uuid.UUID(d.OfRunID.Bytes))
	}
	if err != nil {
		return err
	}
	defer remove()
	if err := onMain(ctx, c, before.BaseCommit.String, "refs/tada/0"); err != nil {
		return err
	}
	head, err := point(ctx, c, "refs/tada/1")
	if err != nil {
		return err
	}
	if head.Commit != d.HeadCommit || head.Tree != before.StagingTree.String {
		return person("the branch of the run %s does not have the change that waits for a decision", uuid.UUID(d.OfRunID.Bytes))
	}
	plan.Change = &head
	plan.Base, err = point(ctx, c, before.BaseCommit.String)
	return err
}

// takeUp begins a round of a review. The gates judge the change first, and then the
// reviewer looks at it: no agent has anything to do before.
func (r *pipelineRun) takeUp() error {
	var a *Activities
	r.Next.Head, r.Skip = *r.Next.Plan.Change, true
	for _, step := range flat(r.Pipeline.Steps) {
		if step.Kind == definition.AgentStep && !slices.Contains(r.Reviewers, step.ID) {
			r.Next.Agent = step.ID
			break
		}
	}
	return r.do(r.short, stepTakeUp, a.TakeUp, nil)
}

// TakeUp makes the branch of a round, and hands over what belongs to its change: the
// difference, what its agent said, and its plan. It can be repeated.
func (a *Activities) TakeUp(ctx context.Context, in StepInput) error {
	return a.step(ctx, stepTakeUp, in, func(ctx context.Context, step uuid.UUID, run db.GetRunRow) error {
		q := db.New(a.Pool)
		d, err := roundBefore(ctx, q, in.Run)
		if err != nil {
			return err
		}
		if d == nil || !d.OfRunID.Valid {
			return person("the run whose change the review was for is deleted")
		}
		if _, ended, err := a.begin(ctx, step, definition.Inputs{}, true); err != nil || ended {
			return err
		}
		settings, err := parseSettings(run.Settings)
		if err != nil {
			return err
		}
		// It makes the branch at the change. Nobody uses these credentials.
		if _, err := a.Keeper.Issue(ctx, settings.claims(in.Run, step), time.Minute); err != nil {
			return err
		}
		before, err := promotion.Load(ctx, q, d.OfRunID.Bytes)
		if err != nil {
			return err
		}
		evidence, err := promotion.Objects{Client: a.Objects, Bucket: agentrun.Bucket}.Evidence(ctx, before)
		if err != nil {
			return err
		}
		plan, err := a.lastPlan(ctx, d.OfRunID.Bytes)
		if err != nil {
			return err
		}
		if plan != nil {
			if _, err := a.artifacts().Write(ctx, step, *plan); err != nil && !errors.Is(err, artifact.ErrWritten) {
				return err
			}
		}
		if evidence.Note != nil {
			if err := q.CarryNote(ctx, db.CarryNoteParams{StepID: pg.UUID(step), RunID: pg.UUID(in.Run), OfRunID: d.OfRunID}); err != nil {
				return err
			}
		}
		in.Handed = true // for keepDiff: there is no patch
		problem, err := a.keepDiff(ctx, in, step, run.StagingName, nil, evidence.Explanation)
		if err != nil {
			return err
		}
		if problem != "" {
			if _, err := a.artifacts().Written(ctx, step, definition.Diff); err != nil {
				return person("%s", problem)
			}
		}
		return a.endStep(ctx, step, "succeeded", "")
	})
}

// takenUp are the words of the agent of an earlier run, if no agent of this one has
// worked on the change.
func (a *Activities) takenUp(ctx context.Context, run uuid.UUID) (explanation string, note *backlog.ClosingNote, err error) {
	step, err := a.find(ctx, run, stepTakeUp, 1)
	if err != nil {
		return "", nil, err
	}
	content, err := a.artifacts().Written(ctx, step.ID.Bytes, definition.Diff)
	if err != nil {
		return "", nil, err
	}
	var diff artifact.Diff
	if err := json.Unmarshal(content, &diff); err != nil {
		return "", nil, err
	}
	note, err = backlog.NoteOf(ctx, db.New(a.Pool), step.ID.Bytes)
	return diff.Explanation, note, err
}

// endRound says how the agent of a round ended it without a change. The item stays
// as it is, because the change before still waits for a decision.
func endRound(plan artifact.Plan) string {
	reason := "the agent changed nothing: " + cmp.Or(plan.Reason, plan.Summary)
	if plan.End == artifact.EndQuestion {
		reason = "the agent asks: " + plan.Questions[0].Text
	}
	return shorten(redact.Text(reason+". The change from before the review still waits for a decision", nil), 2000)
}
