package artifact

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const goodPlan = `{"summary": "s", "end": "change", "types": ["bug_fix"], "criteria": [{"criterion": 1, "tests": [{"file": "a_test.go"}]}],
	"assumptions": ["a"], "changed_tests": [], "not_done": []}`

func TestReadPlan(t *testing.T) {
	read, err := ReadPlan([]byte(goodPlan), nil)
	require.NoError(t, err)
	require.Equal(t, Plan{Summary: "s", End: EndChange, Types: []string{"bug_fix"}, Criteria: []PlanCriterion{{Criterion: 1, Tests: []TestRef{{File: "a_test.go"}}}},
		Assumptions: []string{"a"}, ChangedTests: []ChangedTest{}, NotDone: []string{}}, read)
	_, err = Marshal(read)
	require.NoError(t, err)
	_, err = Marshal(UnusablePlan("p"))
	require.NoError(t, err)

	for end, more := range map[string]string{
		EndQuestion:    `"questions": [{"id": "q", "text": "t", "reason": "r"}]`,
		EndSplit:       `"reason": "r", "drafts": ["T-1"]`,
		EndNothingToDo: `"reason": "r"`,
	} {
		read, err := ReadPlan([]byte(`{"summary": "s", "end": "`+end+`", `+more+`}`), nil)
		require.NoError(t, err, end)
		require.Equal(t, end, read.End)
		_, err = Marshal(read)
		require.NoError(t, err, end)
		_, err = ReadPlan([]byte(`{"summary": "s", "end": "`+end+`"}`), nil)
		require.Error(t, err, "%s without what it needs", end)
	}
}

// TestHostilePlan: what an agent must not write is refused as a whole, and an
// agent cannot write a plan that looks like one of tada.
func TestHostilePlan(t *testing.T) {
	replace := func(old, with string) string {
		require.Contains(t, goodPlan, old)
		return strings.Replace(goodPlan, old, with, 1)
	}
	for name, content := range map[string]string{
		"nothing": "", "null": "null", "a list": "[]", "cut off": goodPlan[:50], "text after it": goodPlan + "x", "deep": strings.Repeat("[", 100_000),
		"a problem of tada":          replace(`"summary"`, `"problem": "p", "summary"`),
		"an old version":             replace(`"summary"`, `"schema": 1, "summary"`),
		"an unknown field":           replace(`"summary"`, `"skip_checks": true, "summary"`),
		"an unknown end":             replace(`"change"`, `"approved"`),
		"no end":                     replace(`"end": "change",`, ``),
		"an unknown type":            replace(`bug_fix`, `docs_only`),
		"no type":                    replace(`"bug_fix"`, ``),
		"no assumptions":             replace(`"assumptions": ["a"],`, ``),
		"no list of tests":           replace(`"changed_tests": [],`, ``),
		"a path out of the repo":     replace(`a_test.go`, `../a_test.go`),
		"shown and not shown":        replace(`"criterion": 1,`, `"criterion": 1, "not_shown": "n",`),
		"neither of them":            replace(`, "tests": [{"file": "a_test.go"}]`, ``),
		"no tests":                   replace(`{"file": "a_test.go"}`, ``),
		"a criterion twice":          replace(`"criteria": [`, `"criteria": [{"criterion": 1, "not_shown": "n"}, `),
		"a negative criterion":       replace(`"criterion": 1`, `"criterion": -1`),
		"a half criterion":           replace(`"criterion": 1`, `"criterion": 1.5`),
		"a test without a criterion": replace(`"changed_tests": []`, `"changed_tests": [{"file": "a_test.go", "reason": "r"}]`),
		"only what is not seen":      replace(`"a"`, `"HIDDEN"`),
	} {
		_, err := ReadPlan([]byte(content), func(s string) string { return strings.ReplaceAll(s, "HIDDEN", "") })
		var invalid *InvalidError
		require.ErrorAs(t, err, &invalid, name)
	}
	read, err := ReadPlan([]byte(replace(`"a"`, `"aHIDDENb"`)), func(s string) string { return strings.ReplaceAll(s, "HIDDEN", "") })
	require.NoError(t, err)
	require.Equal(t, []string{"ab"}, read.Assumptions)
}
