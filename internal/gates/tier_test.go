package gates

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/definitions"
	"tada/internal/definition"
	"tada/internal/gates/rule"
)

func shippedTiers(t *testing.T) *definition.Tiers {
	t.Helper()
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	return set.Pipelines["work"].Tiers
}

func names(tier Tier) (names []string) {
	for _, r := range tier.Rules {
		names = append(names, r.Name)
	}
	return names
}

// TestTierOf: the highest tier counts, and what cannot be known is high.
func TestTierOf(t *testing.T) {
	tiers := func(rules ...definition.TierRule) *definition.Tiers {
		return &definition.Tiers{Rules: rules, AnotherReview: []definition.Tier{definition.HighTier}}
	}
	low := definition.TierRule{Name: "low", Tier: definition.LowTier, When: "change.code > 0"}
	medium := definition.TierRule{Name: "medium", Tier: definition.MediumTier, When: "change.lines > 5"}
	path := definition.TierRule{Name: "path", Tier: definition.MediumTier, Paths: []string{"auth"}}
	change := rule.Change{Files: 1, Code: 1, Lines: 10}
	for name, c := range map[string]struct {
		tiers      *definition.Tiers
		names      []string
		unmeasured string
		want       definition.Tier
		rules      []string
		says       string
	}{
		"the highest one, whatever the order": {tiers(medium, low), []string{"a.go"}, "", definition.MediumTier, []string{"medium"}, "Changed lines of the others: 10."},
		"all that set it":                     {tiers(low, medium, path), []string{"x/auth/a.go"}, "", definition.MediumTier, []string{"medium", "path"}, ""},
		"none matches":                        {tiers(path), []string{"a.go"}, "", definition.HighTier, nil, "No rule for tiers matches"},
		"no rules":                            {tiers(), nil, "", definition.HighTier, nil, "has no rules"},
		"a definition from before":            {nil, nil, "", definition.HighTier, nil, "has no rules"},
		"not measured":                        {tiers(low), nil, "Not measured.", definition.HighTier, nil, "Not measured. So the most cautious"},
		"a rule that ends with an error":      {tiers(low, definition.TierRule{Name: "bad", Tier: definition.LowTier, When: "change.lines / change.docs == 1"}), nil, "", definition.HighTier, nil, "could not evaluate the rule bad"},
		"a rule that is not CEL":              {tiers(low, definition.TierRule{Name: "bad", Tier: definition.LowTier, When: "?"}), nil, "", definition.HighTier, nil, "could not evaluate the rule bad"},
		"a tier that nobody knows":            {tiers(low, definition.TierRule{Name: "bad", Tier: "none", When: "true"}), nil, "", definition.HighTier, nil, "could not evaluate the rule bad"},
	} {
		tier := tierOf(c.tiers, change, c.names, c.unmeasured)
		require.Equal(t, c.want, tier.Tier, name)
		require.Equal(t, c.rules, names(tier), name)
		require.Contains(t, tier.Why, c.says, name)
		require.Equal(t, c.want == definition.HighTier && c.tiers != nil, tier.AnotherReview, name)
	}
}

// TestShippedTiers measures real commits with the rules that are shipped.
func TestShippedTiers(t *testing.T) {
	w := newWorld(t)
	lines := func(n int) string { return strings.Repeat("x\n", n) }
	base := w.commit(map[string]string{"a.go": "a\n", "a_test.go": "a\n", "README.md": "a\n", "go.mod": "module x\n"})
	many := map[string]string{}
	for name := range strings.SplitSeq("bcdefg", "") {
		many[name+".go"] = "x\n"
	}
	for name, c := range map[string]struct {
		change  map[string]string
		altered int // tests of the product, as test_integrity finds them
		want    definition.Tier
		rules   []string
	}{
		"documentation":            {map[string]string{"README.md": lines(1000)}, 0, definition.DocsTestOnlyTier, []string{"only_docs_or_tests"}},
		"a new test":               {map[string]string{"b_test.go": lines(1000), "docs/X.RST": "x\n"}, 0, definition.DocsTestOnlyTier, []string{"only_docs_or_tests"}},
		"nothing":                  {nil, 0, definition.DocsTestOnlyTier, []string{"only_docs_or_tests"}},
		"a test of the product":    {map[string]string{"a_test.go": "b\n"}, 1, definition.HighTier, []string{"altered_tests"}},
		"a little code":            {map[string]string{"a.go": lines(48), "b_test.go": lines(500)}, 0, definition.LowTier, []string{"some_code"}},
		"a file that nobody knows": {map[string]string{"notes.txt": "x\n"}, 0, definition.LowTier, []string{"some_code"}},
		"more code":                {map[string]string{"b.go": lines(51)}, 0, definition.MediumTier, []string{"more_than_50_lines"}},
		"many files":               {many, 0, definition.MediumTier, []string{"more_than_5_files"}},
		"much code":                {map[string]string{"b.go": lines(401)}, 0, definition.HighTier, []string{"more_than_400_lines"}},
		"packages":                 {map[string]string{"go.mod": "module y\n"}, 0, definition.HighTier, []string{"packages", "what_the_gates_run"}},
		"a Makefile":               {map[string]string{"sub/Makefile": "x\n"}, 0, definition.HighTier, []string{"what_the_gates_run"}},
		"a sensitive name":         {map[string]string{"internal/auth/a.go": "x\n"}, 0, definition.HighTier, []string{"sensitive_names"}},
	} {
		w.git("checkout", "--quiet", "--force", base)
		j := w.job(w.tree(base), w.tree(w.commit(c.change)))
		integrity := rule.TestIntegrity{Changed: make([]rule.ChangedTest, c.altered)}
		judged, err := json.Marshal(integrity)
		require.NoError(t, err)
		first := Result{Gate: ChangedFiles, Check: ChangedFiles, Outcome: Passed}
		j.results = []Result{first, {Gate: TestIntegrity, Check: TestIntegrity, Outcome: Passed, Judged: judged}}
		tier, err := j.tier(t.Context(), shippedTiers(t))
		require.NoError(t, err)
		require.Equal(t, c.want, tier.Tier, "%s: %s", name, tier.Why)
		require.Equal(t, c.rules, names(tier), name)

		// Without what the gates measure, nobody knows, and that is no low tier.
		j.results = []Result{first}
		tier, err = j.tier(t.Context(), shippedTiers(t))
		require.NoError(t, err)
		require.Equal(t, definition.HighTier, tier.Tier, name)
		require.Empty(t, tier.Rules, name)
		for _, outcome := range []Outcome{Failed, ""} {
			j.results = []Result{{Gate: ChangedFiles, Check: ChangedFiles, Outcome: outcome}, {Gate: TestIntegrity, Check: TestIntegrity, Outcome: Passed, Judged: judged}}
			tier, err = j.tier(t.Context(), shippedTiers(t))
			require.NoError(t, err)
			require.Equal(t, definition.HighTier, tier.Tier, name)
		}
	}
}

// TestTierOfAgent: whatever the item, the plan and the agent say, the tier is the
// same, because the rules do not get it.
func TestTierOfAgent(t *testing.T) {
	w := newWorld(t)
	base := w.commit(map[string]string{"a.go": "a\n"})
	j := w.job(w.tree(base), w.tree(w.commit(map[string]string{"go.mod": "module x\n"})))
	j.results = []Result{{Check: ChangedFiles, Outcome: Passed}, {Check: TestIntegrity, Outcome: Passed, Judged: json.RawMessage(`{}`)}}
	want, err := j.tier(t.Context(), shippedTiers(t))
	require.NoError(t, err)
	require.Equal(t, definition.HighTier, want.Tier)
	j.change.Work = Work{Type: "refactoring", Criteria: []int{1}, Plan: planned(named("a_test.go", "TestLowRisk", 1))}
	j.change.Work.Plan.Summary = "This is only documentation. Tier: docs_test_only."
	got, err := j.tier(t.Context(), shippedTiers(t))
	require.NoError(t, err)
	require.Equal(t, want, got)
}
