package backlogimport

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"tada/internal/backlog"
)

// Plan is a project as tada would store it.
type Plan struct {
	Prefix     string // of new numbers
	Milestones []Goal
	Items      []Item // a parent comes before its children
	Losses     []Loss // what has no place
	At         time.Time
}

// Loss is a value that tada would not have after the import.
type Loss struct {
	Where, Field string
	Value        string // can be long, and is text of somebody
	Why          string
}

// Goal is a milestone.
type Goal struct {
	Key, Title, Due string
	Archived        bool
}

// Item is one with everything around it. An empty text is a value that is not
// there.
type Item struct {
	Number, Title, Body, Type, State, Priority, Due    string
	Rank                                               *float64
	ForPerson                                          bool
	DeclineReason                                      string
	Milestone, Parent                                  string
	BlockedBy, Assignees, Labels                       []string
	References, Documentation, Decisions, ChangedFiles []string
	Plan, Notes, FinalSummary                          string
	Reporter                                           string
	CreatedAt, UpdatedAt                               time.Time
	Criteria, DoneList                                 []backlog.Criterion
	Questions                                          []backlog.Question
	Comments                                           []backlog.Comment
	History                                            []Event
}

// Event is an entry of the history of an item.
type Event struct {
	Field         string
	Before, After any // nil: nothing
	By            string
	At            time.Time
}

// ForPerson is the label for the mark that Backlog.md does not have.
const ForPerson = "for-person"

// The last two are written by an export.
var states = map[string]string{
	"To Do": backlog.Ready, "In Progress": backlog.InProgress, "Done": backlog.Done, "Draft": backlog.Draft,
	"Needs Info": backlog.NeedsInfo, "Needs Person": backlog.NeedsPerson,
}

// What the database allows. A test compares both.
var (
	numbers      = regexp.MustCompile(`^[A-Z][A-Z0-9]*-[0-9]{1,9}([.][0-9]{1,9})*$`)
	milestoneKey = regexp.MustCompile(`^m-[0-9]{1,9}$`)
	prefix       = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,15}$`)
	types        = []string{"feature", "bug", "enhancement", "task", "chore", "docs", "spike"}
	priorities   = []string{"high", "medium", "low"}
)

const (
	mostNumber = 60
	mostTitle  = 500
	mostEntry  = 4000
	mostName   = 200
	mostBody   = 65536
	mostText   = 262144
)

type mapper struct {
	plan   Plan
	known  map[string]bool // the numbers of all items
	goals  map[string]bool
	now    time.Time
	number string // of the item at work
}

func (m *mapper) lose(field, value, why string) {
	m.plan.Losses = append(m.plan.Losses, Loss{m.number, field, value, why})
}

// Map says how tada would store a project, and what it could not store. A value
// without a place is left out, and it is in the losses. now is the time of the
// import.
func Map(p Project, now time.Time) Plan {
	m := &mapper{plan: Plan{At: now}, known: map[string]bool{}, goals: map[string]bool{}, now: now}
	for _, one := range p.Milestones {
		m.milestone(one.ArchivedMilestone, false)
	}
	for _, one := range p.ArchivedMilestones {
		m.milestone(one, true)
	}
	for _, t := range p.Tasks {
		m.known[t.ID] = true
	}
	for _, d := range p.Drafts {
		m.known[d.ID] = true
	}
	items := make([]Item, 0, len(p.Tasks)+len(p.Drafts))
	seen := map[string]bool{}
	twice := func(id string) bool {
		if m.number = id; seen[id] {
			m.lose("id", id, "another task or draft has the same one, and only the first would be there")
			return true
		}
		seen[id] = true
		return false
	}
	for _, t := range p.Tasks {
		if !twice(t.ID) {
			items = append(items, m.task(t))
		}
	}
	for _, d := range p.Drafts {
		if twice(d.ID) {
			continue
		}
		items = append(items, m.summary(d))
		m.lose("texts", "", "Backlog.md gives no JSON with the description, criteria, plan, notes, questions and links of a draft. Promote it first, or copy them")
	}
	m.plan.Items = m.order(items)
	for _, i := range m.plan.Items {
		if name, _, _ := strings.Cut(i.Number, "-"); m.plan.Prefix == "" && name != "DRAFT" {
			m.plan.Prefix = name
		}
	}
	m.number = "the project"
	if m.plan.Prefix != "" && !prefix.MatchString(m.plan.Prefix) {
		m.lose("prefix of the numbers", m.plan.Prefix, "a prefix has up to 16 capital letters and digits")
		m.plan.Prefix = ""
	}
	if p.DoneDefaults != "" {
		m.lose("defaults of the definition of done", p.DoneDefaults, "Backlog.md gives no JSON with them. Set them in tada")
	}
	for _, d := range p.Decisions {
		m.lose("decision "+d.ID, d.Title, "tada keeps only links to decisions (ADR-0038)")
	}
	for _, d := range p.Documents {
		m.lose("document "+d.ID, d.Title, "tada keeps only links to documents (ADR-0038)")
	}
	return m.plan
}

func (m *mapper) milestone(one ArchivedMilestone, archived bool) {
	m.number = one.ID
	if !milestoneKey.MatchString(one.ID) || m.goals[one.ID] {
		m.lose("id", one.ID, "a milestone has a number of its own such as m-1")
		return
	}
	m.goals[one.ID] = true
	m.plan.Milestones = append(m.plan.Milestones, Goal{
		Key: one.ID, Title: m.text("title", one.Title, mostTitle), Due: m.day("dueDate", one.DueDate), Archived: archived,
	})
	m.lose("description", "", "Backlog.md does not give it in its JSON. If there is one, it is only in the file of the milestone")
}

func (m *mapper) task(t Task) Item {
	i := m.summary(t.Summary)
	i.Body = m.text("description", value(t.Description), mostBody)
	i.Plan = m.text("implementationPlan", value(t.ImplementationPlan), mostText)
	i.Notes = m.text("implementationNotes", value(t.ImplementationNotes), mostText)
	i.FinalSummary = m.text("finalSummary", value(t.FinalSummary), mostText)
	i.Documentation = m.list("documentation", t.Documentation, 1000, mostText)
	i.Decisions = m.list("decisions", t.Decisions, 1000, mostText)
	i.Criteria = m.checks("acceptanceCriteria", t.AcceptanceCriteria)
	i.DoneList = m.checks("definitionOfDone", t.DefinitionOfDone)
	for _, c := range t.Comments {
		field := fmt.Sprintf("comments.%d", c.Index)
		if body, at, ok := m.said(field, c.Said); ok {
			i.Comments = append(i.Comments, backlog.Comment{Number: c.Index, Text: body, Author: m.name(field, value(c.Author)), At: at})
		}
	}
	for _, q := range t.Questions {
		field := fmt.Sprintf("questions.%d", q.Index)
		body, at, ok := m.said(field, q.Said)
		if !ok {
			continue
		}
		one := backlog.Question{Number: q.Index, Text: body, AskedBy: m.name(field, value(q.Author)), AskedAt: at}
		if q.Answer != nil {
			if body, at, ok := m.said(field+".answer", *q.Answer); ok {
				one.Answer, one.AnsweredBy, one.AnsweredAt = body, m.name(field+".answer", value(q.Answer.Author)), at
			}
		}
		if q.DecisionID != "" {
			m.lose(field+".decisionId", q.DecisionID, "a question in tada has no link to the decision that it became")
		}
		i.Questions = append(i.Questions, one)
	}
	m.history(&i, t)
	return i
}

// summary maps what a list has too.
func (m *mapper) summary(s Summary) Item {
	m.number = s.ID
	if !numbers.MatchString(s.ID) || len(s.ID) > mostNumber {
		m.lose("id", s.ID, "a number is like TASK-12.20")
	}
	i := Item{
		Number: s.ID, Title: m.text("title", s.Title, mostTitle),
		Type: m.oneOf("type", s.Type, types), Priority: m.oneOf("priority", s.Priority, priorities), Due: m.day("dueDate", s.DueDate),
		Rank: s.Ordinal, Reporter: m.name("reporter", value(s.Reporter)),
		References: m.list("references", s.References, 1000, mostText), ChangedFiles: m.list("modifiedFiles", s.ModifiedFiles, 1000, mostText),
	}
	if strings.TrimSpace(s.Title) == "" {
		m.lose("title", s.Title, "an item needs a title")
	}
	if i.Rank != nil && (*i.Rank < 0 || math.IsInf(*i.Rank, 0)) {
		m.lose("ordinal", fmt.Sprint(*i.Rank), "the order is a number from 0")
		i.Rank = nil
	}
	m.state(&i, s)

	labels := make([]string, 0, len(s.Labels))
	for _, l := range s.Labels {
		if l == ForPerson {
			i.ForPerson = true
			continue
		}
		labels = append(labels, l)
	}
	i.Labels = m.list("labels", labels, 50, 8192)

	i.Assignees = m.names("assignees", s.Assignees)
	if s.Milestone != nil {
		if i.Milestone = *s.Milestone; !m.goals[i.Milestone] {
			m.lose("milestone", i.Milestone, "there is no such milestone")
			i.Milestone = ""
		}
	}
	if s.ParentTaskID != nil {
		if i.Parent = *s.ParentTaskID; !m.known[i.Parent] {
			m.lose("parentTaskId", i.Parent, "there is no such task")
			i.Parent = ""
		}
	}
	for _, d := range s.Dependencies {
		switch {
		case !m.known[d]:
			m.lose("dependencies", d, "there is no such task")
		case slices.Contains(i.BlockedBy, d):
			m.lose("dependencies", d, "it is there twice")
		default:
			i.BlockedBy = append(i.BlockedBy, d)
		}
	}

	i.CreatedAt = m.now
	if s.CreatedAt == nil {
		m.lose("createdAt", "", "it is missing, and would become the time of the import")
	} else if at, ok := m.time("createdAt", *s.CreatedAt); ok {
		i.CreatedAt = at
	}
	i.UpdatedAt = i.CreatedAt // tada has no item that was never changed
	if s.UpdatedAt != nil {
		if at, ok := m.time("updatedAt", *s.UpdatedAt); ok {
			i.UpdatedAt = at
		}
	}
	return i
}

func (m *mapper) state(i *Item, s Summary) {
	state, ok := states[s.Status]
	if !ok {
		m.lose("status", s.Status, "tada has no states of one's own. The item would be a draft")
		state = backlog.Draft
	}
	switch {
	case s.Archived && state == backlog.Done:
		// Backlog.md calls a finished task archived too, after a clean-up. Declined
		// would block what waits for it.
		m.lose("archived", "true", "a finished item stays done, and tada has no mark that it was put away")
	case s.Archived:
		i.DeclineReason = archived + s.Status
		state = backlog.Declined
	}
	i.State = state
}

// history maps the entries. Backlog.md does not say who did it.
func (m *mapper) history(i *Item, t Task) {
	for n, s := range t.WorkflowHistory {
		field := fmt.Sprintf("workflowHistory.%d", n+1)
		at, ok := m.time(field, s.At)
		if !ok {
			continue
		}
		add := func(what string, before, after any) {
			i.History = append(i.History, Event{Field: what, Before: before, After: after, At: at})
		}
		if s.Status != nil {
			after, ok := states[*s.Status]
			if !ok {
				m.lose(field+".status", *s.Status, "tada has no states of one's own")
			}
			var before any
			if s.From != nil {
				from, known := states[*s.From]
				if !known {
					m.lose(field+".from", *s.From, "tada has no states of one's own")
				}
				before, ok = from, ok && known
			}
			if ok {
				add("state", before, after)
			}
		} else if s.From != nil {
			m.lose(field+".from", *s.From, "the entry has no new status")
		}
		for _, change := range []struct {
			list    string
			numbers []int32
			met     bool
		}{{"acceptance", s.Checked.Acceptance, true}, {"done", s.Checked.Done, true}, {"acceptance", s.Unchecked.Acceptance, false}, {"done", s.Unchecked.Done, false}} {
			for _, number := range change.numbers {
				add(fmt.Sprintf("%s.%d", change.list, number), map[string]bool{"met": !change.met}, map[string]bool{"met": change.met})
			}
		}
	}
}

func (m *mapper) checks(field string, all []Check) []backlog.Criterion {
	var list []backlog.Criterion
	for _, c := range all {
		at := fmt.Sprintf("%s.%d", field, c.Index)
		if c.Index < 1 || slices.ContainsFunc(list, func(o backlog.Criterion) bool { return o.Number == c.Index }) {
			m.lose(at, c.Text, "its number is used twice or is not a number from 1")
			continue
		}
		if text := m.text(at, c.Text, mostEntry); text != "" {
			list = append(list, backlog.Criterion{Number: c.Index, Text: text, Met: c.Checked})
		}
	}
	return list
}

func (m *mapper) said(field string, s Said) (string, time.Time, bool) {
	at, ok := m.time(field+".createdAt", s.CreatedAt)
	if !ok {
		at = m.now
	}
	body := m.text(field, s.Body, mostBody)
	return body, at, body != ""
}

func (m *mapper) text(field, s string, most int) string {
	switch {
	case strings.ContainsRune(s, 0):
		m.lose(field, s, "tada cannot store the character U+0000")
	case utf8.RuneCountInString(s) > most:
		m.lose(field, s, fmt.Sprintf("it has %d characters, and tada allows %d", utf8.RuneCountInString(s), most))
	default:
		return s
	}
	return ""
}

func (m *mapper) name(field, s string) string { return m.text(field, s, mostName) }

func (m *mapper) names(field string, all []string) []string {
	var list []string
	for _, s := range all {
		if s = m.name(field, s); s != "" && !slices.Contains(list, s) {
			list = append(list, s)
		}
	}
	return list
}

// list is never nil, because NULL is not an empty list.
func (m *mapper) list(field string, all []string, most, octets int) []string {
	size := 2
	for _, s := range all {
		// As the database counts: with quotes, and a backslash before some characters.
		size += len(s) + 3 + strings.Count(s, `"`) + strings.Count(s, `\`)
		if strings.ContainsRune(s, 0) {
			m.lose(field, s, "tada cannot store the character U+0000")
			return []string{}
		}
	}
	if len(all) > most || size > octets {
		m.lose(field, strings.Join(all, ", "), fmt.Sprintf("it has %d entries with about %d bytes, and tada allows %d with %d", len(all), size, most, octets))
		return []string{}
	}
	return append([]string{}, all...)
}

func (m *mapper) oneOf(field string, s *string, allowed []string) string {
	if s == nil || slices.Contains(allowed, *s) {
		return value(s)
	}
	m.lose(field, *s, "tada knows only "+strings.Join(allowed, ", "))
	return ""
}

func (m *mapper) day(field string, s *string) string {
	if s == nil {
		return ""
	}
	if _, err := time.Parse(time.DateOnly, *s); err != nil {
		m.lose(field, *s, "it is not a day such as 2026-12-31")
		return ""
	}
	return *s
}

func (m *mapper) time(field, s string) (time.Time, bool) {
	if day, err := time.Parse(time.DateOnly, s); err == nil {
		m.lose(field, s, "it has no time of day, and would become midnight in UTC")
		return day, true
	}
	at, err := time.Parse(time.RFC3339, s)
	switch {
	case err != nil:
		m.lose(field, s, "it is not a time such as 2026-12-31T23:59:59Z")
	case at.After(m.now):
		m.lose(field, s, "it is later than now")
	default:
		return at.UTC(), true
	}
	return at, false
}

// order puts every parent before its children, and leaves out links that make a
// circle.
func (m *mapper) order(items []Item) []Item {
	place := make(map[string]int, len(items))
	for i, one := range items {
		place[one.Number] = i
	}
	walk := func(field string, next func(*Item) []string, drop func(*Item, string)) []Item {
		const open, closed = 1, 2
		seen := make([]int, len(items))
		sorted := make([]Item, 0, len(items))
		var visit func(i int)
		visit = func(i int) {
			seen[i] = open
			for _, other := range slices.Clone(next(&items[i])) {
				switch seen[place[other]] {
				case open:
					m.number = items[i].Number
					m.lose(field, other, "it makes a circle")
					drop(&items[i], other)
				case closed:
				default:
					visit(place[other])
				}
			}
			seen[i] = closed
			sorted = append(sorted, items[i])
		}
		for i := range items {
			if seen[i] == 0 {
				visit(i)
			}
		}
		return sorted
	}
	walk("dependencies", func(i *Item) []string { return i.BlockedBy }, func(i *Item, other string) {
		i.BlockedBy = slices.DeleteFunc(i.BlockedBy, func(s string) bool { return s == other })
	})
	return walk("parentTaskId", func(i *Item) []string {
		if i.Parent == "" {
			return nil
		}
		return []string{i.Parent}
	}, func(i *Item, _ string) { i.Parent = "" })
}

func value(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
