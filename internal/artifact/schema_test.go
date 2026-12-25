package artifact

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/definition"
)

var (
	commitA = strings.Repeat("a", 40)
	commitB = strings.Repeat("b", 40)
	treeA   = strings.Repeat("c", 40)
)

func diff(patch string) Diff {
	d := Diff{Base: commitA, Commit: commitB, Tree: treeA, Files: []string{"shop/cart.go"}, Explanation: "<b>why</b>"}
	d.SetPatch([]byte(patch))
	return d
}

// examples have every field of every kind.
func examples() []Content {
	return []Content{
		Plan{Summary: "s", End: EndChange, Reason: "r", Types: []string{"bug_fix"}, Assumptions: []string{"a"}, NotDone: []string{"n"},
			Criteria:     []PlanCriterion{{Criterion: 1, Tests: []TestRef{{File: "a_test.go", Name: "TestA"}, {File: "b.sh"}}}, {Criterion: 2, NotShown: "why"}},
			ChangedTests: []ChangedTest{{TestRef: TestRef{File: "a_test.go", Name: "TestB"}, Criterion: 1, Reason: "r"}},
			Questions:    []Question{{ID: "q1", Text: "t", Reason: "r"}}, Drafts: []string{"T-1"},
			Steps: []PlanStep{{Description: "d", Files: []string{"a..b/c.go"}}}, Risks: []string{"r"}, Problem: "p"},
		ReproductionTest{Base: commitA, Commit: commitB, Files: []string{"a_test.go"}, Tests: []string{"TestA"}, Failure: "f", Explanation: "e"},
		diff("--- a\n+++ b\n"),
		ReviewFindings{Tree: treeA, Summary: "s", NotChecked: []string{"speed"}, Findings: []Finding{
			{Severity: "high", Blocks: true, Title: "t", Explanation: "e", File: "a.go", Line: 3}, {Severity: "low", Title: "t", Explanation: "e"}},
			Criteria: []CriterionReview{{Criterion: 1, Fits: true, Explanation: "e"}},
			Warnings: []WarningReview{{Gate: "changed_lines", Explanation: "e"}}},
		GateResults{Tree: treeA, Results: []GateResult{{Gate: "tests", Outcome: "failed", Summary: "s", NotChecked: []string{}},
			{Gate: "existing_tests", Outcome: "quarantined", Summary: "s", NotChecked: []string{"what the test covers"}},
			{Gate: "changed_lines", Outcome: "warned", Summary: "s", NotChecked: []string{}}},
			Criteria: []CriterionResult{{Criterion: 1, Text: "t", Shown: true, Tests: []TestResult{{TestRef: TestRef{File: "a_test.go", Name: "TestA"}, Result: "passed"}}},
				{Criterion: 2, Text: "t", Why: "w", Tests: []TestResult{}}}},
		Questions{Questions: []Question{{ID: "q1", Text: "t", Reason: "r", Options: []string{"yes", "no"}}}},
	}
}

func versioned(t *testing.T, content Content) map[string]any {
	t.Helper()
	data, err := json.Marshal(content)
	require.NoError(t, err)
	fields := map[string]any{}
	require.NoError(t, json.Unmarshal(data, &fields))
	fields["schema"] = versions[content.kind()]
	return fields
}

func valid(t *testing.T, kind definition.Artifact, fields any) error {
	t.Helper()
	data, err := json.Marshal(fields)
	require.NoError(t, err)
	_, err = check(kind, data)
	return err
}

// TestKinds: every kind has a schema with its version, a Go type that fits it,
// and refuses what is missing, unknown or of another version.
func TestKinds(t *testing.T) {
	files, err := fs.Glob(schemaFiles, "schemas/*.json")
	require.NoError(t, err)
	var want []string // the old versions too, because they describe what is stored
	for kind, version := range versions {
		for v := range version {
			want = append(want, fmt.Sprintf("schemas/%s.v%d.schema.json", kind, v+1))
		}
	}
	require.ElementsMatch(t, want, files)
	seen := map[definition.Artifact]bool{}
	for _, content := range examples() {
		kind := content.kind()
		seen[kind] = true
		t.Run(string(kind), func(t *testing.T) {
			require.NoError(t, valid(t, kind, versioned(t, content)))
			for name := range versioned(t, content) {
				fields := versioned(t, content)
				fields[name] = nil
				var invalid *InvalidError
				require.ErrorAs(t, valid(t, kind, fields), &invalid, "%s is null", name)
				require.NotEmpty(t, invalid.Problems)
			}
			for _, version := range []any{versions[kind] - 1, versions[kind] + 1, "1", nil} {
				fields := versioned(t, content)
				fields["schema"] = version
				require.Error(t, valid(t, kind, fields), "version %v", version)
			}
			fields := versioned(t, content)
			delete(fields, "schema")
			require.Error(t, valid(t, kind, fields), "no version")
			fields = versioned(t, content)
			fields["more"] = 1
			require.ErrorContains(t, valid(t, kind, fields), "more")
			for other := range versions {
				if other != kind {
					require.Error(t, valid(t, other, versioned(t, content)), "%s as %s", kind, other)
				}
			}
		})
	}
	require.Len(t, seen, len(versions))
}

func TestRefused(t *testing.T) {
	change := func(content Content, name string, value any) map[string]any {
		fields := versioned(t, content)
		fields[name] = value
		return fields
	}
	for name, test := range map[string]struct {
		content Content
		field   string
		value   any
	}{
		"a path out of the repository": {diff("x"), "files", []string{"a/../../etc/passwd"}},
		"an absolute path":             {diff("x"), "files", []string{"/etc/passwd"}},
		"a path with a zero byte":      {diff("x"), "files", []string{"a\x00b"}},
		"a commit that is an option":   {diff("x"), "commit", "--upload-pack=x"},
		"a short commit":               {diff("x"), "commit", "abcdef"},
		"another encoding":             {diff("x"), "encoding", "zip"},
		"an empty patch":               {diff("x"), "patch", ""},
		"a line without a file": {ReviewFindings{Tree: treeA, Summary: "s", Findings: []Finding{}, NotChecked: []string{}}, "findings",
			[]map[string]any{{"severity": "low", "blocks": false, "title": "t", "explanation": "e", "line": 1}}},
		"another outcome": {GateResults{Tree: treeA}, "results", []GateResult{{Gate: "tests", Outcome: "ok", Summary: "s", NotChecked: []string{}}}},
		"no results":      {GateResults{Tree: treeA}, "results", []GateResult{}},
		"no questions":    {Questions{}, "questions", []Question{}},
	} {
		if err := valid(t, test.content.kind(), change(test.content, test.field, test.value)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	for name, content := range map[string]string{
		"nothing": "", "no object": "[]", "text after it": `{"schema":1} x`, "not UTF-8": "{\"a\":\"\xff\"}",
		"deep": strings.Repeat("[", 100_000), "large": `"` + strings.Repeat("x", maxContent) + `"`,
	} {
		var invalid *InvalidError
		if _, err := check(definition.Plan, []byte(content)); !errors.As(err, &invalid) || len(err.Error()) > 1000 {
			t.Errorf("%s: %.200v", name, err)
		}
	}
	for _, kind := range []definition.Artifact{definition.WorkItem, definition.Answers, definition.PRFeedback, "patch", "../plan"} {
		if _, err := check(kind, []byte("{}")); err == nil {
			t.Errorf("a step can write %s", kind)
		}
	}
}

// TestOneForm: what is stored has one value for each key, and is what was checked.
func TestOneForm(t *testing.T) {
	stored, err := check(definition.ReviewFindings, []byte(` {"tree":"`+treeA+`", "findings":[], "summary":"<first>", "schema":3, "not_checked":[], "summary":"<second>"} `))
	require.NoError(t, err)
	require.Equal(t, `{"findings":[],"not_checked":[],"schema":3,"summary":"<second>","tree":"`+treeA+`"}`, string(stored))
}

// TestPatch: a file does not have to be UTF-8.
func TestPatch(t *testing.T) {
	for _, patch := range []string{"+ordinary\n", "+caf\xe9\n", "+\x00\xff\n", "+�\n"} {
		d := diff(patch)
		require.NoError(t, valid(t, definition.Diff, versioned(t, d)))
		data, err := json.Marshal(d)
		require.NoError(t, err)
		var back Diff
		require.NoError(t, json.Unmarshal(data, &back))
		got, err := back.PatchBytes()
		require.NoError(t, err)
		require.Equal(t, []byte(patch), got)
	}
}

// FuzzCheck: hostile content is refused or stored in a form that stays the same
// (threat T19).
func FuzzCheck(f *testing.F) {
	for _, content := range examples() {
		data, err := json.Marshal(content)
		require.NoError(f, err)
		f.Add(string(content.kind()), append([]byte(fmt.Sprintf(`{"schema":%d,`, versions[content.kind()])), data[1:]...))
	}
	f.Fuzz(func(t *testing.T, kind string, content []byte) {
		stored, err := check(definition.Artifact(kind), content)
		if err != nil {
			return
		}
		again, err := check(definition.Artifact(kind), stored)
		if err != nil || !bytes.Equal(stored, again) {
			t.Errorf("%s became %s, and then %s (%v)", content, stored, again, err)
		}
	})
}
