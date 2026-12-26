package backlog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/untrusted"
)

// Rework is the pipeline whose agent changes a plan after a request of a person,
// until a person approves the plan. Each such run is a round.
const Rework = "rework"

// MayRework returns the specification of a plan that an agent can change now,
// before that costs anything. A person can name the epic or the specification.
// The caller has locked the backlog.
func MayRework(ctx context.Context, q *db.Queries, item pgtype.UUID) (specification pgtype.UUID, err error) {
	p, err := openPlan(ctx, q, item)
	if err != nil {
		return specification, err
	}
	switch {
	case p.row.ApprovedAt.Valid:
		return specification, refuse(ErrRefused, "the plan %s is approved, so no agent changes it any more", p.epic.Number)
	case p.epic.State != Draft:
		return specification, refuse(ErrRefused, "the plan %s is %s, and an agent changes only drafts", p.epic.Number, p.epic.State)
	}
	row, err := q.LockItem(ctx, p.row.SpecificationID)
	if err != nil {
		return specification, err
	}
	if row.ReleasedAt.Valid {
		return specification, refuse(ErrRefused, "%s is released, so tada will build it as it is. End the release to change its plan", row.Number)
	}
	if n := len(Parts(row.Body)); n == 0 || n > mostParts {
		return specification, refuse(ErrInvalid, "a specification has 1 to %d parts, such as paragraphs and entries of a list, and %s has %d", mostParts, row.Number, n)
	}
	return row.ID, nil
}

// openPlan finds the plan by its epic or by its specification.
func openPlan(ctx context.Context, q *db.Queries, item pgtype.UUID) (*plan, error) {
	p, err := loadPlan(ctx, q, item)
	if !errors.Is(err, ErrNotFound) {
		return p, err
	}
	row, failed := q.GetWorkItem(ctx, item)
	if failed != nil {
		return nil, missing(failed, "item")
	}
	found, failed := q.FindOpenPlan(ctx, db.FindOpenPlanParams{Specification: item, Label: planLabel})
	if errors.Is(failed, pgx.ErrNoRows) {
		return nil, refuse(ErrRefused, "%s has no plan yet: start with tada plan", row.Number)
	}
	if failed != nil {
		return nil, failed
	}
	return loadPlan(ctx, q, found.ID)
}

// StartRound begins the round of a run that was just made, in its transaction,
// after MayRework. If the specification has a new text, the plan is for that one
// from here on. A round needs a request or a new text.
func (b Backlog) StartRound(ctx context.Context, q *db.Queries, a Actor, specification pgtype.UUID, run uuid.UUID, request string) error {
	if err := a.decides(auth.StartRun); err != nil {
		return err
	}
	if err := text("request", request, bodyText, false); err != nil {
		return err
	}
	// Not the person: what tada writes again is not a change of theirs.
	if err := q.ActAs(ctx, db.ActAsParams{Kind: tada}); err != nil {
		return err
	}
	found, err := openPlan(ctx, q, specification)
	if err != nil {
		return err
	}
	row, err := q.GetWorkItem(ctx, specification)
	if err != nil {
		return err
	}
	news := ""
	p, err := b.settle(ctx, q, Tada(), found.epic.ID, func(p *plan) error {
		news = p.follow(row.Body)
		return nil
	})
	if err != nil {
		return explain(err)
	}
	if strings.TrimSpace(request) == "" && news == "" {
		return refuse(ErrInvalid, "what should the agent change? Give a request, or change the specification first")
	}
	_, err = q.CreatePlanRound(ctx, db.CreatePlanRoundParams{
		RunID: pg.UUID(run), EpicID: p.epic.ID, Request: strings.TrimSpace(request), ChangedParts: news,
		StartedBy: pg.UUID(a.caller.ID), FaultsBefore: int32(len(p.faults)), //nolint:gosec // a short list
	})
	return explain(err)
}

// follow makes the plan one for a new text of the specification, and says what is
// new. A part with the same text keeps its items, wherever it stands now.
func (p *plan) follow(body string) (news string) {
	if body == p.row.Specification {
		return ""
	}
	before, now := Parts(p.row.Specification), Parts(body)
	places := map[string][]int{}
	for i, part := range now {
		places[part] = append(places[part], i+1)
	}
	became := map[int]int{}
	kept := map[int]bool{}
	for i, part := range before {
		if left := places[part]; len(left) > 0 {
			became[i+1], places[part] = left[0], left[1:]
			kept[left[0]] = true
		}
	}
	p.row.Specification = body
	var said []string
	var fresh []int
	for part := range len(now) {
		if !kept[part+1] {
			fresh = append(fresh, part+1)
		}
	}
	if len(fresh) > 0 {
		said = append(said, "New or changed: "+partNumbers(fresh)+".")
	}
	for i, part := range before {
		if became[i+1] > 0 {
			continue
		}
		var by []string
		for _, item := range p.items {
			if item.open() && slices.Contains(item.Covers, i+1) {
				by = append(by, item.Number)
			}
		}
		quote := []rune(oneLine(part))
		if len(quote) > 200 {
			quote = append(quote[:199], '…')
		}
		text := fmt.Sprintf("Not there any more: %q.", string(quote))
		if len(by) > 0 {
			text += " It was covered by " + strings.Join(by, ", ") + "."
		}
		said = append(said, text)
	}
	if len(said) == 0 && slices.Equal(before, now) {
		return "" // only empty lines
	}
	if len(said) == 0 {
		said = []string{"Its parts stand in another order."}
	}
	about := regexp.MustCompile(`\bpart \d`)
	for _, item := range p.items {
		covers := []int{}
		for _, c := range item.Covers {
			if to := became[c]; to > 0 {
				covers = append(covers, to)
			}
		}
		item.Covers = inOrder(covers)
		item.Noted = slices.DeleteFunc(item.Noted, about.MatchString)
	}
	p.noted = slices.DeleteFunc(p.noted, about.MatchString)
	var left []NotCovered
	for _, n := range p.notCovered {
		if to := became[n.Part]; to > 0 {
			left = append(left, NotCovered{to, n.Reason})
		}
	}
	p.notCovered = left
	return some(said, 100, "\n", "And %d more.")
}

// PlanFor is what the agent of a round reads at its start: the request, and the
// plan as it is now, with the rounds before.
func PlanFor(ctx context.Context, q *db.Queries, run uuid.UUID) (request, drafts string, err error) {
	round, err := q.GetPlanRound(ctx, pg.UUID(run))
	if err != nil {
		return "", "", missing(err, "round")
	}
	request = round.Request
	if request == "" {
		request = "Make the plan fit the specification again."
	}
	if round.ChangedParts != "" {
		request += "\n\nThe specification has a new text since the plan was made. tada compared the two:\n" + round.ChangedParts
	}
	p, err := loadPlan(ctx, q, round.EpicID)
	if err != nil {
		return "", "", err
	}
	var b strings.Builder
	b.WriteString(p.overview())
	before, err := roundsOf(ctx, q, p)
	if err != nil {
		return "", "", err
	}
	b.WriteString("\nThe rounds before this one:\n")
	for _, r := range before {
		if r.Run == run {
			continue
		}
		fmt.Fprintf(&b, "Round %d. The request was: %s\n", r.Number, untrusted.Shorten(oneLine(r.Request+" "+r.ChangedParts), 2000))
		if r.Outcome != "" && r.Outcome != "succeeded" {
			b.WriteString("- It did not end normally. What was changed until then stayed.\n")
		}
		for _, c := range r.Changes {
			fmt.Fprintf(&b, "- %s\n", c.line())
		}
	}
	b.WriteString("\nThe texts of the items:\n")
	left := 0
	for _, i := range p.items {
		if !i.open() {
			continue
		}
		text := "\n" + p.show(i)
		// About 40,000 tokens. The rest costs a call of a tool only if it is needed.
		if b.Len()+len(text) > 160000 {
			left++
			continue
		}
		b.WriteString(text)
	}
	if left > 0 {
		fmt.Fprintf(&b, "\nThe texts of %d items are not here, because the plan is long: read them with plan_show.\n", left)
	}
	return request, b.String(), nil
}
