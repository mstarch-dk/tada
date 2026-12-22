package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// notMeasured are the targets that look like a check, with the reason.
var notMeasured = map[string]string{
	"github-login-test":    "waits for a person",
	"github-contract-test": "by hand, on a test repository at GitHub",
	"github-product-test":  "by hand, on a real product",
	"protection-check":     "by hand, on GitHub",
	"dev-e2e-locked":       "part of dev-e2e",
	"kind-e2e-locked":      "part of kind-e2e",
	"dev-seed-check":       "looks at the running stack",
	"kind-deps-check":      "looks at the running cluster",
	"dev-obs-smoke":        "looks at the running stack",
}

// TestEveryCheckIsMeasured fails for a new check in the Makefile that is
// missing in GNUmakefile, and for a name there that is gone.
func TestEveryCheckIsMeasured(t *testing.T) {
	content, err := os.ReadFile("../../Makefile")
	require.NoError(t, err)
	targets := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?m)^([a-z0-9-]+):`).FindAllStringSubmatch(string(content), -1) {
		targets[match[1]] = true
	}
	content, err = os.ReadFile("../../GNUmakefile")
	require.NoError(t, err)
	list := regexp.MustCompile(`(?s)TIMED := (.*?[^\\])\n`).FindStringSubmatch(string(content))
	require.NotNil(t, list)
	timed := map[string]bool{}
	for _, name := range strings.Fields(strings.ReplaceAll(list[1], "\\\n", " ")) {
		timed[name] = true
		require.True(t, targets[name], "%s is not a target", name)
	}
	for name := range containers {
		require.True(t, timed[name], name)
	}
	check := regexp.MustCompile(`-(test|e2e|e2e-locked|check|smoke)$|^scan`)
	for name := range targets {
		if check.MatchString(name) && !timed[name] && notMeasured[name] == "" {
			t.Errorf("%s is missing in TIMED of GNUmakefile", name)
		}
	}
}

func TestTaskOf(t *testing.T) {
	exists := func(id string) bool { return id == "21.7" || id == "12.20" || id == "14" || id == "2" }
	for branch, want := range map[string]string{
		"claude/task-21-7-gates-8cdd96":         "TASK-21.7",
		"claude/task-12-20-integrations-effa40": "TASK-12.20",
		"claude/task-14-affected-tests":         "TASK-14",
		"claude/task-14-3-things":               "TASK-14",
		"claude/task-2-package-mirror-93670b":   "TASK-2",
		"TASK-21-7":                             "TASK-21.7",
		"claude/task-99-unknown":                "claude/task-99-unknown",
		"claude/capability-radar":               "claude/capability-radar",
		"claude/multitask-14":                   "claude/multitask-14",
	} {
		require.Equal(t, want, taskOf(branch, exists), branch)
	}
}

func TestOutput(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	p := &parser{now: func() time.Time { return now }}
	var passedOn bytes.Buffer
	out := &tee{to: &passedOn, parse: p.line}
	text := "Waiting for the compose stack, in use by /x since 12:00:00\nWaited 40 s for the compose stack\n" +
		"=== RUN   TestFlow\n" +
		"    flow_test.go:12: --- PASS: TestQuoted (9.00s)\n" +
		"          --- FAIL: TestLastPageMayBeShorter (0.00s)\n" +
		"    --- FAIL: TestQuotedToo (9.00s)\n" +
		"--- FAIL: TestFlow (12.50s)\n" +
		"    --- PASS: TestFlow/one (2.00s)\n" +
		"        --- PASS: TestFlow/one/deep (1.00s)\n" +
		"FAIL\n" +
		"FAIL\ttada/dev/e2e\t13.000s\n" +
		strings.Repeat("x", 3*maxLine) + "\n" +
		"ok  \tstockroom\t5.000s\n" + // the tests of a fixture
		"--- PASS: TestOther (0.10s)\n" +
		"ok  \ttada/internal/auth\t10.000s\n" + // at the same time
		"ok  \ttada/internal/run\t(cached)\n" +
		"?   \ttada/internal/gen\t[no test files]\n"
	for part := range slices.Chunk([]byte(text), 7) { // as a pipe gives them
		_, err := out.Write(part)
		require.NoError(t, err)
	}
	require.Equal(t, text, passedOn.String())

	require.Equal(t, measured{
		WaitSeconds: 40, TestSeconds: 13,
		Packages: []timed{
			{Name: "tada/dev/e2e", Seconds: 13, Failed: true}, {Name: "tada/internal/auth", Seconds: 10}, {Name: "tada/internal/run", Cached: true},
		},
		Tests: []timed{
			{Name: "TestFlow", Package: "tada/dev/e2e", Seconds: 12.5, Failed: true},
			{Name: "TestFlow/one", Package: "tada/dev/e2e", Seconds: 2},
			{Name: "TestFlow/one/deep", Package: "tada/dev/e2e", Seconds: 1},
			{Name: "TestOther", Package: "tada/internal/auth", Seconds: 0.1},
		},
	}, p.result(100))
}

func TestStepsOfAScript(t *testing.T) {
	p := &parser{now: time.Now}
	for _, line := range []string{"== Terraform, without credentials (0 s)", "ok    it", "== two servers (20 s)", "== dev-e2e: make dev-e2e"} {
		p.line(line)
	}
	require.Equal(t, []timed{{Name: "Terraform, without credentials", Seconds: 20}, {Name: "two servers", Seconds: 70}}, p.result(90).Steps)
}

// project is a repository with the real GNUmakefile and a small Makefile.
func project(t *testing.T) (dir string, start func(args ...string) (string, error)) {
	t.Helper()
	dir = t.TempDir()
	tool := filepath.Join(t.TempDir(), "checktimes")
	out, err := exec.Command("go", "build", "-o", tool, ".").CombinedOutput()
	require.NoError(t, err, string(out))
	// Stands for go: GNUmakefile calls it as go run ./dev/checktimes run <target>.
	fake := filepath.Join(filepath.Dir(tool), "go")
	require.NoError(t, os.WriteFile(fake, []byte("#!/bin/sh\nshift 2\nexec "+tool+" \"$@\"\n"), 0o755)) //nolint:gosec // a program
	content, err := os.ReadFile("../../GNUmakefile")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "GNUmakefile"), content, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "Makefile"), []byte(`.PHONY: check test lint auth-test other
check:
	@$(MAKE) --no-print-directory test auth-test
test:
	@echo unit
auth-test:
	@echo "RUN is $(RUN)"
lint:
	@echo broken >&2; exit 3
other:
	@echo other
`), 0o600))
	for _, args := range [][]string{
		{"init", "--quiet", "--initial-branch", "claude/task-7-things"}, {"add", "."},
		{"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "--quiet", "--message", "one"},
	} {
		_, err := git(dir, args...)
		require.NoError(t, err)
	}
	return dir, func(args ...string) (string, error) {
		cmd := exec.Command("make", append(args, "GO="+fake)...)
		cmd.Dir = dir
		// Not what the make around this test sets.
		for _, one := range os.Environ() {
			switch name, _, _ := strings.Cut(one, "="); name {
			case "CI", "MAKEFLAGS", "MAKELEVEL", "MFLAGS", "GO", "RUN", "WITH", "TADA_TASK", parentVariable:
			default:
				cmd.Env = append(cmd.Env, one)
			}
		}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

func TestRunThroughMake(t *testing.T) {
	dir, start := project(t)
	name := filepath.Join(dir, ".git", "tada-check-times", "runs.jsonl")

	out, err := start("other")
	require.NoError(t, err, out)
	require.Equal(t, "other\n", out)
	require.NoFileExists(t, name)

	out, err = start("check", "RUN=TestOne")
	require.NoError(t, err, out)
	require.Equal(t, "unit\nRUN is TestOne\n", out)
	records, err := load(name)
	require.NoError(t, err)
	require.Len(t, records, 3)
	unit, auth, check := records[0], records[1], records[2]
	require.Equal(t, []string{"test", "auth-test", "check"}, []string{unit.Check, auth.Check, check.Check})
	require.Equal(t, check.ID, unit.Parent)
	require.Equal(t, check.ID, auth.Parent)
	require.Empty(t, check.Parent)
	require.Equal(t, map[string]string{"RUN": "TestOne"}, auth.Args)
	require.Equal(t, passed, auth.Result)
	require.Equal(t, "claude/task-7-things", auth.Branch)
	require.False(t, auth.Dirty)
	require.Greater(t, check.Seconds, unit.Seconds+auth.Seconds)

	out, err = start("lint")
	require.Error(t, err)
	require.Contains(t, out, "broken")
	records, err = load(name)
	require.NoError(t, err)
	require.Equal(t, failed, records[3].Result)

	// Without a place for the record, the check still counts.
	require.NoError(t, os.RemoveAll(filepath.Dir(name)))
	require.NoError(t, os.WriteFile(filepath.Dir(name), nil, 0o600))
	out, err = start("test")
	require.NoError(t, err, out)
	require.Contains(t, out, "unit\n")
	require.Contains(t, out, "not recorded")
	_, err = start("lint")
	require.Error(t, err)
}

func TestTotals(t *testing.T) {
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	records := []record{
		{ID: "a", Parent: "c", Source: live, Check: "test", Task: "TASK-1", Commit: "x", Result: passed, Start: at, Seconds: 10, measured: measured{TestSeconds: 4}},
		{ID: "b", Parent: "c", Source: live, Check: "dev-e2e", Task: "TASK-1", Commit: "x", Result: failed, Start: at, Seconds: 60, measured: measured{WaitSeconds: 20, TestSeconds: 30}},
		{ID: "c", Source: live, Check: "check", Task: "TASK-1", Commit: "x", Result: failed, Start: at, Seconds: 75},
		{ID: "d", Source: live, Check: "test", Task: "TASK-1", Commit: "x", Result: passed, Start: at.Add(time.Hour), Seconds: 2},
		// Of a make check that was killed, so that it has no record.
		{ID: "e", Parent: "gone", Source: live, Check: "test", Task: "TASK-2", Commit: "y", Result: passed, Start: at.Add(48 * time.Hour), Seconds: 5},
	}
	tasks := byTask(records)
	one := tasks["TASK-1"]
	require.InDelta(t, 77, one.total, 0.01)
	require.Equal(t, []int{1, 1, 1}, []int{one.checks, one.byHand, one.failed})
	require.InDelta(t, 5, tasks["TASK-2"].total, 0.01)

	checks, besides := byCheck(records)
	require.InDelta(t, 5, besides, 0.01)
	require.InDelta(t, 17, checks["test"].total, 0.01)
	require.Equal(t, 1, checks["test"].repeats)
	require.InDelta(t, 10, checks["dev-e2e"].rest, 0.01)

	left, err := only(records, "2", "2026-12-21")
	require.NoError(t, err)
	require.Len(t, left, 1)
	_, err = only(records, "", "yesterday")
	require.Error(t, err)
}

func TestParallelSubtests(t *testing.T) {
	tests := byTest([]record{{Check: "promotion-test", measured: measured{
		Tests: []timed{{Name: "TestStops", Package: "p"}, {Name: "TestStops/pushed", Package: "p", Seconds: 6}, {Name: "TestStops/opened", Package: "p", Seconds: 5}},
		Steps: []timed{{Name: "a/b", Seconds: 2}},
	}}})
	require.Len(t, tests, 2)
	require.InDelta(t, 6, tests["promotion-test\tTestStops"].total, 0.01)
}
