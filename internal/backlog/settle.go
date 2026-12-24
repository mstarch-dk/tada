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
)

// mostEnding fits decline_reason and the reason of a run.
const mostEnding = 2000

// Settle changes the item of a run that its agent ends without a change, as
// ADR-0039 says: a question sends it to needs_info, nothing to do declines it,
// and a proposal to split it goes to a person, who decides about the drafts. The
// caller ends the run in the same transaction. If a person has taken the item in
// the meantime, it stays as it is. reason says for people how the run ended.
func Settle(ctx context.Context, q *db.Queries, id uuid.UUID, plan artifact.Plan) (reason string, err error) {
	own, err := q.GetRunItem(ctx, pgUUID(id))
	if err != nil {
		return "", missing(err, "run")
	}
	if _, err := q.LockBacklog(ctx, own.RepositoryID); err != nil {
		return "", err
	}
	if err := q.ActAs(ctx, db.ActAsParams{Kind: run, RunID: pgUUID(id)}); err != nil {
		return "", err
	}
	move := db.SettleItemParams{RunID: pgUUID(id)}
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
	known, err := q.ListQuestions(ctx, own.ID)
	if err != nil {
		return "", err
	}
	for _, question := range plan.Questions {
		text := questionText(question)
		if slices.ContainsFunc(known, func(k db.ListQuestionsRow) bool { return k.Text == text }) {
			continue
		}
		if err := q.AddQuestion(ctx, db.AddQuestionParams{ItemID: own.ID, Text: text}); err != nil {
			return "", err
		}
	}
	return reason, nil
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
	known, err := q.ListDraftsOfItem(ctx, pgUUID(id))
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
