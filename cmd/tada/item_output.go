package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// schemaVersion is that of the JSON of the backlog commands. Raise it when a
// field is removed, renamed or gets another meaning. A new field needs nothing.
const schemaVersion = 1

//go:embed agent-instructions.md
var instructions string

func agentInstructions(context.Context, []string) error {
	printf("%s", instructions)
	return nil
}

// printJSON prints a message of the API with the names of its fields, after the
// version and what it is. Every field is there, also an empty one, except rank.
func printJSON(kind string, m proto.Message) error {
	fields, err := protojson.MarshalOptions{EmitUnpopulated: true}.Marshal(m)
	if err != nil {
		return err
	}
	head, err := json.Marshal(map[string]any{"kind": kind, "schemaVersion": schemaVersion})
	if err != nil {
		return err
	}
	if inner := bytes.TrimSpace(fields[1 : len(fields)-1]); len(inner) > 0 {
		head = append(append(head[:len(head)-1], ','), append(inner, '}')...)
	}
	var out bytes.Buffer
	if err := json.Indent(&out, head, "", "  "); err != nil {
		return err
	}
	printf("%s\n", escaped(out.String()))
	return nil
}

// escaped writes the characters that a person would not see, or that would
// control the terminal, as JSON does. So the reader of the JSON gets them
// unchanged, and the terminal does not. JSON has them only in strings.
func escaped(text string) string {
	var b strings.Builder
	for _, c := range text {
		if s := string(c); c == '\n' || revealed(s) == s {
			b.WriteString(s)
			continue
		}
		for _, unit := range utf16.Encode([]rune{c}) {
			fmt.Fprintf(&b, `\u%04x`, unit)
		}
	}
	return b.String()
}

func stateName(state string) string { return strings.ReplaceAll(state, "_", " ") }

// itemLine is an item in a list, with what a person needs to choose one.
func itemLine(i *tadav1.BacklogItem) string {
	about := []string{stateName(i.State)}
	for _, s := range []string{i.Priority, i.Type} {
		if s != "" {
			about = append(about, s)
		}
	}
	add := func(when bool, format string, args ...any) {
		if when {
			about = append(about, fmt.Sprintf(format, args...))
		}
	}
	add(i.ForPerson, "for a person")
	add(i.Public, "public")
	add(i.Children > 0, "%d children", i.Children)
	add(i.Blocked, "waits for %s", waitsForWhat(i))
	add(i.TakenBy != "", "taken by %s", i.TakenBy)
	add(i.Released, "released")
	add(i.OpenQuestionCount == 1, "1 open question")
	add(i.OpenQuestionCount > 1, "%d open questions", i.OpenQuestionCount)
	add(i.AcceptanceCriteriaMet > 0, "%d of %d criteria", i.AcceptanceCriteriaMet, i.AcceptanceCriteriaCount)
	add(i.DueDate != "", "due %s", i.DueDate)
	return fmt.Sprintf("%-8s %s  (%s)", oneLine(i.Number), oneLine(i.Title), oneLine(strings.Join(about, ", ")))
}

func waitsForWhat(i *tadav1.BacklogItem) string {
	what := slices.Clone(i.OpenBlockers)
	for _, n := range i.OpenRequests {
		what = append(what, fmt.Sprintf("request %d", n))
	}
	return strings.Join(what, " and ")
}

func liner(to io.Writer) func(string, ...any) {
	return func(format string, args ...any) { _, _ = fmt.Fprintf(to, format+"\n", args...) }
}

func printItems(to io.Writer, list *tadav1.ListItemsResponse) {
	line := liner(to)
	for _, i := range list.Items {
		line("%s", itemLine(i))
	}
	switch {
	case list.Total == 0:
		line("No item.")
	case int(list.Total) > len(list.Items):
		line("\n%d of %d items", len(list.Items), list.Total)
	}
}

func printFlow(to io.Writer, flow *tadav1.GetFlowResponse) {
	line := liner(to)
	for n, step := range flow.Steps {
		title := "waits for something in the steps before"
		if n == 0 {
			title = "can begin, or has begun"
		}
		line("== Step %d: %s", n+1, title)
		for _, i := range step.Items {
			line("  %s", itemLine(i))
		}
		line("")
	}
	if len(flow.Stuck) > 0 {
		line("== Needs a person first, or waits for something that does")
		for _, i := range flow.Stuck {
			line("  %s", itemLine(i))
		}
	}
	if len(flow.Steps)+len(flow.Stuck) == 0 {
		line("No open item.")
	}
}

// printDetails shows an item. Its texts are by people and agents, so nothing of
// them reaches the terminal without revealed.
func printDetails(to io.Writer, d *tadav1.BacklogItemDetails) {
	line, i := liner(to), d.Item
	field := func(name, value string) {
		if value != "" {
			line("%-14s %s", name+":", oneLine(value))
		}
	}
	section := func(name, text string) {
		if text != "" {
			line("\n== %s\n%s", name, indent(revealed(text)))
		}
	}
	line("%s  %s", oneLine(i.Number), oneLine(i.Title))
	field("State", stateName(i.State))
	field("Reason", i.DeclineReason)
	if i.Blocked {
		field("Waits for", waitsForWhat(i))
	}
	field("Taken by", i.TakenBy)
	if i.Released {
		field("Released", i.ReleaseType+", mode "+i.ReleaseMode)
	}
	if i.Review != nil {
		field("Review", reviewText(i.Review))
	} else if i.ReviewPolicy != "" {
		field("Review", i.ReviewPolicy+", chosen for this item")
	}
	if i.ForPerson {
		field("For a person", "yes, so tada does not begin it")
	}
	if i.Public {
		field("Public", "yes, so what is in it may become known to everybody")
	}
	field("Type", i.Type)
	field("Priority", i.Priority)
	if i.Rank != nil {
		field("Rank", fmt.Sprint(*i.Rank))
	}
	field("Due", i.DueDate)
	field("Milestone", i.Milestone)
	field("Labels", strings.Join(i.Labels, ", "))
	field("Assigned to", strings.Join(i.Assignees, ", "))
	field("Source", d.SourceUrl)
	field("Created", day(i.CreatedAt.AsTime()))
	field("Changed", day(i.UpdatedAt.AsTime()))
	field("Version", fmt.Sprint(i.Version))
	field("Id", i.Id)

	section("Description", d.Description)
	for _, l := range []struct {
		name     string
		criteria []*tadav1.Criterion
	}{{"Acceptance criteria", d.AcceptanceCriteria}, {"Definition of done", d.DefinitionOfDone}} {
		if len(l.criteria) == 0 {
			continue
		}
		line("\n== %s", l.name)
		for _, c := range l.criteria {
			met := " "
			if c.Met {
				met = "x"
			}
			line("  [%s] %d. %s", met, c.Number, oneLine(c.Text))
		}
	}
	if len(d.Links) > 0 {
		line("\n== Links")
		for _, l := range d.Links {
			line("  %-16s %s %s (%s)", stateName(l.Kind), oneLine(l.Number), oneLine(l.Title), stateName(l.State))
		}
	}
	if len(d.Requests) > 0 {
		line("\n== Requests")
		printRequests(to, d.Requests)
	}
	section("Plan", d.Plan)
	section("Notes", d.Notes)
	if len(d.Questions) > 0 {
		line("\n== Questions")
		for _, q := range d.Questions {
			line("  %d. %s, %s:\n%s", q.Number, oneLine(q.AskedBy), day(q.AskedAt.AsTime()), indent(indent(revealed(q.Text))))
			if q.Answer == "" {
				line("    No answer yet")
				continue
			}
			line("    Answer of %s, %s:\n%s", oneLine(q.AnsweredBy), day(q.AnsweredAt.AsTime()), indent(indent(revealed(q.Answer))))
		}
	}
	if len(d.Comments) > 0 {
		line("\n== Comments")
		for _, c := range d.Comments {
			line("  %d. %s, %s:\n%s", c.Number, oneLine(c.Author), day(c.CreatedAt.AsTime()), indent(indent(revealed(c.Text))))
		}
	}
	section("References", strings.Join(d.References, "\n"))
	section("Documentation", strings.Join(d.Documentation, "\n"))
	section("Decisions", strings.Join(d.Decisions, "\n"))
	section("Changed files", strings.Join(d.ChangedFiles, "\n"))
	section("Final summary", d.FinalSummary)
	for _, n := range d.ClosingNotes {
		line("\n== Closing note of the agent of run %s, approved by %s, %s", oneLine(n.RunId), oneLine(n.ApprovedBy), day(n.ApprovedAt.AsTime()))
		for _, part := range [][2]string{{"Done", n.Done}, {"Decided, and why", n.Decided}, {"Not checked", n.NotChecked}} {
			line("  %s:\n%s", part[0], indent(indent(revealed(part[1]))))
		}
	}
	if len(d.Similar) > 0 {
		line("\n== Perhaps the same as")
		for _, s := range d.Similar {
			line("  %s %s (%s)", oneLine(s.Number), oneLine(s.Title), stateName(s.State))
		}
	}
}

func day(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

// mostOfAValue is how much of a value the history shows in a line. The JSON has
// all of it.
const mostOfAValue = 120

func printHistory(to io.Writer, history *tadav1.GetItemHistoryResponse) {
	line := liner(to)
	short := func(v interface{ AsInterface() any }, there bool) string {
		if !there {
			return "nothing"
		}
		text, err := json.Marshal(v.AsInterface())
		if err != nil {
			return "?"
		}
		if shown := []rune(string(text)); len(shown) > mostOfAValue {
			return oneLine(string(shown[:mostOfAValue])) + "…"
		}
		return oneLine(string(text))
	}
	for _, h := range history.Entries {
		imported := ""
		if h.Imported {
			imported = " (imported)"
		}
		line("%s  %s%s  %s: %s -> %s", day(h.ChangedAt.AsTime()), oneLine(h.ChangedBy), imported, oneLine(h.Field), short(h.Before, h.Before != nil), short(h.After, h.After != nil))
	}
}

func printMilestones(to io.Writer, all []*tadav1.Milestone) {
	line := liner(to)
	for _, m := range all {
		text := fmt.Sprintf("%-5s %s  (%d of %d items are done", oneLine(m.Key), oneLine(m.Title), m.DoneCount, m.ItemCount)
		if m.DueDate != "" {
			text += ", due " + oneLine(m.DueDate)
		}
		if m.Archived {
			text += ", archived"
		}
		line("%s)", text)
	}
	if len(all) == 0 {
		line("No milestone.")
	}
}

func printRequests(to io.Writer, all []*tadav1.BacklogRequest) {
	line := liner(to)
	for _, r := range all {
		scope, who := "the whole repository", "an operator"
		if r.Item != "" {
			scope = r.Item
		}
		if r.Widens {
			who = "an admin"
		}
		line("  %d. %s", r.Number, oneLine(r.Question))
		line("     for %s, asked by %s: %s", oneLine(scope), oneLine(r.AskedBy), oneLine(r.Reason))
		if r.Answer == "yes" || r.Answer == "no" {
			line("     %s, by %s: %s", r.Answer, oneLine(r.AnsweredBy), oneLine(r.AnswerReason))
		} else {
			line("     needs an answer of %s", who)
		}
		if len(r.Waiting) > 0 {
			line("     %s waits for it", oneLine(strings.Join(r.Waiting, ", ")))
		}
	}
	if len(all) == 0 {
		line("No request.")
	}
}

// reviewText says which review policy counts, and why.
func reviewText(r *tadav1.ReviewPolicy) string {
	switch r.From {
	case "item":
		return r.Policy + ", chosen for this item"
	case "run":
		return r.Policy + ", chosen for this run"
	case "repository":
		return r.Policy + ", as in the whole repository"
	}
	return r.Policy + ", by the rule for the " + strings.Replace(r.From, "type ", "type of work ", 1)
}

// printPolicy prints nothing for a run from before the policies, or one that only plans.
func printPolicy(line func(string, ...any), indented string, r *tadav1.ReviewPolicy) {
	if r != nil {
		line("%sReview policy: %s", indented, oneLine(reviewText(r)))
	}
}
