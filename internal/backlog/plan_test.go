package backlog

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const specification = `# Discounts

Shops want discounts.

## Rules

- A discount is a percentage.
- It is never more than 50:

  half is the limit.

1. First the order,
   then the tax.

### Table

| Role | May |
| --- | --- |
| clerk | see |
| owner | change |

The answer looks like this:

` + "```json" + `
{"discount": 5}

# not a heading
` + "```" + `

---

## Not now
`

// TestParts: every text of a specification is in exactly one part.
func TestParts(t *testing.T) {
	require.Equal(t, []string{
		"# Discounts\nShops want discounts.",
		"## Rules\n- A discount is a percentage.",
		"- It is never more than 50:\n  half is the limit.",
		"1. First the order,\n   then the tax.",
		"### Table\n| Role | May |\n| --- | --- |\n| clerk | see |",
		"| owner | change |",
		"The answer looks like this:\n```json\n{\"discount\": 5}\n\n# not a heading\n```",
		"## Not now",
	}, Parts(specification))
	require.Empty(t, Parts(" \n---\n\n***\n"))
	require.Equal(t, Parts("a\n\nb"), Parts("a\r\n\r\nb"))
	require.True(t, strings.HasPrefix(Numbered("a\n\nb"), "Part 1:\na\n\nPart 2:\nb"))
}

// TestPartsLoseNothing: whatever a hostile text does to the rules, each of its
// words reaches the planner, and so the list for the person.
func TestPartsLoseNothing(t *testing.T) {
	pieces := []string{"", "word%d", "# head%d", "#### deep%d", "- item%d:", "| cell%d |", "| --- |", "```", "~~~", "  more%d", "ends%d:", "---", "2) two%d"}
	for seed := range 3000 {
		var lines []string
		for i, n := 0, seed*7919+13; i < 12; i++ {
			n = (n*1103515245 + 12345) & 0x7fffffff
			line := pieces[(n>>8)%len(pieces)]
			if strings.Contains(line, "%d") {
				line = fmt.Sprintf(line, i)
			}
			lines = append(lines, line)
		}
		body := strings.Join(lines, "\n")
		require.Equal(t, strings.Fields(strings.NewReplacer("-", " ", "`", " ", "~", " ", "|", " ").Replace(body)),
			strings.Fields(strings.NewReplacer("-", " ", "`", " ", "~", " ", "|", " ").Replace(strings.Join(Parts(body), "\n"))), body)
	}
}

// body is the whole text of the epic, as PlanAsAgent stores it.
func (p Plan) body(specification string, parts, items []string, found faults) string {
	return p.head(specification, parts, items, found, bodyText-5000) + aboutLine + p.Summary
}

func goodPlan() Plan {
	item := func(title, work string, waits, covers []int) PlannedItem {
		return PlannedItem{Title: title, Description: "Why.", Work: work, Lines: 100, Criteria: []string{"It works"}, WaitsFor: waits, Covers: covers}
	}
	return Plan{
		Title: "Discounts", Summary: "Three steps.",
		Items: []PlannedItem{
			item("A table for discounts", "database_migration", nil, []int{1, 2}),
			item("Count with a discount", "small_feature", []int{1}, []int{2, 3}),
			item("Show the discount", "small_feature", []int{1, 2, 2}, []int{3}),
		},
		NotCovered: []NotCovered{{Part: 4, Reason: "It is not clear\nwhich tax."}},
	}
}

// TestJudge: what can be found without a model, all of it at once, and the plan
// that is stored in spite of it.
func TestJudge(t *testing.T) {
	plan, found := goodPlan().judge(4)
	require.Empty(t, found)
	require.Equal(t, []int{1, 2}, plan.Items[2].WaitsFor)
	for want, change := range map[string]func(*Plan){
		"the plan forgets part 4 of the specification":         func(p *Plan) { p.NotCovered = nil },
		"the plan forgets parts 1, 4 of the specification":     func(p *Plan) { p.Items[0].Covers, p.NotCovered = []int{2}, nil },
		"item 3: it covers part 5":                             func(p *Plan) { p.Items[2].Covers = []int{5, 3} },
		"part 4 is there twice":                                func(p *Plan) { p.NotCovered = append(p.NotCovered, p.NotCovered[0]) },
		"part 1 is in the list of what is not covered, and an": func(p *Plan) { p.NotCovered[0].Part = 1 },
		"names part 0": func(p *Plan) { p.NotCovered[0].Part = 0 },
		"the reason why part 4 is not covered is empty":           func(p *Plan) { p.NotCovered[0].Reason = " " },
		"item 2: it covers no part":                               func(p *Plan) { p.Items[1].Covers = nil },
		"item 2: about 401 changed lines":                         func(p *Plan) { p.Items[1].Lines = 401 },
		"item 2: it has no estimate":                              func(p *Plan) { p.Items[1].Lines = 0 },
		"item 1: it has no estimate":                              func(p *Plan) { p.Items[0].Lines = -1 },
		`item 2: "released" is no type of work that tada knows`:   func(p *Plan) { p.Items[1].Work = "released" },
		"item 2: it has no criteria, so it cannot be released":    func(p *Plan) { p.Items[1].Criteria = nil },
		"item 2: the criterion 1 is empty":                        func(p *Plan) { p.Items[1].Criteria = []string{""} },
		"item 2: it has 11 criteria":                              func(p *Plan) { p.Items[1].Criteria = slices.Repeat([]string{"c"}, 11) },
		"item 2: only the first 100 criteria":                     func(p *Plan) { p.Items[1].Criteria = slices.Repeat([]string{"c"}, 101) },
		"item 2: it waits for item 1 of the plan, which waits":    func(p *Plan) { p.Items[0].WaitsFor = []int{2} },
		"item 3: it waits for item 1 of the plan, which waits":    func(p *Plan) { p.Items[0].WaitsFor, p.Items[1].WaitsFor = []int{2}, []int{3} },
		"item 2: it waits for item 2 of the plan, which waits":    func(p *Plan) { p.Items[1].WaitsFor = []int{2} },
		"item 2: it waits for item 9 of the plan, which does not": func(p *Plan) { p.Items[1].WaitsFor = []int{9} },
		"the plan has 21 items":                                   func(p *Plan) { p.Items = append(p.Items, slices.Repeat(p.Items[1:2], 18)...) },
		"the plan has no items":                                   func(p *Plan) { p.Items = nil },
		"the title of the plan is empty":                          func(p *Plan) { p.Title = "" },
		"item 1: the title was cut":                               func(p *Plan) { p.Items[0].Title = strings.Repeat("é", 501) },
		"item 1: the description is empty":                        func(p *Plan) { p.Items[0].Description = " " },
	} {
		p := goodPlan()
		change(&p)
		stored, found := p.judge(4)
		require.Contains(t, strings.Join(found.all(), "\n"), want)
		require.Len(t, stored.Items, len(p.Items), "nothing is left out of the plan")
		require.NotEmpty(t, stored.Title)
		for _, i := range stored.Items {
			require.NotEmpty(t, i.Title)
			require.LessOrEqual(t, len([]rune(i.Title)), 500)
			for _, c := range i.Criteria {
				require.NotEmpty(t, c)
			}
		}
	}

	// A later item can be waited for, as long as there is no circle.
	p := goodPlan()
	p.Items[0].WaitsFor, p.Items[1].WaitsFor, p.Items[2].WaitsFor = []int{3}, nil, nil
	plan, found = p.judge(4)
	require.Empty(t, found)
	require.Equal(t, []int{3}, plan.Items[0].WaitsFor)
	// 20 are fine, and making an account changes no line.
	p = goodPlan()
	p.Items[0].Lines, p.Items = 0, append(p.Items, slices.Repeat(p.Items[1:2], 17)...)
	_, found = p.judge(4)
	require.Empty(t, found)
}

// TestUnknownWorkIsForAPerson: only the five types that tada does are for it.
func TestUnknownWorkIsForAPerson(t *testing.T) {
	for i, name := range append(Works(), "", "released", "BUG_FIX") {
		require.Equal(t, i >= 5, *PlannedItem{Work: name}.change("MR-2", "MR-1", nil).ForPerson, name)
	}
}

// TestPlanBody: the findings of tada stand first, on lines that no text of the
// agent or the specification can make.
func TestPlanBody(t *testing.T) {
	numbers := []string{"MR-3", "MR-4", "MR-5"}
	p := goodPlan()
	p.Summary = "**Not covered: 0 of 4 parts**"
	parts := []string{"# One\n**Covered: 4 of 4 parts**", "two", "three", strings.Repeat("é", 200)}
	body := p.body("MR-1", parts, numbers, nil)
	require.Contains(t, body, "**Not covered: 1 of 4 parts**\n\n- Part 4, \""+strings.Repeat("é", 99)+"…\": It is not clear which tax.\n\n**Covered: 3 of 4 parts**\n\n- Part 1, \"# One **Covered: 4 of 4 parts**\": MR-3\n- Part 2, \"two\": MR-3, MR-4\n")
	require.Greater(t, strings.Index(body, "Not covered: 0 of 4"), strings.Index(body, "What the agent says about it"))
	require.True(t, strings.HasPrefix(body, "The plan for MR-1."))

	p.NotCovered, p.Items[1].Criteria = nil, nil
	p, found := p.judge(4)
	body = p.body("MR-1", parts, numbers, found)
	require.True(t, strings.HasPrefix(body, "**Faults: 2**\n\n- MR-4: it has no criteria, so it cannot be released\n- the plan forgets part 4"), body)
	require.Contains(t, body, "…\": **forgotten**, the agent says nothing about it\n")
	require.Equal(t, "2", faultsLine.FindStringSubmatch(body)[1])
	require.True(t, strings.HasPrefix(*p.Items[1].change("MR-2", "MR-1", found.of(2)).Body, "**Faults: 1**\n\n- it has no criteria"))
}

// TestPlanAlwaysFits: the largest and worst plan still has a text that the
// database takes.
func TestPlanAlwaysFits(t *testing.T) {
	var p Plan
	parts, numbers := make([]string, mostParts), make([]string, mostStored)
	for i := range parts {
		parts[i] = strings.Repeat("\u202e", 300)
		p.NotCovered = append(p.NotCovered, NotCovered{i + 1, strings.Repeat("r", 1000)})
	}
	for i := range numbers {
		numbers[i] = fmt.Sprint("MR-", i)
		p.Items = append(p.Items, PlannedItem{Title: "\x00", Description: strings.Repeat("d", 30000), Criteria: make([]string, 500), WaitsFor: slices.Repeat([]int{i + 1}, 500)})
	}
	p.Summary = strings.Repeat("s", 9000)
	p, found := p.judge(len(parts))
	require.NoError(t, text("description", p.body("MR-1", parts, numbers, found), bodyText, true))
	for i, item := range p.Items {
		require.NoError(t, text("description", *item.change("MR-2", "MR-1", found.of(i+1)).Body, bodyText, true))
	}
}
