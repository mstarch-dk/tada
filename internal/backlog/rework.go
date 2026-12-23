package backlog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/modelgateway"
)

// Rework is the pipeline whose agent changes a plan after a request of a person,
// until a person approves the plan. Each such run is a round.
const Rework = "rework"

// placed is what only tada reads of an item in a plan: work_items.planned.
type placed struct {
	Place  float64  `json:"place"` // the order, the lowest first
	Work   string   `json:"work"`
	Lines  int      `json:"lines"`
	Covers []int    `json:"covers"`
	Noted  []string `json:"noted,omitempty"` // faults of what the agent sent, which cannot be found again
	Wrote  []string `json:"wrote,omitempty"` // the faults that tada wrote into its text last
	Own    bool     `json:"own,omitempty"`   // a person added it, so nobody planned it
}

// inOrder are the numbers of parts, each once. They are never null.
func inOrder(parts []int) []int {
	return append([]int{}, slices.Compact(slices.Sorted(slices.Values(parts)))...)
}

func (i PlannedItem) placed(place float64, noted, wrote []string) placed {
	kind := modelgateway.Redact(i.Work, nil)
	if r := []rune(kind); len(r) > 100 {
		kind = string(r[:100])
	}
	return placed{Place: place, Work: kind, Lines: i.Lines, Covers: inOrder(i.Covers), Noted: noted, Wrote: wrote}
}

func setPlanned(ctx context.Context, q *db.Queries, item pgtype.UUID, p placed) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return q.SetPlanned(ctx, db.SetPlannedParams{ID: item, Planned: data})
}

func savePlan(ctx context.Context, q *db.Queries, row db.SavePlanParams, notCovered []NotCovered, noted, found []string) error {
	var errs [3]error
	row.NotCovered, errs[0] = json.Marshal(append([]NotCovered{}, notCovered...))
	row.Noted, errs[1] = json.Marshal(append([]string{}, noted...))
	row.Faults, errs[2] = json.Marshal(append([]string{}, found...))
	if err := errors.Join(errs[:]...); err != nil {
		return err
	}
	return q.SavePlan(ctx, row)
}

// plan is a plan as it is stored now, with what people made of it.
type plan struct {
	epic          db.WorkItem
	byPeople      int32  // how often people have changed the epic
	specification string // the number of the item
	row           db.Plan
	notCovered    []NotCovered
	noted, faults []string
	items         []*planItem // in the order of the plan, also those that were declined
	about         string      // what the agent says, and what people wrote in the epic
}

type planItem struct {
	db.ListPlanItemsRow
	placed
	stored      []byte // placed, as the database has it
	description string // without what tada wrote around it
	criteria    []string
	waits       []db.ListPlanWaitsRow
}

func (i *planItem) open() bool { return i.State != Declined }

var (
	faultHead = regexp.MustCompile(`\A\*\*Faults: \d+\*\*\n\n((?:- [^\n]*\n)+)\n?`)
	planFoot  = regexp.MustCompile(`(?:\n\n|\A)Planned from (?:parts? ([\d, ]+) of )?\S+\. The planner expects about (-?\d+) changed lines without tests\.` +
		`(?: It is for a person, because tada does not do this type of work \(ADR-0006, ([^()\n]*)\)\.)?`)
	moreFaults = regexp.MustCompile(`^and \d+ more`)
	// What the plans from before TASK-29.12 have only in their texts.
	notedFault  = regexp.MustCompile(`left out|was cut|is empty|were stored`)
	leftPart    = regexp.MustCompile(`(?m)^- Part (\d+), "(?:[^"\\]|\\.)*": (.*)$`)
	writtenHead = regexp.MustCompile(`^(- Part \d+, |- [A-Z][A-Z0-9]*-[0-9.]+: |- the |- part |- and \d+ more|\*\*(Faults|Not covered|Covered): |The plan for )`)
)

// bare is a text of an agent that does not begin like a list of faults of tada.
func bare(s string) string {
	s = strings.TrimSpace(s)
	for faultHead.MatchString(s + "\n") {
		s = strings.TrimSpace(faultHead.ReplaceAllString(s+"\n", ""))
	}
	return s
}

// read takes the text of an item apart. In the list of faults, every line that
// tada did not write is from a person and stays.
func (i *planItem) read() (found []string) {
	s := i.Body
	if i.Own {
		i.description = s
		return nil
	}
	if head := faultHead.FindStringSubmatch(s); head != nil {
		var kept []string
		for line := range strings.Lines(head[1]) {
			text := strings.TrimSuffix(strings.TrimPrefix(line, "- "), "\n")
			if i.stored != nil && !slices.Contains(i.Wrote, text) && !moreFaults.MatchString(text) {
				kept = append(kept, line)
				continue
			}
			found = append(found, text)
		}
		s = strings.Join(kept, "") + s[len(head[0]):]
	}
	foot := []int(nil)
	if all := planFoot.FindAllStringSubmatchIndex(s, -1); len(all) > 0 {
		foot = all[len(all)-1]
	}
	if foot == nil {
		i.description = strings.TrimSpace(s)
		if i.stored == nil {
			i.Own = true
		}
		return found
	}
	part := func(n int) string {
		if foot[2*n] < 0 {
			return ""
		}
		return s[foot[2*n]:foot[2*n+1]]
	}
	// A person can have corrected them there.
	i.Covers = []int{}
	for n := range strings.SplitSeq(part(1), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			i.Covers = append(i.Covers, n)
		}
	}
	if n, err := strconv.Atoi(part(2)); err == nil {
		i.Lines = n
	}
	if i.stored == nil {
		i.Work = ""
		if at := slices.IndexFunc(works, func(w work) bool { return w.refused != "" && w.refused == part(3) }); at >= 0 {
			i.Work = works[at].name
		}
	}
	i.description = strings.TrimSpace(s[:foot[0]] + s[foot[1]:])
	return found
}

// workOfType is the type of work of a plan from before TASK-29.12, which only
// says it for the work of a person.
var workOfType = map[string]string{"bug": "bug_fix", "feature": "small_feature", "chore": "refactoring", "task": "test_addition"}

// loadPlan reads the plan of an epic.
func loadPlan(ctx context.Context, q *db.Queries, epic pgtype.UUID) (*plan, error) {
	p := &plan{}
	var err error
	if p.epic, err = q.GetWorkItem(ctx, epic); err != nil {
		return nil, missing(err, "item")
	}
	p.row, err = q.GetPlan(ctx, epic)
	old := errors.Is(err, pgx.ErrNoRows)
	if err != nil && !old {
		return nil, err
	}
	none := refuse(ErrNotFound, "%s is not the epic of a plan that an agent made", p.epic.Number)
	if !slices.Contains(p.epic.Labels, planLabel) {
		return nil, none
	}
	if old {
		from, err := q.FindSpecification(ctx, db.FindSpecificationParams{Epic: epic, Label: planLabel})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, none
		}
		if err != nil {
			return nil, err
		}
		p.row = db.Plan{EpicID: epic, SpecificationID: from.ID, Specification: from.PlannedBody}
	} else if err := errors.Join(json.Unmarshal(p.row.NotCovered, &p.notCovered), json.Unmarshal(p.row.Noted, &p.noted), json.Unmarshal(p.row.Faults, &p.faults)); err != nil {
		return nil, err
	}
	if p.specification, err = q.GetItemNumber(ctx, p.row.SpecificationID); err != nil {
		return nil, err
	}
	if p.byPeople, err = q.CountChangesByPeople(ctx, epic); err != nil {
		return nil, err
	}
	rows, err := q.ListPlanItems(ctx, epic)
	if err != nil {
		return nil, err
	}
	criteria, err := q.ListPlanCriteria(ctx, epic)
	if err != nil {
		return nil, err
	}
	waits, err := q.ListPlanWaits(ctx, epic)
	if err != nil {
		return nil, err
	}
	last := 0.0
	for _, row := range rows {
		i := &planItem{ListPlanItemsRow: row, stored: row.Planned}
		if i.stored != nil {
			if err := json.Unmarshal(i.stored, &i.placed); err != nil {
				return nil, err
			}
		} else {
			i.Place = math.Floor(last) + 1
		}
		last = i.Place
		found := i.read()
		if i.stored == nil && !i.Own {
			for _, f := range found {
				if notedFault.MatchString(f) {
					i.Noted = append(i.Noted, f)
				}
			}
			if i.Work == "" && !row.ForPerson {
				item, err := q.GetWorkItem(ctx, i.ID)
				if err != nil {
					return nil, err
				}
				i.Work = workOfType[item.Type.String]
			}
		}
		// Somebody has looked at the item since then.
		if i.ByPeople > 0 {
			i.Noted = nil
		}
		for _, c := range criteria {
			if c.ItemID == i.ID {
				i.criteria = append(i.criteria, c.Text)
			}
		}
		for _, w := range waits {
			if w.ItemID == i.ID {
				i.waits = append(i.waits, w)
			}
		}
		p.items = append(p.items, i)
	}
	if p.byPeople > 0 {
		p.noted = nil
	}
	p.readAbout(old)
	return p, nil
}

// readAbout takes the text of the epic apart. What a person wrote into the part
// of tada comes after the rest, so that it is not lost.
func (p *plan) readAbout(old bool) {
	if rest, ok := strings.CutPrefix(p.epic.Body, p.row.Head+aboutLine); ok && !old {
		p.about = rest
		return
	}
	top, rest, _ := strings.Cut(p.epic.Body, aboutLine)
	written := strings.Split(p.row.Head, "\n")
	var kept []string
	for line := range strings.SplitSeq(top, "\n") {
		if strings.TrimSpace(line) == "" || !old && slices.Contains(written, line) || old && writtenHead.MatchString(line) {
			continue
		}
		kept = append(kept, line)
	}
	p.about = strings.TrimSpace(rest + "\n\n" + strings.Join(kept, "\n"))
	if !old {
		return
	}
	left, _, _ := strings.Cut(top, "**Covered: ")
	_, left, _ = strings.Cut(left, "**Not covered: ")
	for _, m := range leftPart.FindAllStringSubmatch(left, -1) {
		if part, err := strconv.Atoi(m[1]); err == nil && !strings.HasPrefix(m[2], "**forgotten**") {
			p.notCovered = append(p.notCovered, NotCovered{part, m[2]})
		}
	}
}

// numbers are those of the open items, in the order of the plan.
func (p *plan) numbers() (all []string) {
	for _, i := range p.items {
		if i.open() {
			all = append(all, i.Number)
		}
	}
	return all
}

// judged finds the faults again, in the plan as it is now.
func (p *plan) judged() (Plan, faults) {
	now := Plan{Title: p.epic.Title, Summary: p.about, NotCovered: p.notCovered}
	place := map[pgtype.UUID]int{}
	for _, i := range p.items {
		if i.open() {
			place[i.ID] = len(place) + 1
		}
	}
	// Only how long the texts were when an agent sent them is a fault.
	short := func(s string) string {
		if len(s) > 1000 {
			return "long"
		}
		return s
	}
	now.Summary = short(now.Summary)
	var more faults
	for _, i := range p.items {
		if !i.open() {
			continue
		}
		item := PlannedItem{Title: i.Title, Description: short(i.description), Work: i.Work, Lines: i.Lines, Criteria: i.criteria, Covers: i.Covers, own: i.Own}
		for _, w := range i.waits {
			if at, ok := place[w.OtherID]; ok {
				item.WaitsFor = append(item.WaitsFor, at)
			} else if slices.ContainsFunc(p.items, func(o *planItem) bool { return o.ID == w.OtherID }) {
				more = append(more, fault{place[i.ID], fmt.Sprintf("it waits for %s, which was declined", w.Number)})
			}
		}
		for _, text := range i.Noted {
			more = append(more, fault{place[i.ID], text})
		}
		now.Items = append(now.Items, item)
	}
	for _, text := range p.noted {
		more = append(more, fault{0, text})
	}
	now, found := now.judge(len(Parts(p.row.Specification)))
	return now, append(found, more.without(found)...)
}

// settle finds the faults again and writes them into the texts of the drafts,
// with the rest that tada knows.
func (b Backlog) settle(ctx context.Context, q *db.Queries, a Actor, epic pgtype.UUID, change func(*plan) error) (*plan, error) {
	p, err := loadPlan(ctx, q, epic)
	if err != nil {
		return nil, err
	}
	if change != nil {
		if err := change(p); err != nil {
			return nil, err
		}
	}
	now, found := p.judged()
	at := 0
	for _, i := range p.items {
		if i.open() {
			at++
			if err := b.describe(ctx, q, a, p, i, found.of(at)); err != nil {
				return nil, err
			}
		}
		if stored, err := json.Marshal(i.placed); err != nil {
			return nil, err
		} else if !same(stored, i.stored) {
			if err := q.SetPlanned(ctx, db.SetPlannedParams{ID: i.ID, Planned: stored}); err != nil {
				return nil, err
			}
		}
	}
	p.faults = found.named(p.numbers())
	head := now.head(p.specification, Parts(p.row.Specification), p.numbers(), found, bodyText-max(5000, len([]rune(p.about))+100))
	if body := head + aboutLine + p.about; p.epic.State == Draft && body != p.epic.Body && text("", body, bodyText, false) == nil {
		row, err := q.LockItem(ctx, epic)
		if err != nil {
			return nil, err
		}
		if err := b.edit(ctx, q, a, row, Change{Body: &body}); err != nil {
			return nil, err
		}
		p.row.Head = head
	}
	return p, savePlan(ctx, q, db.SavePlanParams{EpicID: epic, SpecificationID: p.row.SpecificationID, Specification: p.row.Specification, Head: p.row.Head},
		p.notCovered, p.noted, p.faults)
}

// describe writes the text of a draft again, if something in it is new.
func (b Backlog) describe(ctx context.Context, q *db.Queries, a Actor, p *plan, i *planItem, found []string) error {
	if i.State != Draft || i.Own {
		return nil
	}
	body := i.text(p.specification, found)
	// A person can have written so much that no list fits before it.
	if body == i.Body || text("", body, bodyText, false) != nil {
		return nil
	}
	row, err := q.LockItem(ctx, i.ID)
	if err != nil {
		return err
	}
	i.Wrote = found
	return b.edit(ctx, q, a, row, Change{Body: &body})
}

func (i *planItem) text(specification string, found []string) string {
	if i.Own {
		return i.description
	}
	item := PlannedItem{Description: i.description, Work: i.Work, Lines: i.Lines, Covers: i.Covers}
	if item.Description == "" {
		item.Description = noDescription
	}
	return item.body(specification, found)
}

// same compares JSON as the database gives it back.
func same(a, b []byte) bool {
	var one, two placed
	if b == nil || json.Unmarshal(a, &one) != nil || json.Unmarshal(b, &two) != nil {
		return false
	}
	x, errX := json.Marshal(one)
	y, errY := json.Marshal(two)
	return errX == nil && errY == nil && bytes.Equal(x, y)
}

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
	row, err := q.GetPlannerRun(ctx, pgUUID(a.run))
	if err != nil {
		return nil, missing(err, "run")
	}
	var epic pgtype.UUID
	switch row.Pipeline {
	case Planner:
		mine, err := q.GetPlanOfRun(ctx, pgUUID(a.run))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, refuse(ErrRefused, "there is no plan yet: store it first with the tool plan")
		}
		if err != nil {
			return nil, err
		}
		epic = mine.ID
	case Rework:
		round, err := q.GetPlanRound(ctx, pgUUID(a.run))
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
		title := strings.TrimSpace(modelgateway.Redact(*s.Title, nil))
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
			i.description = modelgateway.Redact(bare(*s.Description), nil)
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
		return c, b.edit(ctx, q, a, row, Change{State: &state, DeclineReason: modelgateway.Redact(reason, nil)})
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
				seen[one.Part], one.Reason = true, modelgateway.Redact(one.Reason, nil)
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
				p.about = strings.TrimSpace(modelgateway.Redact(*s.Summary, nil))
			}
			if s.NotCovered != nil {
				p.notCovered = *s.NotCovered
			}
			return nil
		})
		return Changed{Number: p.epic.Number}, err
	})
}

// ShowPlan is the plan of a run as its agent reads it, or one item of it.
func (b Backlog) ShowPlan(ctx context.Context, a Actor, repository uuid.UUID, number string) (string, error) {
	if a.kind != run {
		return "", refuse(ErrForbidden, "only an agent of tada reads a plan with this, and this is %s", a.what())
	}
	p, err := b.planOf(ctx, db.New(b.Pool), a, repository)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(number) == "" {
		return p.overview(), nil
	}
	i, err := p.find(number)
	if err != nil {
		return "", err
	}
	return p.show(i), nil
}

func (p *plan) overview() string {
	_, found := p.judged()
	var b strings.Builder
	fmt.Fprintf(&b, "%s (version %d): %s\nThe plan for %s, which has %d parts.\n\nFaults that tada finds now: %d\n",
		p.epic.Number, p.byPeople, oneLine(p.epic.Title), p.specification, len(Parts(p.row.Specification)), len(found))
	for _, f := range found.named(p.numbers()) {
		fmt.Fprintf(&b, "- %s\n", f)
	}
	b.WriteString("\nItems, in the order of the work:\n")
	for _, i := range p.items {
		if i.open() {
			fmt.Fprintf(&b, "- %s\n", p.line(i))
		}
	}
	for _, i := range p.items {
		if !i.open() {
			fmt.Fprintf(&b, "- %s was removed: %s\n", i.Number, oneLine(i.Title))
		}
	}
	b.WriteString("\nNot covered:\n")
	for _, n := range p.notCovered {
		fmt.Fprintf(&b, "- part %d: %s\n", n.Part, oneLine(n.Reason))
	}
	fmt.Fprintf(&b, "\nSummary:\n%s\n", p.about)
	return b.String()
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func (p *plan) line(i *planItem) string {
	said := fmt.Sprintf("%s (version %d, %s): %s", i.Number, i.ByPeople, i.State, oneLine(i.Title))
	if i.Own {
		said += " | added by a person"
	} else {
		covers := "no part"
		if len(i.Covers) > 0 {
			covers = partNumbers(i.Covers)
		}
		said += fmt.Sprintf(" | %s, about %d lines, covers %s", oneLine(i.Work), i.Lines, covers)
		if i.ByPeople > 0 {
			said += " | edited by a person"
		}
	}
	if len(i.waits) > 0 {
		var numbers []string
		for _, w := range i.waits {
			numbers = append(numbers, w.Number)
		}
		said += " | waits for " + strings.Join(numbers, ", ")
	}
	return said
}

func (p *plan) show(i *planItem) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\nDescription:\n%s\n\nCriteria:\n", p.line(i), i.description)
	for n, c := range i.criteria {
		fmt.Fprintf(&b, "%d. %s\n", n+1, c)
	}
	return b.String()
}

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
		RunID: pgUUID(run), EpicID: p.epic.ID, Request: strings.TrimSpace(request), ChangedParts: news,
		StartedBy: pgUUID(a.caller.ID), FaultsBefore: int32(len(p.faults)), //nolint:gosec // a short list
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
	round, err := q.GetPlanRound(ctx, pgUUID(run))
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
		fmt.Fprintf(&b, "Round %d. The request was: %s\n", r.Number, atMost(oneLine(r.Request+" "+r.ChangedParts), 2000))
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

func atMost(s string, most int) string {
	if r := []rune(s); len(r) > most {
		return string(r[:most-1]) + "…"
	}
	return s
}
