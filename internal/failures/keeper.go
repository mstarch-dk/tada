package failures

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/askmodel"
	"tada/internal/environment"
	"tada/internal/gen/db"
	"tada/internal/modelgateway"
	"tada/internal/runcontrol"
	"tada/internal/runtoken"
	"tada/internal/sandbox"
)

const (
	// Role is what an administrator sets a model for, so that it proposes classes:
	// tada models set classifier <model>. Without one, no model is asked.
	Role = "classifier"
	// Script answers instead of a model for the runs that had a made-up one.
	Script = "failure-class"

	interval     = time.Minute
	answerTime   = 5 * time.Minute
	costLimit    = 200_000 // of one question, in millionths of a euro
	ruleSample   = 10      // a person checks one in so many classes of a rule
	modelSample  = 3       // and of the proposals that blame a model
	leftQuestion = 3 * answerTime
)

// Keeper gives failed runs a class: those that end from now on, and those from
// before. Several workers can do it at the same time.
type Keeper struct {
	Pool     *pgxpool.Pool
	Interval time.Duration // 0: a minute
	Asker    *Asker        // nil: without sandboxes, no model is asked
}

// Asker is what a question to a model needs.
type Asker struct {
	Sandboxes sandbox.Provider
	Gateway   string // address of model-gateway in a sandbox
	// Sign makes a token for a run.
	Sign func(ctx context.Context, claims runtoken.Claims, lifetime time.Duration) (string, error)
	// Snapshot finds the environment of a repository, by its name on the product.
	Snapshot func(ctx context.Context, product string) (environment.Snapshot, error)
}

// Run works until the context ends.
func (k *Keeper) Run(ctx context.Context) {
	for ctx.Err() == nil {
		if err := k.Classify(ctx); err != nil && ctx.Err() == nil {
			log.Printf("failure classes: %v", err)
		}
		if err := k.AskNext(ctx); err != nil && ctx.Err() == nil {
			log.Printf("failure classes: ask a model: %v", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(cmp.Or(k.Interval, interval)):
		}
	}
}

// Classify applies the rules to every failed run that they have not looked at.
func (k *Keeper) Classify(ctx context.Context) error {
	q := db.New(k.Pool)
	rules := rulesHash()
	for {
		runs, err := q.ListRunsWithoutClass(ctx, rules)
		if err != nil || len(runs) == 0 {
			return err
		}
		for _, run := range runs {
			_, facts, err := load(ctx, q, run)
			if err != nil {
				return fmt.Errorf("run %s: %w", uuid.UUID(run.Bytes), err)
			}
			rule, ok := Find(facts)
			if !ok {
				err = q.NoteNoRule(ctx, db.NoteNoRuleParams{RunID: run, RulesSha256: rules})
			} else {
				_, err = q.AddClass(ctx, db.AddClassParams{
					RunID: run, Class: string(rule.Class), Source: "rule", Rule: text(rule.Name), Reason: rule.Why,
					StepID: maybe(facts.CountsFor(rule.Class)), ToCheck: sampled(run.Bytes, ruleSample),
				})
			}
			if err != nil {
				return fmt.Errorf("run %s: %w", uuid.UUID(run.Bytes), err)
			}
		}
	}
}

// load reads what is known about a run that ended.
func load(ctx context.Context, q *db.Queries, id pgtype.UUID) (db.GetFailedRunRow, Facts, error) {
	run, err := q.GetFailedRun(ctx, id)
	if err != nil {
		return run, Facts{}, err
	}
	rows, err := q.ListFailureSteps(ctx, id)
	facts := Facts{Reason: run.EndReason}
	for _, s := range rows {
		facts.Steps = append(facts.Steps, Step{
			ID: s.ID.Bytes, Name: s.Name, Agent: s.Agent, Ended: s.Reason, WritesAFile: s.WritesAFile, Model: s.Model,
			Call: Call{Status: s.CallStatus, Stop: s.CallStop, Error: s.CallError},
		})
	}
	return run, facts, err
}

// AskNext asks a model about one failed run that no rule knows, if somebody has
// set one for its repository. A run is asked about once, whatever comes of it, so
// what this costs has a limit. Without a proposal, a person looks at the run.
func (k *Keeper) AskNext(ctx context.Context) error {
	q := db.New(k.Pool)
	if err := q.EndLeftQuestions(ctx, int32(leftQuestion.Seconds())); err != nil {
		return err
	}
	if k.Asker == nil {
		return nil
	}
	runs, err := q.ListRunsToAskAbout(ctx, db.ListRunsToAskAboutParams{RulesSha256: rulesHash(), Role: Role})
	if err != nil || len(runs) == 0 {
		return err
	}
	if err := k.Asker.Sandboxes.Ready(ctx); err != nil {
		return err
	}
	wait := map[string]string{} // by mode; why nothing is asked now
	for mode, cost := range map[string]int64{runtoken.Live: costLimit, runtoken.Fake: 0} {
		if wait[mode], err = runcontrol.Room(ctx, q, cost); err != nil {
			return err
		}
	}
	for _, r := range runs {
		run, facts, err := load(ctx, q, r.RunID)
		if err != nil {
			return err
		}
		model, err := modelFor(ctx, q, r.RepositoryID)
		if err != nil {
			return err
		}
		mode := runtoken.Live
		if run.GatewayMode == runtoken.Fake {
			mode = runtoken.Fake
		}
		// Not claimed: the administrator can still choose another model, and the
		// limits end by themselves.
		if model == "" || wait[mode] != "" || mode == runtoken.Live && !modelgateway.Allows(model, run.DataLevel) {
			continue
		}
		snapshot, err := k.Asker.Snapshot(ctx, run.ProductName)
		if errors.Is(err, environment.ErrNoSnapshot) {
			continue
		}
		if err != nil {
			return err
		}
		claimed, err := q.ClaimQuestion(ctx, r.RunID)
		if err != nil {
			return err
		}
		if claimed == 0 {
			continue // another worker asks
		}
		if err := k.ask(ctx, question{id: r.RunID, run: run, facts: facts, model: model, mode: mode, snapshot: snapshot}); err != nil {
			return fmt.Errorf("run %s: %w", uuid.UUID(r.RunID.Bytes), errors.Join(err, k.problem(ctx, r.RunID, "the question to the model failed: "+err.Error())))
		}
		return nil
	}
	return nil
}

func modelFor(ctx context.Context, q *db.Queries, repository pgtype.UUID) (string, error) {
	rows, err := q.ListRoleModels(ctx, repository)
	for _, row := range rows { // that of the repository comes first
		if row.Role == Role {
			return row.Model, err
		}
	}
	return "", err
}

type question struct {
	id          pgtype.UUID
	run         db.GetFailedRunRow
	facts       Facts
	model, mode string
	snapshot    environment.Snapshot
}

// ask asks one question and stores the proposal, or why there is none.
func (k *Keeper) ask(ctx context.Context, in question) error {
	q := db.New(k.Pool)
	classes, err := q.ListFailureClasses(ctx)
	if err != nil {
		return err
	}
	texts, err := q.ListFailureTexts(ctx, in.id)
	if err != nil {
		return err
	}
	run, step, err := k.begin(ctx, in)
	if err != nil {
		return err
	}
	answer, err := k.send(ctx, in, run, step, askmodel.Request{
		Model: in.model, MaxTokens: maxTokens, System: system(classes),
		Messages: []askmodel.Message{{Role: "user", Content: about(in.run, in.facts, texts)}},
	})
	if err := errors.Join(err, k.end(ctx, run, err)); err != nil {
		return err
	}
	if answer.Stop != askmodel.EndTurn {
		return k.problem(ctx, in.id, "the answer of the model is not complete: "+answer.Stop)
	}
	class, reason, problem := proposal(answer.Text, classes)
	if problem != "" {
		return k.problem(ctx, in.id, problem)
	}
	_, err = q.AddClass(ctx, db.AddClassParams{
		RunID: in.id, Class: string(class), Source: "model", Model: text(in.model), Reason: reason,
		StepID: maybe(in.facts.CountsFor(class)), ToCheck: checkProposal(in.id.Bytes, class, classes),
	})
	return err
}

// begin makes a run of tada for the question, because model-gateway answers
// nobody else, and because its cost and its limit are then those of a run. It is
// in a repository that is only in the database, with the data level of the one
// that it is about.
func (k *Keeper) begin(ctx context.Context, in question) (run, step pgtype.UUID, err error) {
	err = pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		person, err := q.CreateQuestionPerson(ctx)
		if err != nil {
			return err
		}
		repository, err := q.CreateQuestionRepository(ctx, in.run.DataLevel)
		if err != nil {
			return err
		}
		title, body := "Why did a run fail?", "The run "+uuid.UUID(in.id.Bytes).String()
		item, err := q.CreateQuestionItem(ctx, db.CreateQuestionItemParams{RepositoryID: repository, Title: title, Body: body, CreatedBy: person})
		if err != nil {
			return err
		}
		settings, err := json.Marshal(map[string]string{"gateway_mode": in.mode})
		if err != nil {
			return err
		}
		if run, err = q.CreateQuestionRun(ctx, db.CreateQuestionRunParams{
			WorkItemID: item, Title: title, Body: body, CostLimitMicroeuro: costLimit, StartedBy: person, Settings: settings,
		}); err != nil {
			return err
		}
		if step, err = q.CreateQuestionStep(ctx, run); err != nil {
			return err
		}
		return q.SetQuestionRun(ctx, db.SetQuestionRunParams{RunID: in.id, QuestionRunID: run})
	})
	return run, step, err
}

func (k *Keeper) send(ctx context.Context, in question, run, step pgtype.UUID, request askmodel.Request) (askmodel.Answer, error) {
	claims := runtoken.Claims{RunID: run.Bytes, StepID: step.Bytes, Models: []string{in.model}, Mode: in.mode}
	if in.mode == runtoken.Fake {
		claims.Script = Script
	}
	ctx, cancel := context.WithTimeout(ctx, answerTime+time.Minute)
	defer cancel()
	token, err := k.Asker.Sign(ctx, claims, answerTime+5*time.Minute)
	if err != nil {
		return askmodel.Answer{}, err
	}
	return askmodel.Ask(ctx, askmodel.From{
		Sandboxes: k.Asker.Sandboxes, Snapshot: in.snapshot, Gateway: k.Asker.Gateway, ID: claims.StepID.String(), Token: token, Limit: answerTime,
	}, request)
}

// end also works while the worker stops.
func (k *Keeper) end(ctx context.Context, run pgtype.UUID, failed error) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	q := db.New(k.Pool)
	status, reason := "succeeded", pgtype.Text{}
	if failed != nil {
		status, reason = "failed", text("the question failed")
	}
	_, err := q.EndRun(ctx, db.EndRunParams{ID: run, Status: status, EndReason: reason})
	return errors.Join(q.EndQuestionSteps(ctx, db.EndQuestionStepsParams{RunID: run, Status: status}), err)
}

func (k *Keeper) problem(ctx context.Context, run pgtype.UUID, problem string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	return db.New(k.Pool).SetQuestionProblem(ctx, db.SetQuestionProblemParams{RunID: run, Problem: text(clean(problem, maxPart))})
}

// checkProposal: a person sees every proposal that frees a model of the blame,
// because it would make a model look better than it is, and some of the others.
func checkProposal(run uuid.UUID, class Class, classes []db.FailureClass) bool {
	for _, c := range classes {
		if c.Name == string(class) && c.Cause == "model" {
			return sampled(run, modelSample)
		}
	}
	return true
}

// sampled chooses one in n runs, always the same ones. The end of an id is random.
func sampled(run uuid.UUID, n int) bool {
	return (int(run[14])<<8|int(run[15]))%n == 0
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func maybe(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: id != uuid.Nil} }
