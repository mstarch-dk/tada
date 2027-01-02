package github

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	protectedpaths "tada/definitions/protected-paths"
	"tada/internal/gitclone"
	"tada/internal/producthost"
	"tada/internal/protection"
)

// hub is what GitHub says about market-radar, and what main has.
type hub struct {
	about      map[string]any
	rules      []map[string]any
	codeowners string
	status     int // of every answer, if it is not zero
	writes     int
}

func (h *hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const path = "/repos/mstarch-dk/market-radar"
	answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	if r.Method != http.MethodGet { // protection.Apply makes the rules
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		body["id"], body["updated_at"], body["current_user_can_bypass"] = len(h.rules)+1, "2026-12-21T20:00:00Z", "never"
		h.rules = append(h.rules, body)
		h.writes++
		return
	}
	if h.status != 0 {
		http.Error(w, "a text of GitHub", h.status)
		return
	}
	switch name := strings.TrimPrefix(r.URL.Path, path); {
	case name == "":
		answer(h.about)
	case name == "/rulesets":
		answer(h.rules)
	case strings.HasPrefix(name, "/rulesets/"):
		one := map[string]any{}
		for key, value := range h.rules[name[len(name)-1]-'1'] {
			if key != "bypass_actors" { // the app may not see it
				one[key] = value
			}
		}
		answer(one)
	case strings.HasPrefix(name, "/contents/"):
		answer(map[string]any{"content": base64.StdEncoding.EncodeToString([]byte(h.codeowners))})
	default:
		http.NotFound(w, r)
	}
}

// TestConditions: criterion 1 of TASK-30.2, each condition of ADR-0040 as
// integrations sees it with the rights of the app.
func TestConditions(t *testing.T) {
	const product = "mstarch-dk/market-radar"
	products, err := protection.Products()
	require.NoError(t, err)
	h := &hub{about: map[string]any{"private": false, "visibility": "public", "default_branch": "main"}, codeowners: protectedpaths.Codeowners(products[0].Name, products[0].Owner)}
	server := httptest.NewServer(h)
	defer server.Close()
	require.NoError(t, protection.GitHub{API: server.URL, Token: "owner"}.Apply(t.Context(), products[0]))
	writes := h.writes

	root := t.TempDir()
	dir := filepath.Join(root, product+".git")
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(dir, ".github/workflows"), 0o700))
	run("init", "--quiet", "--initial-branch=main")
	workflow := func(name, content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, ".github/workflows", name), []byte(content), 0o600))
		run("add", "--all")
		run("commit", "--quiet", "--allow-empty", "--message", "x")
	}
	workflow("ci.yml", "on: [push, pull_request]\njobs: {a: {steps: [{run: make test}]}}")
	workflow("release.yml", "on: {push: {tags: ['v*']}}\npermissions: {contents: write}\njobs: {a: {steps: [{run: x, env: {K: '${{ secrets.KEY }}'}}]}}")

	clone, err := gitclone.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	on := New(server.URL, "file://"+root, fixed("app"))
	see := func() producthost.Conditions {
		t.Helper()
		look, err := on.Conditions(t.Context(), product, clone)
		require.NoError(t, err)
		return look
	}
	look := see()
	require.Equal(t, producthost.Verdict{}, look.Judge(), "criterion 4 of TASK-68.4: the same rules as before are enough")
	require.False(t, look.Private)
	require.Equal(t, "2026-12-21", look.RulesChanged.UTC().Format("2006-01-02"))

	// The hard minimum: what stops the app from merging, pushing and making a tag.
	for _, test := range []struct {
		want       []string
		do, repair func()
	}{
		{[]string{"merge into main", "push to main"}, func() { h.rules[1]["enforcement"] = "disabled" }, func() { h.rules[1]["enforcement"] = "active" }},
		{[]string{"merge into main", "push to main"}, func() { h.rules[1]["current_user_can_bypass"] = "pull_requests_only" }, func() { h.rules[1]["current_user_can_bypass"] = "never" }},
		{[]string{"cannot see whether its account could merge", "cannot see whether its account could push to main"}, func() { delete(h.rules[1], "current_user_can_bypass") }, func() { h.rules[1]["current_user_can_bypass"] = "never" }},
		{[]string{"push tags"}, func() { h.rules[3]["enforcement"] = "evaluate" }, func() { h.rules[3]["enforcement"] = "active" }},
		{[]string{"push tags"}, func() {
			h.rules[3]["conditions"] = map[string]any{"ref_name": map[string]any{"include": []any{"~ALL"}, "exclude": []any{"refs/tags/x"}}}
		}, func() {
			h.rules[3]["conditions"] = map[string]any{"ref_name": map[string]any{"include": []any{"~ALL"}, "exclude": []any{}}}
		}},
		{[]string{"default branch is dev"}, func() { h.about["default_branch"] = "dev" }, func() { h.about["default_branch"] = "main" }},
	} {
		test.do()
		refused := see().Judge().Refused
		require.Len(t, refused, len(test.want))
		for i, want := range test.want {
			require.Contains(t, refused[i], want)
		}
		test.repair()
		require.Empty(t, see().Judge().Refused, test.want)
	}

	for _, test := range []struct {
		want       string
		do, repair func()
	}{
		{`which reaches: KEY`,
			func() {
				workflow("ci.yml", "on: pull_request\njobs: {a: {steps: [{run: x, env: {K: '${{ secrets.KEY }}'}}]}}")
			},
			func() { workflow("ci.yml", "on: pull_request") }},
		{`which reaches: contents: write`,
			func() { workflow("other.yaml", "on: pull_request_target\npermissions: {contents: write}") },
			func() { workflow("other.yaml", "on: pull_request_target") }},
		{"cannot be judged", func() { workflow("other.yaml", "on: [") }, func() { workflow("other.yaml", "on: push") }},
		{"cannot be read", func() { workflow("other.yaml", "# "+strings.Repeat("x", workflowSize)) }, func() { workflow("other.yaml", "on: push") }},
		{"rules at GitHub are not complete", func() { h.rules[1]["enforcement"] = "disabled" }, func() { h.rules[1]["enforcement"] = "active" }},
		{"CODEOWNERS", func() { h.codeowners += "x" }, func() { h.codeowners = strings.TrimSuffix(h.codeowners, "x") }},
		{"the app of tada has an exception", func() { h.rules[0]["current_user_can_bypass"] = "always" }, func() { h.rules[0]["current_user_can_bypass"] = "never" }},
		{"without the newest main", func() { h.rules[2]["enforcement"] = "disabled" }, func() { h.rules[2]["enforcement"] = "active" }},
		{"without the approval of the owner", func() { h.rules[2]["enforcement"] = "disabled" }, func() { h.rules[2]["enforcement"] = "active" }},
	} {
		test.do()
		require.Contains(t, strings.Join(see().Judge().Approval, "; "), test.want)
		test.repair()
		require.Equal(t, producthost.Verdict{}, see().Judge(), test.want)
	}

	h.about["private"], h.about["visibility"] = true, "internal"
	require.False(t, see().Private, "everybody in the enterprise can read it")
	h.about["visibility"] = "private"
	require.True(t, see().Private)
	require.Len(t, see().Judge().Shown, 1, "drafts depend on the plan")

	h.status = http.StatusForbidden
	_, err = on.Conditions(t.Context(), product, clone)
	require.Error(t, err, "no answer is not a good one")
	h.status = 0

	// A repository that tada has no rules for.
	require.NoError(t, os.MkdirAll(filepath.Join(root, "acme"), 0o700))
	require.NoError(t, os.Symlink(dir, filepath.Join(root, "acme/other.git")))
	h.about["private"], h.about["visibility"] = false, "public"
	unknown := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = strings.Replace(r.URL.Path, "acme/other", product, 1)
		h.ServeHTTP(w, r)
	}))
	defer unknown.Close()
	other, err := New(unknown.URL, "file://"+root, fixed("app")).Conditions(t.Context(), "acme/other", clone)
	require.NoError(t, err)
	require.Len(t, other.Judge().Approval, 1)
	require.Contains(t, other.Judge().Approval[0], "definitions/products")
	require.Empty(t, other.Judge().Refused, "the minimum depends on what the rules do")
	h.rules = nil
	other, err = New(unknown.URL, "file://"+root, fixed("app")).Conditions(t.Context(), "acme/other", clone)
	require.NoError(t, err)
	require.Len(t, other.Judge().Refused, 3)
	require.Equal(t, writes, h.writes, "a look changes nothing")
}
