package environment

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/language"
	"tada/internal/language/languages"
	"tada/internal/language/present"
)

func TestScanWorkflow(t *testing.T) {
	for name, test := range map[string]struct {
		content string
		secrets []string
		rights  []string
	}{
		"nothing":        {"# ${{ secrets.OLD }}\njobs: {a: {steps: [{run: 'echo secrets.X', env: {T: '${{ secrets.GITHUB_TOKEN }}'}}]}}", nil, nil},
		"by name":        {"jobs: {a: {steps: [{env: {T: '${{ secrets.NPM_TOKEN }}'}}]}}", []string{"NPM_TOKEN"}, nil},
		"in a condition": {"jobs: {a: {if: secrets.KEY != ''}}", []string{"KEY"}, nil},
		"all":            {"jobs: {a: {steps: [{run: \"echo '${{ toJSON(secrets) }}'\"}]}}", []string{"all secrets"}, nil},
		"by expression":  {"jobs: {a: {steps: [{run: \"${{ secrets[format('A{0}', 1)] }}\"}]}}", []string{"all secrets"}, nil},
		"inherit":        {"jobs: {a: {uses: ./x.yml, secrets: inherit}}", []string{"all secrets"}, nil},
		"cloud login":    {"permissions: {id-token: write, contents: write}", []string{"id-token: write (login to other services)"}, []string{"contents: write"}},
		"all rights":     {"permissions: write-all", nil, []string{"write-all"}},
	} {
		t.Run(name, func(t *testing.T) {
			secrets, rights, err := scanWorkflow([]byte(test.content))
			require.NoError(t, err)
			require.Equal(t, test.secrets, secrets)
			require.Equal(t, test.rights, rights)
		})
	}
	_, _, err := scanWorkflow([]byte("a: ["))
	require.Error(t, err)
}

func TestGitHubSecrets(t *testing.T) {
	answers := map[string]string{
		"/repos/o/r":                              `{"owner":{"type":"Organization"},"default_branch":"main"}`,
		"/repos/o/r/branches/main":                `{"protection":{"required_status_checks":{"contexts":["tests","older"]}}}`,
		"/repos/o/r/rules/branches/main":          `[{"type":"deletion"},{"type":"required_status_checks","parameters":{"required_status_checks":[{"context":"tests"},{"context":"newer"}]}}]`,
		"/repos/o/r/actions/secrets":              `{"total_count":1,"secrets":[{"name":"DEPLOY_KEY"}]}`,
		"/repos/o/r/actions/organization-secrets": `{"total_count":0,"secrets":[]}`,
		"/repos/o/r/environments":                 `{"total_count":1,"environments":[{"name":"prod/eu"}]}`,
		"/repos/o/r/environments/prod/eu/secrets": `{"total_count":1,"secrets":[{"name":"CLOUD"}]}`,
		"/repos/o/r/actions/permissions/workflow": `{"default_workflow_permissions":"write"}`,
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer, ok := answers[r.URL.Path]
		if !ok || r.Header.Get("Authorization") != "Bearer t" {
			http.Error(w, "no", http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(answer))
	}))
	defer server.Close()
	github := GitHub{Token: "t", URL: server.URL}

	var ci CI
	require.NoError(t, github.list(t.Context(), "https://github.com/o/r", &ci))
	require.True(t, ci.HostAsked)
	require.Equal(t, []string{"CLOUD of the environment prod/eu", "DEPLOY_KEY of the repository"}, ci.Secrets)
	require.Len(t, ci.Rights, 1)
	require.Equal(t, []string{"newer", "older", "tests"}, ci.Required, "of both kinds of rules")

	// No answer is not the same as no check either.
	for _, address := range []string{"/repos/o/r/branches/main", "/repos/o/r/rules/branches/main"} {
		answer := answers[address]
		delete(answers, address)
		require.ErrorContains(t, github.list(t.Context(), "https://github.com/o/r", &CI{}), "403")
		answers[address] = answer
	}
	answers["/repos/o/r/branches/main"] = `{"name":"main"}`
	require.ErrorContains(t, github.list(t.Context(), "https://github.com/o/r", &CI{}), "protected")

	// No answer is not the same as no secret.
	delete(answers, "/repos/o/r/actions/secrets")
	ci = CI{}
	require.ErrorContains(t, github.list(t.Context(), "https://github.com/o/r", &ci), "403")
	require.False(t, ci.HostAsked)
	require.Error(t, GitHub{}.list(t.Context(), "https://github.com/o/r", &ci))
	require.Error(t, github.list(t.Context(), "https://example.com/o/r", &ci))
}

func TestVerdict(t *testing.T) {
	report := func(change func(*Report)) Verdict {
		r := Report{
			Snapshot: Snapshot{Specification: Specification{Repository: "https://github.com/o/r"}},
			CI:       CI{HostAsked: true},
			Commands: []Measured{{Kind: "build"}, {Kind: "test"}},
			Tests:    map[string][]Outcome{"a": {Passed, Passed}},
		}
		change(&r)
		return r.Verdict()
	}
	require.Equal(t, Ready, report(func(*Report) {}))
	require.Equal(t, Blocked, report(func(r *Report) { r.CI.Secrets = []string{"KEY"} }))
	require.Equal(t, Blocked, report(func(r *Report) { r.Committed = []string{"key in a file"} }))
	require.Equal(t, Blocked, report(func(r *Report) { r.CI.HostAsked = false }))
	require.Equal(t, NotReady, report(func(r *Report) { r.Commands[0].Failures = 1 }))
	require.Equal(t, NotReady, report(func(r *Report) { r.Commands[1].Failures = 1 }), "nothing says which test")
	require.Equal(t, KnownFailures, report(func(r *Report) { r.Commands = append(r.Commands, Measured{Kind: "lint", Failures: 1}) }), "the gates know what main has")
	require.Equal(t, NotReady, report(func(r *Report) { r.Tests["a"][0] = Failed }), "no test passes")
	for _, outcomes := range [][]Outcome{{Failed, Failed}, {Passed, Failed}, {"", Passed}} {
		require.Equal(t, KnownFailures, report(func(r *Report) { r.Commands[1].Failures = 1; r.Tests["b"] = outcomes }))
	}
}

func TestRequiredChecks(t *testing.T) {
	spec := Specification{Repository: "https://github.com/o/r", RequiredChecks: map[string][]string{"a": {}, "b": {"Coverage", "Windows"}, "gone": {"x"}}}
	text := Report{Snapshot: Snapshot{Specification: spec}, CI: CI{HostAsked: true, Required: []string{"a", "b", "new|one"}}}.Markdown()
	for _, line := range []string{"| `a` | Nothing |", "| `b` | Coverage. Windows |", "| `new\\|one` | **All of it, because nobody", "names `gone`, which the git host does not demand"} {
		require.Contains(t, text, line)
	}
	checks, compared := spec.Uncovered()
	require.True(t, compared)
	require.Equal(t, []Check{{"b", []string{"Coverage", "Windows"}}, {"gone", []string{"x"}}}, checks)
	_, compared = Specification{}.Uncovered()
	require.False(t, compared)
}

// The report says what tada can check, with the words of the list of capabilities,
// and the verdict does not depend on it.
func TestWhatCanBeChecked(t *testing.T) {
	r := Report{Files: countFiles([]string{"a.zig"})}
	before := r.Verdict()
	for _, p := range languages.All {
		r.Files.Languages = append(r.Files.Languages, present.Language{Name: p.Name, Files: 1})
	}
	text := r.Markdown()
	require.Equal(t, before, r.Verdict())
	for _, p := range languages.All {
		require.Contains(t, text, "\n### "+p.Name+"\n")
		for _, c := range p.Capabilities() {
			require.Contains(t, text, "| "+c.Title+" | "+strings.ReplaceAll(string(c.Level), "_", " ")+" | "+c.Means+" | "+c.Work+" |")
		}
	}
	require.Contains(t, text, "`.zig` 1. "+language.Unknown)
	require.Less(t, strings.Index(text, "## What tada can check"), strings.Index(text, "## Required checks"))
}

// An exception covers one line of one commit, and the report still shows it.
func TestHarmlessFindings(t *testing.T) {
	known := Finding{Rule: "key", File: "a_test.go", Line: 3, Commit: strings.Repeat("a", 40), Why: "made up"}
	seen := known
	seen.Why = ""
	for name, change := range map[string]func(*Finding){
		"the same": func(*Finding) {}, "rule": func(f *Finding) { f.Rule = "token" }, "file": func(f *Finding) { f.File = "b.go" },
		"line": func(f *Finding) { f.Line = 4 }, "commit": func(f *Finding) { f.Commit = strings.Repeat("a", 39) + "b" },
	} {
		found := seen
		change(&found)
		r := Report{Snapshot: Snapshot{Specification: Specification{Harmless: []Finding{known}}}}
		r.history([]Finding{found})
		if name == "the same" {
			require.Empty(t, r.Committed)
			require.Contains(t, r.Markdown(), "line 3, commit aaaaaaaaaaaa: made up")
			continue
		}
		require.Len(t, r.Committed, 1, name)
		require.Equal(t, Blocked, r.Verdict(), name)
	}
}

// Names and output are chosen by the code under test.
func TestMarkdownHoldsHostileText(t *testing.T) {
	text := Report{
		Snapshot: Snapshot{Specification: Specification{Name: "x", Repository: "fixture:x"}},
		Rounds:   1,
		Commands: []Measured{{Kind: "test", Command: "t", Failures: 1, Output: "a\n# heading\n\u202ereversed"}},
		Tests:    map[string][]Outcome{"`x`\n**Verdict: ready.**" + strings.Repeat("y", 500): {Failed}},
	}.Markdown()
	require.Contains(t, text, "\n    # heading\n")
	require.NotContains(t, text, "\u202e")
	require.NotContains(t, text, "\n**Verdict: ready.**")
	require.NotContains(t, text, strings.Repeat("y", 201))
}
