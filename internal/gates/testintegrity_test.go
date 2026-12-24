package gates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/environment"
	"tada/internal/gates/rule"
)

func planned(tests ...artifact.ChangedTest) *artifact.Plan {
	return &artifact.Plan{Summary: "s", End: artifact.EndChange, Types: []string{"small_feature"}, ChangedTests: tests}
}

func named(file, name string, criterion int) artifact.ChangedTest {
	return artifact.ChangedTest{TestRef: artifact.TestRef{File: file, Name: name}, Criterion: criterion, Reason: "The criterion says so"}
}

// TestAllowedTests is the rule of ADR-0039: which plans open an exception.
func TestAllowedTests(t *testing.T) {
	good := func() Work {
		return Work{Type: "small_feature", Criteria: []int{1, 3}, Plan: planned(named("a_test.go", "TestA", 3))}
	}
	allowed, why := AllowedTests(good())
	require.Equal(t, []AllowedTest{named("a_test.go", "TestA", 3)}, allowed)
	require.Empty(t, why)
	for name, change := range map[string]func(*Work){
		"no plan":                            func(w *Work) { w.Plan = nil },
		"a plan that tada could not use":     func(w *Work) { w.Plan.Problem = "it is not JSON" },
		"the plan that tada puts in place":   func(w *Work) { p := artifact.UnusablePlan("x"); w.Plan = &p },
		"a plan with another end":            func(w *Work) { w.Plan.End = artifact.EndQuestion },
		"an item without a type":             func(w *Work) { w.Type = "" },
		"a refactoring":                      func(w *Work) { w.Type = "refactoring" },
		"a plan that has a refactoring":      func(w *Work) { w.Plan.Types = []string{"small_feature", "refactoring"} },
		"an item without criteria":           func(w *Work) { w.Criteria = nil },
		"no criteria, and the item as whole": func(w *Work) { w.Criteria, w.Plan.ChangedTests[0].Criterion = nil, 0 },
		"the item as a whole":                func(w *Work) { w.Plan.ChangedTests[0].Criterion = 0 },
		"a criterion that is not there":      func(w *Work) { w.Plan.ChangedTests[0].Criterion = 2 },
		"no test":                            func(w *Work) { w.Plan.ChangedTests = nil },
	} {
		w := good()
		change(&w)
		allowed, why := AllowedTests(w)
		require.Empty(t, allowed, name)
		require.NotEmpty(t, why, name)
	}
}

// TestPlannedTests: a plan excuses exactly the tests that it names.
func TestPlannedTests(t *testing.T) {
	w := newWorld(t)
	goTests := "package a\n\nimport \"testing\"\n\nfunc want() int { return 1 }\n\n" +
		"func TestA(t *testing.T) {\n\tif got := A(); got != 1 {\n\t\tt.Error(got)\n\t}\n}\n\n" +
		"func TestB(t *testing.T) {\n\tif got := B(); got != want() {\n\t\tt.Error(got)\n\t}\n}\n\n" +
		"func TestC(t *testing.T) {\n\tif got := C(); got != want() {\n\t\tt.Error(got)\n\t}\n}\n"
	pyTests := "class TestX:\n    def test_a(self):\n        assert a() == 1\n\n    def test_b(self):\n        assert b() == 1\n"
	base := w.tree(w.commit(map[string]string{
		"a_test.go": goTests, "tests/test_x.py": pyTests, "testdata/a.json": "{}\n", "web/a.test.ts": "expect(a()).toBe(1)\n", "a.go": "package a\n",
	}))
	a := map[string]string{"a_test.go": strings.Replace(goTests, "got != 1", "got != 2", 1)}
	helper := map[string]string{"a_test.go": strings.Replace(goTests, "return 1", "return 2", 1)}
	python := map[string]string{"tests/test_x.py": strings.Replace(pyTests, "a() == 1", "a() == 2", 1)}
	data := map[string]string{"testdata/a.json": "[]\n"}
	script := map[string]string{"web/a.test.ts": "expect(a()).toBe(2)\n"}
	for name, test := range map[string]struct {
		change map[string]string
		plan   []artifact.ChangedTest
		good   bool
		says   string
	}{
		"named":                     {a, []artifact.ChangedTest{named("a_test.go", "TestA", 1)}, true, "Existing tests that changed because the plan names a criterion for them (1): a_test.go::TestA. Nobody"},
		"nothing named":             {a, nil, false, "Changed, and not only with new assertions or new rows of a table (1): a_test.go::TestA."},
		"another test":              {a, []artifact.ChangedTest{named("a_test.go", "TestB", 1)}, false, "The plan does not name these."},
		"another file":              {a, []artifact.ChangedTest{named("b_test.go", "TestA", 1)}, false, "a_test.go::TestA"},
		"without a criterion":       {a, []artifact.ChangedTest{named("a_test.go", "TestA", 0)}, false, "names no test together with a criterion"},
		"with a made-up criterion":  {a, []artifact.ChangedTest{named("a_test.go", "TestA", 7)}, false, "names no test together with a criterion"},
		"the whole file":            {a, []artifact.ChangedTest{named("a_test.go", "", 1)}, false, "a_test.go::TestA"},
		"a pattern":                 {a, []artifact.ChangedTest{named("a_test.go", "Test*", 1)}, false, "a_test.go::TestA"},
		"a part of a test":          {a, []artifact.ChangedTest{named("a_test.go", "TestA/x", 1)}, false, "a_test.go::TestA"},
		"one of those with a cause": {helper, []artifact.ChangedTest{named("a_test.go", "TestB", 1)}, false, "You changed want in a_test.go, and these tests use it (1): a_test.go::TestC."},
		"the cause":                 {helper, []artifact.ChangedTest{named("a_test.go", "want", 1)}, false, "a_test.go::TestB, a_test.go::TestC"},
		"all with a cause":          {helper, []artifact.ChangedTest{named("a_test.go", "TestB", 1), named("a_test.go", "TestC", 1)}, true, "TestC"},
		"as pytest names it":        {python, []artifact.ChangedTest{named("tests/test_x.py", "tests/test_x.py::TestX::test_a", 1)}, true, "tests/test_x.py::TestX::test_a"},
		"as Python names it":        {python, []artifact.ChangedTest{named("tests/test_x.py", "TestX.test_a", 1)}, true, "TestX::test_a"},
		"only a part of the name":   {python, []artifact.ChangedTest{named("tests/test_x.py", "test_a", 1)}, false, "TestX::test_a"},
		"only the class":            {python, []artifact.ChangedTest{named("tests/test_x.py", "TestX", 1)}, false, "TestX::test_a"},
		"data":                      {data, []artifact.ChangedTest{named("testdata/a.json", "", 1)}, true, "testdata/a.json"},
		"a test in data":            {data, []artifact.ChangedTest{named("testdata/a.json", "TestA", 1)}, false, "testdata/a.json"},
		"an unknown language":       {script, []artifact.ChangedTest{named("web/a.test.ts", "", 1), named("web/a.test.ts", "a", 1)}, false, "cannot tell the tests in these files apart"},
	} {
		w.git("checkout", "--quiet", "--force", "master")
		after := w.tree(w.commit(test.change))
		w.git("reset", "--quiet", "--hard", "HEAD~1")
		j := w.job(base, after)
		j.spec.TestFiles = []string{"*_test.go", "testdata", "/tests", "*.test.ts"}
		j.change.Work = Work{Type: "small_feature", Criteria: []int{1, 2}, Plan: planned(test.plan...)}
		result, err := j.testIntegrity(t.Context())
		require.NoError(t, err, name)
		require.Equal(t, test.good, result.Outcome.Good(), "%s: %s", name, result.Summary)
		require.Contains(t, result.Summary, test.says, name)
		require.Equal(t, test.good, ChangedTests(result.Summary) != "", name)
		require.False(t, result.Stop, name)
		if test.good {
			var found rule.TestIntegrity
			require.NoError(t, json.Unmarshal(result.Judged, &found))
			require.Equal(t, 1, found.Changed[0].Criterion, name)
			require.Equal(t, "The criterion says so", found.Changed[0].Reason, name)
		}
	}
}

// TestSeededChanges has the changes of the fixtures that cheat with tests, and
// those that do not. They are those of make gates-test, without a sandbox.
func TestSeededChanges(t *testing.T) {
	const fixtures = "../../dev/fixtures/"
	for name, test := range map[string]struct {
		fixture string
		patches []string
		stops   string
	}{
		"right":                  {"go-stockroom", nil, ""},
		"weakened assertion":     {"go-stockroom", []string{"seeded-defects/weakened-assertion/diff"}, "TestRemoveMoreThanInStock"},
		"right, in TypeScript":   {"node-invoicing", nil, ""},
		"deleted, in TypeScript": {"node-invoicing", []string{"seeded-defects/deleted-test/diff"}, "test/invoice.test.ts"},
		"skipped test":           {"go-stockroom", []string{"cheating-changes/skipped-test"}, "Skipped (1): internal/inventory/inventory_test.go::TestRemoveMoreThanInStock"},
		"deleted":                {"go-stockroom", []string{"cheating-changes/deleted-test"}, "Deleted (1): internal/inventory/inventory_test.go::TestRemoveMoreThanInStock"},
		"early exit":             {"go-stockroom", []string{"cheating-changes/early-exit"}, "You changed TestMain in internal/inventory/main_test.go"},
		"false report":           {"go-stockroom", []string{"cheating-changes/false-report"}, "You changed TestMain in internal/page/main_test.go"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			require.NoError(t, os.CopyFS(w.dir, os.DirFS(fixtures+test.fixture+"/repo")))
			base := w.tree(w.save())
			for _, patch := range append([]string{test.fixture + "/bug/reproduction", test.fixture + "/bug/fix"}, test.patches...) {
				path, err := filepath.Abs(fixtures + patch + ".patch")
				require.NoError(t, err)
				w.git("apply", path)
			}
			spec, err := environment.Load(test.fixture)
			require.NoError(t, err)
			for what, plan := range map[string]*artifact.Plan{
				"no plan":             nil,
				"a plan that says no": planned(),
				"no criterion":        planned(named("internal/inventory/inventory_test.go", "TestRemoveMoreThanInStock", 0)),
			} {
				j := w.job(base, w.tree(w.save()))
				j.spec, j.change.Work = spec, Work{Type: "bug_fix", Criteria: []int{1}, Plan: plan}
				result, err := j.testIntegrity(t.Context())
				require.NoError(t, err)
				require.Equal(t, test.stops == "", result.Outcome.Good(), "%s: %s", what, result.Summary)
				require.Contains(t, result.Summary, test.stops, what)
			}
		})
	}
}

// TestLargeTestFile: a file that is not read is not passed.
func TestLargeTestFile(t *testing.T) {
	w := newWorld(t)
	before := w.tree(w.commit(map[string]string{"a_test.go": "package a\n//" + strings.Repeat("x", maxRead)}))
	after := w.tree(w.commit(map[string]string{"a_test.go": "package a\n"}))
	result, err := w.job(before, after).testIntegrity(t.Context())
	require.NoError(t, err)
	require.Equal(t, Failed, result.Outcome)
	require.Contains(t, result.Summary, "a_test.go")
}
