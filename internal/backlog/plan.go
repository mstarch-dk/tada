package backlog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/modelgateway"
)

// Planner is the pipeline whose agent turns a specification into drafts. It is
// in the settings of the run. Only such a run may store a plan.
const Planner = "planner"

// What a good plan keeps to. More is stored all the same, with a fault that a
// person sees. mostLines is the size limit of ADR-0006.
const (
	mostPlanned  = 20
	mostLines    = 400
	mostCriteria = 10
	// mostStored stops an agent that runs wild: more items are refused.
	mostStored = 100
	// mostParts keeps the lists at the top of the epic readable.
	mostParts       = 150
	mostDescription = 20000
	mostReason      = 1000 // why a part is not covered
	// mostShown faults stand in one text.
	mostShown = 50
	// planLabel marks the epic of a plan. A person who removes it says that it is
	// not one any more.
	planLabel = "plan"
	// noDescription stands for one that the agent did not give.
	noDescription = "The planner gave no description."
	// aboutLine is between what tada and what the agent says in the epic.
	aboutLine = "\n**What the agent says about it**\n\n"
)

// Plan is what a planner makes of a specification: an epic with items.
type Plan struct {
	Title      string        `json:"title"`
	Summary    string        `json:"summary"`
	Items      []PlannedItem `json:"items"` // in the order of the work
	NotCovered []NotCovered  `json:"not_covered"`
}

// PlannedItem is an item of a Plan.
type PlannedItem struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Work        string   `json:"work"` // one of works
	Lines       int      `json:"lines"`
	Criteria    []string `json:"criteria"`
	WaitsFor    []int    `json:"waits_for"` // places in Plan.Items; the first one is 1
	Covers      []int    `json:"covers"`    // parts of the specification; the first one is 1
	own         bool     // a person added it, so nobody planned it
}

// NotCovered is a part of the specification without an item.
type NotCovered struct {
	Part   int    `json:"part"`
	Reason string `json:"reason"`
}

// work is a type of ADR-0006.
type work struct {
	name, itemType string
	// refused says why tada does not do it. Such an item is for a person.
	refused string
}

var works = []work{
	{"bug_fix", "bug", ""},
	{"small_feature", "feature", ""},
	{"test_addition", "task", ""},
	{"refactoring", "chore", ""},
	{"dependency_upgrade", "chore", ""},
	{"database_migration", "task", "R1, a database migration or a change of stored data"},
	{"infrastructure", "task", "R2, infrastructure or deployment"},
	{"other_repository", "task", "R3, a change in another repository"},
	{"visual_design", "task", "R4, work that must be judged by eye"},
	{"security_sensitive", "task", "R5, security-sensitive code"},
	{"protected_files", "task", "R6, files that control how work is checked"},
	{"other", "task", "R7, no type of work that tada can check"},
}

// unknownWork stands for a type that is not one of works. tada cannot check such
// work, so a person has it until somebody has decided what it is.
var unknownWork = work{"", "task", "R7, its type of work is not known"}

func kindOfWork(name string) work {
	if i := slices.IndexFunc(works, func(w work) bool { return w.name == name }); i >= 0 {
		return works[i]
	}
	return unknownWork
}

// Works are the names of the types of ADR-0006, first those that tada can do.
func Works() (names []string) {
	for _, w := range works {
		names = append(names, w.name)
	}
	return names
}

var (
	heading   = regexp.MustCompile(`^ {0,3}(#{1,6})(\s|$)`)
	listItem  = regexp.MustCompile(`^\s*([-*+]|\d{1,9}[.)])\s+\S`)
	tableRow  = regexp.MustCompile(`^\s*\|`)
	tableLine = regexp.MustCompile(`^[\s|:-]+$`)
	fence     = regexp.MustCompile("^\\s*(```|~~~)")
)

// Parts splits a specification, by fixed rules, so that the same text always
// gives the same parts: a paragraph, an entry of a list, a row of a table or a
// block of code. A heading and a line that ends with a colon belong to what
// follows. Nothing with a letter or a digit is left out.
func Parts(body string) (parts []string) {
	var (
		now    []string // the lines of the part
		level  int      // of the last heading in it, if nothing follows it yet
		open   bool     // the part is only an introduction so far
		fenced string   // the marks of the block of code, or empty
		rows   int      // of a table, with the one below its head
	)
	end := func() {
		text := strings.Trim(strings.Join(now, "\n"), "\n")
		if strings.ContainsFunc(text, func(c rune) bool { return unicode.IsLetter(c) || unicode.IsDigit(c) }) {
			parts = append(parts, text)
		}
		now, level, open = nil, 0, false
	}
	add := func(line string) { now, level, open = append(now, line), 0, false }
	for _, line := range strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n") {
		if fenced != "" {
			add(line)
			if strings.HasPrefix(strings.TrimSpace(line), fenced) {
				fenced = ""
				end()
			}
			continue
		}
		if !tableRow.MatchString(line) {
			rows = 0
		}
		switch h := heading.FindStringSubmatch(line); {
		case strings.TrimSpace(line) == "":
			if !open {
				end()
			}
		case h != nil:
			// Only a heading above this one goes on. Another one has no text.
			if !open || level == 0 || len(h[1]) <= level {
				end()
			}
			now, level, open = append(now, line), len(h[1]), true
		case fence.MatchString(line):
			if !open {
				end()
			}
			fenced = fence.FindStringSubmatch(line)[1]
			add(line)
		case tableRow.MatchString(line):
			// The head, the line below it and the first row belong together.
			rows++
			if rows == 1 && !open || rows == 2 && !tableLine.MatchString(line) || rows == 3 && !tableLine.MatchString(now[len(now)-1]) || rows > 3 {
				end()
			}
			add(line)
		default:
			if listItem.MatchString(line) && !open {
				end()
			}
			add(line)
			open = strings.HasSuffix(strings.TrimSpace(line), ":")
		}
	}
	end()
	return parts
}

// Numbered is the specification as the planner reads it.
func Numbered(body string) string {
	var b strings.Builder
	for i, part := range Parts(body) {
		fmt.Fprintf(&b, "Part %d:\n%s\n\n", i+1, part)
	}
	return strings.TrimSpace(b.String())
}

// MayPlan refuses an item that cannot be planned now, before that costs
// anything. The caller has locked the backlog.
func MayPlan(ctx context.Context, q *db.Queries, id pgtype.UUID) error {
	item, err := q.LockItem(ctx, id)
	if err != nil {
		return missing(err, "item")
	}
	if item.ReleasedAt.Valid {
		return refuse(ErrRefused, "%s is released, so tada will build it as it is. End the release to plan it", item.Number)
	}
	if n := len(Parts(item.Body)); n == 0 || n > mostParts {
		return refuse(ErrInvalid, "a specification has 1 to %d parts, such as paragraphs and entries of a list, and %s has %d", mostParts, item.Number, n)
	}
	return noPlan(ctx, q, item)
}

func noPlan(ctx context.Context, q *db.Queries, specification db.WorkItem) error {
	epic, err := q.FindOpenPlan(ctx, db.FindOpenPlanParams{Specification: specification.ID, Label: planLabel})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return refuse(ErrRefused, "%s has a plan already, %s. To change it, use tada rework. To plan it again, decline %s and the drafts in it", specification.Number, epic.Number, epic.Number)
}

// Planned is a plan that is stored.
type Planned struct {
	Epic   string // its number
	Items  int
	Faults []string // that tada found in it, for the agent
}

// faultsLine is the first line of an epic whose plan has faults.
var faultsLine = regexp.MustCompile(`^\*\*Faults: (\d+)\*\*\n`)

// PlanOf says where the plan is that a run has stored or changed, or returns
// nothing.
func PlanOf(ctx context.Context, q *db.Queries, run uuid.UUID) (string, error) {
	epic, err := q.GetPlanOfRun(ctx, pgUUID(run))
	if errors.Is(err, pgx.ErrNoRows) {
		return roundOf(ctx, q, run)
	}
	if err != nil {
		return "", err
	}
	said := fmt.Sprintf("the plan is %s, with %d drafts", epic.Number, epic.Items)
	if faults := faultsLine.FindStringSubmatch(epic.Body); faults != nil {
		said += fmt.Sprintf(" and %s faults, which stand first in it", faults[1])
	}
	return said + ". Nothing is released", nil
}

// unfinished says why nobody can release an item that a planner drafted, or
// nothing. It asks the history, so no later change of the item hides where it
// comes from.
func unfinished(ctx context.Context, q *db.Queries, id pgtype.UUID, number string) (string, error) {
	missing, err := q.IsPlannedWithoutCriteria(ctx, id)
	if err != nil || !missing {
		return "", err
	}
	return number + " comes from a plan and has no criteria: add how somebody sees that it is done", nil
}

// Unfinished is unfinished as an error, for the start of a run by hand.
func Unfinished(ctx context.Context, q *db.Queries, id pgtype.UUID) error {
	why, err := unfinished(ctx, q, id, "the work item")
	if err == nil && why != "" {
		err = refuse(ErrRefused, "%s", why)
	}
	return err
}

// PlanAsAgent stores the plan of a planner as drafts, also one with faults: they
// stand first on the epic and at the item, and the agent gets them back. Another
// call of the same run replaces the plan. Each version is stored completely or
// not at all.
func (b Backlog) PlanAsAgent(ctx context.Context, a Actor, repository uuid.UUID, plan Plan) (planned Planned, err error) {
	if a.kind != run {
		return planned, refuse(ErrForbidden, "only an agent of tada plans, and this is %s", a.what())
	}
	origin, err := itemOfRun(ctx, db.New(b.Pool), a, repository)
	if err != nil {
		return planned, err
	}
	row, err := db.New(b.Pool).GetPlannerRun(ctx, pgUUID(a.run))
	if err != nil {
		return planned, missing(err, "run")
	}
	if row.Pipeline != Planner {
		return planned, refuse(ErrForbidden, "only a run that a person started as a planner may store a plan")
	}
	if n := len(plan.Items); n > mostStored {
		return planned, refuse(ErrInvalid, "nothing was stored: the plan has %d items, and at most %d can be stored", n, mostStored)
	}
	// The text that the person accepted, and not the one of now.
	parts := Parts(row.Body)
	plan, said := plan.judge(len(parts))
	// What stands in the plan now can be found again. The rest is only known here,
	// such as a wait that was left out.
	_, found := plan.judge(len(parts))
	noted := said.without(found)
	found = append(found, noted...)
	err = b.write(ctx, a, repository, func(q *db.Queries, settings db.Backlog) error {
		specification, err := q.LockItem(ctx, origin.ID)
		if err != nil {
			return err
		}
		epic, items, err := b.planItems(ctx, q, a, specification, repository, plan, settings.DoneDefaults)
		if err != nil {
			return err
		}
		numbers := make([]string, len(plan.Items))
		for i := range plan.Items {
			numbers[i] = items[i].Number
		}
		for i, item := range plan.Items {
			if err := b.edit(ctx, q, a, items[i], item.change(epic.Number, specification.Number, found.of(i+1))); err != nil {
				return fmt.Errorf("item %d: %w", i+1, err)
			}
			if err := setPlanned(ctx, q, items[i].ID, item.placed(float64(i+1), noted.of(i+1), found.of(i+1))); err != nil {
				return err
			}
		}
		// The rest of the version before. Nothing disappears.
		for _, item := range items[len(plan.Items):] {
			if item.State == Declined {
				continue
			}
			state := Declined
			if err := b.edit(ctx, q, a, item, Change{State: &state, DeclineReason: "The planner left it out of the next version of its plan."}); err != nil {
				return err
			}
		}
		// Last, when no wait of the version before is left that could close a circle.
		for i, item := range plan.Items {
			for _, n := range item.WaitsFor {
				if err := q.AddRelation(ctx, db.AddRelationParams{RepositoryID: pgUUID(repository), ItemID: items[i].ID, Kind: "blocked_by", OtherID: items[n-1].ID}); err != nil {
					return err
				}
			}
		}
		for i := range plan.NotCovered {
			plan.NotCovered[i].Reason = modelgateway.Redact(plan.NotCovered[i].Reason, nil)
		}
		head := modelgateway.Redact(plan.head(specification.Number, parts, numbers, found, bodyText-5000), nil)
		title, body := plan.Title, head+aboutLine+plan.Summary
		planned = Planned{Epic: epic.Number, Items: len(numbers), Faults: said.all()}
		if err := b.edit(ctx, q, a, epic, redacted(Change{
			Title: &title, Body: &body, Labels: List{Add: []string{planLabel}}, DiscoveredFrom: List{Add: []string{specification.Number}},
		})); err != nil {
			return err
		}
		return savePlan(ctx, q, db.SavePlanParams{EpicID: epic.ID, SpecificationID: specification.ID, Specification: row.Body, Head: head},
			plan.NotCovered, noted.of(0), found.named(numbers))
	})
	if err != nil {
		return Planned{}, err
	}
	return planned, nil
}

// planItems returns the epic and at least as many items as the plan has: those of
// the version before, and new ones. They wait for nothing.
func (b Backlog) planItems(ctx context.Context, q *db.Queries, a Actor, specification db.WorkItem, repository uuid.UUID, plan Plan, done []string) (epic db.WorkItem, items []db.WorkItem, err error) {
	insert := func(title string) (db.WorkItem, error) {
		// The history keeps this title too.
		id, err := q.InsertItem(ctx, db.InsertItemParams{RepositoryID: pgUUID(repository), Title: modelgateway.Redact(title, nil)})
		if err != nil {
			return db.WorkItem{}, err
		}
		return q.LockItem(ctx, id)
	}
	before, err := q.GetPlanOfRun(ctx, pgUUID(a.run))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if err := noPlan(ctx, q, specification); err != nil {
			return epic, nil, err
		}
		if epic, err = insert(plan.Title); err != nil {
			return epic, nil, err
		}
	case err != nil:
		return epic, nil, err
	default:
		if epic, err = q.LockItem(ctx, before.ID); err != nil {
			return epic, nil, err
		}
		ids, err := q.ListPlannedItems(ctx, before.ID)
		if err != nil {
			return epic, nil, err
		}
		for _, id := range ids {
			item, err := q.LockItem(ctx, id)
			if err != nil {
				return epic, nil, err
			}
			items = append(items, item)
		}
		// After the locks, so that no change of a person comes in between.
		touched, err := q.IsPlanTouched(ctx, db.IsPlanTouchedParams{Epic: before.ID, RunID: pgUUID(a.run)})
		if err != nil {
			return epic, nil, err
		}
		if touched {
			return epic, nil, refuse(ErrRefused, "somebody works with the plan %s already, so it stays as it is. End your work", before.Number)
		}
		for _, item := range items {
			if err := relations(ctx, q, item, Change{BlockedBy: List{Replace: true}}); err != nil {
				return epic, nil, err
			}
		}
	}
	for i := len(items); i < len(plan.Items); i++ {
		item, err := insert(plan.Items[i].Title)
		if err != nil {
			return epic, nil, err
		}
		if _, _, err := criteria(ctx, q, item.ID, Change{DoneList: Checklist{Add: done}}); err != nil {
			return epic, nil, err
		}
		items = append(items, item)
	}
	return epic, items, nil
}

// fault is something that a person should know about a plan. item is its place
// in the plan, or 0 for the plan itself.
type fault struct {
	item int
	text string
}

type faults []fault

// of returns those of an item, in words that need no number.
func (f faults) of(item int) (texts []string) {
	for _, one := range f {
		if one.item == item {
			texts = append(texts, one.text)
		}
	}
	return texts
}

// without returns those that are not in the others.
func (f faults) without(others faults) (rest faults) {
	for _, one := range f {
		if !slices.Contains(others, one) {
			rest = append(rest, one)
		}
	}
	return rest
}

// named are all of them, with the numbers of the items.
func (f faults) named(items []string) []string {
	texts := make([]string, len(f))
	for i, one := range f {
		texts[i] = one.text
		if one.item > 0 {
			texts[i] = items[one.item-1] + ": " + one.text
		}
	}
	return texts
}

func (f faults) all() (texts []string) {
	for _, one := range f {
		if one.item > 0 {
			one.text = fmt.Sprintf("item %d: %s", one.item, one.text)
		}
		texts = append(texts, one.text)
	}
	return texts
}

// judge finds every fault that needs no look into the database, and returns the
// plan as it can be stored. parts is how many the specification has.
func (p Plan) judge(parts int) (Plan, faults) {
	var found faults
	place := 0
	say := func(format string, args ...any) { found = append(found, fault{place, fmt.Sprintf(format, args...)}) }
	// clean makes a text that can be stored.
	clean := func(what, s, instead string, most int) string {
		s = strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(s, "�"), "\x00", "�"))
		if s == "" {
			say("the %s is empty", what)
			return instead
		}
		if utf8.RuneCountInString(s) > most {
			say("the %s was cut: it had more than %d characters", what, most)
			s = strings.TrimSpace(string([]rune(s)[:most]))
		}
		return s
	}
	p.Title = clean("title of the plan", p.Title, "A plan without a title", 500)
	p.Summary = clean("summary of the plan", p.Summary, "Nothing.", 4000)
	switch n := len(p.Items); {
	case n == 0:
		say("the plan has no items")
	case n > mostPlanned:
		say("the plan has %d items. More than %d are hard to review together: look whether it is one solution or several", n, mostPlanned)
	}

	covered := map[int]bool{}
	waits := make([][]int, len(p.Items)) // places from 0
	p.Items = slices.Clone(p.Items)
	for i := range p.Items {
		item := &p.Items[i]
		place = i + 1
		item.Title = clean("title", item.Title, fmt.Sprintf("Item %d without a title", place), 500)
		if item.Description == noDescription {
			item.Description = ""
		}
		if !item.own {
			item.Description = clean("description", item.Description, noDescription, mostDescription)
		}
		least := 1
		switch w := kindOfWork(item.Work); {
		case item.own:
			least = item.Lines
		case w.name == "":
			say("%.40q is no type of work that tada knows, so it is for a person", item.Work)
			least = 0
		case w.refused != "":
			least = 0 // such as making an account
		}
		switch {
		case item.Lines > mostLines:
			say("about %d changed lines are expected, and at most %d can be reviewed well: cut it into several items", item.Lines, mostLines)
		case item.Lines < least:
			say("it has no estimate of its changed lines")
		}
		var criteria []string
		for n, c := range item.Criteria {
			if c = clean(fmt.Sprintf("criterion %d", n+1), c, "", 4000); c != "" {
				criteria = append(criteria, c)
			}
		}
		switch item.Criteria = criteria; {
		case len(criteria) == 0:
			say("it has no criteria, so it cannot be released")
		case len(criteria) > mostCriteria:
			say("it has %d criteria. More than %d are a sign that it is several items", len(criteria), mostCriteria)
		}
		if len(item.Criteria) > mostStored {
			item.Criteria = item.Criteria[:mostStored]
			say("only the first %d criteria were stored", mostStored)
		}
		var after []int
		for _, n := range item.WaitsFor {
			switch {
			case n < 1 || n > len(p.Items):
				say("it waits for item %d of the plan, which does not exist. This was left out", n)
			case n == place || reaches(waits, n-1, i):
				say("it waits for item %d of the plan, which waits for it. This was left out, so one of the two is in the wrong place", n)
			case !slices.Contains(after, n):
				after = append(after, n)
				waits[i] = append(waits[i], n-1)
			}
		}
		item.WaitsFor = after
		var covers []int
		for _, part := range item.Covers {
			if part < 1 || part > parts {
				say("it covers part %d, and the specification has the parts 1 to %d", part, parts)
				continue
			}
			covers, covered[part] = append(covers, part), true
		}
		if item.Covers = covers; len(covers) == 0 && !item.own {
			say("it covers no part of the specification: who needs it?")
		}
	}

	place = 0
	left := map[int]bool{}
	var out []NotCovered
	for _, n := range p.NotCovered {
		switch {
		case n.Part < 1 || n.Part > parts:
			say("the list of what is not covered names part %d, and the specification has the parts 1 to %d", n.Part, parts)
		case left[n.Part]:
			say("part %d is there twice in the list of what is not covered", n.Part)
		case covered[n.Part]:
			say("part %d is in the list of what is not covered, and an item covers it", n.Part)
		default:
			left[n.Part] = true
			if n.Reason == "no reason" {
				n.Reason = ""
			}
			n.Reason = clean(fmt.Sprintf("reason why part %d is not covered", n.Part), n.Reason, "no reason", mostReason)
			out = append(out, n)
		}
	}
	p.NotCovered = out
	var forgotten []int
	for part := 1; part <= parts; part++ {
		if !covered[part] && !left[part] {
			forgotten = append(forgotten, part)
		}
	}
	if len(forgotten) > 0 {
		say("the plan forgets %s of the specification: no item covers it, and no reason says why", partNumbers(forgotten))
	}
	return p, found
}

// reaches says whether from waits for to, also through others.
func reaches(waits [][]int, from, to int) bool {
	seen := map[int]bool{}
	var look func(at int) bool
	look = func(at int) bool {
		if at == to {
			return true
		}
		if seen[at] {
			return false
		}
		seen[at] = true
		return slices.ContainsFunc(waits[at], look)
	}
	return look(from)
}

// some joins at most so many texts. rest counts the others.
func some(all []string, most int, between, rest string) string {
	if len(all) > most {
		all = append(slices.Clone(all[:most]), fmt.Sprintf(rest, len(all)-most))
	}
	return strings.Join(all, between)
}

// faultList has the faults, as the first thing in a text.
func faultList(found []string) string {
	if len(found) == 0 {
		return ""
	}
	return fmt.Sprintf("**Faults: %d**\n\n- %s\n\n", len(found), some(found, mostShown, "\n- ", "and %d more"))
}

// change is a planned item as a draft, for a new item and for one of the version
// before.
func (i PlannedItem) change(epic, specification string, found []string) Change {
	w := kindOfWork(i.Work)
	draft, forPerson, body := Draft, w.refused != "", i.body(specification, found)
	c := redacted(Change{Title: &i.Title, Body: &body, Criteria: Checklist{Replace: true, Set: i.Criteria}})
	c.State, c.Type, c.ForPerson, c.Parent = &draft, &w.itemType, &forPerson, &epic
	return c
}

// body is the text of the item, with what tada knows around it. planFoot reads
// the end of it.
func (i PlannedItem) body(specification string, found []string) string {
	from := specification
	if len(i.Covers) > 0 {
		from = partNumbers(i.Covers) + " of " + specification
	}
	body := fmt.Sprintf("%s%s\n\nPlanned from %s. The planner expects about %d changed lines without tests.",
		faultList(found), i.Description, from, i.Lines)
	if w := kindOfWork(i.Work); w.refused != "" {
		body += fmt.Sprintf(" It is for a person, because tada does not do this type of work (ADR-0006, %s).", w.refused)
	}
	return body
}

func partNumbers(parts []int) string {
	parts = slices.Compact(slices.Sorted(slices.Values(parts)))
	if len(parts) == 1 {
		return fmt.Sprintf("part %d", parts[0])
	}
	return "parts " + strings.Trim(strings.ReplaceAll(fmt.Sprint(parts), " ", ", "), "[]")
}

// head is the first part of the text of the epic, with at most so many characters:
// what tada found out, so that no text of the agent can pretend to be it.
// aboutLine and the summary follow.
func (p Plan) head(specification string, parts, items []string, found faults, most int) string {
	reasons, covered := map[int]string{}, map[int][]string{}
	for _, n := range p.NotCovered {
		reasons[n.Part] = n.Reason
	}
	for i, item := range p.Items {
		for _, part := range slices.Compact(slices.Sorted(slices.Values(item.Covers))) {
			covered[part] = append(covered[part], items[i])
		}
	}
	short := func(text string, most int) string {
		s := []rune(strings.Join(strings.Fields(text), " "))
		if len(s) > most {
			s = append(s[:most-1], '…')
		}
		return string(s)
	}
	quote := func(part int) string { return strconv.Quote(short(parts[part-1], 100)) }
	var b strings.Builder
	if texts := found.named(items); len(texts) > 0 {
		fmt.Fprintf(&b, "**Faults: %d**\n\n- %s\n\n", len(texts), some(texts, mostShown, "\n- ", "and %d more, at the items"))
	}
	fmt.Fprintf(&b, "The plan for %s. An agent of tada made it. tada looked for each of the %d parts of the specification in it, and not whether an item does all that its part asks for.\n\n", specification, len(parts))
	left := len(parts) - len(covered)
	fmt.Fprintf(&b, "**Not covered: %d of %d parts**\n\n", left, len(parts))
	for part := range len(parts) {
		if len(covered[part+1]) > 0 {
			continue
		}
		reason, ok := reasons[part+1]
		if !ok {
			reason = "**forgotten**, the agent says nothing about it"
		}
		fmt.Fprintf(&b, "- Part %d, %s: %s\n", part+1, quote(part+1), short(reason, 200))
	}
	if left > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "**Covered: %d of %d parts**\n\n", len(covered), len(parts))
	for part := range len(parts) {
		if by := covered[part+1]; len(by) > 0 {
			fmt.Fprintf(&b, "- Part %d, %s: %s\n", part+1, quote(part+1), some(by, 5, ", ", "and %d more"))
		}
	}
	text := []rune(b.String())
	if len(text) > most {
		text = append(text[:max(most-2, 0)], '…', '\n')
	}
	return string(text)
}
