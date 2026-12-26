package backlog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/artifact"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// mostEnding fits decline_reason and the reason of a run.
const mostEnding = 2000

// Settle changes the item of a run that its agent ends without a change, as
// ADR-0039 says: a question sends it to needs_info, nothing to do declines it,
// and a proposal to split it goes to a person, who decides about the drafts. The
// caller ends the run in the same transaction. If a person has taken the item in
// the meantime, it stays as it is. reason says for people how the run ended.
func Settle(ctx context.Context, q *db.Queries, id uuid.UUID, plan artifact.Plan) (reason string, err error) {
	own, err := q.GetRunItem(ctx, pg.UUID(id))
	if err != nil {
		return "", missing(err, "run")
	}
	if _, err := q.LockBacklog(ctx, own.RepositoryID); err != nil {
		return "", err
	}
	if err := q.ActAs(ctx, db.ActAsParams{Kind: run, RunID: pg.UUID(id)}); err != nil {
		return "", err
	}
	move := db.SettleItemParams{RunID: pg.UUID(id)}
	switch plan.End {
	case artifact.EndQuestion:
		move.State, reason = NeedsInfo, fmt.Sprintf("the agent needs an answer before it can do the work: %s", plan.Questions[0].Text)
	case artifact.EndSplit:
		move.State, reason = NeedsPerson, fmt.Sprintf("the agent proposes to split the item into %s: %s", strings.Join(plan.Drafts, ", "), plan.Reason)
	case artifact.EndNothingToDo:
		move.State, reason = Declined, "the agent found nothing to do: "+plan.Reason
	default:
		return "", fmt.Errorf("a run cannot end with %q", plan.End)
	}
	if runes := []rune(reason); len(runes) > mostEnding {
		reason = string(runes[:mostEnding-1]) + "…"
	}
	if move.State == Declined {
		move.DeclineReason = pgtype.Text{String: reason, Valid: true}
	}
	count, err := q.SettleItem(ctx, move)
	if err != nil || count == 0 || plan.End != artifact.EndQuestion {
		return reason, err
	}
	_, err = addQuestions(ctx, q, own.ID, plan.Questions)
	return reason, err
}

// addQuestions puts the questions of an agent on an item, and returns their
// numbers. One that is there already stays, with its answer.
func addQuestions(ctx context.Context, q *db.Queries, item pgtype.UUID, questions []artifact.Question) (numbers []int32, err error) {
	for _, question := range questions {
		text := questionText(question)
		same := func(k db.ListQuestionsRow) bool { return k.Text == text }
		known, err := q.ListQuestions(ctx, item)
		if err != nil {
			return nil, err
		}
		at := slices.IndexFunc(known, same)
		if at < 0 {
			if err := q.AddQuestion(ctx, db.AddQuestionParams{ItemID: item, Text: text}); err != nil {
				return nil, err
			}
			if known, err = q.ListQuestions(ctx, item); err != nil {
				return nil, err
			}
			if at = slices.IndexFunc(known, same); at < 0 {
				return nil, errors.New("a new question is not on its item")
			}
		}
		if number := known[at].Number; !slices.Contains(numbers, number) {
			numbers = append(numbers, number)
		}
	}
	return numbers, nil
}

func questionText(q artifact.Question) string {
	text := q.Text + "\n\nWhat depends on it: " + q.Reason
	if len(q.Options) > 0 {
		text += "\n\nPossible answers:\n- " + strings.Join(q.Options, "\n- ")
	}
	return text
}

// CheckSplit says why the drafts of a proposal to split the item of a run cannot
// be used, or nothing. An agent can only name what agents proposed for this item.
func CheckSplit(ctx context.Context, q *db.Queries, id uuid.UUID, drafts []string) (problem string, err error) {
	known, err := q.ListDraftsOfItem(ctx, pg.UUID(id))
	if err != nil {
		return "", err
	}
	var wrong []error
	for _, number := range drafts {
		if !slices.Contains(known, number) {
			wrong = append(wrong, fmt.Errorf("%q is no draft that an agent proposed for this item", number))
		}
	}
	if len(wrong) == 0 {
		return "", nil
	}
	return errors.Join(wrong...).Error(), nil
}
