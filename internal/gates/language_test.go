package gates

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/environment"
	"tada/internal/gates/rule"
	"tada/internal/language"
	"tada/internal/language/languages"
)

// TestMissingAbility: a provider for a made-up language that can read nothing.
// Whatever depends on it fails, or is named as not checked.
func TestMissingAbility(t *testing.T) {
	quill := &language.Provider{
		Name:      "Quill",
		Words:     []string{".ql"},
		Unread:    language.Unread{Names: []string{"quill.pkg"}, Fixes: []string{"quill.lock"}},
		Steering:  []string{"quill.build"},
		Installed: []string{"quill_parts"},
		Written:   []string{"quill.lock"},
		Elsewhere: []string{"a line #take in a script of Quill"},

		Cryptography: []*regexp.Regexp{regexp.MustCompile(`^take cipher$`)},
	}
	base := map[string]string{"a.ql": "say 1\n", "tests/a.ql": "check 1\ncheck 2\n", "quill.pkg": "one 1\n", "quill.lock": "one 1\n"}
	judge := func(set language.Set, change map[string]string) (*job, func(run func(*job) (Result, error)) Result) {
		w := newWorld(t)
		j := w.job(w.tree(w.commit(base)), w.tree(w.commit(change)))
		j.languages, j.plan = set, forAll(t)
		j.spec.TestFiles = append(j.spec.TestFiles, "/tests")
		return j, func(run func(*job) (Result, error)) Result {
			result, err := run(j)
			require.NoError(t, err)
			return result
		}
	}
	files := func(j *job) (Result, error) { return j.changedFiles(t.Context()) }
	dependencies := func(j *job) (Result, error) { return j.dependencies(t.Context()) }
	all := append(language.Set{quill}, languages.All...)

	_, run := judge(all, map[string]string{"quill.pkg": "one 1\ntwo 2\n"})
	result := run(dependencies)
	require.Equal(t, Failed, result.Outcome)
	require.Contains(t, result.Summary, "quill.pkg: tada cannot read the packages of Quill")
	require.Contains(t, strings.Join(result.NotChecked, "\n"), "such as a line #take in a script of Quill or setup.py")

	_, run = judge(all, map[string]string{"quill.lock": ""})
	result = run(dependencies)
	require.Equal(t, Failed, result.Outcome)
	require.Contains(t, result.Summary, "quill.lock was deleted, so nothing fixes the versions of quill.pkg")

	j, run := judge(all, map[string]string{"quill.build": "run x\n"})
	require.Contains(t, strings.Join(run(files).NotChecked, "\n"), "Read them: quill.build.")
	require.True(t, j.steers("quill.build"))
	_, run = judge(all, map[string]string{"quill_parts/one.ql": "say 2\n"})
	require.Contains(t, run(files).Summary, "replace installed dependencies")
	_, run = judge(all, map[string]string{"a.ql": "take cipher\n"})
	require.Contains(t, run(files).Summary, "R5: ")

	// Nothing reads its tests, so a changed one needs a person, and a plan cannot
	// show a criterion with one.
	j, run = judge(all, map[string]string{"tests/a.ql": "check 1\n"})
	result = run(func(j *job) (Result, error) { return j.testIntegrity(t.Context()) })
	require.Equal(t, Warned, result.Outcome)
	require.Contains(t, UnreadTests(result.Summary), "tests/a.ql")
	j.results = []Result{ranWith(environment.Outcomes{"tests.a.check 1": environment.Passed})}
	j.change.Work = Work{Type: "bug_fix", Criteria: []int{1}, Plan: &artifact.Plan{
		End:      artifact.EndChange,
		Criteria: []artifact.PlanCriterion{{Criterion: 1, Tests: []artifact.TestRef{{File: "tests/a.ql", Name: "check 1"}}}},
	}}
	result = run(func(j *job) (Result, error) { return j.criteria(t.Context()) })
	require.Contains(t, result.Summary, "tada cannot tell the tests in this file apart")
	require.Contains(t, string(result.Judged), string(rule.TestUnclear))

	// A file that a provider knows and does not read is no silence either.
	quill.Unread, quill.Packages = language.Unread{}, &language.Packages{System: "quill", Files: map[string]language.File{"quill.pkg": {}}}
	_, run = judge(all, map[string]string{"quill.pkg": "one 1\ntwo 2\n"})
	result = run(dependencies)
	require.Equal(t, Failed, result.Outcome)
	require.Contains(t, result.Summary, "quill.pkg: tada cannot read this kind of file")

	// One that has only a name breaks nothing.
	_, run = judge(language.Set{{Name: "Quill"}}, map[string]string{"a.ql": "say 2\n"})
	require.Equal(t, Passed, run(files).Outcome)
	require.Equal(t, Passed, run(dependencies).Outcome)
}
