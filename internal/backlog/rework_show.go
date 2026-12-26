package backlog

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"tada/internal/gen/db"
)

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
