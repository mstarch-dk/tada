package backlog

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/modelgateway"
)

// Planner is the pipeline whose agent turns a specification into drafts. It is
// in the settings of the run. Only such a run may store a plan.
const Planner = "planner"

// The limits of a plan. They are starting values, except for mostLines, which is
// the size limit of ADR-0006.
const (
	mostPlanned  = 20
	mostParts    = 150
	mostLines    = 400
	mostCriteria = 10
	// planLabel marks the epic of a plan. A person who removes it says that it is
	// not one any more.
	planLabel = "plan"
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
	return refuse(ErrRefused, "%s has a plan already, %s. To plan it again, decline %s and the drafts in it", specification.Number, epic, epic)
}

// Planned is a plan that is stored.
type Planned struct {
	Epic  string // its number
	Items int
	Known bool // this run had stored one already, and nothing was changed
}

// PlanOf returns the plan that a run has stored, or false.
func PlanOf(ctx context.Context, q *db.Queries, run uuid.UUID) (Planned, bool, error) {
	row, err := q.GetPlanOfRun(ctx, db.GetPlanOfRunParams{RunID: pgUUID(run), Label: planLabel})
	if errors.Is(err, pgx.ErrNoRows) {
		return Planned{}, false, nil
	}
	return Planned{Epic: row.Number, Items: int(row.Items), Known: true}, err == nil, err
}

// PlanAsAgent stores the plan of a planner as drafts: all of it, or nothing. It
// checks what can be checked without a model, and names every mistake at once,
// so that the agent can correct them.
func (b Backlog) PlanAsAgent(ctx context.Context, a Actor, repository uuid.UUID, plan Plan) (planned Planned, err error) {
	if a.kind != run {
		return planned, refuse(ErrForbidden, "only an agent of tada plans, and this is %s", a.what())
	}
	origin, err := b.itemOfRun(ctx, a, repository)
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
	// The text that the person accepted, and not the one of now.
	parts := Parts(row.Body)
	if err := plan.check(len(parts)); err != nil {
		return planned, err
	}
	err = b.write(ctx, a, repository, func(q *db.Queries, settings db.Backlog) error {
		if known, found, err := PlanOf(ctx, q, a.run); err != nil || found {
			planned = known
			return err
		}
		specification, err := q.LockItem(ctx, origin.ID)
		if err != nil {
			return err
		}
		if err := noPlan(ctx, q, specification); err != nil {
			return err
		}
		insert := func(title string) (db.WorkItem, error) {
			// The history keeps this title too.
			id, err := q.InsertItem(ctx, db.InsertItemParams{RepositoryID: pgUUID(repository), Title: modelgateway.Redact(strings.TrimSpace(title), nil)})
			if err != nil {
				return db.WorkItem{}, err
			}
			return q.LockItem(ctx, id)
		}
		// First without its text, which names the items.
		epic, err := insert(plan.Title)
		if err != nil {
			return err
		}
		numbers := make([]string, len(plan.Items))
		for i, item := range plan.Items {
			created, err := insert(item.Title)
			if err != nil {
				return err
			}
			numbers[i] = created.Number
			if err := b.edit(ctx, q, a, created, item.change(epic.Number, specification.Number, numbers, settings.DoneDefaults)); err != nil {
				return fmt.Errorf("item %d: %w", i+1, err)
			}
		}
		title, body := plan.Title, plan.body(specification.Number, parts, numbers)
		planned = Planned{Epic: epic.Number, Items: len(numbers)}
		return b.edit(ctx, q, a, epic, redacted(Change{
			Title: &title, Body: &body, Labels: List{Add: []string{planLabel}}, DiscoveredFrom: List{Add: []string{specification.Number}},
		}))
	})
	if err != nil {
		return Planned{}, err
	}
	return planned, nil
}

// check finds every mistake that needs no look into the database. parts is how
// many the specification has.
func (p Plan) check(parts int) error {
	var wrong []string
	say := func(format string, args ...any) { wrong = append(wrong, fmt.Sprintf(format, args...)) }
	words := func(what, s string, most int) {
		if err := text(what, s, most, true); err != nil {
			say("%s", err)
		}
	}
	words("title of the plan", p.Title, 500)
	words("summary of the plan", p.Summary, 4000)
	if n := len(p.Items); n == 0 || n > mostPlanned {
		say("a plan has 1 to %d items, and this one has %d: if the specification is larger, plan the first part of it and list the rest as not covered", mostPlanned, n)
	}
	where := map[int]string{} // the parts, with who names them
	for i, item := range p.Items {
		name := fmt.Sprintf("item %d", i+1)
		words("title of "+name, item.Title, 500)
		words("description of "+name, item.Description, 20000)
		at := slices.IndexFunc(works, func(w work) bool { return w.name == item.Work })
		if at < 0 {
			say("%s: work is one of %s", name, strings.Join(Works(), ", "))
		}
		least := 1
		if at >= 0 && works[at].refused != "" {
			least = 0 // such as making an account
		}
		if item.Lines < least || item.Lines > mostLines {
			say("%s: lines is %d, and it must be %d to %d: cut a larger item into several", name, item.Lines, least, mostLines)
		}
		if n := len(item.Criteria); n == 0 || n > mostCriteria {
			say("%s needs 1 to %d criteria, and has %d", name, mostCriteria, n)
		}
		for n, c := range item.Criteria {
			words(fmt.Sprintf("criterion %d of %s", n+1, name), c, 4000)
		}
		for _, n := range item.WaitsFor {
			if n < 1 || n > i {
				say("%s waits for %d, and it can only wait for an item before it in the list", name, n)
			}
		}
		if len(item.Covers) == 0 {
			say("%s covers no part of the specification: leave it out, or name the part that needs it", name)
		}
		for _, part := range item.Covers {
			if part < 1 || part > parts {
				say("%s covers part %d, and the specification has the parts 1 to %d", name, part, parts)
				continue
			}
			where[part] = name
		}
	}
	for _, n := range p.NotCovered {
		words(fmt.Sprintf("reason for part %d", n.Part), n.Reason, 1000)
		switch by := where[n.Part]; {
		case n.Part < 1 || n.Part > parts:
			say("not_covered names part %d, and the specification has the parts 1 to %d", n.Part, parts)
		case by == "not_covered":
			say("part %d is there twice in not_covered", n.Part)
		case by != "":
			say("part %d is in not_covered, and %s covers it: decide for one", n.Part, by)
		default:
			where[n.Part] = "not_covered"
		}
	}
	for part := 1; part <= parts; part++ {
		if where[part] == "" {
			say("part %d of the specification is missing: let an item cover it, or list it in not_covered with the reason", part)
		}
	}
	if len(wrong) > 0 {
		return refuse(ErrInvalid, "nothing was stored. Correct this and send the whole plan again:\n- %s", strings.Join(wrong, "\n- "))
	}
	return nil
}

// change is a planned item as a draft. numbers has those of the items before it.
func (i PlannedItem) change(epic, specification string, numbers, done []string) Change {
	w := works[slices.IndexFunc(works, func(w work) bool { return w.name == i.Work })]
	draft, forPerson := Draft, w.refused != ""
	body := fmt.Sprintf("%s\n\nPlanned from %s of %s. The planner expects about %d changed lines without tests.",
		strings.TrimSpace(i.Description), partNumbers(i.Covers), specification, i.Lines)
	if forPerson {
		body += fmt.Sprintf(" It is for a person, because tada does not do this type of work (ADR-0006, %s).", w.refused)
	}
	c := redacted(Change{Title: &i.Title, Body: &body, Criteria: Checklist{Add: i.Criteria}})
	c.State, c.Type, c.ForPerson, c.Parent = &draft, &w.itemType, &forPerson, &epic
	c.DoneList.Add = done
	for _, n := range i.WaitsFor {
		if number := numbers[n-1]; !slices.Contains(c.BlockedBy.Add, number) {
			c.BlockedBy.Add = append(c.BlockedBy.Add, number)
		}
	}
	return c
}

func partNumbers(parts []int) string {
	parts = slices.Compact(slices.Sorted(slices.Values(parts)))
	if len(parts) == 1 {
		return fmt.Sprintf("part %d", parts[0])
	}
	return "parts " + strings.Trim(strings.ReplaceAll(fmt.Sprint(parts), " ", ", "), "[]")
}

// body of the epic. What tada found out stands first, so that no text of the
// agent can pretend to be it.
func (p Plan) body(specification string, parts, items []string) string {
	reasons, covered := map[int]string{}, map[int][]string{}
	for _, n := range p.NotCovered {
		reasons[n.Part] = n.Reason
	}
	for i, item := range p.Items {
		for _, part := range slices.Compact(slices.Sorted(slices.Values(item.Covers))) {
			covered[part] = append(covered[part], items[i])
		}
	}
	quote := func(part int) string {
		s := []rune(strings.Join(strings.Fields(parts[part-1]), " "))
		if len(s) > 100 {
			s = append(s[:99], '…')
		}
		return fmt.Sprintf("%q", string(s))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "The plan for %s. An agent of tada made it. tada checked that each of the %d parts of the specification is in one of the two lists, and not whether an item does all that its part asks for.\n\n", specification, len(parts))
	fmt.Fprintf(&b, "**Not covered: %d of %d parts**\n\n", len(reasons), len(parts))
	for part := range len(parts) {
		if reason, ok := reasons[part+1]; ok {
			fmt.Fprintf(&b, "- Part %d, %s: %s\n", part+1, quote(part+1), strings.Join(strings.Fields(reason), " "))
		}
	}
	if len(reasons) > 0 {
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "**Covered: %d of %d parts**\n\n", len(parts)-len(reasons), len(parts))
	for part := range len(parts) {
		if by := covered[part+1]; len(by) > 0 {
			fmt.Fprintf(&b, "- Part %d, %s: %s\n", part+1, quote(part+1), strings.Join(by, ", "))
		}
	}
	fmt.Fprintf(&b, "\n**What the agent says about it**\n\n%s", strings.TrimSpace(p.Summary))
	return b.String()
}
