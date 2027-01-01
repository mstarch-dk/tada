package backlogimport

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"tada/internal/backlog"
)

// Out is a stored backlog in the terms of Backlog.md, before it is written into
// files.
type Out struct {
	Prefix       string // of the numbers that Backlog.md will read
	Tasks        []Task // also the drafts, with all their texts
	Milestones   []OutMilestone
	DoneDefaults []string
	Missing      []Loss // what has no field in Backlog.md
}

// OutMilestone has the description too, which the JSON of Backlog.md does not
// give.
type OutMilestone struct {
	Goal
	Body string
}

// archived begins the reason of an item that was archived in Backlog.md.
const archived = "Archived in Backlog.md, with the status "

// draftPrefix begins the numbers of drafts that were made in Backlog.md.
const draftPrefix = "DRAFT-"

// Unmap is the way back of Map.
func Unmap(w backlog.Whole) Out {
	o := Out{Prefix: w.Settings.Prefix, DoneDefaults: w.Settings.DoneDefaults}
	for _, m := range w.Milestones {
		o.Milestones = append(o.Milestones, OutMilestone{Goal{Key: m.Key, Title: m.Title, Due: m.Due, Archived: m.Archived}, m.Body})
	}
	// Backlog.md reads the numbers of one prefix only: that of most items.
	count := map[string]int{}
	for _, i := range w.Items {
		if !strings.HasPrefix(i.Number, draftPrefix) {
			count[prefixOf(i.Number)]++
		}
	}
	for _, i := range w.Items {
		if p := prefixOf(i.Number); count[p] > count[o.Prefix] {
			o.Prefix = p
		}
	}
	for _, i := range w.Items {
		one := unmapper{out: &o, item: i}
		o.Tasks = append(o.Tasks, one.task())
	}
	for _, r := range w.Requests {
		about := []string{r.Question, "Reason: " + r.Reason}
		if r.Item != "" {
			about = append(about, "Only for "+r.Item)
		}
		if len(r.Waiting) > 0 {
			about = append(about, "Waiting: "+strings.Join(r.Waiting, ", "))
		}
		if r.Answer != "" {
			about = append(about, fmt.Sprintf("Answer: %s, by %s: %s", r.Answer, r.AnsweredBy, r.AnswerReason))
		}
		o.Missing = append(o.Missing, Loss{"request " + strconv.Itoa(int(r.Number)), "", strings.Join(about, ". "), "Backlog.md has no requests"})
	}
	return o
}

func prefixOf(number string) string {
	prefix, _, _ := strings.Cut(number, "-")
	return prefix
}

type unmapper struct {
	out  *Out
	item backlog.WholeItem
}

func (u unmapper) miss(field, value, why string) {
	u.out.Missing = append(u.out.Missing, Loss{u.item.Number, field, value, why})
}

func (u unmapper) task() Task {
	i := u.item
	var t Task
	created := stamp(i.CreatedAt)
	t.Summary = Summary{
		ID: i.Number, Title: i.Title, Type: maybeText(i.Type), Priority: maybeText(i.Priority), Assignees: some(i.Assignees), Labels: some(i.Labels),
		Milestone: maybeText(i.Milestone), ParentTaskID: maybeText(i.Parent), Dependencies: []string{},
		AcceptanceCriteriaCompleted: int(i.CriteriaMet), AcceptanceCriteriaCount: int(i.Criteria),
		References: some(i.References), ModifiedFiles: some(i.ChangedFiles), Ordinal: i.Rank, CreatedAt: &created, DueDate: maybeText(i.Due),
	}
	if updated := stamp(i.UpdatedAt); updated != created { // the same: it was never changed
		t.UpdatedAt = &updated
	}
	if i.ForPerson && !slices.Contains(t.Labels, ForPerson) {
		t.Labels = append(t.Labels, ForPerson)
	}
	u.status(&t)
	t.IsReady, t.IsBlocked, t.OpenQuestionCount, t.NeedsFeedback = i.Ready, i.Blocked, int(i.OpenQuestions), i.OpenQuestions > 0
	t.Description, t.ImplementationPlan, t.ImplementationNotes, t.FinalSummary = maybeText(i.Body), maybeText(i.Plan), maybeText(i.Notes), maybeText(i.FinalSummary)
	t.Documentation, t.Decisions = some(i.Documentation), some(i.Decisions)

	for _, l := range i.Links {
		switch {
		case l.Kind == "parent", l.From: // the parent is there already, and the other item has the rest
		case l.Kind == "blocked_by":
			t.Dependencies = append(t.Dependencies, l.Number)
		default:
			u.miss(strings.ReplaceAll(l.Kind, "_", " "), l.Number, "Backlog.md has no such link")
		}
	}
	slices.SortFunc(t.Dependencies, byNumber)
	u.asAdded(t.Dependencies, "blocked_by", word)
	u.asAdded(t.Assignees, "assignee", func(raw json.RawMessage) string {
		var a struct{ Name string } // somebody whom tada knows has none here, and comes last
		_ = json.Unmarshal(raw, &a)
		return a.Name
	})

	numbersOf := map[string]func(int32) (int32, bool){}
	t.AcceptanceCriteria, numbersOf["acceptance"] = u.checks("acceptance criterion", i.AcceptanceCriteria)
	t.DefinitionOfDone, numbersOf["done"] = u.checks("definition of done", i.DoneList)
	t.Comments, t.Questions = []Remark{}, []Question{}
	for _, c := range i.Comments {
		t.Comments = append(t.Comments, Remark{c.Number, Said{c.Text, stamp(c.At), maybeText(c.Author)}})
	}
	for _, q := range i.Questions {
		one := Question{Remark: Remark{q.Number, Said{q.Text, stamp(q.AskedAt), maybeText(q.AskedBy)}}}
		if q.Answer != "" {
			one.Answer = &Said{q.Answer, stamp(q.AnsweredAt), maybeText(q.AnsweredBy)}
		}
		t.Questions = append(t.Questions, one)
	}
	u.history(&t, numbersOf)

	for _, n := range i.ClosingNotes {
		passed := "Approved by " + n.ApprovedBy
		if n.ApprovedBy == "" {
			passed = "Passed on by the merge of its change"
		}
		about := fmt.Sprintf("Done: %s\n\nDecided, and why: %s\n\nNot checked: %s\n\n%s", n.Done, n.Decided, n.NotChecked, passed)
		u.miss("closing note of run "+n.Run.String(), about, "Backlog.md has one summary, and this is the text of an agent")
	}
	if i.TakenBy != "" {
		u.miss("taken by", i.TakenBy, "Backlog.md has only assignees")
	}
	if i.Released {
		u.miss("released", i.ReleaseType+", "+i.ReleaseMode, "Backlog.md has no release, and an import never brings one")
	}
	if i.ReviewPolicy != "" {
		u.miss("review policy", i.ReviewPolicy, "Backlog.md has no field for it")
	}
	if i.Source != "" {
		u.miss("source", i.Source, "Backlog.md has no field for it")
	}
	return t
}

// asAdded puts a list in the order in which its entries were added. tada shows
// it in another one, and only the history knows this.
func (u unmapper) asAdded(list []string, field string, name func(json.RawMessage) string) {
	added := map[string]int{}
	for n, h := range u.item.History {
		if h.Field == field && h.After != nil {
			added[name(h.After)] = n
		}
	}
	place := func(s string) int {
		if n, ok := added[s]; ok {
			return n
		}
		return len(u.item.History)
	}
	slices.SortStableFunc(list, func(a, b string) int { return cmp.Compare(place(a), place(b)) })
}

// statusNames are what the states are called in Backlog.md. The last two are
// not among those that it begins with.
var statusNames = map[string]string{
	backlog.Ready: "To Do", backlog.InProgress: "In Progress", backlog.Done: "Done", backlog.Draft: "Draft",
	backlog.NeedsInfo: "Needs Info", backlog.NeedsPerson: "Needs Person",
}

func (u unmapper) status(t *Task) {
	if u.item.State != backlog.Declined {
		t.Status = statusNames[u.item.State]
		return
	}
	t.Archived, t.Status = true, statusNames[backlog.Ready]
	if status, ok := strings.CutPrefix(u.item.DeclineReason, archived); ok && states[status] != "" && status != "Done" {
		t.Status = status
		return
	}
	u.miss("declined", u.item.DeclineReason, "Backlog.md archives without a reason")
}

// checks also returns what the number of a criterion becomes. Backlog.md counts
// them anew, and tada keeps the numbers when one is removed.
func (u unmapper) checks(what string, all []backlog.Criterion) ([]Check, func(int32) (int32, bool)) {
	list := []Check{}
	became := map[int32]int32{}
	same := true
	for n, c := range all {
		index := int32(n) + 1
		became[c.Number] = index
		if c.Number != index {
			same = false
			u.miss(what, strconv.Itoa(int(c.Number)), fmt.Sprintf("it is number %d in Backlog.md, which has no gaps", index))
		}
		list = append(list, Check{index, c.Text, c.Met})
	}
	return list, func(number int32) (int32, bool) {
		if same { // also the ticks of criteria that Backlog.md removed
			return number, true
		}
		now, ok := became[number]
		return now, ok
	}
}

// history keeps the states and the ticks. Backlog.md has no other history.
func (u unmapper) history(t *Task, numbersOf map[string]func(int32) (int32, bool)) {
	t.WorkflowHistory = []Step{}
	var importedAt time.Time // zero: it was made in tada
	if slices.ContainsFunc(u.item.History, func(h backlog.Entry) bool { return h.Imported && h.Field == "created" }) {
		importedAt = made(u.item.History)
	}
	step := func(at string, status bool) *Step {
		last := len(t.WorkflowHistory) - 1
		// One entry of Backlog.md is several in tada, all with its time.
		if last < 0 || t.WorkflowHistory[last].At != at || status {
			t.WorkflowHistory = append(t.WorkflowHistory, Step{At: at, Checked: Ticks{[]int32{}, []int32{}}, Unchecked: Ticks{[]int32{}, []int32{}}})
			last++
		}
		return &t.WorkflowHistory[last]
	}
	for _, h := range u.item.History {
		if !h.Imported && h.At.Equal(importedAt) { // the import itself
			continue
		}
		at := stamp(h.At)
		list, number, _ := strings.Cut(h.Field, ".")
		switch list {
		case "created":
			t.Reporter = maybeText(h.By)
			var row struct{ State string }
			if !h.Imported && json.Unmarshal(h.After, &row) == nil && statusNames[row.State] != "" {
				step(at, true).Status = maybeText(statusNames[row.State])
			}
		case "state":
			before, after := statusNames[word(h.Before)], statusNames[word(h.After)]
			if after != "" { // not declined, which Backlog.md does not record
				// tada makes every item as a draft, and gives it its state at once.
				begins := !h.Imported && importedAt.IsZero() && h.At.Equal(made(u.item.History)) && len(t.WorkflowHistory) == 1
				if begins {
					before = ""
				}
				s := step(at, !begins)
				s.From, s.Status = maybeText(before), maybeText(after)
			}
		case "acceptance", "done":
			n, err := strconv.ParseInt(number, 10, 32)
			index, ok := numbersOf[list](int32(n))
			before, after := met(h.Before), met(h.After)
			if err != nil || !ok || before == after || h.After == nil {
				continue
			}
			s := step(at, false)
			ticks := &s.Unchecked
			if after {
				ticks = &s.Checked
			}
			to := &ticks.Acceptance
			if list == "done" {
				to = &ticks.Done
			}
			*to = append(*to, index)
		}
	}
}

// made is when the item came into this database: made here, or imported.
func made(history []backlog.Entry) time.Time {
	for _, h := range history {
		if h.Field == "created" && !h.Imported {
			return h.At
		}
	}
	return time.Time{}
}

func word(raw json.RawMessage) string {
	var s string
	_ = json.Unmarshal(raw, &s) // nothing: empty
	return s
}

func met(raw json.RawMessage) bool {
	var c struct{ Met bool }
	_ = json.Unmarshal(raw, &c) // nothing: not met
	return c.Met
}

// byNumber puts TASK-2 before TASK-10.
func byNumber(a, b string) int {
	split := func(s string) (string, []string) {
		prefix, numbers, _ := strings.Cut(s, "-")
		return prefix, strings.Split(numbers, ".")
	}
	prefixA, partsA := split(a)
	prefixB, partsB := split(b)
	return cmp.Or(strings.Compare(prefixA, prefixB), slices.CompareFunc(partsA, partsB, func(x, y string) int {
		return cmp.Or(cmp.Compare(len(x), len(y)), strings.Compare(x, y))
	}))
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func maybeText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
