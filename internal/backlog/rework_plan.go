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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/redact"
)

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
	kind := redact.Text(i.Work, nil)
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
		return nil //nolint:nilerr // the text stays as it is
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
