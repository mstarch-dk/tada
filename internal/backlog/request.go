package backlog

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// The answers to a request.
const (
	Yes       = "yes"
	No        = "no"
	Withdrawn = "withdrawn" // as if nobody had answered
)

// NewRequest is a question that a yes or a no of a person answers.
type NewRequest struct {
	Question, Reason string
	// Item is what a yes covers; empty: the whole repository.
	Item string
	// NotWidening: a yes gives tada and its agents no new right, so an operator
	// can answer. It counts only from a person or tada; otherwise an admin has to
	// answer.
	NotWidening bool
	// Waiting are the numbers of the items that need the yes.
	Waiting []string
}

// Raise asks a person, and lets items wait for the answer. The same question is
// not asked twice: if it exists for the repository or the same item, the items
// wait for that one, also when it has an answer already.
func (b Backlog) Raise(ctx context.Context, a Actor, repository uuid.UUID, r NewRequest) (number int32, err error) {
	if a.kind == run {
		own, err := itemOfRun(ctx, db.New(b.Pool), a, repository)
		if err != nil {
			return 0, err
		}
		for _, item := range append(slices.Clone(r.Waiting), r.Item) {
			if item != "" && !strings.EqualFold(item, own.Number) {
				return 0, refuse(ErrForbidden, "a run may only ask for its own item, %s", own.Number)
			}
		}
	} else if err := a.may(auth.ChangeBacklog); err != nil {
		return 0, err
	}
	if err := r.check(); err != nil {
		return 0, err
	}
	err = b.write(ctx, a, repository, func(q *db.Queries, _ db.Backlog) error {
		request, err := raise(ctx, q, pg.UUID(repository), r, !r.NotWidening || a.kind == run || a.kind == assistant)
		number = request.Number
		return err
	})
	return number, err
}

func (r *NewRequest) check() error {
	r.Question = strings.Join(strings.Fields(r.Question), " ")
	return errors.Join(text("question", r.Question, 4000, true), text("reason", r.Reason, bodyText, true))
}

// raise stores a request that was checked, or finds the same one.
func raise(ctx context.Context, q *db.Queries, repository pgtype.UUID, r NewRequest, widens bool) (request db.Request, err error) {
	scope := pgtype.UUID{}
	if r.Item != "" {
		if scope, err = byNumber(ctx, q, repository, r.Item); err != nil {
			return request, err
		}
	}
	request, err = q.FindSameRequest(ctx, db.FindSameRequestParams{RepositoryID: repository, Question: r.Question, ItemID: scope})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		request, err = q.InsertRequest(ctx, db.InsertRequestParams{RepositoryID: repository, Question: r.Question, Reason: r.Reason, ItemID: scope, Widens: widens})
		if err != nil {
			return request, err
		}
	case err != nil:
		return request, err
	case widens && !request.Widens:
		// Otherwise the yes of an operator would count for more than they may
		// decide.
		if request.Answer.String == Yes {
			return request, refuse(ErrRefused, "request %d has the same question, and its yes was given as one that widens no right: withdraw it, or ask more exactly", request.Number)
		}
		if err := q.SetRequestWidens(ctx, request.ID); err != nil {
			return request, err
		}
	}
	for _, waiting := range r.Waiting {
		item, err := byNumber(ctx, q, repository, waiting)
		if err != nil {
			return request, err
		}
		count, err := q.AddWait(ctx, db.AddWaitParams{RepositoryID: repository, ItemID: item, RequestID: request.ID})
		if err != nil {
			return request, err
		}
		if count > 0 {
			if err := q.TouchItem(ctx, item); err != nil {
				return request, err
			}
		}
	}
	return request, nil
}

// waits changes which requests an item waits for.
func waits(ctx context.Context, q *db.Queries, a Actor, item db.WorkItem, change Numbers) error {
	if len(change.Remove) > 0 && a.kind != person {
		return refuse(ErrForbidden, "only a person can let an item stop waiting for a request, and this is %s", a.what())
	}
	for i, number := range slices.Concat(change.Add, change.Remove) {
		request, err := q.FindRequest(ctx, db.FindRequestParams{RepositoryID: item.RepositoryID, Number: number})
		if err != nil {
			return missing(err, "request")
		}
		if i < len(change.Add) {
			_, err = q.AddWait(ctx, db.AddWaitParams{RepositoryID: item.RepositoryID, ItemID: item.ID, RequestID: request.ID})
		} else {
			_, err = q.RemoveWait(ctx, db.RemoveWaitParams{ItemID: item.ID, RequestID: request.ID})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Answer is the decision of a person about a request: Yes or No, with a reason.
func (b Backlog) Answer(ctx context.Context, a Actor, id uuid.UUID, version int32, answer, reason string) error {
	if answer != Yes && answer != No {
		return refuse(ErrInvalid, "the answer is yes or no")
	}
	return b.decide(ctx, a, id, version, answer, reason)
}

// Withdraw takes an answer back. Items that have not begun wait again; a run
// that works goes on. The request can then be answered anew.
func (b Backlog) Withdraw(ctx context.Context, a Actor, id uuid.UUID, version int32, reason string) error {
	return b.decide(ctx, a, id, version, Withdrawn, reason)
}

func (b Backlog) decide(ctx context.Context, a Actor, id uuid.UUID, version int32, answer, reason string) error {
	if err := a.decides(auth.AnswerRequest); err != nil {
		return err
	}
	if err := text("reason", reason, 2000, true); err != nil {
		return err
	}
	repository, err := db.New(b.Pool).GetRequestRepository(ctx, pg.UUID(id))
	if err != nil {
		return missing(err, "request")
	}
	return b.write(ctx, a, repository.Bytes, func(q *db.Queries, _ db.Backlog) error {
		request, err := q.LockRequest(ctx, pg.UUID(id))
		if err != nil {
			return missing(err, "request")
		}
		if request.Version != version {
			return changed("the request", version, request.Version)
		}
		// Taking a yes back widens nothing.
		if request.Widens && answer != Withdrawn {
			if err := a.decides(auth.WidenRights); err != nil {
				return err
			}
		}
		answered := request.Answer.Valid && request.Answer.String != Withdrawn
		if answer == Withdrawn && !answered {
			return refuse(ErrRefused, "the request has no answer")
		}
		if answer != Withdrawn && answered {
			return refuse(ErrRefused, "the request has the answer %s: withdraw it first", request.Answer.String)
		}
		if err := q.SetAnswer(ctx, db.SetAnswerParams{ID: request.ID, Answer: answer, AnsweredBy: pg.UUID(a.caller.ID), AnswerReason: reason}); err != nil {
			return err
		}
		event := "request.answered"
		if answer == Withdrawn {
			event = "request.withdrawn"
		}
		return b.audit(ctx, q, a, event, request.RepositoryID, request.ItemID, map[string]any{"request": request.Number, "answer": answer, "widens": request.Widens})
	})
}

// Request is a question to a person, with its answer if there is one.
type Request struct {
	ID               uuid.UUID
	Number, Version  int32
	Question, Reason string
	Item             string // what it covers; empty: the whole repository
	Widens           bool   // only an admin can answer
	AskedBy          string
	AskedAt          time.Time
	Answer           string // empty, Yes, No or Withdrawn
	AnsweredBy       string
	AnsweredAt       time.Time
	AnswerReason     string
	Waiting          []string // numbers of items
}

// Requests lists those of a repository, or only those that need an answer.
func (b Backlog) Requests(ctx context.Context, a Actor, repository uuid.UUID, onlyOpen bool) ([]Request, error) {
	if err := a.may(auth.See); err != nil {
		return nil, err
	}
	return requests(ctx, db.New(b.Pool), db.ListRequestsParams{RepositoryID: pg.UUID(repository), OnlyOpen: onlyOpen})
}

func requests(ctx context.Context, q *db.Queries, filter db.ListRequestsParams) ([]Request, error) {
	rows, err := q.ListRequests(ctx, filter)
	if err != nil {
		return nil, err
	}
	found := make([]Request, len(rows))
	for i, r := range rows {
		found[i] = Request{
			ID: r.Request.ID.Bytes, Number: r.Request.Number, Version: r.Request.Version, Question: r.Request.Question, Reason: r.Request.Reason,
			Item: r.Scope, Widens: r.Request.Widens, AskedBy: Who(r.AskedKind, r.AskedLogin, r.AskedName, r.AskedRun), AskedAt: r.Request.AskedAt.Time,
			Answer: r.Request.Answer.String, AnsweredBy: r.AnsweredLogin, AnsweredAt: r.Request.AnsweredAt.Time, AnswerReason: r.Request.AnswerReason.String,
			Waiting: r.Waiting,
		}
	}
	return found, nil
}
