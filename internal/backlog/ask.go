package backlog

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/redact"
	"tada/internal/runcontrol"
)

// Decision is the answer to a run that needs a decision of a person.
type Decision struct {
	Request int32
	Answer  string // Yes, No, or empty: nobody has decided yet, and the run has ended
	Reason  string
}

// AskAsAgent is for a need that shows during a run. If a person has decided about
// the same question for this item or the whole repository, the run gets the
// answer and goes on. Otherwise tada raises one request, ends the run and makes
// the item ready again. It keeps its release, so it begins anew after a yes.
func (b Backlog) AskAsAgent(ctx context.Context, a Actor, repository uuid.UUID, question, reason string) (d Decision, err error) {
	own, err := itemOfRun(ctx, db.New(b.Pool), a, repository)
	if err != nil {
		return d, err
	}
	// Without secrets before the check, because that can make a text longer, and
	// before the search for the same request, which has the cleaned question.
	r := NewRequest{Question: redact.Text(question, nil), Reason: redact.Text(reason, nil), Item: own.Number, Waiting: []string{own.Number}}
	if err := r.check(); err != nil {
		return d, err
	}
	err = runcontrol.GiveBack(ctx, b.Pool, a.run, runcontrol.By{Service: b.Service, Command: "ask"}, func(q *db.Queries) (string, error) {
		if _, err := q.LockBacklog(ctx, pg.UUID(repository)); err != nil {
			return "", err
		}
		if err := q.ActAs(ctx, db.ActAsParams{Kind: a.kind, RunID: pg.UUID(a.run)}); err != nil {
			return "", err
		}
		known, err := q.FindSameRequest(ctx, db.FindSameRequestParams{RepositoryID: pg.UUID(repository), Question: r.Question, ItemID: own.ID})
		if answer := known.Answer.String; err == nil && (answer == Yes || answer == No) {
			d = Decision{Request: known.Number, Answer: answer, Reason: known.AnswerReason.String}
			return "", nil
		}
		// What an agent asks for can always widen what it may do, so an
		// administrator answers.
		request, err := raise(ctx, q, pg.UUID(repository), r, true)
		d.Request = request.Number
		return fmt.Sprintf("it needs an answer to request %d", request.Number), err
	})
	if errors.Is(err, runcontrol.ErrEnded) || errors.Is(err, runcontrol.ErrNoRun) {
		return Decision{}, refuse(ErrForbidden, "the run has ended")
	}
	if err = explain(err); err != nil {
		return Decision{}, err
	}
	return d, nil
}
