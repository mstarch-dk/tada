package planning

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

	"tada/internal/askmodel"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/untrusted"
)

const (
	// Script answers instead of a model where runs have a made-up one.
	Script = "proposes-criteria"

	kind       = "criteria" // in planning_work
	costLimit  = 200_000    // of one question, in millionths of a euro
	answerTime = 2 * time.Minute
	leftTime   = answerTime + time.Minute // then nobody works on a question any more
	interval   = time.Second              // a person waits
	atOnce     = 4                        // questions of one worker
)

// Keeper takes the questions that people ask on the pages. Several workers can do
// it at the same time.
type Keeper struct{ Models Models }

// Run works until the context ends.
func (k *Keeper) Run(ctx context.Context) {
	places := make(chan struct{}, atOnce)
	said := ""
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case places <- struct{}{}:
		}
		taken, err := k.next(ctx, func() { <-places })
		if !taken {
			<-places
		}
		// The same problem again says nothing new.
		problem := ""
		if err != nil && ctx.Err() == nil {
			problem = err.Error()
			if problem != said {
				log.Printf("planning: %s", problem)
			}
		}
		said = problem
		if taken {
			continue
		}
		select {
		case <-ctx.Done():
		case <-time.After(interval):
		}
	}
}

// next takes one question, if there is one, and asks it in the background.
func (k *Keeper) next(ctx context.Context, done func()) (taken bool, err error) {
	q := db.New(k.Models.Pool)
	if err := errors.Join(q.EndLeftCriteriaQuestions(ctx, int32(leftTime.Seconds())), q.DeleteOldCriteriaQuestions(ctx)); err != nil {
		return false, err
	}
	row, err := q.TakeCriteriaQuestion(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	go func() {
		defer done()
		if err := k.answer(ctx, row); err != nil {
			log.Printf("planning %s: %v", uuid.UUID(row.PlanningID.Bytes), err)
		}
	}()
	return true, nil
}

// answer asks the model, and stores what it proposed, or why there is nothing.
func (k *Keeper) answer(ctx context.Context, row db.TakeCriteriaQuestionRow) error {
	found, problem, err := k.ask(ctx, row)
	if err != nil {
		problem = cmp.Or(problem, "the question to the model failed. Ask again later")
	}
	params := db.EndCriteriaQuestionParams{PlanningID: row.PlanningID, Problem: pg.Text(untrusted.Shorten(clean(problem), 2000))}
	if problem == "" {
		if params.Answer, err = json.Marshal(found); err != nil {
			return err
		}
	}
	// Also while the worker stops.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	q := db.New(k.Models.Pool)
	_, failed := q.EndCriteriaQuestion(ctx, params)
	return errors.Join(err, failed, q.EndPlanningWork(ctx, row.PlanningID))
}

func (k *Keeper) ask(ctx context.Context, row db.TakeCriteriaQuestionRow) (found proposed, problem string, err error) {
	var in given
	if err := json.Unmarshal(row.Given, &in); err != nil {
		return found, "", err
	}
	// As it is now: an administrator can have changed something since the click.
	o, err := offerFor(ctx, db.New(k.Models.Pool), row.RepositoryID, Role, costLimit)
	if err != nil || o.obstacle != "" {
		return found, o.obstacle, err
	}
	request, shortened := question(in)
	request.Model = o.model
	answer, err := k.Models.Ask(ctx, Question{Work: row.PlanningID.Bytes, Mode: o.mode, Script: Script, Limit: answerTime, Request: request})
	if refused := (askmodel.Refused{}); errors.As(err, &refused) {
		return found, "no answer: " + refused.Message, nil
	}
	if err != nil {
		return found, "", err
	}
	if answer.Stop != askmodel.EndTurn {
		return found, fmt.Sprintf("the answer of the model is not complete (%s). Ask again", answer.Stop), nil
	}
	found, problem = read(answer.Text)
	found.Shortened = shortened
	return found, problem, nil
}
