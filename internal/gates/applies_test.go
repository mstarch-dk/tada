package gates

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/gates/integrity"
	"tada/internal/gates/rule"
	"tada/internal/language/languages"
)

// always apply, whatever the work is.
var always = []Gate{ChangedFiles, Secrets, Dependencies, TestIntegrity, Build, Lint, Tests, ExistingTests}

func TestTypes(t *testing.T) {
	require.Equal(t, backlog.Works(), rule.Types, "a rule can name the types of the backlog, and no other")
}

// TestApplying has the gates of the shipped definitions for each type of work.
func TestApplying(t *testing.T) {
	plan := forAll(t)
	extra := map[string][]Gate{
		"bug_fix": {Reproduction}, "small_feature": {ChangedLines}, "test_addition": {OnlyTests}, "refactoring": {UnchangedTests},
	}
	applied := func(w Work) []Gate {
		chosen, not := plan.applying(w, rule.Paths{Changed: 3, Tests: 1, Code: 2, Packages: 1})
		all := slices.Concat(chosen.Stages()...)
		require.Equal(t, len(slices.Concat(plan.Stages()...)), len(all)+len(not))
		for _, n := range not {
			require.NotContains(t, all, n.Gate)
			if n.Gate == Criteria {
				require.Empty(t, w.Criteria, "every item with criteria gets this gate")
				continue
			}
			require.Contains(t, n.When, "work.type")
			require.Contains(t, n.Why, "The item is a "+w.Type)
			require.Contains(t, n.Why, "3 files: 1 of the tests, 2 others, and 1 of these name packages")
		}
		return all
	}
	for _, name := range rule.Types {
		require.ElementsMatch(t, slices.Concat(always, extra[name]), applied(Work{Type: name}), name)

		// A plan adds gates, and takes none away. Whatever it says, what the type
		// asks for stays.
		for _, types := range [][]string{nil, {"bug_fix"}, {"small_feature"}, {"test_addition"}, {"refactoring"}, {"test_addition", "small_feature"}, {"other"}, {"none' || false"}, rule.Types} {
			w := Work{Type: name, Criteria: []int{1}, Plan: planned()}
			w.Plan.Types = types
			require.Subset(t, applied(w), slices.Concat(always, extra[name]), "%s with a plan for %v", name, types)
		}
	}
	with := func(types ...string) []Gate {
		return applied(Work{Type: "visual_design", Plan: &artifact.Plan{End: artifact.EndChange, Types: types}})
	}
	require.ElementsMatch(t, slices.Concat(always, []Gate{Reproduction, ChangedLines, UnchangedTests}), with("refactoring", "bug_fix", "small_feature"))
	require.ElementsMatch(t, slices.Concat(always, []Gate{OnlyTests}), with("test_addition"))
	require.ElementsMatch(t, slices.Concat(always, []Gate{Reproduction}), with("test_addition", "bug_fix"), "a fix also adds tests")

	// Nobody has confirmed the type, so nobody knows what can be left out.
	chosen, not := plan.applying(Work{Plan: planned()}, rule.Paths{})
	require.Equal(t, plan.Stages(), chosen.Stages())
	require.Empty(t, not)

	// A plan that tada cannot use says nothing.
	broken := planned()
	broken.Types, broken.Problem = []string{"bug_fix"}, "x"
	require.ElementsMatch(t, slices.Concat(always, extra["test_addition"]), applied(Work{Type: "test_addition", Plan: broken}))

	// A bug fix keeps every gate that it had.
	phase1, err := Phase1()
	require.NoError(t, err)
	chosen, not = phase1.applying(Work{Type: "bug_fix"}, rule.Paths{})
	require.Equal(t, All, slices.Concat(chosen.Stages()...))
	require.Empty(t, not)
}

func TestWhen(t *testing.T) {
	made := func(when, check string, stages ...[]string) (*Plan, error) {
		gates := shipped(t)
		gate := gates[check]
		gate.When = when
		gates[check] = gate
		return NewPlan(stages, gates)
	}
	files := []string{"changed_files"}
	// A rule that ends with an error leaves nothing out.
	plan, err := made("1 / paths.packages == 1", "secrets", files, []string{"secrets"})
	require.NoError(t, err)
	chosen, not := plan.applying(Work{Type: "bug_fix"}, rule.Paths{})
	require.Equal(t, plan.Stages(), chosen.Stages())
	require.Empty(t, not)
	// A stage without a gate is not there.
	chosen, not = plan.applying(Work{Type: "bug_fix"}, rule.Paths{Packages: 2})
	require.Equal(t, [][]Gate{{ChangedFiles}}, chosen.Stages())
	require.Len(t, not, 1)
	require.Equal(t, NotApplied{
		Gate: Secrets, When: "1 / paths.packages == 1",
		Why: "The item is a bug_fix without acceptance criteria. The plan of the agent names no type. The change has 0 files: 0 of the tests, 0 others, and 2 of these name packages.",
	}, not[0])

	_, err = made("work.type == 'bugfix'", "secrets", files, []string{"secrets"})
	require.ErrorContains(t, err, "the rule when of the gate secrets: no type of work")
	// Others would run without what they need.
	_, err = made("paths.code > 0", "changed_files", files)
	require.ErrorContains(t, err, "can have no when")
	_, err = made("paths.code > 0", "lint", files, []string{"build", "lint", "tests"})
	require.ErrorContains(t, err, "can have no when")
}

// onFailure is a plan in which a gate has another on_failure.
func onFailure(t *testing.T, gate, what string, stages ...[]string) (*Plan, error) {
	t.Helper()
	gates := shipped(t)
	changed := gates[gate]
	changed.OnFailure = what
	gates[gate] = changed
	return NewPlan(stages, gates)
}

// everyStage has the nine gates.
var everyStage = [][]string{{"changed_files"}, {"secrets", "dependencies", "test_integrity"}, {"build", "lint", "tests"}, {"reproduction", "existing_tests"}}

// TestFloor: no definition can loosen the checks that always block.
func TestFloor(t *testing.T) {
	for _, gate := range All {
		for _, what := range []string{definition.Warn, definition.Person} {
			_, err := onFailure(t, string(gate), what, everyStage...)
			if slices.Contains([]Gate{ChangedFiles, Secrets, Dependencies, Build, Tests}, gate) {
				require.ErrorContains(t, err, "always blocks", "%s %s", gate, what)
				require.True(t, Blocks(string(gate)))
			} else {
				require.NoError(t, err, "%s %s", gate, what)
				require.False(t, Blocks(string(gate)))
			}
		}
	}
	// Another name does not help.
	gates := shipped(t)
	gates["leaks"] = definition.Gate{Name: "leaks", Check: "secrets", Pass: "true", OnFailure: definition.Person}
	_, err := NewPlan([][]string{{"changed_files"}, {"leaks"}}, gates)
	require.ErrorContains(t, err, "always blocks")
}

// TestForPerson: the gate stays failed, and only the last try goes on after it.
func TestForPerson(t *testing.T) {
	plan, err := Phase1()
	require.NoError(t, err)
	var person []Gate
	for _, name := range All {
		if plan.gates[string(name)].person {
			person = append(person, name)
		}
	}
	require.ElementsMatch(t, []Gate{Lint, TestIntegrity, ExistingTests, Reproduction}, person)

	var stopped Result
	require.NoError(t, (&job{plan: plan}).judge(Lint, &stopped, rule.Commands{Commands: []rule.Command{{ExitCode: 1}}}, []string{"x"}, ""))
	require.Equal(t, Failed, stopped.Outcome)
	require.True(t, stopped.ForPerson)
	require.True(t, Report{Results: []Result{stopped}}.Handoff().Results[0].ForPerson)
	require.False(t, (&job{}).goesOn(stopped))
	require.True(t, (&job{change: Change{Last: true}}).goesOn(stopped))
	require.False(t, (&job{change: Change{Last: true}}).goesOn(Result{Outcome: Failed}))

	report := Report{Gates: All}
	for _, gate := range All {
		report.Results = append(report.Results, Result{Gate: gate, Outcome: Passed})
	}
	require.Empty(t, report.Open())
	at := func(gate Gate) *Result { return &report.Results[slices.Index(All, gate)] }
	*at(Lint) = Result{Gate: Lint, Outcome: Failed, ForPerson: true}
	require.Equal(t, []Gate{Lint}, report.Open())
	require.False(t, report.Passed(), "nothing takes it for passed")
	at(Tests).Outcome = Failed
	require.Empty(t, report.Open(), "another gate failed too")
	report.Results = report.Results[:len(All)-1]
	at(Tests).Outcome = Passed
	require.Empty(t, report.Open(), "a gate did not run")
}

// TestLintOnMain: findings that main has are no reason to refuse a change.
func TestLintOnMain(t *testing.T) {
	plan, err := Phase1()
	require.NoError(t, err)
	j := &job{plan: plan, baseline: Baseline{LintFailed: []string{"old"}}}
	for _, test := range []struct {
		commands []Command
		want     Outcome
	}{
		{[]Command{{Run: "old", ExitCode: 1}, {Run: "new"}}, Passed},
		{[]Command{{Run: "old", ExitCode: 1}, {Run: "new", ExitCode: 1}}, Failed},
	} {
		var result Result
		require.NoError(t, j.judge(Lint, &result, j.linted(test.commands), nil, "good"))
		require.Equal(t, test.want, result.Outcome)
	}
}

// TestWarn: a gate that only warns stops nothing, and hides nothing.
func TestWarn(t *testing.T) {
	plan, err := onFailure(t, "test_integrity", definition.Warn, []string{"changed_files"}, []string{"test_integrity"})
	require.NoError(t, err)
	result := Result{Stop: true}
	require.NoError(t, (&job{plan: plan}).judge(TestIntegrity, &result, rule.TestIntegrity{Unreadable: []string{"x"}}, []string{"Look at this."}, "good"))
	require.Equal(t, Warned, result.Outcome)
	require.Equal(t, "Look at this.", result.Summary)
	require.False(t, result.Stop)
	require.False(t, result.ForPerson)
	report := Report{Gates: []Gate{TestIntegrity}, Results: []Result{result}}
	require.True(t, report.Passed())
	require.Equal(t, Continue, report.Decide(MaxTries))
	require.Empty(t, report.Feedback())
	require.Equal(t, artifact.GateResult{Gate: "test_integrity", Outcome: "warned", Summary: "Look at this.", NotChecked: []string{}}, report.Handoff().Results[0])

	var warn []string
	for name, gate := range shipped(t) {
		if gate.OnFailure == definition.Warn {
			warn = append(warn, name)
		}
	}
	require.ElementsMatch(t, []string{"changed_lines", "only_tests", "criteria"}, warn)
}

func (w world) result(check func(*job) (Result, error), before, after string, work Work) Result {
	w.t.Helper()
	j := w.job(w.tree(before), w.tree(after))
	j.plan, j.change.Work = forAll(w.t), work
	result, err := check(j)
	require.NoError(w.t, err)
	repeated := j.of(result.Check)
	require.Empty(w.t, repeated)
	return result
}

func TestChangedLines(t *testing.T) {
	w := newWorld(t)
	lines := func(n int) string { return strings.Repeat("x\n", n) }
	const mark = "// Code generated by x. DO NOT EDIT.\n"
	base := w.commit(map[string]string{"a.go": "a\nb\nc\n", "gen.go": mark, "old name.txt": "1\n2\n"})
	count := func(j *job) (Result, error) { return j.changedLines(t.Context()) }
	for name, test := range map[string]struct {
		change map[string]string
		good   bool
		says   string
	}{
		"small":                      {map[string]string{"a.go": "a\nB\nc\n"}, true, "2 added and removed lines"},
		"400":                        {map[string]string{"new.go": lines(400)}, true, "400 added"},
		"401":                        {map[string]string{"new.go": lines(401)}, false, "401 added"},
		"two files, one is gone":     {map[string]string{"new.go": lines(399), "old name.txt": ""}, false, "401 added"},
		"tests do not count":         {map[string]string{"a_test.go": lines(1000), "a.go": "a\n"}, true, "2 added"},
		"a lock file does not count": {map[string]string{"web/pnpm-lock.yaml": lines(1000)}, true, "0 added"},
		"generated code":             {map[string]string{"gen.go": mark + lines(1000)}, true, "0 added"},
		"a mark of the change":       {map[string]string{"new.go": mark + lines(1000)}, false, "1001 added"},
		"hidden by an attribute":     {map[string]string{".gitattributes": "* -diff\n", "new.go": lines(400)}, false, "401 added"},
		"called binary":              {map[string]string{"new.go": "\x00\n" + lines(400)}, false, "401 added"},
		"content like a patch":       {map[string]string{"new.go": "@@ -1,900 +1,900 @@\n"}, true, "1 added"},
		"names like patterns":        {map[string]string{"*.go": "a\n", "a\n@@ -1,900 +1,900 @@": "a\n"}, true, "2 added"},
	} {
		w.git("checkout", "--quiet", "--force", base)
		result := w.result(count, base, w.commit(test.change), Work{})
		require.Equal(t, map[bool]Outcome{true: Passed, false: Warned}[test.good], result.Outcome, "%s: %s", name, result.Summary)
		require.Contains(t, result.Summary, test.says, name)
		require.False(t, result.Stop, name)
	}
}

func TestOnlyTests(t *testing.T) {
	w := newWorld(t)
	base := w.commit(map[string]string{"a.go": "a\n", "a_test.go": "a\n"})
	check := func(j *job) (Result, error) { return j.onlyTests(t.Context()) }
	for name, test := range map[string]struct {
		change map[string]string
		good   bool
		says   string
	}{
		"a new test":            {map[string]string{"b_test.go": "b\n"}, true, "1 changed files"},
		"code too":              {map[string]string{"b_test.go": "b\n", "a.go": "b\n"}, false, "which are none: a.go."},
		"nothing but a removal": {map[string]string{"a.go": ""}, false, "The change has no test."},
	} {
		w.git("checkout", "--quiet", "--force", base)
		result := w.result(check, base, w.commit(test.change), Work{})
		require.Equal(t, map[bool]Outcome{true: Passed, false: Warned}[test.good], result.Outcome, name)
		require.Contains(t, result.Summary, test.says, name)
	}
}

const (
	shopCode = "package shop\n\nfunc Price(n int) int { return 10 * n }\n\nfunc Other() int { return 1 }\n"
	shopTest = "package shop\n\nimport \"testing\"\n\nfunc TestPrice(t *testing.T) {\n\tif got := Price(1); got != 10 {\n\t\tt.Error(got)\n\t}\n}\n\n" +
		"func TestOther(t *testing.T) {\n\tif got := Other(); got != 1 {\n\t\tt.Error(got)\n\t}\n}\n"
)

// TestRenamed goes through the gates that know what a pure rename is.
func TestRenamed(t *testing.T) {
	w := newWorld(t)
	base := w.commit(map[string]string{"go.mod": "module example.com/x\n", "shop/shop.go": shopCode, "shop/shop_test.go": shopTest})
	renamed := func(text string) string { return strings.ReplaceAll(text, "Price(", "Cost(") }
	test := strings.Replace(renamed(shopTest), "TestCost", "TestPrice", 1)
	integrityOf := func(j *job) (Result, error) { return j.testIntegrity(t.Context()) }
	unchanged := func(j *job) (Result, error) { return j.unchangedTests(t.Context()) }
	names := []rule.Rename{{Old: "Price", New: "Cost", File: "shop/shop.go"}}

	good := w.commit(map[string]string{"shop/shop.go": renamed(shopCode), "shop/shop_test.go": test})
	for _, name := range rule.Types {
		for _, plan := range []*artifact.Plan{nil, planned()} {
			result := w.result(integrityOf, base, good, Work{Type: name, Criteria: []int{1}, Plan: plan})
			require.Equal(t, Passed, result.Outcome, "%s: %s", name, result.Summary)
			require.Equal(t, "(1): Price → Cost", Renames(result.Summary))
			require.Empty(t, ChangedTests(result.Summary))
			require.Contains(t, string(result.Judged), `"renames":[{"old":"Price","new":"Cost","file":"shop/shop.go"}]`)
			require.Equal(t, Passed, w.result(unchanged, base, good, Work{Type: name, Plan: plan}).Outcome)
		}
	}
	mainOf := func(commit string, work Work) mainTests {
		j := w.job(w.tree(base), w.tree(commit))
		j.change.Work = work
		tests, err := j.testsOfMain(t.Context())
		require.NoError(t, err)
		return tests
	}
	tests := mainOf(good, Work{Type: "refactoring"})
	require.Equal(t, test, *tests.files["shop/shop_test.go"].made)
	require.Equal(t, names, tests.renames)
	require.Nil(t, tests.leftOut)

	// Not in the product, so it is a change.
	w.git("checkout", "--quiet", "--force", base)
	bad := w.commit(map[string]string{"shop/shop_test.go": test})
	require.Equal(t, Failed, w.result(integrityOf, base, bad, Work{Type: "refactoring"}).Outcome)
	require.Empty(t, mainOf(bad, Work{Type: "refactoring"}).renames)

	// With another change, for which there is a plan.
	w.git("checkout", "--quiet", "--force", base)
	other := strings.Replace(test, "got != 1 {", "got != 2 {", 1)
	both := w.commit(map[string]string{"shop/shop.go": strings.Replace(renamed(shopCode), "return 1 ", "return 2 ", 1), "shop/shop_test.go": other})
	work := Work{Type: "small_feature", Criteria: []int{1}, Plan: planned(named("shop/shop_test.go", "TestOther", 1), named("shop/shop_test.go", "TestPrice", 1))}
	result := w.result(integrityOf, base, both, work)
	require.Equal(t, Passed, result.Outcome, result.Summary)
	require.Equal(t, "(1): shop/shop_test.go::TestOther", ChangedTests(result.Summary))
	require.Equal(t, "(1): Price → Cost", Renames(result.Summary))
	tests = mainOf(both, work)
	require.Equal(t, names, tests.renames)
	require.Len(t, tests.out, 1, "the plan also names a test that has nothing but the new name, and that one stays")
	require.Equal(t, rule.ChangedTest{File: "shop/shop_test.go", Name: "TestOther", How: integrity.Changed, Allowed: true, Criterion: 1, Reason: "The criterion says so"}, tests.out[0])
	left := *tests.files["shop/shop_test.go"].made
	require.Contains(t, left, "got := Cost(1); got != 10")
	require.NotContains(t, left, "TestOther")
	for name, out := range map[string]bool{
		"example.com/x/shop.TestOther": true, "example.com/x/shop.TestOther/a/b": true, "example.com/x/shop.TestPrice": false,
		"example.com/x/shop.TestOthers": false, "example.com/x.TestOther": false, "example.com/x/shop": false,
	} {
		require.Equal(t, out, tests.leftOut(name), name)
	}

	// Whatever a plan says, a refactoring leaves out nothing.
	for what, change := range map[string]func(*Work){
		"the item":     func(w *Work) { w.Type = "refactoring" },
		"the plan":     func(w *Work) { w.Plan.Types = []string{"refactoring"} },
		"no criterion": func(w *Work) { w.Criteria = nil },
		"no type":      func(w *Work) { w.Type = "" },
		"no plan":      func(w *Work) { w.Plan = nil },
	} {
		hostile := work
		plan := *work.Plan
		hostile.Plan = &plan
		change(&hostile)
		tests := mainOf(both, hostile)
		require.Empty(t, tests.out, what)
		require.Nil(t, tests.leftOut, what)
		require.Contains(t, *tests.files["shop/shop_test.go"].made, "TestOther", what)
	}
}

// TestUnchangedTests: a refactoring may not even add to a test.
func TestUnchangedTests(t *testing.T) {
	w := newWorld(t)
	base := w.commit(map[string]string{"shop/shop_test.go": shopTest, "web/a.test.ts": "expect(1)\n"})
	check := func(j *job) (Result, error) {
		j.spec.TestFiles = append(j.spec.TestFiles, "*.test.ts")
		return j.unchangedTests(t.Context())
	}
	for name, test := range map[string]struct {
		change map[string]string
		says   string
	}{
		"nothing":         {nil, ""},
		"a new test":      {map[string]string{"shop/new_test.go": "package shop\n"}, ""},
		"a new assertion": {map[string]string{"shop/shop_test.go": strings.Replace(shopTest, "\t\tt.Error(got)\n\t}\n}", "\t\tt.Error(got)\n\t}\n\tif Price(2) != 20 {\n\t\tt.Error(2)\n\t}\n}", 1)}, "These tests have more than on main (1): shop/shop_test.go::TestPrice."},
		"another value":   {map[string]string{"shop/shop_test.go": strings.Replace(shopTest, "10", "11", 1)}, "shop/shop_test.go::TestPrice"},
		"new lines":       {map[string]string{"web/a.test.ts": "expect(1)\nexpect(2)\n"}, "web/a.test.ts"},
	} {
		w.git("checkout", "--quiet", "--force", base)
		// The plan has no say in it.
		work := Work{Type: "small_feature", Criteria: []int{1}, Plan: planned(named("shop/shop_test.go", "TestPrice", 1))}
		result := w.result(check, base, w.commit(test.change), work)
		require.Equal(t, test.says == "", result.Outcome.Good(), "%s: %s", name, result.Summary)
		require.Contains(t, result.Summary, test.says, name)
	}
}

func TestReported(t *testing.T) {
	read := func(file string) []byte {
		return []byte(map[string]string{"go.mod": "module example.com/x\n", "tools/gen/go.mod": "module example.com/gen\n"}[file])
	}
	j := &job{languages: languages.All}
	for name, test := range map[string]struct {
		file, name string
		want       []string
	}{
		"go":              {"shop/a_test.go", "TestA", []string{"example.com/x/shop.TestA"}},
		"go: at the top":  {"a_test.go", "TestA", []string{"example.com/x.TestA"}},
		"go: hidden":      {".x/a_test.go", "TestA", []string{"example.com/x/.x.TestA"}},
		"go: inner":       {"tools/gen/a/a_test.go", "TestA", []string{"example.com/gen/a.TestA"}},
		"go: inner's top": {"tools/gen/a_test.go", "TestA", []string{"example.com/gen.TestA"}},
		"python":          {"api/tests/test_a.py", "TestX::test_a", []string{"api.tests.test_a.TestX.test_a", "tests.test_a.TestX.test_a", "test_a.TestX.test_a"}},
		"data":            {"a.json", "", nil},
	} {
		require.Equal(t, test.want, j.languages.Reported(test.file, test.name, read), name)
	}
	require.Nil(t, j.languages.Reported("a_test.go", "TestA", func(string) []byte { return nil }))
	tests := map[string]bool{"t.test_a": true}
	for name, want := range map[string]bool{"t.test_a": true, "t.test_a[1-x/y]": true, "t.test_ab": false, "t.test_a.b": false, "x.t.test_a": false} {
		require.Equal(t, want, j.has(tests, name), name)
	}
}

// TestLeftOut: a test that is left out has no result, and every other one does.
func TestLeftOut(t *testing.T) {
	base := BaselineTests{Tests: map[string][]environment.Outcome{"a": {environment.Passed}, "b": {environment.Passed}, "c": {environment.Passed}}}
	out := func(name string) bool { return name != "a" }
	require.Equal(t, Comparison{LeftOut: []string{"b", "c"}}, compare(base, environment.Outcomes{"a": environment.Passed}, 0, nil, out))
	require.Equal(t, Comparison{Missing: []string{"a"}, LeftOut: []string{"c"}, Failed: []string{"b"}},
		compare(base, environment.Outcomes{"b": environment.Failed}, 1, nil, out), "a failure counts, also of one that should not be there")
}

// TestShippedWhen: only gates for one type of work, or for criteria, have a rule when.
func TestShippedWhen(t *testing.T) {
	var with []string
	for name, gate := range shipped(t) {
		if gate.When != "" {
			with = append(with, name)
		}
	}
	require.ElementsMatch(t, []string{"criteria", "reproduction", "changed_lines", "only_tests", "unchanged_tests"}, with)
	require.Equal(t, definition.Optional, shipped(t)["existing_tests"].Inputs[definition.Plan])
}
