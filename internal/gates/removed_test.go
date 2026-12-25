package gates

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/environment"
	"tada/internal/gates/rule"
)

// TestRemovedTests goes through the ways to pass a missing test off as one that
// the change may remove. The rule of the gate tests judges each.
func TestRemovedTests(t *testing.T) {
	w := newWorld(t)
	const (
		file, id   = "shop/shop_test.go", "example.com/x/shop."
		priceTest  = "func TestPrice(t *testing.T) {\n\tif got := Price(1); got != 10 {\n\t\tt.Error(got)\n\t}\n}\n\n"
		python, py = "api/a/test_y.py", "def test_old():\n    assert 1 == 1\n"
	)
	start := map[string]string{
		"go.mod": "module example.com/x\n", "shop/shop.go": shopCode, file: shopTest,
		python: py + "\n\ndef test_stays():\n    assert 2 == 2\n", "api/b/test_y.py": "def test_other():\n    assert 3 == 3\n",
	}
	base := w.commit(start)
	without := strings.Replace(shopTest, priceTest, "", 1)
	require.NotEqual(t, shopTest, without)
	gone := map[string]string{file: without}
	all := []string{id + "TestPrice", id + "TestPrice/one", id + "TestOther", "test_y.test_old", "test_y.test_stays", "test_y.test_other"}
	plan := func(names ...artifact.ChangedTest) Work {
		return Work{Type: "small_feature", Criteria: []int{1}, Plan: planned(names...)}
	}
	price := plan(named(file, "TestPrice", 1))
	refactoring := plan(named(file, "TestPrice", 1))
	refactoring.Type = "refactoring"
	untyped := plan(named(file, "TestPrice", 1))
	untyped.Type = ""

	for name, test := range map[string]struct {
		change map[string]string
		work   Work
		silent []string // are not in the report
		good   bool
	}{
		"allowed":                             {gone, price, []string{id + "TestPrice", id + "TestPrice/one"}, true},
		"allowed in Python":                   {map[string]string{python: "def test_stays():\n    assert 2 == 2\n"}, plan(named(python, "test_old", 1)), []string{"test_y.test_old"}, true},
		"not in the plan":                     {gone, plan(named(file, "TestOther", 1)), []string{id + "TestPrice"}, false},
		"no plan":                             {gone, Work{Type: "small_feature", Criteria: []int{1}}, []string{id + "TestPrice"}, false},
		"for the whole item":                  {gone, plan(named(file, "TestPrice", 0)), []string{id + "TestPrice"}, false},
		"for a criterion that is not there":   {gone, plan(named(file, "TestPrice", 7)), []string{id + "TestPrice"}, false},
		"the file and not the test":           {gone, plan(named(file, "", 1)), []string{id + "TestPrice"}, false},
		"in a refactoring":                    {gone, refactoring, []string{id + "TestPrice"}, false},
		"no type":                             {gone, untyped, []string{id + "TestPrice"}, false},
		"another name":                        {map[string]string{file: strings.Replace(shopTest, "TestPrice", "TestCost", 1)}, price, []string{id + "TestPrice"}, false},
		"skipped":                             {map[string]string{file: strings.Replace(shopTest, "{\n", "{\n\tt.Skip()\n", 1)}, price, []string{id + "TestPrice"}, false},
		"for another system":                  {map[string]string{file: without, "shop/a_windows_test.go": "package shop\n\nimport \"testing\"\n\n" + priceTest}, price, []string{id + "TestPrice"}, false},
		"still there, and ends early":         {map[string]string{"shop/shop.go": shopCode + "\nfunc init() { os.Exit(0) }\n"}, price, []string{id + "TestPrice"}, false},
		"another one is missing too":          {gone, price, []string{id + "TestPrice", id + "TestOther"}, false},
		"another one with this name is there": {map[string]string{python: "def test_stays():\n    assert 2 == 2\n", "api/b/test_y.py": "def test_old():\n    assert 4 == 4\n"}, plan(named(python, "test_old", 1)), []string{"test_y.test_old"}, false},
		"another file cannot be read":         {map[string]string{python: "def test_stays():\n    assert 2 == 2\n", "api/b/test_y.py": "def ("}, plan(named(python, "test_old", 1)), []string{"test_y.test_old"}, false},
	} {
		w.git("checkout", "--quiet", "--force", base)
		w.git("clean", "-fdq")
		j := w.job(w.tree(base), w.tree(w.commit(test.change)))
		j.plan, j.change.Work = forAll(t), test.work
		removed, may, err := j.removedTests(t.Context())
		require.NoError(t, err, name)
		main, outcomes := BaselineTests{Tests: map[string][]environment.Outcome{}}, environment.Outcomes{}
		for _, one := range all {
			main.Tests[one] = []environment.Outcome{didPass}
			if !slices.Contains(test.silent, one) {
				outcomes[one] = didPass
			}
		}
		comparison := compare(main, outcomes, 0, nil, may)
		var result Result
		require.NoError(t, j.judge(Tests, &result, rule.Tests{Comparisons: []Comparison{comparison}, Removed: removed}, problemsOf(comparison), "good"), name)
		require.Equal(t, test.good, result.Outcome.Good(), "%s: %s", name, result.Summary)
		if test.good {
			require.Equal(t, test.silent, comparison.LeftOut, name)
			require.Len(t, removed, 1, name)
			require.Equal(t, 1, removed[0].Criterion)
			require.Equal(t, "The criterion says so", removed[0].Reason)
			require.Contains(t, string(result.Judged), `"removed":[{`)
		}
	}
}
