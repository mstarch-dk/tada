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

// The states of an item. "Blocked" and "ready to begin" follow from its
// relations: Item.Blocked and Item.Ready.
const (
	Draft       = "draft"
	NeedsInfo   = "needs_info"
	Ready       = "ready"
	InProgress  = "in_progress"
	NeedsPerson = "needs_person"
	Done        = "done"
	Declined    = "declined"
)

var (
	states     = []string{Draft, NeedsInfo, Ready, InProgress, NeedsPerson, Done, Declined}
	types      = []string{"feature", "bug", "enhancement", "task", "chore", "docs", "spike"}
	priorities = []string{"high", "medium", "low"}
	// workTypes are the types of ADR-0006 that the pipeline General can do. The
	// definition has them too, and a test of internal/pipeline compares.
	workTypes = []string{"bug_fix", "small_feature", "test_addition", "refactoring"}
)

// mostDrafts is how many items one run may propose (ADR-0038).
const mostDrafts = 5

const (
	longText = 262144
	bodyText = 65536
)

// Change says what to change in an item. Everything that is empty stays. A
// pointer to an empty text clears a field that can be empty.
type Change struct {
	Title, Body *string
	Type        *string
	Priority    *string
	Rank        *float64 // the order by hand, the lowest first
	NoRank      bool
	Due         *string // as 2026-12-31
	ForPerson   *bool
	Public      *bool   // only a person can set it
	Milestone   *string // its key or title
	Labels      List

	// State does not take an item: that is Take. A reason is needed for
	// declined, and Force for done with an open criterion.
	State         *string
	DeclineReason string
	Force         bool
	TakeOver      bool // change the state although somebody else works on it

	Parent                             *string // a number
	BlockedBy, Related, DiscoveredFrom List    // numbers
	WaitsFor                           Numbers // of requests; only a person can remove one

	Assignees                                          List // logins, or names that tada does not know
	References, Documentation, Decisions, ChangedFiles List

	Plan, Notes, FinalSummary Text
	Criteria, DoneList        Checklist
	Comments, Questions       []string
	Answers                   map[int32]string // by the number of the question
}

// List changes a list: replace it, or add and remove entries.
type List struct {
	Replace     bool
	Set         []string // with Replace; empty empties the list
	Add, Remove []string
}

func (l List) empty() bool { return !l.Replace && len(l.Add)+len(l.Remove) == 0 }

func (l List) apply(what string, now []string) ([]string, error) {
	next := slices.Clone(now)
	if l.Replace {
		next = nil
	}
	for _, s := range l.Remove {
		i := slices.Index(next, strings.TrimSpace(s))
		if i < 0 {
			return nil, refuse(ErrInvalid, "%q is not in the list %s", s, what)
		}
		next = slices.Delete(next, i, i+1)
	}
	for _, s := range slices.Concat(l.Set, l.Add) {
		if err := text("entry of the list "+what, s, 4000, true); err != nil {
			return nil, err
		}
		if s = strings.TrimSpace(s); !slices.Contains(next, s) {
			next = append(next, s)
		}
	}
	if next == nil {
		next = []string{} // NULL is not an empty list
	}
	return next, nil
}

// Numbers changes a list of requests.
type Numbers struct{ Add, Remove []int32 }

// Text changes a long text: replace it, then add paragraphs.
type Text struct {
	Set    *string
	Append []string
}

func (t Text) apply(what string, now *string) error {
	next := *now
	if t.Set != nil {
		next = *t.Set
	}
	for _, s := range t.Append {
		if next != "" {
			next += "\n\n"
		}
		next += s
	}
	*now = next
	return text(what, next, longText, false)
}

// Checklist changes a list of criteria. The other criteria keep their numbers
// when one is removed, because notes and commits name them.
type Checklist struct {
	Replace                bool
	Set                    []string // with Replace; one with the same text stays met
	Add                    []string
	Remove, Check, Uncheck []int32
}

// Criterion is one entry of a checklist.
type Criterion struct {
	Number int32
	Text   string
	Met    bool
}

// apply also says whether a text changed, and not only a tick.
func (l Checklist) apply(now []Criterion) (next []Criterion, texts bool, err error) {
	next = slices.Clone(now)
	if l.Replace {
		next = nil
		for i, s := range l.Set {
			s = strings.TrimSpace(s)
			met := slices.ContainsFunc(now, func(c Criterion) bool { return c.Text == s && c.Met })
			next = append(next, Criterion{int32(i) + 1, s, met})
		}
	}
	find := func(number int32) (int, error) {
		i := slices.IndexFunc(next, func(c Criterion) bool { return c.Number == number })
		if i < 0 {
			return 0, refuse(ErrInvalid, "there is no criterion %d", number)
		}
		return i, nil
	}
	// First the ticks, which name numbers that may be removed or replaced.
	for met, numbers := range map[bool][]int32{true: l.Check, false: l.Uncheck} {
		for _, n := range numbers {
			i, err := find(n)
			if err != nil {
				return nil, false, err
			}
			next[i].Met = met
		}
	}
	last := int32(0)
	for _, c := range next {
		last = max(last, c.Number)
	}
	for _, n := range l.Remove {
		i, err := find(n)
		if err != nil {
			return nil, false, err
		}
		next = slices.Delete(next, i, i+1)
	}
	for _, s := range l.Add {
		last++
		next = append(next, Criterion{Number: last, Text: strings.TrimSpace(s)})
	}
	for _, c := range next {
		if err := text("criterion", c.Text, 4000, true); err != nil {
			return nil, false, err
		}
	}
	return next, !slices.EqualFunc(now, next, func(a, b Criterion) bool { return a.Number == b.Number && a.Text == b.Text }), nil
}

// Create adds an item and returns its id. It is ready to be planned with, unless
// the change says draft. An item of a run is always a draft that was discovered
// from the item of that run.
func (b Backlog) Create(ctx context.Context, a Actor, repository uuid.UUID, c Change) (id uuid.UUID, err error) {
	id, _, err = b.create(ctx, a, repository, c)
	return id, err
}

// create also says whether the item existed already: an agent that proposes the
// same again, such as in its next try, gets the first one.
func (b Backlog) create(ctx context.Context, a Actor, repository uuid.UUID, c Change) (id uuid.UUID, known bool, err error) {
	if c.Title == nil {
		return uuid.Nil, false, refuse(ErrInvalid, "an item needs a title")
	}
	if a.kind == run {
		c = redacted(c)
	}
	if err := text("title", *c.Title, 500, true); err != nil {
		return uuid.Nil, false, err
	}
	var origin db.GetRunItemRow
	if a.kind == run {
		if origin, err = itemOfRun(ctx, db.New(b.Pool), a, repository); err != nil {
			return uuid.Nil, false, err
		}
		if c, err = proposal(origin.Number, c); err != nil {
			return uuid.Nil, false, err
		}
	} else {
		if err := a.may(auth.ChangeBacklog); err != nil {
			return uuid.Nil, false, err
		}
		if c.State == nil {
			c.State = new(string)
			*c.State = Ready
		}
		if *c.State != Ready && *c.State != Draft {
			return uuid.Nil, false, refuse(ErrInvalid, "a new item is ready or a draft")
		}
	}
	err = b.write(ctx, a, repository, func(q *db.Queries, settings db.Backlog) error {
		if a.kind == run {
			before, err := q.FindProposal(ctx, db.FindProposalParams{Origin: origin.ID, Title: strings.TrimSpace(*c.Title)})
			if err == nil {
				id, known = before.Bytes, true
				return nil
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			count, err := q.CountItemsOfRun(ctx, pg.UUID(a.run))
			if err != nil {
				return err
			}
			if count >= mostDrafts {
				return refuse(ErrRefused, "a run may propose at most %d items", mostDrafts)
			}
		}
		created, err := q.InsertItem(ctx, db.InsertItemParams{RepositoryID: pg.UUID(repository), Title: strings.TrimSpace(*c.Title), CreatedBy: pg.MaybeUUID(a.caller.ID)})
		if err != nil {
			return err
		}
		if !c.DoneList.Replace {
			c.DoneList.Add = slices.Concat(settings.DoneDefaults, c.DoneList.Add)
		}
		item, err := q.LockItem(ctx, created)
		if err != nil {
			return err
		}
		id = created.Bytes
		return b.edit(ctx, q, a, item, c)
	})
	if err != nil {
		return uuid.Nil, false, err
	}
	return id, known, nil
}

// proposal is what is left of the change of a run. origin is the item of the run.
func proposal(origin string, c Change) (Change, error) {
	if c.Criteria.Replace || len(c.Criteria.Remove)+len(c.Criteria.Check)+len(c.Criteria.Uncheck) > 0 {
		return Change{}, refuse(ErrInvalid, "a new item has only new criteria")
	}
	draft := Draft
	return Change{
		Title: c.Title, Body: c.Body, Type: c.Type, Criteria: Checklist{Add: c.Criteria.Add},
		State: &draft, DiscoveredFrom: List{Add: []string{origin}},
	}, nil
}

// itemOfRun makes sure that a run works, and only in its own repository.
func itemOfRun(ctx context.Context, q *db.Queries, a Actor, repository uuid.UUID) (db.GetRunItemRow, error) {
	own, err := q.GetRunItem(ctx, pg.UUID(a.run))
	if err != nil {
		return own, missing(err, "run")
	}
	if own.RepositoryID.Bytes != repository {
		return own, refuse(ErrForbidden, "a run may only use the backlog of its own repository")
	}
	if !own.Active {
		return own, refuse(ErrForbidden, "the run has ended")
	}
	return own, nil
}

// Edit changes an item. version is the one that the caller has read.
func (b Backlog) Edit(ctx context.Context, a Actor, id uuid.UUID, version int32, c Change) error {
	if err := a.may(auth.ChangeBacklog); err != nil {
		return err
	}
	return b.writeItem(ctx, a, id, version, func(q *db.Queries, item db.WorkItem) error { return b.edit(ctx, q, a, item, c) })
}

// Version is an item as the caller has read it.
type Version struct {
	Number  string
	Version int32
}

// mostAtOnce is how many items one change may have.
const mostAtOnce = 100

// EditAll makes the same change in several items, or in none if one refuses it.
// It returns their ids in the same order. With several items, a label is removed
// from those that have it, and only one that none of them has is refused.
func (b Backlog) EditAll(ctx context.Context, a Actor, repository uuid.UUID, items []Version, c Change) (ids []uuid.UUID, err error) {
	if err := a.may(auth.ChangeBacklog); err != nil {
		return nil, err
	}
	switch {
	case len(items) == 0:
		return nil, refuse(ErrInvalid, "which item?")
	case len(items) > mostAtOnce:
		return nil, refuse(ErrInvalid, "at most %d items at once", mostAtOnce)
	}
	remove, had := c.Labels.Remove, map[string]bool{}
	err = b.write(ctx, a, repository, func(q *db.Queries, _ db.Backlog) error {
		for _, one := range items {
			id, err := byNumber(ctx, q, pg.UUID(repository), one.Number)
			if err != nil {
				return err
			}
			if slices.Contains(ids, uuid.UUID(id.Bytes)) {
				return refuse(ErrInvalid, "%s is there twice", one.Number)
			}
			item, err := lockVersion(ctx, q, id, one.Version)
			if err == nil {
				if len(items) > 1 {
					c.Labels.Remove = nil
					for _, label := range remove {
						if slices.Contains(item.Labels, strings.TrimSpace(label)) {
							c.Labels.Remove, had[label] = append(c.Labels.Remove, label), true
						}
					}
				}
				err = b.edit(ctx, q, a, item, c)
			}
			if err = explain(err); len(items) > 1 && errors.As(err, new(refusal)) {
				return refuse(errors.Unwrap(err), "%s: %s. Nothing was changed", item.Number, err)
			}
			if err != nil {
				return err
			}
			ids = append(ids, id.Bytes)
		}
		for _, label := range remove {
			if len(items) > 1 && !had[label] {
				return refuse(ErrInvalid, "none of these items has the label %q. Nothing was changed", label)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func (b Backlog) edit(ctx context.Context, q *db.Queries, a Actor, item db.WorkItem, c Change) error {
	before := item
	if err := fields(&item, c); err != nil {
		return err
	}
	if err := places(ctx, q, &item, c); err != nil {
		return err
	}
	texts, open, err := criteria(ctx, q, item.ID, c)
	if err != nil {
		return err
	}
	if err := state(ctx, q, a, &item, c, open); err != nil {
		return err
	}
	// Of a run that waits, whose person reads the answers before it goes on.
	waiting := before.State == NeedsInfo && item.State == NeedsInfo
	if err := public(a, before, &item, c, texts); err != nil {
		return err
	}
	if item.ReleasedAt.Valid {
		texts = texts || item.Title != before.Title || item.Body != before.Body || len(c.Answers) > 0 && !waiting
		why := ""
		switch {
		case item.ForPerson:
			why = "it is for a person now"
		case item.State != Ready && item.State != InProgress && !waiting:
			why = "it is " + item.State
		// A person who may release accepts the text by writing it (ADR-0040).
		case texts && a.decides(auth.ReleaseItem) != nil:
			why = "its text was changed by " + a.what()
		// The agent gets the text of the parent too.
		case item.ParentID != before.ParentID && a.decides(auth.ReleaseItem) != nil:
			why = "its parent was changed by " + a.what()
		case strings.TrimSpace(item.Body) == "":
			why = "it has no text any more"
		}
		if why != "" {
			if err := b.endRelease(ctx, q, a, &item, why); err != nil {
				return err
			}
		}
	}
	// No agent gets the text of a parent that is a draft. A plan is one until a
	// person approves it, and tada writes its faults again and again.
	unread := before.State == Draft && item.State == Draft && (a.kind == run || a.kind == tada)
	if (item.Title != before.Title || item.Body != before.Body) && !unread && a.decides(auth.ReleaseItem) != nil {
		if err := b.endReleaseOfChildren(ctx, q, a, item); err != nil {
			return err
		}
	}
	if err := q.UpdateItem(ctx, db.UpdateItemParams{
		ID: item.ID, State: item.State, Type: item.Type, Title: item.Title, Body: item.Body, ParentID: item.ParentID, MilestoneID: item.MilestoneID,
		ForPerson: item.ForPerson, Public: item.Public, Labels: item.Labels, Priority: item.Priority, Rank: item.Rank, DueDate: item.DueDate,
		Plan: item.Plan, Notes: item.Notes, FinalSummary: item.FinalSummary, References: item.References, Documentation: item.Documentation,
		Decisions: item.Decisions, ChangedFiles: item.ChangedFiles, DeclineReason: item.DeclineReason,
		ReleasedAt: item.ReleasedAt, ReleasedBy: item.ReleasedBy, ReleaseType: item.ReleaseType, ReleaseMode: item.ReleaseMode,
	}); err != nil {
		return err
	}
	// A person accepts a text by writing it, but the rules for a release hold for it
	// too. A run that works goes on.
	if item.ReleasedAt.Valid && item.State == Ready && (texts || item.Type != before.Type) {
		why, err := noLonger(ctx, q, item)
		if err != nil {
			return err
		}
		if why != "" {
			if err := errors.Join(b.endRelease(ctx, q, a, &item, why), updateRelease(ctx, q, item)); err != nil {
				return err
			}
		}
	}
	if err := relations(ctx, q, item, c); err != nil {
		return err
	}
	if err := waits(ctx, q, a, item, c.WaitsFor); err != nil {
		return err
	}
	if err := assignees(ctx, q, item.ID, c.Assignees); err != nil {
		return err
	}
	return talk(ctx, q, item.ID, c)
}

// public keeps the mark that everybody may read the item. Only a person gives it,
// and only for what they have read: when somebody else changes what agents get,
// it ends. Notes and summaries of runs and of tada itself do not reach agents
// (the view agent_items).
func public(a Actor, before db.WorkItem, item *db.WorkItem, c Change, criteria bool) error {
	may := a.decides(auth.MarkPublic)
	if c.Public != nil && *c.Public != before.Public {
		if *c.Public && may != nil {
			return may
		}
		item.Public = *c.Public
	}
	if may == nil {
		return nil
	}
	changed := criteria || item.Title != before.Title || item.Body != before.Body || !slices.Equal(item.Labels, before.Labels) || len(c.Answers)+len(c.Questions) > 0
	if a.kind == person || a.kind == assistant {
		changed = changed || item.Notes != before.Notes || item.FinalSummary != before.FinalSummary
	}
	if changed {
		item.Public = false
	}
	return nil
}

// fields sets what is in the row of the item and needs no look elsewhere.
func fields(item *db.WorkItem, c Change) error {
	if c.Title != nil {
		if err := text("title", *c.Title, 500, true); err != nil {
			return err
		}
		item.Title = strings.TrimSpace(*c.Title)
	}
	if c.Body != nil {
		if err := text("description", *c.Body, bodyText, false); err != nil {
			return err
		}
		item.Body = *c.Body
	}
	for _, f := range []struct {
		what    string
		set     *string
		allowed []string
		to      *pgtype.Text
	}{{"type", c.Type, types, &item.Type}, {"priority", c.Priority, priorities, &item.Priority}} {
		if f.set == nil {
			continue
		}
		if *f.set != "" && !slices.Contains(f.allowed, *f.set) {
			return refuse(ErrInvalid, "the %s %q does not exist: it is one of %s", f.what, *f.set, strings.Join(f.allowed, ", "))
		}
		*f.to = pg.Text(*f.set)
	}
	if c.Rank != nil || c.NoRank {
		item.Rank = pgtype.Float8{}
		if c.Rank != nil {
			item.Rank = pgtype.Float8{Float64: *c.Rank, Valid: true}
		}
	}
	if c.Due != nil {
		due, err := date(*c.Due)
		if err != nil {
			return err
		}
		item.DueDate = due
	}
	if c.ForPerson != nil {
		item.ForPerson = *c.ForPerson
	}
	for _, l := range []struct {
		what   string
		change List
		to     *[]string
	}{
		{"labels", c.Labels, &item.Labels}, {"references", c.References, &item.References}, {"documentation", c.Documentation, &item.Documentation},
		{"decisions", c.Decisions, &item.Decisions}, {"changed files", c.ChangedFiles, &item.ChangedFiles},
	} {
		next, err := l.change.apply(l.what, *l.to)
		if err != nil {
			return err
		}
		*l.to = next
	}
	return errors.Join(c.Plan.apply("plan", &item.Plan), c.Notes.apply("notes", &item.Notes), c.FinalSummary.apply("final summary", &item.FinalSummary))
}

func date(s string) (pgtype.Date, error) {
	if s == "" {
		return pgtype.Date{}, nil
	}
	day, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return pgtype.Date{}, refuse(ErrInvalid, "a date looks like 2026-12-31")
	}
	return pgtype.Date{Time: day, Valid: true}, nil
}

// places sets the parent and the milestone.
func places(ctx context.Context, q *db.Queries, item *db.WorkItem, c Change) error {
	if c.Parent != nil {
		item.ParentID = pgtype.UUID{}
		if *c.Parent != "" {
			parent, err := byNumber(ctx, q, item.RepositoryID, *c.Parent)
			if err != nil {
				return err
			}
			item.ParentID = parent
		}
	}
	if c.Milestone != nil {
		item.MilestoneID = pgtype.UUID{}
		if *c.Milestone != "" {
			m, err := q.FindMilestone(ctx, db.FindMilestoneParams{RepositoryID: item.RepositoryID, Name: *c.Milestone})
			if err != nil {
				return missing(err, "milestone")
			}
			item.MilestoneID = m.ID
		}
	}
	return nil
}

func byNumber(ctx context.Context, q *db.Queries, repository pgtype.UUID, number string) (pgtype.UUID, error) {
	number = strings.ToUpper(strings.TrimSpace(number))
	id, err := q.FindItem(ctx, db.FindItemParams{RepositoryID: repository, Number: number})
	if errors.Is(err, pgx.ErrNoRows) {
		return id, refuse(ErrNotFound, "there is no item %s in this repository", number)
	}
	return id, err
}

// criteria changes both checklists. It says whether a text changed, and how many
// criteria are open afterwards.
func criteria(ctx context.Context, q *db.Queries, item pgtype.UUID, c Change) (texts bool, open int, err error) {
	rows, err := q.ListCriteria(ctx, item)
	if err != nil {
		return false, 0, err
	}
	for list, change := range map[string]Checklist{"acceptance": c.Criteria, "done": c.DoneList} {
		now := checklist(rows, list)
		next, changed, err := change.apply(now)
		if err != nil {
			return false, 0, err
		}
		texts = texts || changed
		for _, old := range now {
			if !slices.ContainsFunc(next, func(n Criterion) bool { return n.Number == old.Number }) {
				if err := q.RemoveCriterion(ctx, db.RemoveCriterionParams{ItemID: item, List: list, Number: old.Number}); err != nil {
					return false, 0, err
				}
			}
		}
		for _, n := range next {
			if !n.Met {
				open++
			}
			if !slices.Contains(now, n) {
				if err := q.SetCriterion(ctx, db.SetCriterionParams{ItemID: item, List: list, Number: n.Number, Text: n.Text, Met: n.Met}); err != nil {
					return false, 0, err
				}
			}
		}
	}
	return texts, open, nil
}

func checklist(rows []db.ListCriteriaRow, list string) (found []Criterion) {
	for _, r := range rows {
		if r.List == list {
			found = append(found, Criterion{r.Number, r.Text, r.Met})
		}
	}
	return found
}

// state changes the state, if the change wants that.
func state(ctx context.Context, q *db.Queries, a Actor, item *db.WorkItem, c Change, open int) error {
	if c.State == nil || *c.State == item.State {
		return nil
	}
	if !slices.Contains(states, *c.State) {
		return refuse(ErrInvalid, "the state %q does not exist: it is one of %s", *c.State, strings.Join(states, ", "))
	}
	if item.State == NeedsInfo {
		if err := NotWaiting(ctx, q, item.ID); err != nil {
			return err
		}
	}
	if item.TakenBy.Valid && a.kind != tada {
		holder, err := q.GetActor(ctx, item.TakenBy)
		if err != nil {
			return err
		}
		if holder.Kind == tada {
			return refuse(ErrRefused, "tada works on %s: stop its run, or decide about its change", item.Number)
		}
		if !a.is(holder) && !c.TakeOver {
			return refuse(ErrRefused, "%s is taken by %s", item.Number, Who(holder.Kind, holder.Login, holder.Name, holder.RunID))
		}
		// They have it with a run that they took over, which needs it afterwards.
		if err := NotWaiting(ctx, q, item.ID); err != nil {
			return err
		}
	}
	switch *c.State {
	case InProgress:
		return refuse(ErrInvalid, "an item gets in progress when somebody takes it")
	case Done:
		if open > 0 && !c.Force {
			return refuse(ErrRefused, "%d criteria of %s are open", open, item.Number)
		}
	case Declined:
		if err := text("reason", c.DeclineReason, 2000, true); err != nil {
			return err
		}
		item.DeclineReason = pg.Text(c.DeclineReason)
	}
	if *c.State != Declined {
		item.DeclineReason = pgtype.Text{}
	}
	item.State = *c.State
	return nil
}

func (a Actor) is(holder db.GetActorRow) bool {
	return a.kind == holder.Kind && a.name == holder.Name && pg.MaybeUUID(a.caller.ID) == holder.PersonID && pg.MaybeUUID(a.run) == holder.RunID
}

// relations changes the links to other items. Triggers refuse circles.
func relations(ctx context.Context, q *db.Queries, item db.WorkItem, c Change) error {
	for kind, list := range map[string]List{"blocked_by": c.BlockedBy, "related": c.Related, "discovered_from": c.DiscoveredFrom} {
		if list.empty() {
			continue
		}
		rows, err := q.ListRelations(ctx, item.ID)
		if err != nil {
			return err
		}
		var now []string
		for _, r := range rows {
			if r.Kind == kind && (r.Outgoing || kind == "related") {
				now = append(now, r.Number)
			}
		}
		list.Set, list.Add, list.Remove = upper(list.Set), upper(list.Add), upper(list.Remove)
		next, err := list.apply(strings.ReplaceAll(kind, "_", " "), now)
		if err != nil {
			return err
		}
		// Removed first, so that a link can be turned around.
		for _, number := range now {
			if slices.Contains(next, number) {
				continue
			}
			other, err := byNumber(ctx, q, item.RepositoryID, number)
			if err != nil {
				return err
			}
			if _, err := q.RemoveRelation(ctx, db.RemoveRelationParams{Kind: kind, ItemID: item.ID, OtherID: other}); err != nil {
				return err
			}
		}
		for _, number := range next {
			if slices.Contains(now, number) {
				continue
			}
			other, err := byNumber(ctx, q, item.RepositoryID, number)
			if err != nil {
				return err
			}
			if err := q.AddRelation(ctx, db.AddRelationParams{RepositoryID: item.RepositoryID, ItemID: item.ID, Kind: kind, OtherID: other}); err != nil {
				return err
			}
		}
	}
	return nil
}

func upper(numbers []string) []string {
	next := make([]string, len(numbers))
	for i, n := range numbers {
		next[i] = strings.ToUpper(strings.TrimSpace(n))
	}
	return next
}

func assignees(ctx context.Context, q *db.Queries, item pgtype.UUID, change List) error {
	if change.empty() {
		return nil
	}
	rows, err := q.ListAssignees(ctx, item)
	if err != nil {
		return err
	}
	now := make([]string, len(rows))
	for i, r := range rows {
		now[i] = r.Shown
	}
	next, err := change.apply("assignees", now)
	if err != nil {
		return err
	}
	for i, r := range rows {
		if !slices.Contains(next, now[i]) {
			if err := q.RemoveAssignee(ctx, db.RemoveAssigneeParams{ItemID: item, PersonID: r.PersonID, Name: r.Name}); err != nil {
				return err
			}
		}
	}
	for _, name := range next {
		if slices.Contains(now, name) {
			continue
		}
		people, err := q.FindPeopleByLogin(ctx, name)
		if err != nil {
			return err
		}
		one := db.AddAssigneeParams{ItemID: item, Name: pg.Text(name)}
		if len(people) == 1 {
			one = db.AddAssigneeParams{ItemID: item, PersonID: people[0]}
		}
		if err := q.AddAssignee(ctx, one); err != nil {
			return err
		}
	}
	return nil
}

// talk adds comments, questions and answers.
func talk(ctx context.Context, q *db.Queries, item pgtype.UUID, c Change) error {
	for _, s := range c.Comments {
		if err := text("comment", s, bodyText, true); err != nil {
			return err
		}
		if err := q.AddComment(ctx, db.AddCommentParams{ItemID: item, Text: s}); err != nil {
			return err
		}
	}
	for _, s := range c.Questions {
		if err := text("question", s, bodyText, true); err != nil {
			return err
		}
		if err := q.AddQuestion(ctx, db.AddQuestionParams{ItemID: item, Text: s}); err != nil {
			return err
		}
	}
	for number, s := range c.Answers {
		if err := text("answer", s, bodyText, true); err != nil {
			return err
		}
		count, err := q.AnswerQuestion(ctx, db.AnswerQuestionParams{ItemID: item, Number: number, Answer: s})
		if err != nil {
			return err
		}
		if count == 0 {
			return refuse(ErrInvalid, "there is no question %d", number)
		}
	}
	return nil
}

// Take gives an item to whoever asks, so that nobody else works on it. An item
// that somebody has needs takeOver, also from the same person: they may have
// two assistants. What tada works on cannot be taken. A release ends.
func (b Backlog) Take(ctx context.Context, a Actor, id uuid.UUID, version int32, takeOver bool) error {
	if a.kind == tada || a.kind == run {
		return refuse(ErrForbidden, "%s takes an item by starting a run", a.what())
	}
	if err := a.may(auth.ChangeBacklog); err != nil {
		return err
	}
	return b.writeItem(ctx, a, id, version, func(q *db.Queries, item db.WorkItem) error {
		if item.State == Done || item.State == Declined {
			return refuse(ErrRefused, "%s is %s", item.Number, item.State)
		}
		if err := NotWaiting(ctx, q, item.ID); err != nil {
			return err
		}
		if item.TakenBy.Valid {
			holder, err := q.GetActor(ctx, item.TakenBy)
			if err != nil {
				return err
			}
			if holder.Kind == tada {
				return refuse(ErrRefused, "tada works on %s: stop its run, or decide about its change", item.Number)
			}
			if !takeOver {
				return refuse(ErrRefused, "%s is taken by %s", item.Number, Who(holder.Kind, holder.Login, holder.Name, holder.RunID))
			}
		}
		if item.ReleasedAt.Valid {
			if err := b.endRelease(ctx, q, a, &item, "somebody took it"); err != nil {
				return err
			}
		}
		return q.TakeItem(ctx, item.ID)
	})
}

// Delete removes an item with its history, for an admin. Its number stays used.
func (b Backlog) Delete(ctx context.Context, a Actor, id uuid.UUID, version int32) error {
	if err := a.decides(auth.DeleteItem); err != nil {
		return err
	}
	return b.writeItem(ctx, a, id, version, func(q *db.Queries, item db.WorkItem) error {
		return q.DeleteItem(ctx, db.DeleteItemParams{ID: item.ID, PersonID: pg.UUID(a.caller.ID), Service: b.Service})
	})
}

// MilestoneChange says what to change in a milestone. Empty fields stay.
type MilestoneChange struct {
	Title, Body *string
	Due         *string
	Archived    *bool
}

func (c MilestoneChange) apply(m *db.Milestone) error {
	if c.Title != nil {
		if err := text("title", *c.Title, 500, true); err != nil {
			return err
		}
		m.Title = strings.TrimSpace(*c.Title)
	}
	if c.Body != nil {
		if err := text("description", *c.Body, bodyText, false); err != nil {
			return err
		}
		m.Body = *c.Body
	}
	if c.Due != nil {
		due, err := date(*c.Due)
		if err != nil {
			return err
		}
		m.DueDate = due
	}
	if c.Archived != nil && *c.Archived != m.ArchivedAt.Valid {
		m.ArchivedAt = pgtype.Timestamptz{Time: time.Now(), Valid: *c.Archived}
	}
	return nil
}

// CreateMilestone returns the key of the new milestone, such as m-3.
func (b Backlog) CreateMilestone(ctx context.Context, a Actor, repository uuid.UUID, c MilestoneChange) (key string, err error) {
	if err := a.may(auth.ChangeBacklog); err != nil {
		return "", err
	}
	var m db.Milestone
	if err := c.apply(&m); err != nil {
		return "", err
	}
	if m.Title == "" {
		return "", refuse(ErrInvalid, "a milestone needs a title")
	}
	err = b.write(ctx, a, repository, func(q *db.Queries, _ db.Backlog) error {
		created, err := q.InsertMilestone(ctx, db.InsertMilestoneParams{RepositoryID: pg.UUID(repository), Title: m.Title, Body: m.Body, DueDate: m.DueDate})
		key = created.Key
		return err
	})
	return key, err
}

// EditMilestone changes a milestone. Its items keep it when it is archived.
func (b Backlog) EditMilestone(ctx context.Context, a Actor, id uuid.UUID, version int32, c MilestoneChange) error {
	if err := a.may(auth.ChangeBacklog); err != nil {
		return err
	}
	repository, err := db.New(b.Pool).GetMilestoneRepository(ctx, pg.UUID(id))
	if err != nil {
		return missing(err, "milestone")
	}
	return b.write(ctx, a, repository.Bytes, func(q *db.Queries, _ db.Backlog) error {
		m, err := q.LockMilestone(ctx, pg.UUID(id))
		if err != nil {
			return missing(err, "milestone")
		}
		if m.Version != version {
			return changed(m.Key, version, m.Version)
		}
		if err := c.apply(&m); err != nil {
			return err
		}
		return q.UpdateMilestone(ctx, db.UpdateMilestoneParams{ID: m.ID, Title: m.Title, Body: m.Body, DueDate: m.DueDate, ArchivedAt: m.ArchivedAt})
	})
}
