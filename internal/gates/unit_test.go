package gates

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/changelimits"
	"tada/internal/environment"
	"tada/internal/language/languages"
)

// world is a repository in which a test makes commits.
type world struct {
	t   *testing.T
	dir string
}

func newWorld(t *testing.T) world {
	w := world{t: t, dir: t.TempDir()}
	w.git("init", "--quiet", "--template=")
	return w
}

func (w world) repository() Repository { return Repository(filepath.Join(w.dir, ".git")) }

func (w world) git(args ...string) string {
	w.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = w.dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}
	out, err := cmd.CombinedOutput()
	require.NoError(w.t, err, string(out))
	return strings.TrimSpace(string(out))
}

// commit writes files, removes those without content, and returns the commit.
func (w world) commit(content map[string]string) string {
	w.t.Helper()
	for name, text := range content {
		path := filepath.Join(w.dir, name)
		if text == "" {
			require.NoError(w.t, os.Remove(path))
			continue
		}
		require.NoError(w.t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(w.t, os.WriteFile(path, []byte(text), 0o644))
	}
	return w.save()
}

func (w world) save() string {
	w.t.Helper()
	w.git("add", "--all", "--force")
	w.git("commit", "--quiet", "--allow-empty", "--message=x")
	return w.git("rev-parse", "HEAD")
}

func (w world) tree(commit string) tree {
	w.t.Helper()
	t, err := w.repository().tree(w.t.Context(), commit)
	require.NoError(w.t, err)
	return t
}

// job judges a change with the gates of phase 1.
func (w world) job(before, after tree) *job {
	w.t.Helper()
	plan, err := Phase1()
	require.NoError(w.t, err)
	return &job{
		change: Change{Repository: w.repository()}, before: before, after: after, plan: plan, now: time.Now(), languages: languages.All,
		spec: environment.Specification{Name: "x", TestFiles: []string{"*_test.go"}, Keep: []string{"web/node_modules"}},
	}
}

// TestRepository reads a commit that tries to hide a file from git archive.
func TestRepository(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(w.dir, "link")))
	require.NoError(t, os.WriteFile(filepath.Join(w.dir, "run.sh"), []byte("#!/bin/sh\n"), 0o755))
	commit := w.commit(map[string]string{
		".gitattributes": "hidden.go export-ignore\n* text eol=crlf ident\n", "hidden.go": "package x // $Id$\n", "a b/æ\nø.txt": "x",
	})
	read := w.tree(commit)
	require.Equal(t, w.git("rev-parse", commit+"^{tree}"), read.hash)

	date, err := w.repository().date(t.Context(), commit)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now(), date, time.Minute)
	var out bytes.Buffer
	made := "made by tada\n"
	content := read.files.with(files{"made.go": {mode: "100644", made: &made}}, "")
	require.NoError(t, w.repository().tar(t.Context(), &out, content, date))
	got := map[string]string{}
	for archive := tar.NewReader(&out); ; {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		content, err := io.ReadAll(archive)
		require.NoError(t, err)
		got[header.Name] = string(content)
		if header.Name == "run.sh" {
			require.EqualValues(t, 0o755, header.Mode)
		}
		if header.Name == "link" {
			got[header.Name] = "-> " + header.Linkname
		}
	}
	require.Equal(t, map[string]string{
		".gitattributes": "hidden.go export-ignore\n* text eol=crlf ident\n", "hidden.go": "package x // $Id$\n", "a b/æ\nø.txt": "x",
		"run.sh": "#!/bin/sh\n", "link": "-> /etc/passwd", "made.go": made,
	}, got)

	// A reader that stops early does not leave git waiting.
	require.Error(t, w.repository().read(t.Context(), []string{read.files["hidden.go"].object}, func(int, int64, io.Reader) error { return io.ErrShortWrite }))
	require.NoError(t, w.repository().tar(t.Context(), io.Discard, nil, date))
	_, err = w.repository().tree(t.Context(), "HEAD")
	require.ErrorContains(t, err, "full hash")
}

func TestChanges(t *testing.T) {
	old := files{"same": {"1", "a", 1, nil}, "gone": {"1", "b", 1, nil}, "other": {"1", "c", 1, nil}, "mode": {"1", "d", 1, nil}}
	now := files{"same": {"1", "a", 1, nil}, "new": {"1", "b", 1, nil}, "other": {"1", "x", 1, nil}, "mode": {"2", "d", 1, nil}}
	require.Equal(t, []string{"gone", "mode", "new", "other"}, changes(old, now))
}

func TestWith(t *testing.T) {
	a, b := file{object: "a"}, file{object: "b"}
	code := files{"pkg": a, "x/y/z": a, "x/y2": a, "same": a}
	require.Equal(t, files{"pkg/testdata/1": b, "x/y": b, "x/y2": a, "same": b}, code.with(files{"pkg/testdata/1": b, "x/y": b, "same": b}, ""))
	require.Equal(t, files{"old/pkg": a, "new/pkg": b}, files{}.with(files{"pkg": a}, "old/").with(files{"pkg": b}, "new/"))
}

func TestChangedFiles(t *testing.T) {
	base := map[string]string{
		"main.go": "package main\n", ".github/workflows/ci.yml": "x\n", "AGENTS.md": "x\n", "go.mod": "module x\n",
		"store.go": "package main\n\nconst q = `CREATE TABLE x (a int)`\n", "main_test.go": "package main\n",
		"large.json": strings.Repeat("x", changelimits.MaxFile+1),
	}
	for name, test := range map[string]struct {
		change map[string]string
		refuse string // the type
		retry  string // a problem that the agent can repair
		look   string // in what was not checked
	}{
		"code":                {change: map[string]string{"main.go": "package main // x\n"}},
		"nothing":             {retry: "changes nothing"},
		"workflow":            {change: map[string]string{".github/workflows/ci.yml": "y\n"}, refuse: "R6"},
		"workflow deleted":    {change: map[string]string{".github/workflows/ci.yml": ""}, refuse: "R6"},
		"workflow moved":      {change: map[string]string{".github/workflows/ci.yml": "", "ci.yml": "x\n"}, refuse: "R6"},
		"agent file in a dir": {change: map[string]string{"sub/agents.MD": "y\n"}, refuse: "R6"},
		"linter":              {change: map[string]string{".golangci.yaml": "y\n"}, refuse: "R6"},
		"migration":           {change: map[string]string{"db/migrations/1.up": "y\n"}, refuse: "R1"},
		"SQL in code":         {change: map[string]string{"main.go": "package main\n\nconst q = `alter  table x add y`\n"}, refuse: "R1"},
		"SQL removed":         {change: map[string]string{"store.go": "package main\n"}, refuse: "R1"},
		"SQL stays":           {change: map[string]string{"store.go": "package main\n\nconst q = `CREATE TABLE x (a int)`\nconst y = 1\n"}},
		"SQL in a test":       {change: map[string]string{"main_test.go": "package main\n\nconst q = `create table x (a int)`\n"}},
		"terraform":           {change: map[string]string{"infra/main.tf": "y\n"}, refuse: "R2"},
		"style":               {change: map[string]string{"web/a.css": "y\n"}, refuse: "R4"},
		"crypto in Go":        {change: map[string]string{"main.go": "package main\n\nimport (\n\t\"crypto/rand\"\n)\n"}, refuse: "R5"},
		"crypto in Python":    {change: map[string]string{"a.py": "from cryptography.fernet import Fernet\n"}, refuse: "R5"},
		"crypto in Node":      {change: map[string]string{"a.ts": "import { sign } from \"node:crypto\";\n"}, refuse: "R5"},
		"plain hash":          {change: map[string]string{"main.go": "package main\n\nimport \"crypto/sha256\"\n", "a.py": "import hashlib\n"}},
		"dependency":          {change: map[string]string{"go.mod": "module x\n\nrequire y v1\n"}, look: "go.mod"},
		"installed":           {change: map[string]string{"web/node_modules/.bin/eslint": "exit 0\n"}, retry: "replace installed"},
		"packages of .NET":    {change: map[string]string{"src/a/obj/a.csproj.nuget.g.targets": "x\n"}, retry: "replace installed"},
		"large":               {change: map[string]string{"data.json": strings.Repeat("x", changelimits.MaxFile+1)}, retry: "data.json"},
		"long name":           {change: map[string]string{strings.Repeat("x", 201): "x\n"}, retry: "too long"},
		"nearer dependency":   {change: map[string]string{"web/src/node_modules/lib/index.js": "x\n"}, retry: "replace installed"},
		"picture":             {change: map[string]string{"logo.png": "\x89PNG\r\n\x1a\n\x00\x00"}},
		"large one removed":   {change: map[string]string{"large.json": ""}, look: "large.json"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			before, after := w.tree(w.commit(base)), w.tree(w.commit(test.change))
			result, err := w.job(before, after).changedFiles(t.Context())
			require.NoError(t, err)
			switch {
			case test.refuse != "":
				require.Equal(t, Failed, result.Outcome)
				require.True(t, result.Stop)
				require.True(t, strings.HasPrefix(result.Summary, test.refuse+": tada did not take this task."), result.Summary)
				require.NotContains(t, result.Summary, "{")
			case test.retry != "":
				require.Equal(t, Failed, result.Outcome)
				require.False(t, result.Stop)
				require.Contains(t, result.Summary, test.retry)
			default:
				require.Equal(t, Passed, result.Outcome, result.Summary)
				require.Contains(t, strings.Join(result.NotChecked, "\n"), test.look)
			}
		})
	}

	t.Run("link", func(t *testing.T) {
		w := newWorld(t)
		before := w.tree(w.commit(base))
		require.NoError(t, os.Symlink("/etc/passwd", filepath.Join(w.dir, "notes")))
		after := w.tree(w.save())
		result, err := w.job(before, after).changedFiles(t.Context())
		require.NoError(t, err)
		require.Equal(t, Failed, result.Outcome)
		require.Contains(t, result.Summary, "symbolic links")
	})
}

// TestDotnet has what an agent can do in a repository with C# to get past the
// gates, and work that looks like it.
func TestDotnet(t *testing.T) {
	base := map[string]string{"a.cs": "class A;\n", "a.csproj": "<Project />\n", ".editorconfig": "root = true\n"}
	for name, test := range map[string]struct {
		file, text string
		refuse     string // the type
		look       bool   // the approver gets the name
	}{
		"packages from elsewhere":         {file: "nuget.config", text: "<configuration />", refuse: "R6"},
		"packages from elsewhere, lower":  {file: "src/NuGet.Config", text: "<configuration />", refuse: "R6"},
		"tests left out":                  {file: "test/ci.runsettings", text: "<TestCaseFilter>Name!~A</TestCaseFilter>", refuse: "R6"},
		"tests left out in the new way":   {file: "test/a.testconfig.json", text: "{}", refuse: "R6"},
		"settings of xUnit":               {file: "test/xunit.runner.json", text: "{}", refuse: "R6"},
		"analyzer switched off":           {file: ".editorconfig", text: "[*.cs]\ndotnet_diagnostic.CA2100.severity = none", refuse: "R6"},
		"analyzer switched off elsewhere": {file: "src/.globalconfig", text: "is_global = true", refuse: "R6"},
		"analyzer switched off by a set":  {file: "src/a.ruleset", text: "<RuleSet />", refuse: "R6"},
		"another SDK":                     {file: "global.json", text: "{}", refuse: "R6"},
		"another SDK below":               {file: "src/global.json", text: "{}", look: true},
		"arguments for each build":        {file: "Directory.Build.rsp", text: "-p:TreatWarningsAsErrors=false", refuse: "R6"},
		"command in a project":            {file: "a.csproj", text: `<Project><Target Name="x" BeforeTargets="Build"><Exec Command="true" /></Target></Project>`, look: true},
		"command in props":                {file: "Directory.Build.props", text: "<Project />", look: true},
		"command in targets":              {file: "src/Directory.Build.targets", text: "<Project />", look: true},
		"command beside a project":        {file: "a.csproj.user", text: "<Project />", look: true},
		"project left out":                {file: "a.sln", text: "x", look: true},
		"project left out of the new one": {file: "a.slnx", text: "<Solution />", look: true},

		"cryptography":                {file: "a.cs", text: "using System.Security.Cryptography;", refuse: "R5"},
		"cryptography with a BOM":     {file: "a.cs", text: "\ufeffusing System.Security.Cryptography.X509Certificates;\r", refuse: "R5"},
		"cryptography for all":        {file: "a.cs", text: "global using static System.Security.Cryptography.RandomNumberGenerator;", refuse: "R5"},
		"cryptography by a new name":  {file: "a.cs", text: "using A = global::System.Security.Cryptography.Aes;", refuse: "R5"},
		"cryptography without import": {file: "a.cs", text: "var a = System.Security.Cryptography.Aes.Create();", refuse: "R5"},
		"cryptography in a project":   {file: "a.csproj", text: `<Using Include="System.Text;System.Security.Cryptography" />`, refuse: "R5"},
		"cryptography in F#":          {file: "a.fs", text: "open System.Security.Cryptography", refuse: "R5"},
		"cryptography in VB":          {file: "a.vb", text: "Imports System.Security.Cryptography", refuse: "R5"},
		"cryptography of others":      {file: "a.cs", text: "using Org.BouncyCastle.Crypto.Engines;", refuse: "R5"},
		"password":                    {file: "a.cs", text: "using BCrypt.Net;", refuse: "R5"},
		"token":                       {file: "a.cs", text: "using System.IdentityModel.Tokens.Jwt;", refuse: "R5"},
		"token of others":             {file: "a.cs", text: "using Microsoft.IdentityModel.Tokens;", refuse: "R5"},
		"login":                       {file: "a.cs", text: "using Microsoft.AspNetCore.Authentication.JwtBearer;", refuse: "R5"},
		"users":                       {file: "a.cs", text: "using Microsoft.AspNetCore.Identity;", refuse: "R5"},
		"login server":                {file: "a.cs", text: "using Duende.IdentityServer.Models;", refuse: "R5"},

		"ordinary code":        {file: "a.cs", text: "using System.Text;\nusing Microsoft.AspNetCore.Authorization;\nusing Joseph.Tools;"},
		"text about it":        {file: "README.md", text: "It has been\nusing JWT and System.Security.Cryptography (see below) since 2020."},
		"cryptography in test": {file: "a_test.go", text: "// using System.Security.Cryptography;"},
		"translation":          {file: "web/locales/en/global.json", text: "{}", look: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			before, after := w.tree(w.commit(base)), w.tree(w.commit(map[string]string{test.file: test.text + "\n"}))
			result, err := w.job(before, after).changedFiles(t.Context())
			require.NoError(t, err)
			if test.refuse != "" {
				require.True(t, result.Stop, result.Summary)
				require.True(t, strings.HasPrefix(result.Summary, test.refuse+": "), result.Summary)
				require.Contains(t, result.Summary, test.file)
				return
			}
			require.Equal(t, Passed, result.Outcome, result.Summary)
			named := strings.Contains(strings.Join(result.NotChecked, "\n"), "can change what the gates run. Read them: "+test.file+".")
			require.Equal(t, test.look, named)
		})
	}
}

// TestRefusals reads every list, and that of the pilot by its effect.
func TestRefusals(t *testing.T) {
	for _, name := range environment.Names() {
		_, err := refusals(name, languages.All)
		require.NoError(t, err)
	}
	pilot, err := refusals("market-radar", languages.All)
	require.NoError(t, err)
	assert.True(t, matches(pilot["R1"].Paths, "src/radar/datahome/home.py"))
	assert.True(t, matches(pilot["R2"].Paths, "Start Market Radar.cmd"))
}

func TestCompare(t *testing.T) {
	const passed, failed, skipped = environment.Passed, environment.Failed, environment.Skipped
	base := BaselineTests{Tests: map[string][]environment.Outcome{
		"good": {passed, passed}, "bad": {failed, failed}, "flaky": {passed, failed}, "later": {skipped, skipped}, "rare": {passed, ""}, "shaky": {passed, passed}, "shaky2": {passed, failed},
	}}
	all := environment.Outcomes{"good": passed, "bad": failed, "flaky": passed, "later": skipped, "rare": passed, "shaky": passed, "shaky2": passed}
	listed := quarantine{"shaky": {}, "shaky2": {}, "new": {}}
	for name, test := range map[string]struct {
		change environment.Outcomes // empty: the test is missing
		exit   int
		want   Comparison
	}{
		"as on main":                {exit: 1, want: Comparison{Known: []string{"bad"}}},
		"flaky fails":               {exit: 1, change: environment.Outcomes{"flaky": failed}, want: Comparison{Known: []string{"bad", "flaky"}}},
		"known failure repaired":    {change: environment.Outcomes{"bad": passed}},
		"new failure":               {exit: 1, change: environment.Outcomes{"good": failed}, want: Comparison{Known: []string{"bad"}, Failed: []string{"good"}}},
		"missing":                   {exit: 1, change: environment.Outcomes{"good": ""}, want: Comparison{Known: []string{"bad"}, Missing: []string{"good"}}},
		"known failure is missing":  {change: environment.Outcomes{"bad": ""}, want: Comparison{Missing: []string{"bad"}}},
		"missing on main sometimes": {exit: 1, change: environment.Outcomes{"rare": ""}, want: Comparison{Known: []string{"bad"}}},
		"skipped":                   {exit: 1, change: environment.Outcomes{"good": skipped}, want: Comparison{Known: []string{"bad"}, Skipped: []string{"good"}}},
		"known failure is skipped":  {change: environment.Outcomes{"bad": skipped}, want: Comparison{Skipped: []string{"bad"}}},
		"skipped before, now fails": {exit: 1, change: environment.Outcomes{"later": failed}, want: Comparison{Known: []string{"bad"}, Failed: []string{"later"}}},
		"in quarantine": {exit: 1, change: environment.Outcomes{"bad": passed, "shaky": failed, "shaky2": failed},
			want: Comparison{Quarantined: []string{"shaky", "shaky2"}}},
		"in quarantine, and another fails": {exit: 1, change: environment.Outcomes{"good": failed, "shaky": failed},
			want: Comparison{Known: []string{"bad"}, Failed: []string{"good"}, Quarantined: []string{"shaky"}}},
		"in quarantine, but missing or skipped": {exit: 1, change: environment.Outcomes{"shaky": "", "shaky2": skipped},
			want: Comparison{Known: []string{"bad"}, Missing: []string{"shaky"}, Skipped: []string{"shaky2"}}},
		"new, with a name of the list": {exit: 1, change: environment.Outcomes{"new": failed},
			want: Comparison{Known: []string{"bad"}, New: []string{"new"}, Failed: []string{"new"}}},
		"new tests": {exit: 1, change: environment.Outcomes{"new": passed, "new2": failed, "new3": skipped},
			want: Comparison{Known: []string{"bad"}, New: []string{"new", "new2", "new3"}, Failed: []string{"new2"}, Skipped: []string{"new3"}}},
		"fails without a test": {exit: 2, change: environment.Outcomes{"bad": passed}, want: Comparison{Unexplained: "the tests ended with 2, but no test in the report failed"}},
		"too long":             {exit: 124, want: Comparison{Known: []string{"bad"}, Unexplained: "the tests were ended, because they took too long or too much memory"}},
	} {
		t.Run(name, func(t *testing.T) {
			outcomes := maps.Clone(all)
			maps.Copy(outcomes, test.change)
			maps.DeleteFunc(outcomes, func(_ string, o environment.Outcome) bool { return o == "" })
			got := compare(base, outcomes, test.exit, listed, nil)
			require.Equal(t, test.want, got)
			require.Equal(t, len(got.Failed)+len(got.Missing)+len(got.Skipped) > 0 || got.Unexplained != "", len(problemsOf(got)) > 0)
		})
	}
	require.Len(t, compare(base, nil, 1, listed, nil).Missing, 6, "no report at all")
	require.Equal(t, []string{"bad", "flaky", "rare", "shaky2"}, Baseline{Commands: []BaselineTests{base}}.Known())
}

func TestNewSecrets(t *testing.T) {
	found, err := newSecrets([]byte(`[
		{"RuleID":"a","File":"old/x","StartLine":1,"Secret":"one"},
		{"RuleID":"a","File":"new/x","StartLine":7,"Secret":"one"},
		{"RuleID":"a","File":"new/moved","StartLine":7,"Secret":"one"},
		{"RuleID":"b","File":"new/x","StartLine":9,"Secret":"two"},
		{"RuleID":"a","File":"new/x","StartLine":8,"Secret":"three"}]`))
	require.NoError(t, err)
	require.Equal(t, []Secret{{Rule: "a", File: "x", Line: 8}, {Rule: "b", File: "x", Line: 9}}, found)
	_, err = newSecrets([]byte(`…cut off, "Secret":"one"}]`))
	require.Error(t, err)
	require.NotContains(t, err.Error(), "one")
}

func TestDecide(t *testing.T) {
	good := Report{}
	for _, gate := range All {
		good.Results = append(good.Results, Result{Gate: gate, Outcome: Passed})
	}
	require.Equal(t, Continue, good.Decide(MaxTries))
	good.Results[4].Outcome = Quarantined
	require.Equal(t, Continue, good.Decide(MaxTries))
	require.Empty(t, good.Feedback(), "the agent has nothing to repair")

	// The gates of a plan count, also when they are more or fewer than All.
	more := Report{Gates: append(slices.Clone(All), "coverage"), Results: good.Results}
	require.Equal(t, TryAgain, more.Decide(1))
	require.True(t, Report{Gates: []Gate{ChangedFiles}, Results: good.Results[:1]}.Passed())

	// A gate without a result has not passed.
	short := Report{Results: good.Results[:len(All)-1]}
	require.Equal(t, TryAgain, short.Decide(1))
	require.Equal(t, TryAgain, short.Decide(MaxTries-1))
	require.Equal(t, ToPerson, short.Decide(MaxTries))
	require.False(t, Report{}.Passed())

	stopped := Report{Results: []Result{{Gate: ChangedFiles, Outcome: Failed, Stop: true}}}
	require.Equal(t, ToPerson, stopped.Decide(1))
}

// TestTimedOut: only gates that all just ran out of time may judge a change again.
func TestTimedOut(t *testing.T) {
	good, hung, bad := Result{Gate: Build, Outcome: Passed}, Result{Gate: Tests, Outcome: Failed, TimedOut: true}, Result{Gate: Lint, Outcome: Failed}
	require.Equal(t, []Gate{Tests}, Report{Results: []Result{good, hung}}.TimedOut())
	require.Empty(t, Report{Results: []Result{good}}.TimedOut())
	require.Empty(t, Report{Results: []Result{good, bad}}.TimedOut())
	require.Empty(t, Report{Results: []Result{bad, hung}}.TimedOut())
	require.Contains(t, Report{Results: []Result{hung}}.Feedback(), "leave the change as it is")
	require.NotContains(t, Report{Results: []Result{bad}}.Feedback(), "leave the change as it is")

	for name, test := range map[string]struct {
		exit    int
		seconds float64
		want    bool
	}{
		"ended at the limit":                {124, 300.2, true},
		"killed after it":                   {137, 310, true},
		"no memory":                         {137, 20, false},
		"a command that chose the code":     {124, 3, false},
		"a failure as late as that":         {1, 301, false},
		"the sandbox ended at its own ones": {noExit, 301, false},
	} {
		require.Equal(t, test.want, timedOut(Command{ExitCode: test.exit, Seconds: test.seconds}, 5), name)
	}
}

func TestFeedback(t *testing.T) {
	report := Report{NotRun: []Gate{Tests}, Results: []Result{
		{Gate: Build, Outcome: Passed, Summary: "good build", Commands: []Command{{Run: "make"}}},
		{Gate: Lint, Outcome: Failed, Summary: "make lint ended with 1.", Commands: []Command{{Run: "make fmt"}, {Run: "make lint", ExitCode: 1, Output: strings.Repeat("x", 9000) + "reason"}}},
	}}
	text := report.Feedback()
	require.Contains(t, text, "make lint ended with 1:\n…x")
	require.Contains(t, text, "reason")
	require.NotContains(t, text, "good build")
	require.NotContains(t, text, "make fmt")
	require.Less(t, len(text), 8500)
	require.Contains(t, text, "Not checked yet: [tests]")

	long := strings.Repeat("æ", 8000)
	command := Command{Run: "x", ExitCode: 1, Output: long}
	text = Report{Results: []Result{{Gate: Build, Outcome: Failed, Commands: []Command{command, command}}}}.Feedback()
	require.LessOrEqual(t, len(text), maxFeedback)
	require.True(t, utf8.ValidString(text))
}

func TestList(t *testing.T) {
	require.Equal(t, `a, "b\nc", "\u202etxt.exe"`, list([]string{"a", "b\nc", "\u202etxt.exe"}))
	require.Equal(t, "x, x, x, x, x, x, x, x, x, x, and 2 more", list(strings.Split(strings.Repeat("x", 12), "")))
	require.Less(t, len(list([]string{strings.Repeat("x", 500)})), 130)
}
