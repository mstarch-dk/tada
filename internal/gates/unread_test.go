package gates

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/gates/integrity"
	"tada/internal/gates/rule"
	"tada/internal/language"
	"tada/internal/language/languages"
)

// TestUnreadTests: where tada cannot tell tests apart, a test file that lost
// something warns and costs no try, and everything that is read is judged as
// without it (ADR-0045). It is so for a made-up provider without abilities too.
func TestUnreadTests(t *testing.T) {
	quill := &language.Provider{Name: "Quill", Words: []string{".ql"}}
	all := append(language.Set{quill}, languages.All...)
	goTest := "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif A() != 1 {\n\t\tt.Error()\n\t}\n}\n"
	script := "test('a', () => {\n  expect(a()).toBe(1);\n});\ntest('b', () => {\n  expect(b()).toBe(1);\n});\n"
	base := map[string]string{
		"a_test.go": goTest, "a.go": "package a\n", "web/a.test.ts": script, "tests/a.ql": "check 1\ncheck 2\n", "spec/b.ql": "check 3\n", "testdata/a.json": "{}\n",
	}
	weaker := strings.Replace(goTest, "!= 1", "== 0", 1)
	const goes = "" // nothing fails
	for name, test := range map[string]struct {
		change map[string]string
		unread []string // how, file and language
		fails  string   // what the gate says that fails
	}{
		"weaker":                {map[string]string{"web/a.test.ts": strings.Replace(script, "toBe(1)", "toBeDefined()", 1)}, []string{"changed web/a.test.ts Node"}, goes},
		"a test is deleted":     {map[string]string{"web/a.test.ts": script[:strings.Index(script, "test('b'")]}, []string{"changed web/a.test.ts Node"}, goes},
		"emptied":               {map[string]string{"web/a.test.ts": "\n"}, []string{"changed web/a.test.ts Node"}, goes},
		"a test is renamed":     {map[string]string{"web/a.test.ts": strings.Replace(script, "'b'", "'c'", 1)}, []string{"changed web/a.test.ts Node"}, goes},
		"the file is deleted":   {map[string]string{"web/a.test.ts": ""}, []string{"deleted web/a.test.ts Node"}, goes},
		"the file is renamed":   {map[string]string{"web/a.test.ts": "", "web/b.test.ts": script}, []string{"deleted web/a.test.ts Node"}, goes},
		"too large now":         {map[string]string{"web/a.test.ts": "//" + strings.Repeat("x", maxRead)}, []string{"changed web/a.test.ts Node"}, goes},
		"made up":               {map[string]string{"tests/a.ql": "check 1\n"}, []string{"changed tests/a.ql Quill"}, goes},
		"made up, deleted":      {map[string]string{"tests/a.ql": ""}, []string{"deleted tests/a.ql Quill"}, goes},
		"not a test by its env": {map[string]string{"spec/b.ql": "check 4\n"}, []string{"changed spec/b.ql Quill NOT RUN"}, goes},
		"only new lines":        {map[string]string{"web/a.test.ts": script + "test('c', () => {});\n"}, nil, goes},
		"a new file":            {map[string]string{"web/c.test.ts": "test.skip('c')\n"}, nil, goes},

		"with a weaker one that is read": {map[string]string{"web/a.test.ts": "", "a_test.go": weaker}, []string{"deleted web/a.test.ts Node"}, "a_test.go::TestA"},
		"with data":                      {map[string]string{"web/a.test.ts": "", "testdata/a.json": "[]\n"}, []string{"deleted web/a.test.ts Node"}, "testdata/a.json"},
		"with one that is broken":        {map[string]string{"web/a.test.ts": "", "a_test.go": "package"}, []string{"deleted web/a.test.ts Node"}, "cannot read these test files"},
		"a read one alone":               {map[string]string{"a_test.go": weaker}, nil, "a_test.go::TestA"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			j := w.job(w.tree(w.commit(base)), w.tree(w.commit(test.change)))
			j.languages = all
			j.spec.TestFiles = []string{"*_test.go", "testdata", "/tests", "*.test.ts"}
			result, err := j.testIntegrity(t.Context())
			require.NoError(t, err)

			var found rule.TestIntegrity
			require.NoError(t, json.Unmarshal(result.Judged, &found))
			var unread []string
			for _, f := range found.Unread {
				text := f.How + " " + f.File + " " + f.Language
				if f.NotRun {
					text += " NOT RUN"
				}
				unread = append(unread, text)
			}
			require.Equal(t, test.unread, unread)
			require.Equal(t, len(unread) > 0, strings.Contains(result.Summary+strings.Join(result.NotChecked, " "), unreadTests), "it is never silent")
			require.False(t, result.Stop)
			feedback := Report{Results: []Result{result}}.Feedback()
			switch {
			case test.fails != goes:
				require.Equal(t, Failed, result.Outcome)
				require.Contains(t, result.Summary, test.fails)
				require.True(t, result.ForPerson)
				require.NotContains(t, feedback, "web/a.test.ts", "the agent could repair nothing there")
			case len(unread) > 0:
				require.Equal(t, Warned, result.Outcome)
				require.False(t, result.ForPerson)
				require.Empty(t, feedback, "it costs no try")
				require.Contains(t, UnreadTests(result.Summary), found.Unread[0].File)
			default:
				require.Equal(t, Passed, result.Outcome)
				require.Empty(t, UnreadTests(result.Summary))
			}

			// A refactoring has no such exception.
			j.plan, j.tests = forAll(t), nil
			result, err = j.unchangedTests(t.Context())
			require.NoError(t, err)
			if len(unread) > 0 {
				require.Equal(t, Failed, result.Outcome)
			}
		})
	}
}

// TestUnreadWithPlan: a plan that names something else is still seen, and one
// that names such a file changes nothing.
func TestUnreadWithPlan(t *testing.T) {
	w := newWorld(t)
	before := w.tree(w.commit(map[string]string{"testdata/a.json": "{}\n", "a.test.ts": "expect(1)\n", "a.go": "package a\n"}))
	j := w.job(before, w.tree(w.commit(map[string]string{"testdata/a.json": "[]\n", "a.test.ts": "expect(2)\n"})))
	j.spec.TestFiles = []string{"testdata", "*.test.ts"}
	j.change.Work = Work{Type: "small_feature", Criteria: []int{1}, Plan: planned(named("testdata/a.json", "", 1), named("a.test.ts", "", 1), artifact.ChangedTest{File: "a.test.ts", Name: "a", Criterion: 1})}
	result, err := j.testIntegrity(t.Context())
	require.NoError(t, err)
	require.Equal(t, Warned, result.Outcome)
	require.Equal(t, "(1): testdata/a.json", ChangedTests(result.Summary))
	require.Equal(t, "(1): a.test.ts", UnreadTests(result.Summary))
	require.Contains(t, string(result.Judged), `"levels":[{"language":"Node","level":"by_file"}]`)
}

// TestLevelIsWhatTheGateDoes: a provider cannot advertise another level than the
// comparison has.
func TestLevelIsWhatTheGateDoes(t *testing.T) {
	isTest := func(string) bool { return true }
	for _, p := range languages.All {
		for _, word := range p.Words {
			if !strings.HasPrefix(word, ".") {
				continue
			}
			file := "tests/a" + word
			if languages.All.Of(file) != p {
				continue
			}
			read := integrity.Reads(languages.All, file, isTest)
			require.Equal(t, p.Level(language.TestChanges) == language.ByTest, read, file)
			require.Equal(t, !read, integrity.ByFile(languages.All, file), file)
		}
	}
}
