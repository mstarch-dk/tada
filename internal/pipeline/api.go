package pipeline

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	enumspb "go.temporal.io/api/enums/v1"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/client"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
	"tada/internal/rpc"
	"tada/internal/runcontrol"
	"tada/internal/runcreds"
	"tada/internal/tracing"
)

// API implements tada.v1.RunService. internal/auth refuses people without the
// right before it is called.
type API struct {
	Pool        *pgxpool.Pool
	Definitions Versions
}

func invalid(message string) error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(message))
}

func parseID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.UUID{}, invalid("the id is not valid")
	}
	return parsed, nil
}

// unfit is the error of newestSet for the client: what a person has to repair, or
// nothing about it.
func unfit(err error) error {
	if errors.As(err, new(unusable)) {
		return connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("no run can begin: %w. An administrator finds help in docs/runbooks/platform-config.md", err))
	}
	return internal(err)
}

// internal hides what went wrong from the client. It can have an address or a
// part of a query in it.
func internal(err error) error { return rpc.Internal("runs", err) }

// CreateWorkItem implements tadav1connect.RunServiceHandler. The text is stored
// as it came. What cannot be seen in it goes back to the person, and is removed
// before an agent gets the text.
func (a API) CreateWorkItem(ctx context.Context, req *connect.Request[tadav1.CreateWorkItemRequest]) (*connect.Response[tadav1.CreateWorkItemResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	m := req.Msg
	switch {
	case strings.TrimSpace(m.Title) == "" || strings.TrimSpace(m.Body) == "":
		return nil, invalid("a work item needs a title and a text")
	case utf8.RuneCountInString(m.Title) > 500 || utf8.RuneCountInString(m.Body) > 65536 || len(m.SourceUrl) > 2000:
		return nil, invalid("the work item is too long: at most 500 characters for the title and 65536 for the text")
	case m.SourceUrl != "" && !strings.HasPrefix(m.SourceUrl, "https://") && !strings.HasPrefix(m.SourceUrl, "http://"):
		return nil, invalid("the source must be a web address")
	case strings.ContainsRune(m.Title+m.Body+m.SourceUrl, 0):
		return nil, invalid("the text contains a zero byte")
	}
	q := db.New(a.Pool)
	repository, err := q.GetRepositoryByName(ctx, m.Repository)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("tada does not know this repository"))
	}
	if err != nil {
		return nil, internal(err)
	}
	var id pgtype.UUID
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.ActAs(ctx, db.ActAsParams{Kind: "person", PersonID: pg.UUID(caller.ID)}); err != nil {
			return err
		}
		id, err = q.CreateWorkItem(ctx, db.CreateWorkItemParams{
			RepositoryID: repository.ID, Title: m.Title, Body: m.Body, SourceUrl: pg.Text(m.SourceUrl), CreatedBy: pg.UUID(caller.ID),
		})
		return err
	})
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.CreateWorkItemResponse{
		WorkItemId: uuid.UUID(id.Bytes).String(), HiddenText: hiddenIn(m.Title, m.Body),
	}), nil
}

func hiddenIn(title, body string) *tadav1.HiddenText {
	_, hidden := clean(title + "\n" + body)
	return &tadav1.HiddenText{Characters: int32(hidden.Count), CodePoints: hidden.Kinds} //nolint:gosec // below 70000
}

// StartRun implements tadav1connect.RunServiceHandler. The run waits in the
// database until the worker lets it begin: StartQueued.
func (a API) StartRun(ctx context.Context, req *connect.Request[tadav1.StartRunRequest]) (*connect.Response[tadav1.StartRunResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	item, err := parseID(req.Msg.WorkItemId)
	if err != nil {
		return nil, err
	}
	settings, err := settingsOf(req.Msg.Settings)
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
	var hidden *tadav1.HiddenText
	var models map[string]string
	ctx, end := tracing.Run(ctx, run, "api: start the run")
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		hidden, models, err = start(ctx, db.New(tx), set, beginning{Service: "api", Person: caller.ID, Item: item, Run: run, Settings: settings, Mode: req.Msg.Mode, WorkType: req.Msg.WorkType, Review: req.Msg.Review, Caller: caller, Request: req.Msg.Request})
		return err
	})
	end(err)
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.StartRunResponse{RunId: run.String(), HiddenText: hidden, Models: models}), nil
}

func settingsOf(m *tadav1.RunSettings) (Settings, error) {
	if m == nil {
		return Settings{}, invalid("a run needs settings")
	}
	s := Settings{Executor: m.Executor, Model: m.Model, Models: m.Models, GatewayMode: m.GatewayMode, FakeScript: m.FakeScript, Pipeline: m.Pipeline, Executors: m.Executors, FakeScripts: m.FakeScripts}
	if s.Pipeline == pipelineName { // every run without a name has it
		s.Pipeline = ""
	}
	if m.RecordedRunId != "" {
		id, err := parseID(m.RecordedRunId)
		if err != nil {
			return Settings{}, err
		}
		s.RecordedRun = &id
	}
	return s, nil
}

// beginning is a run that is about to be made.
type beginning struct {
	Service string // that makes it, for the audit log
	// Person started it, or released its item. The run has their rights.
	Person, Item, Run uuid.UUID
	Released          bool // tada starts it by itself
	Settings          Settings
	// Mode is the one that the person chose, or empty for the default of the
	// repository. A run that only plans has none.
	Mode string
	// WorkType is what the person confirmed, or empty for that of the release.
	WorkType string
	// Review is the policy that the person chose for this run, or empty for that of
	// the item or the repository.
	Review string
	// Only for a rework: who asks for it, and what the agent should change.
	Caller  auth.Caller
	Request string
}

// start copies the text to the run, with the criteria, the parent, the results of
// the blockers and the answers of people. That is what the person accepts. It also
// fixes the models, which it returns.
func start(ctx context.Context, q *db.Queries, set *definition.Set, b beginning) (*tadav1.HiddenText, map[string]string, error) {
	person, item, run, settings := b.Person, b.Item, b.Run, b.Settings
	repository, err := q.GetItemRepository(ctx, pg.UUID(item))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, connect.NewError(connect.CodeNotFound, errors.New("there is no such work item"))
	}
	if err != nil {
		return nil, nil, err
	}
	// In this order, as internal/backlog does. Nobody takes back a yes meanwhile.
	if _, err := q.LockBacklog(ctx, repository); err != nil {
		return nil, nil, err
	}
	switch rework := settings.Pipeline == backlog.Rework; {
	case rework:
		specification, err := backlog.MayRework(ctx, q, pg.UUID(item))
		if err != nil {
			return nil, nil, precondition(err)
		}
		item = specification.Bytes
	case b.Request != "":
		return nil, nil, invalid("only a rework of a plan has a request")
	}
	row, err := q.LockWorkItem(ctx, pg.UUID(item))
	if err != nil {
		return nil, nil, err
	}
	switch row.State {
	case "in_progress":
		return nil, nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the work item has a run already, or a person works on it"))
	case "done", "declined":
		return nil, nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the work item is "+row.State))
	}
	if open, err := q.HasOpenPull(ctx, pg.UUID(item)); err != nil {
		return nil, nil, err
	} else if open {
		return nil, nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the work item has an open pull request. Say there what should change, and tada goes on with it, or close it first"))
	}
	if err := backlog.NotWaiting(ctx, q, pg.UUID(item)); err != nil {
		return nil, nil, precondition(err)
	}
	if err := backlog.MayRead(ctx, q, pg.UUID(item)); err != nil {
		return nil, nil, precondition(err)
	}
	if row.ForPerson {
		return nil, nil, connect.NewError(connect.CodeFailedPrecondition, errors.New("the work item is for a person"))
	}
	open, err := q.ListOpenRequestsOfItem(ctx, pg.UUID(item))
	if err != nil {
		return nil, nil, err
	}
	if len(open) > 0 {
		return nil, nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("the work item waits for a yes to request %d", open[0]))
	}
	if err := settings.check(row.DataLevel, row.RealModelInWork); err != nil {
		return nil, nil, invalid(err.Error())
	}
	released, err := q.GetReleaseType(ctx, pg.UUID(item))
	if err != nil {
		return nil, nil, err
	}
	workType, err := workTypeOf(set.Pipelines[settings.pipeline()], b.WorkType, released)
	if err != nil {
		return nil, nil, invalid(err.Error())
	}
	review, err := reviewFor(ctx, q, set, b, workType)
	if err != nil {
		return nil, nil, err
	}
	settings, err = settings.choose(ctx, q, set, row.RepositoryID, row.DataLevel, canReview(review.Policy))
	if errors.As(err, new(unusable)) {
		return nil, nil, invalid(err.Error())
	}
	if err != nil {
		return nil, nil, err
	}
	switch settings.Pipeline {
	case backlog.Rework:
	case backlog.Planner:
		err = backlog.MayPlan(ctx, q, pg.UUID(item))
	default:
		if err = backlog.Unfinished(ctx, q, pg.UUID(item)); err == nil {
			err = backlog.NotRefused(ctx, q, pg.UUID(item))
		}
	}
	if err != nil {
		return nil, nil, precondition(err)
	}
	mode := b.Mode
	if plans(settings.Pipeline) {
		if mode != "" {
			return nil, nil, invalid("a run that makes a plan of work items has no mode: a person decides about its drafts at the end")
		}
	} else if mode, err = backlog.ModeOf(ctx, q, row.RepositoryID, mode); err != nil {
		return nil, nil, invalid(err.Error())
	}
	elsewhere := set.ReadsElsewhere(set.Pipelines[settings.pipeline()])
	stored, err := json.Marshal(settings)
	if err != nil {
		return nil, nil, err
	}
	around, err := backlog.ForStart(ctx, q, pg.UUID(item))
	if err != nil {
		return nil, nil, err
	}
	if err := q.CreateRun(ctx, db.CreateRunParams{
		ID: pg.UUID(run), WorkItemID: pg.UUID(item), Title: row.Title, Body: row.Body, Backlog: around,
		StartedBy: pg.UUID(person), Settings: stored, Mode: pg.Text(mode), ReadsElsewhere: len(elsewhere) > 0, WorkType: pg.Text(workType),
		ReviewPolicy: pg.Text(review.Policy), ReviewFrom: pg.Text(review.From),
	}); err != nil {
		return nil, nil, err
	}
	if settings.Pipeline == backlog.Rework {
		plans := backlog.Backlog{Service: b.Service}
		if err := plans.StartRound(ctx, q, backlog.Person(b.Caller), pg.UUID(item), run, b.Request); err != nil {
			return nil, nil, precondition(err)
		}
	}
	if err := errors.Join(q.ActAs(ctx, db.ActAsParams{Kind: "person", PersonID: pg.UUID(person)}), q.StartWorkItem(ctx, pg.UUID(item))); err != nil {
		return nil, nil, err
	}
	hidden := hiddenIn(row.Title, row.Body+"\n"+around+"\n"+b.Request)
	about, err := json.Marshal(map[string]any{"settings": settings, "hidden_characters": hidden.Characters, "released": b.Released, "mode": mode, "review": review.Policy, "review_from": review.From, "reads_elsewhere": elsewhere})
	if err != nil {
		return nil, nil, err
	}
	return hidden, settings.Models, q.WriteEvent(ctx, db.WriteEventParams{
		Type: "run.started", Service: b.Service, PersonID: pg.UUID(person), RepositoryID: row.RepositoryID,
		WorkItemID: pg.UUID(item), RunID: pg.UUID(run), Data: about,
	})
}

// reviewFor is the review policy of a run that is about to be made. One that only
// plans has none.
func reviewFor(ctx context.Context, q *db.Queries, set *definition.Set, b beginning, workType string) (review backlog.Review, err error) {
	pipeline := b.Settings.pipeline()
	switch {
	case plans(pipeline) && b.Review != "":
		return review, invalid("a run that makes a plan of work items has no review policy: a person decides about its drafts at the end")
	case plans(pipeline):
		return review, nil
	case b.Review != "":
		if err := backlog.KnownReview(b.Review); err != nil {
			return review, invalid(err.Error())
		}
		review = backlog.Review{Policy: b.Review, From: "run"}
	default:
		if review, err = backlog.ReviewOf(ctx, q, pg.UUID(b.Item), workType); err != nil {
			return review, err
		}
	}
	if canReview(review.Policy) && !hasReviewer(set, pipeline) {
		return review, invalid(fmt.Sprintf("the review policy is %s (%s), and the pipeline %s has no reviewer. Use the pipeline %s, or choose never or by_hand", review.Policy, review.From, pipeline, workName))
	}
	return review, nil
}

// canReview: with this policy, tada's reviewer may have to work.
func canReview(policy string) bool {
	return policy == backlog.ReviewHighRisk || policy == backlog.ReviewAlways
}

// workTypeOf is the type of work of a run: what the person who starts it says, or
// else what a person confirmed at the release. For a pipeline with one type, that
// one is the default. A pipeline that plans has none.
func workTypeOf(pipeline definition.Pipeline, confirmed, released string) (string, error) {
	if plans(pipeline.Name) {
		if confirmed != "" {
			return "", errors.New("a run that makes a plan has no type of work")
		}
		return "", nil
	}
	work, types := cmp.Or(confirmed, released), strings.Join(pipeline.TaskTypes, ", ")
	if work == "" && len(pipeline.TaskTypes) == 1 {
		return pipeline.TaskTypes[0], nil
	}
	switch {
	case work == "":
		return "", fmt.Errorf("the gates of the pipeline %s go by the type of work, so say which one it is: %s. Give it with --type, or use --pipeline bugfix for a bug", pipeline.Name, types)
	case !slices.Contains(pipeline.TaskTypes, work):
		return "", fmt.Errorf("the pipeline %s is not for the type of work %q, but for %s", pipeline.Name, work, types)
	}
	return work, nil
}

// precondition is what internal/backlog refuses, for the client.
func precondition(err error) error {
	for _, known := range []error{backlog.ErrRefused, backlog.ErrInvalid, backlog.ErrNotFound, backlog.ErrForbidden} {
		if errors.Is(err, known) {
			return connect.NewError(connect.CodeFailedPrecondition, err)
		}
	}
	return err
}

// Begin starts the workflow of a run. If it has one, that one sleeps until a
// person has answered, and Begin wakes it: Activities.Resume looks why.
func Begin(ctx context.Context, temporal client.Client, run uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := temporal.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID: WorkflowID(run), TaskQueue: TaskQueue,
		WorkflowIDReusePolicy: enumspb.WORKFLOW_ID_REUSE_POLICY_REJECT_DUPLICATE,
		// Otherwise the client hides that there is one, and nobody wakes it.
		WorkflowExecutionErrorWhenAlreadyStarted: true,
	}, Pipeline, PipelineInput{Run: run})
	if !errors.As(err, new(*serviceerror.WorkflowExecutionAlreadyStarted)) {
		return err
	}
	err = temporal.SignalWorkflow(ctx, WorkflowID(run), "", wake, nil)
	if errors.As(err, new(*serviceerror.NotFound)) {
		return nil // it has ended
	}
	return err
}

// StartQueued begins the runs that wait, and then released items, as soon as the
// limits and the pauses allow it, until the context ends.
func StartQueued(ctx context.Context, pool *pgxpool.Pool, temporal client.Client, versions Versions) {
	said := ""
	for round := 0; ; round++ {
		runs, failed, err := startNew(ctx, pool, versions)
		// A problem with an item stays until a person does something, so once is
		// enough.
		problem := ""
		if failed != nil {
			problem = failed.Error()
		}
		if problem != said && problem != "" && ctx.Err() == nil {
			log.Printf("start released items and answers: %s", problem)
		}
		said = problem
		if round%5 == 0 { // those that were admitted, but whose workflow did not start
			missed, failed := db.New(pool).ListRunsToBegin(ctx)
			err = errors.Join(err, failed)
			for _, run := range missed {
				runs = append(runs, run.Bytes)
			}
		}
		for _, run := range runs {
			traced, end := tracing.Run(ctx, run, "worker: begin the run")
			failed := Begin(traced, temporal, run)
			end(failed)
			err = errors.Join(err, failed)
		}
		err = errors.Join(err, signalHolds(ctx, pool, temporal))
		if err != nil && ctx.Err() == nil {
			log.Printf("begin queued runs: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

// startNew returns the runs that may begin or go on now. failed is about what
// could not be made, and stays until a person does something. Without definitions
// that a run could follow, everything waits in its place: it would only fail.
func startNew(ctx context.Context, pool *pgxpool.Pool, versions Versions) (runs []uuid.UUID, failed, err error) {
	set, err := newestSet(ctx, versions)
	if errors.As(err, new(unusable)) {
		return nil, fmt.Errorf("no run begins: %w", err), nil
	}
	if err != nil {
		return nil, nil, err
	}
	followups := startFollowups(ctx, pool, set) // before the others: somebody waits for an answer
	runs, err = runcontrol.Admit(ctx, pool)
	released, failed := startReleased(ctx, pool, set)
	return append(runs, released...), errors.Join(followups, failed), err
}

// GetRun implements tadav1connect.RunServiceHandler.
func (a API) GetRun(ctx context.Context, req *connect.Request[tadav1.GetRunRequest]) (*connect.Response[tadav1.GetRunResponse], error) {
	id, err := parseID(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	q := db.New(a.Pool)
	run, err := q.GetRun(ctx, pg.UUID(id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, connect.NewError(connect.CodeNotFound, errors.New("there is no such run"))
	}
	if err != nil {
		return nil, internal(err)
	}
	steps, err := q.ListSteps(ctx, pg.UUID(id))
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.GetRunResponse{
		WorkItemId: uuid.UUID(run.WorkItemID.Bytes).String(), WorkItemState: run.WorkItemState, Repository: run.StagingName,
		Title: run.Title, Status: run.Status, EndReason: run.EndReason.String, Branch: runcreds.Branch(id),
		StagingCommit: run.StagingCommit.String, StagingTree: run.StagingTree.String, CostMicroeuro: run.CostMicroeuro,
		Mode: run.Mode, Review: reviewPolicy(run.ReviewPolicy, run.ReviewFrom), Item: run.ItemNumber, ItemVersion: run.ItemVersion,
	}
	fate, err := q.GetFateOfChange(ctx, pg.UUID(id))
	if err != nil {
		return nil, internal(err)
	}
	answer.Change, answer.PullRequestNumber, answer.WithdrawnReason = fate.Change, fate.PullRequestNumber, fate.WithdrawnReason
	if run.Status == "waiting" {
		if answer.Wait, err = waitOf(ctx, q, id); err != nil {
			return nil, internal(err)
		}
	}
	if err := steered(ctx, q, id, answer); err != nil {
		return nil, internal(err)
	}
	if err := addRounds(ctx, q, id, answer); err != nil {
		return nil, internal(err)
	}
	byStep := map[uuid.UUID]*tadav1.Step{}
	for _, s := range steps {
		step := &tadav1.Step{
			Id: uuid.UUID(s.ID.Bytes).String(), Name: s.Name, Attempt: s.Attempt, Status: s.Status, EndReason: s.EndReason.String,
			StartedAt: at(s.StartedAt), EndedAt: at(s.EndedAt),
		}
		byStep[s.ID.Bytes] = step
		answer.Steps = append(answer.Steps, step)
	}
	if err := details(ctx, q, id, byStep); err != nil {
		return nil, internal(err)
	}
	if answer.TranscriptDeleted, err = q.IsTranscriptDeleted(ctx, pg.UUID(id)); err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(answer), nil
}

// details adds to each step its cost, its agent and its gates.
func details(ctx context.Context, q *db.Queries, run uuid.UUID, steps map[uuid.UUID]*tadav1.Step) error {
	costs, err := q.ListStepCosts(ctx, pg.UUID(run))
	if err != nil {
		return err
	}
	for _, c := range costs {
		if step := steps[c.StepID.Bytes]; step != nil {
			step.CostMicroeuro = c.CostMicroeuro
		}
	}
	agents, err := q.ListAgentsOfRun(ctx, pg.UUID(run))
	if err != nil {
		return err
	}
	for _, a := range agents {
		if step := steps[a.StepID.Bytes]; step != nil {
			step.Agent = &tadav1.Agent{
				Events: a.EventCount, Reason: a.Reason.String, Detail: a.Detail.String, PatchKey: a.PatchKey.String,
				InterruptRequested: a.InterruptRequested, Messages: a.Messages, UndeliveredMessages: a.UndeliveredMessages,
			}
		}
	}
	cut, err := q.ListCutAnswers(ctx, pg.UUID(run))
	if err != nil {
		return err
	}
	for _, c := range cut {
		if step := steps[c.StepID.Bytes]; step != nil && step.Agent != nil {
			step.Agent.CutModelAnswers, step.Agent.CutToolAnswers = c.OfModels, c.OfTools
		}
	}
	gates, err := q.ListGateResultsOfRun(ctx, pg.UUID(run))
	if err != nil {
		return err
	}
	for _, g := range gates {
		if step := steps[g.StepID.Bytes]; step != nil {
			step.Gates = append(step.Gates, &tadav1.StepGate{
				Gate: g.Gate, TreeHash: g.TreeHash, Outcome: g.Outcome, Summary: g.Summary, NotChecked: g.NotChecked, EvidenceKey: g.EvidenceKey.String,
			})
		}
	}
	return nil
}

func at(t pgtype.Timestamptz) *timestamppb.Timestamp {
	if !t.Valid {
		return nil
	}
	return timestamppb.New(t.Time)
}

func reviewPolicy(policy, from string) *tadav1.ReviewPolicy {
	if policy == "" {
		return nil
	}
	return &tadav1.ReviewPolicy{Policy: policy, From: from}
}
