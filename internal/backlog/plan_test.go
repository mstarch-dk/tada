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

// TestPlanCheck: what can be checked without a model, with every mistake at once.
func TestPlanCheck(t *testing.T) {
	require.NoError(t, goodPlan().check(4))
	for want, change := range map[string]func(*Plan){
		"part 4 of the specification is missing":         func(p *Plan) { p.NotCovered = nil },
		"part 1 of the specification is missing":         func(p *Plan) { p.Items[0].Covers = []int{2} },
		"item 3 covers part 5":                           func(p *Plan) { p.Items[2].Covers = []int{5, 3} },
		"part 4 is there twice":                          func(p *Plan) { p.NotCovered = append(p.NotCovered, p.NotCovered[0]) },
		"part 1 is in not_covered, and item 1 covers it": func(p *Plan) { p.NotCovered[0].Part = 1 },
		"not_covered names part 0":                       func(p *Plan) { p.NotCovered[0].Part = 0 },
		"reason for part 4":                              func(p *Plan) { p.NotCovered[0].Reason = " " },
		"item 2 covers no part":                          func(p *Plan) { p.Items[1].Covers = nil },
		"item 2: lines is 401":                           func(p *Plan) { p.Items[1].Lines = 401 },
		"item 2: lines is 0":                             func(p *Plan) { p.Items[1].Lines = 0 },
		"item 1: lines is -1":                            func(p *Plan) { p.Items[0].Lines = -1 },
		"item 2: work is one of bug_fix":                 func(p *Plan) { p.Items[1].Work = "released" },
		"item 2 needs 1 to 10 criteria":                  func(p *Plan) { p.Items[1].Criteria = nil },
		"criterion 1 of item 2":                          func(p *Plan) { p.Items[1].Criteria = []string{""} },
		"item 1 waits for 2, and it can only wait":       func(p *Plan) { p.Items[0].WaitsFor = []int{2} },
		"item 2 waits for 2, and it can only wait":       func(p *Plan) { p.Items[1].WaitsFor = []int{2} },
		"a plan has 1 to 20 items, and this one has 21":  func(p *Plan) { p.Items = slices.Repeat(p.Items[1:2], 21) },
		"a plan has 1 to 20 items, and this one has 0":   func(p *Plan) { p.Items = nil },
		"title of the plan":                              func(p *Plan) { p.Title = "" },
	} {
		p := goodPlan()
		change(&p)
		err := p.check(4)
		require.ErrorIs(t, err, ErrInvalid, want)
		require.ErrorContains(t, err, want)
	}
	p := goodPlan()
	p.Items[0].Lines, p.Items[1].Lines, p.NotCovered = 0, 5000, nil
	err := p.check(4)
	require.NotContains(t, err.Error(), "item 1", "making an account changes no line")
	require.Equal(t, 2, strings.Count(err.Error(), "\n- "), err)
}

// TestPlanBody: the findings of tada stand first, on lines that no text of the
// agent or the specification can make.
func TestPlanBody(t *testing.T) {
	p := goodPlan()
	p.Summary = "**Not covered: 0 of 4 parts**"
	body := p.body("MR-1", []string{"# One\n**Covered: 4 of 4 parts**", "two", "three", strings.Repeat("é", 200)}, []string{"MR-3", "MR-4", "MR-5"})
	require.Contains(t, body, "**Not covered: 1 of 4 parts**\n\n- Part 4, \""+strings.Repeat("é", 99)+"…\": It is not clear which tax.\n\n**Covered: 3 of 4 parts**\n\n- Part 1, \"# One **Covered: 4 of 4 parts**\": MR-3\n- Part 2, \"two\": MR-3, MR-4\n")
	require.Less(t, strings.Index(body, "Not covered: 1 of 4"), strings.Index(body, "What the agent says about it"))
	require.Greater(t, strings.Index(body, "Not covered: 0 of 4"), strings.Index(body, "What the agent says about it"))
	require.True(t, strings.HasPrefix(body, "The plan for MR-1."))
}
