package gates

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"tada/definitions"
	protectedpaths "tada/definitions/protected-paths"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/gates/rule"
)

func shipped(t *testing.T) map[string]definition.Gate {
	t.Helper()
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	return maps.Clone(set.Gates)
}

func TestPlan(t *testing.T) {
	plan, err := Phase1()
	require.NoError(t, err)
	require.Equal(t, All, slices.Concat(plan.Stages()...))

	// Every check of a definition can run, and has a result for its rule.
	var names []string
	for _, c := range checks {
		names = append(names, c.names...)
	}
	require.ElementsMatch(t, slices.Collect(maps.Keys(rule.Results)), names)

	gates := shipped(t)
	gates["slow"] = definition.Gate{Name: "slow", Check: "tests", Pass: "true"}
	gates["wrong"] = definition.Gate{Name: "wrong", Check: "secrets", Pass: "result.commands == 1"}
	gates["magic"] = definition.Gate{Name: "magic", Check: "magic", Pass: "true"}
	gates["loose"] = definition.Gate{Name: "loose", Check: "secrets", Pass: "true", OnFailure: definition.Warn}
	gates["sometimes"] = definition.Gate{Name: "sometimes", Check: "tests", Pass: "true", When: "true"}
	gates["never"] = definition.Gate{Name: "never", Check: "only_tests", Pass: "true", When: "magic"}
	files := []string{"changed_files"}
	whole := []string{"build", "lint", "tests"}
	for want, stages := range map[string][][]string{
		"a plan needs a gate":                                           nil,
		"stage 1 has no gate":                                           {{}},
		"there is no gate coverage":                                     {{"coverage"}},
		"there is no check magic":                                       {{"magic"}},
		"undefined field 'commands'":                                    {{"wrong"}},
		"the check tests is in the plan twice":                          {files, whole, {"slow"}},
		"the check secrets always blocks, so on_failure cannot be warn": {files, {"loose"}},
		"can have no when":                                              {files, {"build", "lint", "sometimes"}},
		"the rule when of the gate never":                               {files, {"never"}},
		"stage 2: build, lint, tests share":                             {files, {"build"}},
		"share a sandbox":                                               {files, {"build"}, {"lint", "tests"}},
		"needs changed_files in an earlier":                             {{"changed_files", "secrets"}},
		"reproduction needs tests in an earlier":                        {files, {"reproduction"}},
	} {
		_, err := NewPlan(stages, gates)
		require.ErrorContains(t, err, want)
	}

	// The name of a gate is not that of its check, and is what the report has.
	plan, err = NewPlan([][]string{files, {"build", "lint", "slow"}}, gates)
	require.NoError(t, err)
	require.Equal(t, [][]Gate{{"changed_files"}, {"build", "lint", "slow"}}, plan.Stages())
	j := job{plan: plan}
	var result Result
	require.NoError(t, j.judge(Tests, &result, rule.Tests{}, []string{"One failed."}, "Fine."))
	require.Equal(t, Gate("slow"), result.Gate)
	require.Equal(t, Tests, result.Check)
	require.Equal(t, Passed, result.Outcome, "the rule decides, and not the words")
	require.Contains(t, result.NotChecked[0], "One failed.", "but the approver reads them")
}

// forAll is a plan with every gate that tada has.
func forAll(t *testing.T) *Plan {
	t.Helper()
	plan, err := NewPlan([][]string{
		{"changed_files"}, {"changed_lines", "only_tests", "secrets", "dependencies", "test_integrity", "unchanged_tests"},
		{"build", "lint", "tests"}, {"criteria", "reproduction", "existing_tests"},
	}, shipped(t))
	require.NoError(t, err)
	return plan
}

// TestRules has what the rules decide, from the typed results alone.
func TestRules(t *testing.T) {
	plan := forAll(t)
	existing := func(c rule.Comparison, out ...rule.ChangedTest) rule.ExistingTests {
		return rule.ExistingTests{Comparisons: []rule.Comparison{c}, LeftOut: out}
	}
	packages := func(d ...rule.Dependency) rule.Dependencies { return rule.Dependencies{Changed: d} }
	tests := func(c ...rule.Comparison) rule.Tests { return rule.Tests{Comparisons: c} }
	for _, test := range []struct {
		check Gate
		found any
		want  Outcome
	}{
		{ChangedFiles, rule.Files{Changed: 1}, Passed},
		{ChangedFiles, rule.Files{}, Failed},
		{ChangedFiles, rule.Files{Changed: 1, OverLimits: []string{"x"}}, Failed},
		{ChangedFiles, rule.Files{Changed: 1, Refused: []string{"R1"}}, Failed},
		{ChangedFiles, rule.Files{Changed: 1, Links: []string{"x"}}, Failed},
		{ChangedFiles, rule.Files{Changed: 1, Installed: []string{"x"}}, Failed},
		{Secrets, rule.Secrets{Complete: true}, Passed},
		{Secrets, rule.Secrets{}, Failed},
		{Secrets, rule.Secrets{Complete: true, Found: []rule.Secret{{File: "x"}}}, Failed},
		{Dependencies, rule.Dependencies{}, Passed},
		{Dependencies, packages(rule.Dependency{Known: true, LicenceAllowed: true, Vulnerabilities: []string{"x"}}), Passed},
		{Dependencies, packages(rule.Dependency{Known: true, LicenceOnMain: true}), Passed},
		{Dependencies, packages(rule.Dependency{Known: true}), Failed},
		{Dependencies, packages(rule.Dependency{LicenceAllowed: true}), Failed},
		{Dependencies, packages(rule.Dependency{Known: true, LicenceAllowed: true}, rule.Dependency{Known: true, LicenceAllowed: true, NewVulnerabilities: []string{"x"}}), Failed},
		{Dependencies, packages(rule.Dependency{Known: true, LicenceAllowed: true, Source: "x"}), Failed},
		{Dependencies, rule.Dependencies{WaitDays: 7, Changed: []rule.Dependency{{Known: true, LicenceAllowed: true, Published: "x", AgeDays: 7}}}, Passed},
		{Dependencies, rule.Dependencies{WaitDays: 7, Changed: []rule.Dependency{{Known: true, LicenceAllowed: true, Published: "x", AgeDays: 6}}}, Failed},
		{Dependencies, rule.Dependencies{WaitDays: 7, Changed: []rule.Dependency{{Known: true, LicenceAllowed: true}}}, Failed},
		{Dependencies, rule.Dependencies{WaitDays: 7, Changed: []rule.Dependency{{Known: true, LicenceAllowed: true, Published: "x", Fixes: []string{"x"}}}}, Passed},
		{Dependencies, rule.Dependencies{Unreadable: []string{"x"}}, Failed},
		{Dependencies, rule.Dependencies{Unclear: []string{"x"}}, Failed},
		{TestIntegrity, rule.TestIntegrity{OnlyAdded: []string{"x"}}, Passed},
		{TestIntegrity, rule.TestIntegrity{Changed: []rule.ChangedTest{{Allowed: true, Criterion: 1}}}, Passed},
		{TestIntegrity, rule.TestIntegrity{Changed: []rule.ChangedTest{{Allowed: true, Criterion: 1}, {}}}, Failed},
		{TestIntegrity, rule.TestIntegrity{Changed: []rule.ChangedTest{{Allowed: true}}}, Failed},
		{TestIntegrity, rule.TestIntegrity{Unreadable: []string{"x"}}, Failed},
		{Build, rule.Commands{Commands: []rule.Command{{}, {}}}, Passed},
		{Build, rule.Commands{Commands: []rule.Command{{}, {ExitCode: 1}}}, Failed},
		{Lint, rule.Commands{Commands: []rule.Command{{}}}, Passed},
		{Lint, rule.Commands{Commands: []rule.Command{{ExitCode: noExit}}}, Failed},
		{Tests, tests(rule.Comparison{Known: []string{"x"}, New: []string{"x"}}), Passed},
		{Tests, tests(rule.Comparison{}, rule.Comparison{Failed: []string{"x"}}), Failed},
		{Tests, tests(rule.Comparison{Missing: []string{"x"}}), Failed},
		{Tests, tests(rule.Comparison{Skipped: []string{"x"}}), Failed},
		{Tests, tests(rule.Comparison{Unexplained: "x"}), Failed},
		{ExistingTests, existing(rule.Comparison{LeftOut: []string{"x"}}, rule.ChangedTest{Allowed: true, Criterion: 1}), Passed},
		{ExistingTests, existing(rule.Comparison{}, rule.ChangedTest{}), Failed},
		{ExistingTests, existing(rule.Comparison{}, rule.ChangedTest{Allowed: true}), Failed},
		{ExistingTests, existing(rule.Comparison{Missing: []string{"x"}}), Failed},
		{ExistingTests, existing(rule.Comparison{Failed: []string{"x"}}), Failed},
		{ChangedLines, rule.Lines{Counted: 400, NotCounted: []string{"x"}}, Passed},
		{ChangedLines, rule.Lines{Counted: 401}, Warned},
		{OnlyTests, rule.OnlyTests{Tests: 1}, Passed},
		{OnlyTests, rule.OnlyTests{}, Warned},
		{OnlyTests, rule.OnlyTests{Tests: 1, Others: []string{"x"}}, Warned},
		{UnchangedTests, rule.TestIntegrity{Renames: []rule.Rename{{Old: "a", New: "b"}}}, Passed},
		{UnchangedTests, rule.TestIntegrity{Changed: []rule.ChangedTest{{Allowed: true, Criterion: 1}}}, Failed},
		{UnchangedTests, rule.TestIntegrity{Extended: []string{"x"}}, Failed},
		{UnchangedTests, rule.TestIntegrity{OnlyAdded: []string{"x"}}, Failed},
		{UnchangedTests, rule.TestIntegrity{Unreadable: []string{"x"}}, Failed},
		{Criteria, rule.Criteria{Criteria: []rule.Criterion{{Shown: true}}, Unknown: []int{7}}, Passed},
		{Criteria, rule.Criteria{Criteria: []rule.Criterion{{Shown: true}, {}}}, Warned},
		{Criteria, rule.Criteria{}, Passed},
		{Reproduction, rule.Reproduction{Failed: []string{"x"}, Passed: []string{"y"}}, Passed},
		{Reproduction, rule.Reproduction{Passed: []string{"y"}, NoResult: []string{"z"}}, Failed},
	} {
		var result Result
		require.NoError(t, (&job{plan: plan}).judge(test.check, &result, test.found, nil, "good"))
		require.Equal(t, test.want, result.Outcome, "%s: %+v", test.check, test.found)
		require.NotEmpty(t, result.Summary)
		require.NotEmpty(t, result.Rule)
		require.NotEmpty(t, result.Judged)
	}
}

func TestQuarantine(t *testing.T) {
	read := func(content string) (quarantine, error) {
		return quarantineOf(fstest.MapFS{"x.yaml": {Data: []byte(content)}}, "x")
	}
	listed, err := read("- {test: pkg.TestA, reason: The clock of the test., since: 2026-12-22}\n")
	require.NoError(t, err)
	require.Contains(t, listed, "pkg.TestA")
	for _, content := range []string{
		"", "[]", "# nothing yet\n",
	} {
		listed, err := read(content)
		require.NoError(t, err)
		require.Empty(t, listed)
	}
	for _, content := range []string{
		"- {test: a, since: 2026-12-22}", "- {test: a, reason: r}", "- {reason: r, since: 2026-12-22}", "- {test: a, reason: r, since: soon}",
		"- {test: a, reason: r, since: 2026-12-22, until: x}", "- {test: a, reason: r, since: 2026-12-22}\n- {test: a, reason: r, since: 2026-12-22}", "test: a",
	} {
		_, err := read(content)
		require.Error(t, err, content)
	}
	none, err := quarantineOf(QuarantineLists, "no-such-repository")
	require.NoError(t, err)
	require.Empty(t, none)

	// What the approver sees.
	plan, err := Phase1()
	require.NoError(t, err)
	j := &job{plan: plan, quarantine: listed}
	c := Comparison{Quarantined: []string{"pkg.TestA"}}
	result := Result{Comparison: []Comparison{c}, NotChecked: []string{"Something else."}}
	require.NoError(t, j.judge(Tests, &result, rule.Tests{Comparisons: result.Comparison}, nil, "12 tests, no worse than on main."))
	require.Equal(t, Quarantined, result.Outcome)
	require.True(t, strings.HasPrefix(result.Summary, "Failed, but on the quarantine list (1): pkg.TestA."), result.Summary)
	require.Contains(t, result.NotChecked[0], "since 2026-12-22: The clock of the test.")
	require.Len(t, result.NotChecked, 2)

	// It is no excuse for another failure.
	c.Failed = []string{"pkg.TestB"}
	result = Result{Comparison: []Comparison{c}}
	require.NoError(t, j.judge(Tests, &result, rule.Tests{Comparisons: result.Comparison}, problemsOf(c), ""))
	require.Equal(t, Failed, result.Outcome)
}

// TestShippedQuarantine reads every list. Only a person changes one: it is a
// protected path of tada, and no other repository has it.
func TestShippedQuarantine(t *testing.T) {
	names, err := fs.Glob(QuarantineLists, "*")
	require.NoError(t, err)
	for _, name := range names {
		repository, isList := strings.CutSuffix(name, ".yaml")
		if !isList {
			require.Contains(t, []string{"README.md", "embed.go"}, name, "nothing would read this file")
			continue
		}
		require.Contains(t, environment.Names(), repository)
		_, err := quarantineOf(QuarantineLists, repository)
		require.NoError(t, err)
	}
	require.True(t, matches(protectedpaths.For("tada"), "definitions/quarantine/market-radar.yaml"))
}
