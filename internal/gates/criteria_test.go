package gates

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/environment"
	"tada/internal/gates/rule"
)

const didPass, didFail, wasSkipped = environment.Passed, environment.Failed, environment.Skipped

// ranWith is what the gate tests found: the outcomes of one command, and which
// tests are new.
func ranWith(outcomes environment.Outcomes, added ...string) Result {
	return Result{Check: Tests, Commands: []Command{{Outcomes: outcomes}}, Comparison: []Comparison{{New: added}}}
}

func refs(names ...string) (found []artifact.TestRef) {
	for _, name := range names {
		file, test, _ := strings.Cut(name, " ")
		found = append(found, artifact.TestRef{File: file, Name: test})
	}
	return found
}

func (w world) criteria(commit string, ran Result, work Work) (Result, rule.Criteria) {
	w.t.Helper()
	j := w.job(w.tree(commit), w.tree(commit))
	j.spec.TestFiles = append(j.spec.TestFiles, "/tests", "/api")
	j.plan, j.change.Work, j.results = forAll(w.t), work, []Result{ran}
	result, err := j.criteria(w.t.Context())
	require.NoError(w.t, err)
	var found rule.Criteria
	require.NoError(w.t, json.Unmarshal(result.Judged, &found))
	return result, found
}

// TestCriteriaTests: what a plan says about a test proves nothing. It has to be
// where the plan says, and to have passed.
func TestCriteriaTests(t *testing.T) {
	w := newWorld(t)
	const code, py = "package shop\n\nimport \"testing\"\n\n", "def test_a():\n    assert 1\n\n\nclass TestShop:\n    def test_b(self):\n        assert 1\n"
	commit := w.commit(map[string]string{
		"go.mod": "module example.com/x\n", "gen/go.mod": "module example.com/gen\n",
		"shop/shop_test.go":     code + "func TestA(t *testing.T) {}\nfunc TestOff(t *testing.T) {}\nfunc TestBad(t *testing.T) {}\nfunc TestGone(t *testing.T) {}\nfunc TestTable(t *testing.T) {}\nfunc helper() {}\n",
		"shop/x_linux_test.go":  code + "func TestSystem(t *testing.T) {}\n",
		"shop/x_darwin_test.go": code + "func TestSystem(t *testing.T) {}\n",
		"gen/gen_test.go":       code + "func TestA(t *testing.T) {}\n",
		"shop/broken_test.go":   "package",
		"tests/test_x.py":       py, "api/tests/test_x.py": py, "api/a/test_y.py": py, "api/b/test_y.py": py,
		"tests/a.test.ts": "test('a')\n", "README.md": "TestA\n",
	})
	ran := ranWith(environment.Outcomes{
		"example.com/x/shop.TestA": didPass, "example.com/x/shop.TestOff": wasSkipped, "example.com/x/shop.TestBad": didFail, "example.com/x/shop.TestSystem": didPass,
		"example.com/x/shop.TestTable": didPass, "example.com/x/shop.TestTable/no_page": didPass, "example.com/x/shop.TestTable/late": wasSkipped,
		"example.com/x/shop.TestTableau": didFail,
		"tests.test_x.test_a[1]":         didPass, "tests.test_x.test_a[2]": didPass, "tests.test_x.TestShop.test_b": didPass, "api.tests.test_x.test_a": didFail, "api.tests.test_x.TestShop.test_b": didPass,
		"test_y.test_a": didPass,
	}, "example.com/x/shop.TestA")
	for name, test := range map[string]struct {
		test, result string
	}{
		"go":                                {"shop/shop_test.go TestA", rule.TestPassed},
		"with the file":                     {"shop/shop_test.go shop/shop_test.go::TestA", rule.TestPassed},
		"a case":                            {"shop/shop_test.go TestTable/no page", rule.TestPassed},
		"a table with a skipped case":       {"shop/shop_test.go TestTable", rule.TestSkipped},
		"no such case":                      {"shop/shop_test.go TestTable/other", rule.TestMissing},
		"skipped":                           {"shop/shop_test.go TestOff", rule.TestSkipped},
		"failed":                            {"shop/shop_test.go TestBad", rule.TestFailed},
		"there, but did not run":            {"shop/shop_test.go TestGone", rule.TestMissing},
		"no such test":                      {"shop/shop_test.go TestNever", rule.TestMissing},
		"a part of a name":                  {"shop/shop_test.go Test", rule.TestMissing},
		"no test, but a helper":             {"shop/shop_test.go helper", rule.TestMissing},
		"no name":                           {"shop/shop_test.go", rule.TestMissing},
		"no such file":                      {"shop/other_test.go TestA", rule.TestMissing},
		"in another file":                   {"shop/x_linux_test.go TestA", rule.TestMissing},
		"outside":                           {"../shop/shop_test.go TestA", rule.TestMissing},
		"another module, which did not run": {"gen/gen_test.go TestA", rule.TestMissing},
		"two that could be meant":           {"shop/x_darwin_test.go TestSystem", rule.TestUnclear},
		"a file that cannot be read":        {"shop/broken_test.go TestA", rule.TestUnclear},
		"another language":                  {"tests/a.test.ts a", rule.TestUnclear},
		"no test file":                      {"README.md TestA", rule.TestUnclear},
		"python":                            {"tests/test_x.py test_a", rule.TestPassed},
		"python: a case":                    {"tests/test_x.py test_a[2]", rule.TestPassed},
		"python: a class":                   {"tests/test_x.py TestShop::test_b", rule.TestPassed},
		"python: as Python writes it":       {"tests/test_x.py TestShop.test_b", rule.TestPassed},
		"python: a method alone":            {"tests/test_x.py test_b", rule.TestMissing},
		"python: the one further inside":    {"api/tests/test_x.py test_a", rule.TestFailed},
		"python: two that could be meant":   {"api/a/test_y.py test_a", rule.TestUnclear},
	} {
		plan := planned()
		plan.Criteria = []artifact.PlanCriterion{{Criterion: 1, Tests: refs(test.test)}}
		result, found := w.criteria(commit, ran, Work{Type: "small_feature", Criteria: []int{1}, Texts: map[int]string{1: "It works"}, Plan: plan})
		c := found.Criteria[0]
		require.Equal(t, test.result, c.Tests[0].Result, "%s: %+v", name, c)
		require.Equal(t, test.result == rule.TestPassed, c.Shown, name)
		require.Equal(t, c.Shown, c.Tests[0].Why == "" && c.Why == "", name)
		require.Equal(t, "It works", c.Text)
		require.Equal(t, map[bool]Outcome{true: Passed, false: Warned}[c.Shown], result.Outcome, name)
		require.True(t, result.Outcome.Good(), "it never stops a change")
	}

	plan := planned()
	plan.Criteria = []artifact.PlanCriterion{{Criterion: 1, Tests: refs("shop/shop_test.go TestA", "shop/shop_test.go TestTable/no_page")}}
	_, found := w.criteria(commit, ran, Work{Type: "bug_fix", Criteria: []int{1}, Plan: plan})
	require.False(t, found.Criteria[0].Tests[0].OnMain)
	require.True(t, found.Criteria[0].Tests[1].OnMain)
	plan.Criteria[0].Tests = append(plan.Criteria[0].Tests, refs("shop/shop_test.go TestOff")...)
	_, found = w.criteria(commit, ran, Work{Type: "bug_fix", Criteria: []int{1}, Plan: plan})
	require.False(t, found.Criteria[0].Shown, "one that did not pass is enough")
}

// TestCriteria: every criterion of the item is in the result, whatever the plan
// says.
func TestCriteria(t *testing.T) {
	w := newWorld(t)
	commit := w.commit(map[string]string{"go.mod": "module x\n", "a_test.go": "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"})
	ran := ranWith(environment.Outcomes{"x.TestA": didPass})
	good := planned()
	good.Criteria = []artifact.PlanCriterion{
		{Criterion: 0, NotShown: "x"}, {Criterion: 1, Tests: refs("a_test.go TestA")}, {Criterion: 2, NotShown: "Only a person\ncan see it"},
		{Criterion: 4, Tests: []artifact.TestRef{}}, {Criterion: 9, Tests: refs("a_test.go TestA")},
	}
	work := Work{Type: "small_feature", Criteria: []int{1, 2, 3, 4}, Plan: good}
	result, found := w.criteria(commit, ran, work)
	require.Equal(t, Warned, result.Outcome)
	require.Equal(t, []int{9}, found.Unknown)
	require.Contains(t, strings.Join(result.NotChecked, "\n"), "does not have: 9.")
	require.Len(t, found.Criteria, 4)
	for i, shown := range []bool{true, false, false, false} {
		require.Equal(t, i+1, found.Criteria[i].Number)
		require.Equal(t, shown, found.Criteria[i].Shown)
		require.Equal(t, shown, found.Criteria[i].Why == "")
	}
	require.Equal(t, "Only a person\ncan see it", found.Criteria[1].Said)
	require.NotContains(t, result.Summary, "Only a person", "the summary has no words of the agent")
	with, without := CriteriaByTest(result.Summary)
	require.Equal(t, "1", with)
	require.Equal(t, "2, 3, 4", without)

	for name, change := range map[string]func(*Work){
		"no plan":           func(w *Work) { w.Plan = nil },
		"a wrong plan":      func(w *Work) { w.Plan.Problem = "x" },
		"not about changes": func(w *Work) { w.Plan.End = artifact.EndQuestion },
	} {
		w2, plan := work, *good
		w2.Plan = &plan
		change(&w2)
		result, found = w.criteria(commit, ran, w2)
		require.Equal(t, Warned, result.Outcome, name)
		require.False(t, slices.ContainsFunc(found.Criteria, func(c rule.Criterion) bool { return c.Shown }), name)
		_, without = CriteriaByTest(result.Summary)
		require.Equal(t, "1, 2, 3, 4", without, name)
	}

	work.Criteria = []int{1}
	result, _ = w.criteria(commit, ran, work)
	require.Equal(t, Passed, result.Outcome)
	with, without = CriteriaByTest(result.Summary)
	require.Equal(t, []string{"1", ""}, []string{with, without})

	work.Type = ""
	result, _ = w.criteria(commit, ran, work)
	require.Contains(t, strings.Join(result.NotChecked, "\n"), "has no release now")
	result, _ = w.criteria(commit, ran, Work{})
	require.Equal(t, Passed, result.Outcome, "an item without criteria")
	for _, text := range []string{result.Summary, "", "x", shownByTests + "1, [x](https://a)" + notByTests + "2."} {
		with, without = CriteriaByTest(text)
		require.Empty(t, with+without, text)
	}
}

// TestManyClaims: a plan can name very many tests, and tests can have odd names.
func TestManyClaims(t *testing.T) {
	w := newWorld(t)
	commit := w.commit(map[string]string{"go.mod": "module x\n", "a_test.go": "package x\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"})
	outcomes := environment.Outcomes{"x.TestA": didPass, strings.Repeat("/", maxNames): didPass}
	for i := range 20000 {
		outcomes["x.TestA/"+strings.Repeat("[", i%40)+string(rune('a'+i%26))] = didPass
	}
	work := Work{Type: "bug_fix", Plan: planned()}
	for i := range 100 {
		c := artifact.PlanCriterion{Criterion: i + 1}
		for range 200 {
			c.Tests = append(c.Tests, artifact.TestRef{File: "a_test.go", Name: "TestA"})
		}
		work.Criteria, work.Plan.Criteria = append(work.Criteria, i+1), append(work.Plan.Criteria, c)
	}
	result, _ := w.criteria(commit, ranWith(outcomes), work)
	require.Equal(t, Passed, result.Outcome)
}
