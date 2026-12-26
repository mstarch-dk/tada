package backlog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/redact"
)

// Changed is what the agent hears after a step.
type Changed struct {
	Number string   // of the item, or of the epic
	Said   []string // what else happened
	Faults []string // of the whole plan now
}

// step is one change of an agent in its plan. The run says which plan that is,
// and never the agent. It is stored completely or not at all, and a run that
// ends later leaves it as it is.
func (b Backlog) step(ctx context.Context, a Actor, repository uuid.UUID, do func(q *db.Queries, p *plan, done []string) (Changed, error)) (c Changed, err error) {
	if a.kind != run {
		return c, refuse(ErrForbidden, "only an agent of tada changes a plan with this, and this is %s", a.what())
	}
	err = b.write(ctx, a, repository, func(q *db.Queries, settings db.Backlog) error {
		p, err := b.planOf(ctx, q, a, repository)
		if err != nil {
			return err
		}
		switch {
		case p.row.ApprovedAt.Valid:
			return refuse(ErrForbidden, "a person has approved the plan %s, so no agent changes it any more. End your work", p.epic.Number)
		case p.epic.State != Draft:
			return refuse(ErrForbidden, "the plan %s is %s, and an agent changes only drafts. End your work", p.epic.Number, p.epic.State)
		}
		if c, err = do(q, p, settings.DoneDefaults); err != nil {
			return err
		}
		p, err = b.settle(ctx, q, a, p.epic.ID, nil)
		if err == nil {
			c.Faults = p.faults
		}
		return err
	})
	if err != nil {
		return Changed{}, err
	}
	return c, nil
}

// planOf returns the plan that a run works on, as long as it works.
func (b Backlog) planOf(ctx context.Context, q *db.Queries, a Actor, repository uuid.UUID) (*plan, error) {
	if _, err := itemOfRun(ctx, q, a, repository); err != nil {
		return nil, err
	}
	row, err := q.GetPlannerRun(ctx, pg.UUID(a.run))
	if err != nil {
		return nil, missing(err, "run")
	}
	var epic pgtype.UUID
	switch row.Pipeline {
	case Planner:
		mine, err := q.GetPlanOfRun(ctx, pg.UUID(a.run))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, refuse(ErrRefused, "there is no plan yet: store it first with the tool plan")
		}
		if err != nil {
			return nil, err
		}
		epic = mine.ID
	case Rework:
		round, err := q.GetPlanRound(ctx, pg.UUID(a.run))
		if err != nil {
			return nil, missing(err, "round")
		}
		epic = round.EpicID
	default:
		return nil, refuse(ErrForbidden, "only a run that a person started to plan may change a plan")
	}
	p, err := loadPlan(ctx, q, epic)
	if err != nil {
		return nil, err
	}
	if p.epic.RepositoryID.Bytes != repository {
		return nil, refuse(ErrForbidden, "a run may only use the backlog of its own repository")
	}
	return p, nil
}

// find returns an item of the plan that is not declined.
func (p *plan) find(number string) (*planItem, error) {
	number = strings.ToUpper(strings.TrimSpace(number))
	for _, i := range p.items {
		if i.Number == number && i.open() {
			return i, nil
		}
	}
	return nil, refuse(ErrNotFound, "there is no item %.60q in this plan", number)
}

// draft is find for an item that the agent wants to change as it has read it.
func (p *plan) draft(number string, version int32) (*planItem, error) {
	i, err := p.find(number)
	switch {
	case err != nil:
		return nil, err
	case i.State != Draft:
		return nil, refuse(ErrForbidden, "%s is %s, so a person has decided about it: an agent changes only drafts", i.Number, i.State)
	case i.Children > 0:
		return nil, refuse(ErrForbidden, "a person has put items into %s, so an agent leaves it as it is", i.Number)
	case i.ByPeople != version:
		return nil, refuse(ErrRefused, "a person has changed %s since you read it. Nothing was changed. This is how it is now:\n\n%s", i.Number, p.show(i))
	}
	return i, nil
}

// Step has what an agent wants to add or to change. What is nil stays.
type Step struct {
	Title, Description, Work *string
	Lines                    *int
	Criteria, WaitsFor       *[]string // WaitsFor has numbers
	Covers                   *[]int
	// After is the item that comes before it in the order, or First.
	After *string
}

// First stands for the place before all items.
const First = "first"

// check refuses what cannot be stored as it is. Nothing is cut here, because the
// agent can send it again.
func (s Step) check(p *plan) error {
	if s.Title != nil {
		if err := text("title", *s.Title, 500, true); err != nil {
			return err
		}
	}
	if s.Description != nil {
		if err := text("description", *s.Description, mostDescription, false); err != nil {
			return err
		}
	}
	if s.Work != nil {
		if err := text("type of work", *s.Work, 100, false); err != nil {
			return err
		}
	}
	if s.Lines != nil && (*s.Lines < 0 || *s.Lines > math.MaxInt32) {
		return refuse(ErrInvalid, "the estimate of the changed lines is not possible")
	}
	if s.Criteria != nil {
		if len(*s.Criteria) > mostStored {
			return refuse(ErrInvalid, "at most %d criteria can be stored", mostStored)
		}
		for _, c := range *s.Criteria {
			if err := text("criterion", c, 4000, true); err != nil {
				return err
			}
		}
	}
	if s.Covers != nil {
		return p.parts(*s.Covers)
	}
	return nil
}

func (p *plan) parts(numbers []int) error {
	parts := len(Parts(p.row.Specification))
	for _, n := range numbers {
		if n < 1 || n > parts {
			return refuse(ErrInvalid, "there is no part %d: the specification has the parts 1 to %d", n, parts)
		}
	}
	return nil
}

// place finds the number that sorts an item after another one.
func (p *plan) place(ctx context.Context, q *db.Queries, item *planItem, after string) (float64, error) {
	var others []*planItem
	for _, i := range p.items {
		if i.open() && i != item {
			others = append(others, i)
		}
	}
	at := 0
	if !strings.EqualFold(strings.TrimSpace(after), First) {
		before, err := p.find(after)
		if err != nil {
			return 0, err
		}
		if before == item {
			return 0, refuse(ErrInvalid, "%s cannot come after itself", item.Number)
		}
		at = slices.Index(others, before) + 1
	}
	for range 2 {
		low := 0.0
		if at > 0 {
			low = others[at-1].Place
		}
		if at == len(others) {
			return math.Floor(low) + 1, nil
		}
		if middle := (low + others[at].Place) / 2; low < middle && middle < others[at].Place {
			return middle, nil
		}
		// No number is left between the two.
		for n, i := range others {
			i.Place = float64(n + 1)
			if err := setPlanned(ctx, q, i.ID, i.placed); err != nil {
				return 0, err
			}
		}
	}
	return 0, errors.New("the places of a plan are not in order")
}

// waitsFor sets for which items of the plan one waits. Other waits are from
// people and stay. The database refuses a circle, and then the whole step.
func (p *plan) waitsFor(ctx context.Context, q *db.Queries, item pgtype.UUID, now []db.ListPlanWaitsRow, numbers []string) error {
	var next []pgtype.UUID
	for _, n := range numbers {
		other, err := p.find(n)
		if err != nil {
			return err
		}
		if !slices.Contains(next, other.ID) {
			next = append(next, other.ID)
		}
	}
	var had []pgtype.UUID
	for _, w := range now {
		had = append(had, w.OtherID)
		inside := slices.ContainsFunc(p.items, func(i *planItem) bool { return i.ID == w.OtherID })
		if inside && !slices.Contains(next, w.OtherID) {
			if _, err := q.RemoveRelation(ctx, db.RemoveRelationParams{Kind: "blocked_by", ItemID: item, OtherID: w.OtherID}); err != nil {
				return err
			}
		}
	}
	for _, id := range next {
		if slices.Contains(had, id) {
			continue
		}
		if err := q.AddRelation(ctx, db.AddRelationParams{RepositoryID: p.epic.RepositoryID, ItemID: item, Kind: "blocked_by", OtherID: id}); err != nil {
			return err
		}
	}
	return nil
}

// AddToPlan adds an item to the plan of a run.
func (b Backlog) AddToPlan(ctx context.Context, a Actor, repository uuid.UUID, s Step) (Changed, error) {
	return b.step(ctx, a, repository, func(q *db.Queries, p *plan, done []string) (c Changed, err error) {
		if s.Title == nil {
			return c, refuse(ErrInvalid, "an item needs a title")
		}
		if err := s.check(p); err != nil {
			return c, err
		}
		title := strings.TrimSpace(redact.Text(*s.Title, nil))
		for _, i := range p.items {
			if i.open() && strings.EqualFold(i.Title, title) {
				return c, refuse(ErrRefused, "%s has this title already. Nothing was added", i.Number)
			}
		}
		if len(p.items) >= mostStored {
			return c, refuse(ErrRefused, "the plan had %d items over all rounds, with those that were removed, and more are not stored. Say in the summary what is missing", len(p.items))
		}
		item := PlannedItem{Title: title}
		if s.Description != nil {
			item.Description = bare(*s.Description)
		}
		if item.Description == "" {
			item.Description = noDescription
		}
		if s.Work != nil {
			item.Work = *s.Work
		}
		if s.Lines != nil {
			item.Lines = *s.Lines
		}
		if s.Criteria != nil {
			item.Criteria = *s.Criteria
		}
		if s.Covers != nil {
			item.Covers = *s.Covers
		}
		after := First
		if all := p.numbers(); len(all) > 0 {
			after = all[len(all)-1]
		}
		if s.After != nil && strings.TrimSpace(*s.After) != "" {
			after = *s.After
		}
		place, err := p.place(ctx, q, nil, after)
		if err != nil {
			return c, err
		}
		id, err := q.InsertItem(ctx, db.InsertItemParams{RepositoryID: p.epic.RepositoryID, Title: title})
		if err != nil {
			return c, err
		}
		row, err := q.LockItem(ctx, id)
		if err != nil {
			return c, err
		}
		change := item.change(p.epic.Number, p.specification, nil)
		change.DoneList = Checklist{Add: done}
		if err := b.edit(ctx, q, a, row, change); err != nil {
			return c, err
		}
		if err := setPlanned(ctx, q, id, item.placed(place, nil, nil)); err != nil {
			return c, err
		}
		if s.WaitsFor != nil {
			if err := p.waitsFor(ctx, q, id, nil, *s.WaitsFor); err != nil {
				return c, err
			}
		}
		return Changed{Number: row.Number}, nil
	})
}

// ChangeInPlan changes a draft in the plan of a run, or its place in the order.
// version is the one that the agent has read: the changes of people count.
func (b Backlog) ChangeInPlan(ctx context.Context, a Actor, repository uuid.UUID, number string, version int32, s Step) (Changed, error) {
	return b.step(ctx, a, repository, func(q *db.Queries, p *plan, _ []string) (c Changed, err error) {
		i, err := p.draft(number, version)
		if err != nil {
			return c, err
		}
		if s == (Step{}) {
			return c, refuse(ErrInvalid, "what should change in %s?", i.Number)
		}
		if err := s.check(p); err != nil {
			return c, err
		}
		change := redacted(Change{Title: s.Title})
		if s.Criteria != nil {
			change.Criteria = redacted(Change{Criteria: Checklist{Replace: true, Set: *s.Criteria}}).Criteria
		}
		if s.Description != nil {
			i.description = redact.Text(bare(*s.Description), nil)
		}
		if s.Work != nil {
			before, now := kindOfWork(i.Work), kindOfWork(*s.Work)
			// Only a person takes back that an item is for a person, if they said it.
			forPerson := now.refused != "" || i.ForPerson && (i.Own || before.refused == "")
			change.Type, change.ForPerson = &now.itemType, &forPerson
			i.Work = PlannedItem{Work: *s.Work}.placed(0, nil, nil).Work
		}
		if s.Lines != nil {
			i.Lines = *s.Lines
		}
		if s.Covers != nil {
			i.Covers = inOrder(*s.Covers)
		}
		i.Own = i.Own && s.Work == nil && s.Lines == nil && s.Covers == nil
		i.Noted = nil
		if s.After != nil {
			if i.Place, err = p.place(ctx, q, i, *s.After); err != nil {
				return c, err
			}
		}
		// With the faults of before. They are found again right after this, so that
		// the text is written only once if they are the same.
		body := i.text(p.specification, i.Wrote)
		change.Body = &body
		row, err := q.LockItem(ctx, i.ID)
		if err != nil {
			return c, err
		}
		if err := b.edit(ctx, q, a, row, change); err != nil {
			return c, err
		}
		if err := setPlanned(ctx, q, i.ID, i.placed); err != nil {
			return c, err
		}
		if s.WaitsFor != nil {
			if err := p.waitsFor(ctx, q, i.ID, i.waits, *s.WaitsFor); err != nil {
				return c, err
			}
		}
		c.Number = i.Number
		if i.ByPeople > 0 {
			c.Said = append(c.Said, "A person had edited this item. They see that you changed it.")
		}
		return c, nil
	})
}

// RemoveFromPlan declines a draft in the plan of a run, so that it stays in the
// history. What waited for it now waits for what it waited for.
func (b Backlog) RemoveFromPlan(ctx context.Context, a Actor, repository uuid.UUID, number string, version int32, reason string) (Changed, error) {
	return b.step(ctx, a, repository, func(q *db.Queries, p *plan, _ []string) (c Changed, err error) {
		i, err := p.draft(number, version)
		if err != nil {
			return c, err
		}
		links, err := q.ListRelations(ctx, i.ID)
		if err != nil {
			return c, err
		}
		for _, l := range links {
			if l.Kind != "blocked_by" || l.Outgoing || l.State == Declined || l.State == Done {
				continue
			}
			waiting, err := p.find(l.Number)
			if err != nil || waiting.State != Draft {
				return c, refuse(ErrRefused, "%s waits for %s and is not a draft of this plan, so only a person can remove %s", l.Number, i.Number, i.Number)
			}
			if _, err := q.RemoveRelation(ctx, db.RemoveRelationParams{Kind: "blocked_by", ItemID: waiting.ID, OtherID: i.ID}); err != nil {
				return c, err
			}
			var instead []string
			for _, w := range i.waits {
				instead = append(instead, w.Number)
				if slices.ContainsFunc(waiting.waits, func(had db.ListPlanWaitsRow) bool { return had.OtherID == w.OtherID }) {
					continue
				}
				if err := q.AddRelation(ctx, db.AddRelationParams{RepositoryID: p.epic.RepositoryID, ItemID: waiting.ID, Kind: "blocked_by", OtherID: w.OtherID}); err != nil {
					return c, err
				}
			}
			said := fmt.Sprintf("%s waited for it and does not any more.", waiting.Number)
			if len(instead) > 0 {
				said = fmt.Sprintf("%s waited for it, and now waits for %s instead.", waiting.Number, strings.Join(instead, ", "))
			}
			c.Said = append(c.Said, said)
		}
		row, err := q.LockItem(ctx, i.ID)
		if err != nil {
			return c, err
		}
		state := Declined
		c.Number = i.Number
		return c, b.edit(ctx, q, a, row, Change{State: &state, DeclineReason: redact.Text(reason, nil)})
	})
}

// About is what an agent changes in the plan as a whole. What is nil stays.
type About struct {
	Title, Summary *string
	NotCovered     *[]NotCovered // the whole list
}

// ChangePlan changes the epic of the plan of a run.
func (b Backlog) ChangePlan(ctx context.Context, a Actor, repository uuid.UUID, version int32, s About) (Changed, error) {
	return b.step(ctx, a, repository, func(q *db.Queries, p *plan, _ []string) (c Changed, err error) {
		if p.byPeople != version {
			return c, refuse(ErrRefused, "a person has changed %s since you read it. Nothing was changed. Read the plan again with plan_show", p.epic.Number)
		}
		if s.Summary != nil {
			if err := text("summary", *s.Summary, 4000, true); err != nil {
				return c, err
			}
		}
		if s.NotCovered != nil {
			seen := map[int]bool{}
			for n := range *s.NotCovered {
				one := &(*s.NotCovered)[n]
				if err := errors.Join(p.parts([]int{one.Part}), text("reason", one.Reason, mostReason, true)); err != nil {
					return c, err
				}
				if seen[one.Part] {
					return c, refuse(ErrInvalid, "part %d is there twice", one.Part)
				}
				seen[one.Part], one.Reason = true, redact.Text(one.Reason, nil)
			}
		}
		if s.Title != nil {
			row, err := q.LockItem(ctx, p.epic.ID)
			if err != nil {
				return c, err
			}
			if err := b.edit(ctx, q, a, row, redacted(Change{Title: s.Title})); err != nil {
				return c, err
			}
		}
		_, err = b.settle(ctx, q, a, p.epic.ID, func(p *plan) error {
			p.noted = nil
			if s.Summary != nil {
				p.about = strings.TrimSpace(redact.Text(*s.Summary, nil))
			}
			if s.NotCovered != nil {
				p.notCovered = *s.NotCovered
			}
			return nil
		})
		return Changed{Number: p.epic.Number}, err
	})
}
