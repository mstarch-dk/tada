package backlog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/artifact"
	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// The item of a run that waits for a person (internal/pipeline/wait.go). It is in
// needs_info, and tada still works on it: nobody else can take or finish it.

// mostAnswer is the limit of run_waits.answer.
const mostAnswer = 200000

// Ask moves the item of a run that begins to wait, and puts the questions of its
// agent on it. The run must be in the state waiting already, or the release of the
// item ends. It returns the numbers of the questions, or none for a plan.
func Ask(ctx context.Context, q *db.Queries, id uuid.UUID, plan artifact.Plan) (questions []int32, err error) {
	own, err := q.GetRunItem(ctx, pg.UUID(id))
	if err != nil {
		return nil, missing(err, "run")
	}
	if _, err := q.LockBacklog(ctx, own.RepositoryID); err != nil {
		return nil, err
	}
	if err := q.ActAs(ctx, db.ActAsParams{Kind: run, RunID: pg.UUID(id)}); err != nil {
		return nil, err
	}
	count, err := q.SettleItem(ctx, db.SettleItemParams{RunID: pg.UUID(id), State: NeedsInfo})
	if err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, refuse(ErrRefused, "somebody else has %s now", own.Number)
	}
	if plan.End != artifact.EndQuestion {
		return nil, nil
	}
	return addQuestions(ctx, q, own.ID, plan.Questions)
}

// RunAnswer is what a person says to a run that waits, or their assistant for them.
type RunAnswer struct {
	Version int32            // of the item, as the person read it
	Answers map[int32]string // by the number of the question
	Comment string
}

// AnswerRun stores the answers of a person, or of their assistant, on the item, gives the item back to
// tada, and returns the text for the agent. That is empty for a plain yes to a
// plan. An answer that is on the item already, also from an assistant, counts as
// the one of this person, who has read it in this version.
func AnswerRun(ctx context.Context, q *db.Queries, a Actor, wait db.GetOpenWaitRow, answer RunAnswer) (string, error) {
	said, err := answerRun(ctx, q, a, wait, answer)
	return said, explain(err)
}

func answerRun(ctx context.Context, q *db.Queries, a Actor, wait db.GetOpenWaitRow, answer RunAnswer) (string, error) {
	// A yes to a plan lets tada change code, so only a person gives it. An answer
	// to a question can come from the assistant of a person too.
	may := a.decides(auth.SteerRun)
	if len(wait.Questions) > 0 {
		may = a.may(auth.AnswerRun)
	}
	if may != nil {
		return "", may
	}
	comment := strings.TrimSpace(answer.Comment)
	if err := text("comment", comment, bodyText, false); err != nil {
		return "", err
	}
	if _, err := q.LockBacklog(ctx, wait.RepositoryID); err != nil {
		return "", err
	}
	if _, err := lockVersion(ctx, q, wait.WorkItemID, answer.Version); err != nil {
		return "", err
	}
	if err := q.ActAs(ctx, db.ActAsParams{Kind: a.kind, PersonID: pg.MaybeUUID(a.caller.ID), Name: pg.Text(a.name)}); err != nil {
		return "", err
	}
	for number := range answer.Answers {
		if !slices.Contains(wait.Questions, number) {
			return "", refuse(ErrInvalid, "the run does not wait for an answer to question %d", number)
		}
	}
	if err := talk(ctx, q, wait.WorkItemID, Change{Answers: answer.Answers}); err != nil {
		return "", err
	}
	questions, err := q.ListQuestions(ctx, wait.WorkItemID)
	if err != nil {
		return "", err
	}
	var parts, open []string
	for _, question := range questions {
		if !slices.Contains(wait.Questions, question.Number) {
			continue
		}
		if strings.TrimSpace(question.Answer.String) == "" {
			open = append(open, fmt.Sprint(question.Number))
		}
		parts = append(parts, asked(question))
	}
	if len(open) > 0 {
		return "", refuse(ErrInvalid, "the agent needs an answer to each question, and these have none: %s", strings.Join(open, ", "))
	}
	if comment != "" {
		if len(parts) > 0 {
			comment = "They added: " + comment
		}
		parts = append(parts, comment)
	}
	all := strings.Join(parts, "\n\n")
	if utf8.RuneCountInString(all) > mostAnswer {
		return "", refuse(ErrInvalid, "all answers together are too long: at most %d characters with the questions", mostAnswer)
	}
	return all, q.StartWorkItem(ctx, wait.WorkItemID)
}

func asked(q db.ListQuestionsRow) string {
	return fmt.Sprintf("Question %d was: %s\n\nThe answer is: %s", q.Number, strings.TrimSpace(q.Text), strings.TrimSpace(q.Answer.String))
}

// NotWaiting refuses if a run waits for a person about this item.
func NotWaiting(ctx context.Context, q *db.Queries, item pgtype.UUID) error {
	id, err := q.FindWaitingRun(ctx, item)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	run := uuid.UUID(id.Bytes)
	return refuse(ErrRefused, "the run %s waits for a person about this item: tada show %s says for what. Do that, or stop the run", run, run)
}
