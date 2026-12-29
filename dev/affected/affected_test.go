package main

import (
	"maps"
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

const root = "../.."

func rules(t *testing.T) selector {
	t.Helper()
	s, err := newSelector(root)
	require.NoError(t, err)
	return s
}

// selected returns the names of the checks that a change requires, with those
// that it recommends after a question mark.
func selected(s selector, changed changes) []string {
	var names []string
	for _, c := range s.checks {
		switch s.reason(c, changed).level {
		case required:
			names = append(names, c.name)
		case recommended:
			names = append(names, c.name+"?")
		}
	}
	return names
}

func files(names ...string) changes { return changes{files: names} }

func tracked(t *testing.T) []string {
	t.Helper()
	out, err := repository{root}.git("ls-files")
	require.NoError(t, err)
	return strings.Split(out, "\n")
}

// TestEveryFileHasARule fails for a new file that no check and no line of
// quick names. Decide which checks it can break.
func TestEveryFileHasARule(t *testing.T) {
	s := rules(t)
	for _, file := range tracked(t) {
		if s.unknown([]string{file}) != "" {
			t.Errorf("%s has no rule in dev/affected/rules.go", file)
		}
	}
}

// TestNoRuleIsOld fails for a pattern that names nothing any more, because it
// would silently stop to select its check.
func TestNoRuleIsOld(t *testing.T) {
	patterns := slices.Concat(quick, pinned)
	for _, c := range checks {
		patterns = slices.Concat(patterns, c.paths, c.broad)
	}
	files := tracked(t)
	for _, pattern := range patterns {
		if !slices.ContainsFunc(files, func(file string) bool { return matches([]string{pattern}, file) }) {
			t.Errorf("no file matches %s", pattern)
		}
	}
}

// TestEverySlowTargetHasARule fails for a new test in the Makefile, and for one
// that is gone.
func TestEverySlowTargetHasARule(t *testing.T) {
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	require.NoError(t, err)
	targets := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?m)^([a-z0-9-]+):`).FindAllStringSubmatch(string(makefile), -1) {
		targets[match[1]] = true
	}
	known := maps.Clone(notSelected)
	for _, c := range checks {
		known[c.run[0]] = "selected"
	}
	for name := range known {
		require.True(t, targets[name], "%s is not a target", name)
	}
	slow := regexp.MustCompile(`-(test|e2e|e2e-locked|e2e-full|check|smoke)$|^scan`)
	for name := range targets {
		if slow.MatchString(name) && known[name] == "" {
			t.Errorf("%s has no rule in dev/affected/rules.go", name)
		}
	}
}

// TestEveryServiceCounts fails for a new program in the image of the services.
func TestEveryServiceCounts(t *testing.T) {
	dockerfile, err := os.ReadFile(filepath.Join(root, "deploy/Dockerfile"))
	require.NoError(t, err)
	var built []string
	for _, match := range regexp.MustCompile(`\./(cmd/[a-z-]+)`).FindAllStringSubmatch(string(dockerfile), -1) {
		built = append(built, match[1])
	}
	require.ElementsMatch(t, services, built)
}

func TestSelection(t *testing.T) {
	s := rules(t)
	for _, test := range []struct {
		changed changes
		want    []string
	}{
		{files("README.md", "docs/dev-setup.md", "backlog/config.yml"), nil},
		{files("internal/modelgateway/gateway.go"), []string{"gateway-test", "dev-e2e", "agentrun-test"}},
		{files("internal/hello/workflow.go"), []string{"dev-e2e"}},
		{files("internal/hello/hello_test.go"), nil},
		{files("docs/runbooks/changes-side-by-side.md"), []string{"promotion-test"}}, // it runs these commands
		{files("internal/gen/db/models.go"), []string{"dev-e2e"}},
		{files("internal/auth/dev.go"), []string{"auth-test", "dev-e2e"}},
		{files("dev/e2e/login_test.go"), []string{"dev-e2e"}},
		{files("cmd/api/main.go"), []string{"dev-e2e", "kind-e2e?"}},
		{files("internal/sandbox/kubernetes/kubernetes.go"), []string{"dev-e2e", "kind-e2e", "kind-sandbox-test", "kind-gvisor-test"}},
		{files("deploy/helm/tada/values.yaml"), []string{"kind-e2e"}},
		{files("definitions/protected-paths/common.txt"), []string{
			"dev-e2e", "protected paths on compose", "protected paths on kind", "promotion-test", "protection-test", "credentials-test", "gates-test",
		}},
		{files("something/new.conf"), []string{"dev-e2e", "protected paths on compose", "kind-e2e", "protected paths on kind"}},
		// Broad files only recommend.
		{files("deploy/Dockerfile"), []string{"dev-e2e?", "kind-e2e?", "pilot-test?"}},
		{files("web/src/run.tsx"), []string{"web-test"}},
		{files("web/package-lock.json"), []string{"web-test", "dev-e2e?", "scan"}},
		{files("go.mod"), []string{"dev-e2e?", "scan"}},
		{files("images/agent/Dockerfile"), []string{"kind-e2e?", "agentrun-test", "gates-test?", "environment-test"}}, // kind-app builds the agent layer for env-builder
		{files("db/migrations/00099_something.sql"), []string{"migrations-test", "dev-e2e?", "kind-e2e?"}},
		// A direct file wins over a broad one.
		{files("deploy/Dockerfile", "dev/e2e/run.sh"), []string{"dev-e2e", "kind-e2e?", "pilot-test?"}},
		// Pinned files are required in broad too.
		{files("deploy/release-check.sh"), []string{"dev-e2e", "kind-e2e", "pilot-test"}},
		{files("db/migrations/00004_database_roles.sql"), []string{"migrations-test", "audit-test", "dev-e2e", "kind-e2e"}},
		// The kill test is run by hand: no change requires it, also not of its target.
		{files("internal/pipeline/activities.go"), []string{"dev-e2e", "bugfix-test", "kill-test?"}},
		{files("cmd/orchestrator-worker/flow_test.go"), []string{"bugfix-test", "kill-test?"}},
		{changes{files: []string{makefile}, targets: []string{"kill-test"}}, []string{"kill-test?"}},
		// The Makefile counts by target.
		{changes{files: []string{makefile}, targets: []string{"backlog-map"}}, nil},
		{changes{files: []string{makefile}, targets: []string{"kind-app"}}, []string{"kind-e2e", "protected paths on kind"}},
		{changes{files: []string{makefile}, targets: []string{"migrate-up"}}, []string{
			"gateway-test", "mcp-test", "auth-test", "runcontrol-test", "failures-test", "planning-test", "scoreboard-test", "backlog-test", "audit-test", "recorded-data-test", "overview-test", "artifacts-test", "dev-e2e", "protected paths on compose",
			"promotion-test", "definitions-test", "credentials-test", "agentrun-test", "bugfix-test", "gates-test", "environment-test", "kill-test?",
		}},
		{changes{files: []string{makefile}, targets: []string{"pilot-tool"}}, []string{"pilot-test"}},
		// kind-e2e calls dev/kind/snapshots.sh itself, not the target.
		{changes{files: []string{makefile}, targets: []string{"kind-snapshots"}}, nil},
		{changes{files: []string{makefile}, targets: []string{makeVariables}}, []string{"dev-e2e?", "kind-e2e?"}},
	} {
		require.Equal(t, test.want, selected(s, test.changed), test.changed)
	}
}

func TestByHandIsNeverRequired(t *testing.T) {
	s := selector{checks: checks}
	for _, file := range append([]string{"go.mod", "something/new.conf"}, pinned...) {
		c := check{name: "a", byHand: true, paths: []string{file}, broad: pinned, e2e: true}
		require.Equal(t, recommended, s.reason(c, files(file)).level, file)
	}
}

func TestMakefileTargets(t *testing.T) {
	const before = "# a comment\nGO ?= go\n.PHONY: a b \\\n\tc\n\na: b ## A\n\t@echo a\n\nb:\n\t$(MAKE) c\nc d:\n\t@true\n"
	require.Equal(t, [][]string{
		nil, {makeVariables}, nil, nil, nil, {"a"}, {"a"}, nil, {"b"}, {"b"}, {"c", "d"}, {"c", "d"},
	}, makeLines(before))
	graph := makeGraph(before)
	require.Equal(t, map[string][]string{"a": {"b"}, "b": {"c"}}, graph)
	require.Equal(t, map[string]bool{"a": true, "b": true, "c": true}, reach(graph, "a"))

	diff := func(hunks ...string) string {
		return "diff --git a/Makefile b/Makefile\n--- a/Makefile\n+++ b/Makefile\n" + strings.Join(hunks, "\n") + "\n"
	}
	require.Empty(t, makeTargets(diff("@@ -1 +1 @@", "@@ -3,2 +3,2 @@"), before, before), "a comment and .PHONY")
	require.Equal(t, []string{"a"}, makeTargets(diff("@@ -7 +7 @@"), before, before))
	require.Equal(t, []string{"c", "d", makeVariables}, makeTargets(diff("@@ -2 +2 @@", "@@ -12 +12 @@"), before, before))
	after := strings.Replace(before, "\t@echo a\n", "", 1)
	require.Equal(t, []string{"a"}, makeTargets(diff("@@ -7 +6,0 @@"), before, after), "a deleted line")
	require.Empty(t, makeTargets("diff --git a/x.mk b/x.mk\n@@ -1 +1 @@\n", before, before), "another file")
}

func TestWith(t *testing.T) {
	steps := []step{
		{name: "a", cause: cause{"x", required}},
		{name: "b c", cause: cause{"x", recommended}},
		{name: "d", cause: cause{"x", recommended}},
		{name: "e"},
		{name: "f", cause: cause{"x", required}, passed: "abc"},
	}
	names := func(with string) (found []string) {
		t.Helper()
		chosen, err := due(steps, with)
		require.NoError(t, err)
		for _, one := range chosen {
			found = append(found, one.name)
		}
		return found
	}
	require.Equal(t, []string{"a"}, names(""))
	require.Equal(t, []string{"a", "b c"}, names("b-c"))
	require.Equal(t, []string{"a", "b c", "d"}, names("all"))
	require.Equal(t, []string{"a", "d", "e"}, names("d, e"))
	_, err := due(steps, "g")
	require.ErrorContains(t, err, "no check is called g")
}

func TestNewImageSelectsItsChecks(t *testing.T) {
	const file = "dev/mirror/some.yaml" // only for mirror-test
	chosen := func(diff string) (names []string) {
		for _, c := range checks {
			if (selector{checks: checks}).reason(c, changes{files: []string{file}, images: images(diff)}).level != unaffected {
				names = append(names, c.name)
			}
		}
		return names
	}
	const header = "diff --git a/" + file + " b/" + file + "\n--- a/" + file + "\n+++ b/" + file + "\n@@ -1 +1 @@\n"
	require.Equal(t, []string{"mirror-test"}, chosen(header+"+x\n\n+strings.Contains(line, \"@sha256:\")"))
	digest := "@sha256:" + strings.Repeat("a1", 32)
	require.Equal(t, []string{"mirror-test", "scan"}, chosen(header+"-image: redis:1"+digest))
	require.Equal(t, []string{"promotion-test", "protection-test", "definitions-test", "mirror-test", "scan", "credentials-test"},
		chosen(header+"+image: codeberg.org/forgejo/forgejo:15"+digest))
	// Updates of Dex and OpenHands are tested with what uses them: criterion 3 of TASK-12.19.
	require.Equal(t, []string{"dev-e2e", "mirror-test", "scan"}, chosen(header+"+image: ghcr.io/dexidp/dex:v2.46.1-distroless"+digest))
	require.Equal(t, []string{"mirror-test", "scan", "agentrun-test"}, chosen(header+"+FROM ghcr.io/openhands/agent-server:1.73.1-python"+digest))
}

// world is a repository with a branch and a main that both can change.
type world struct {
	t *testing.T
	repository
}

func newWorld(t *testing.T) world {
	t.Helper()
	// A hook or another git command must not point git at a real repository.
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(name, "")
		require.NoError(t, os.Unsetenv(name))
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	w := world{t, repository{t.TempDir()}}
	w.do("init", "--quiet", "--initial-branch=main")
	w.do("config", "user.name", "test")
	w.do("config", "user.email", "test@example.com")
	w.commit("start.md")
	w.main()
	w.do("checkout", "--quiet", "-b", "branch")
	return w
}

func (w world) do(args ...string) string {
	w.t.Helper()
	out, err := w.git(args...)
	require.NoError(w.t, err)
	return out
}

// main moves origin/main to the local main.
func (w world) main() { w.t.Helper(); w.do("update-ref", "refs/remotes/origin/main", "main") }

func (w world) commit(files ...string) string {
	w.t.Helper()
	for _, name := range files {
		file := filepath.Join(w.dir, name)
		require.NoError(w.t, os.MkdirAll(filepath.Dir(file), 0o755))
		f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		require.NoError(w.t, err)
		_, err = f.WriteString("line\n")
		require.NoError(w.t, err)
		require.NoError(w.t, f.Close())
	}
	w.do("add", "--all")
	w.do("commit", "--quiet", "--message", "test")
	return w.do("rev-parse", "HEAD")
}

// mergeMain commits files on main and merges main into the branch.
func (w world) mergeMain(files ...string) {
	w.t.Helper()
	w.do("checkout", "--quiet", "main")
	w.commit(files...)
	w.main()
	w.do("checkout", "--quiet", "branch")
	w.do("merge", "--quiet", "--no-edit", "main")
}

// due returns the checks that must run now.
func (w world) due() (names []string) {
	w.t.Helper()
	own, err := w.own()
	require.NoError(w.t, err)
	steps, err := selector{checks: []check{{name: "a", paths: []string{"a/"}}, {name: "b", paths: []string{"b/"}}}}.plan(own,
		func(name string) (commits []string) {
			runs, err := w.records(name, "HEAD")
			require.NoError(w.t, err)
			for _, run := range runs {
				commits = append(commits, run.commit)
			}
			return commits
		}, w.since)
	require.NoError(w.t, err)
	for _, one := range steps {
		if one.level != unaffected && one.passed == "" {
			names = append(names, one.name)
		}
	}
	return names
}

func TestPassedChecksAreNotRepeated(t *testing.T) {
	w := newWorld(t)
	require.Empty(t, w.due())
	first := w.commit("a/1")
	require.Equal(t, []string{"a"}, w.due())
	require.NoError(t, w.record("a", first, time.Now()))
	require.Empty(t, w.due())

	w.mergeMain("b/main", "c/main")
	require.Empty(t, w.due(), "only main affects b, and nothing new affects a")
	w.mergeMain("a/main")
	require.Equal(t, []string{"a"}, w.due(), "the branch and the merge affect a")
	require.NoError(t, w.record("a", w.do("rev-parse", "HEAD"), time.Now()))
	require.Empty(t, w.due())

	w.commit("a/2")
	require.Equal(t, []string{"a"}, w.due(), "a later commit")
	// The state of an earlier run is as good as a new run.
	w.do("revert", "--no-edit", "HEAD")
	require.Empty(t, w.due())
}

func TestWorkThatIsNotCommittedCounts(t *testing.T) {
	w := newWorld(t)
	w.commit("a/1")
	require.NoError(t, w.record("a", w.do("rev-parse", "HEAD"), time.Now()))
	require.NoError(t, os.WriteFile(filepath.Join(w.dir, "a", "new"), nil, 0o644))
	require.Equal(t, []string{"a"}, w.due())

	commit, clean, err := w.clean()
	require.NoError(t, err)
	require.False(t, clean)
	require.NoError(t, recordIfSame(w.repository, []string{"b"}, commit, clean))
	runs, err := w.records("b", "HEAD")
	require.NoError(t, err)
	require.Empty(t, runs)
}

func TestRunOnAnotherBranchDoesNotCount(t *testing.T) {
	w := newWorld(t)
	w.do("checkout", "--quiet", "-b", "other")
	other := w.commit("a/1", "a/2")
	require.NoError(t, w.record("a", other, time.Now()))
	w.do("checkout", "--quiet", "branch")
	w.commit("a/1")
	require.Equal(t, []string{"a"}, w.due())
}

func TestMovedFileCountsAtBothPlaces(t *testing.T) {
	w := newWorld(t)
	w.do("checkout", "--quiet", "main")
	w.commit("a/1")
	w.main()
	w.do("checkout", "--quiet", "branch")
	w.do("merge", "--quiet", "main")
	require.NoError(t, os.MkdirAll(filepath.Join(w.dir, "b"), 0o755))
	w.do("mv", "a/1", "b/1")
	w.do("commit", "--quiet", "--message", "move")
	require.Equal(t, []string{"a", "b"}, w.due())
}

func TestReminder(t *testing.T) {
	w := newWorld(t)
	now := time.Now()
	remind := func(at time.Time) string {
		t.Helper()
		text, err := w.reminder(at, selector{})
		require.NoError(t, err)
		return text
	}
	require.Contains(t, remind(now), "no full end-to-end run")
	require.NoError(t, w.record(fullRun, w.do("rev-parse", "origin/main"), now))
	require.Empty(t, remind(now.Add(48*time.Hour)), "main has not moved")
	w.mergeMain("a/main")
	w.mergeMain("b/main")
	require.Empty(t, remind(now.Add(23*time.Hour)))
	require.Contains(t, remind(now.Add(25*time.Hour)), "2 commits ago")
	// A run on the branch says nothing about main.
	require.NoError(t, w.record(fullRun, w.commit("c"), now.Add(25*time.Hour)))
	require.Contains(t, remind(now.Add(26*time.Hour)), "2 commits ago")
}

func TestPartsOfASuiteRunTogether(t *testing.T) {
	find := func(names ...string) (steps []step) {
		for _, c := range checks {
			if slices.Contains(names, c.name) {
				steps = append(steps, step{check: c})
			}
		}
		return steps
	}
	require.Equal(t, []target{{[]string{"dev-e2e"}, []string{"dev-e2e", "PROTECTED_PATHS=no"}}}, group(find("dev-e2e")))
	require.Equal(t, []target{
		{[]string{"dev-e2e", "protected paths on compose"}, []string{"dev-e2e"}},
		{[]string{"protected paths on kind"}, []string{"kind-e2e", "TESTS=no"}},
	}, group(find("dev-e2e", "protected paths on compose", "protected paths on kind")))
	require.Equal(t, []string{"dev-e2e", "PROTECTED_PATHS=no"}, find("dev-e2e")[0].run, "the rules stay as they are")
}

// TestFailureIsNotRecorded runs real make targets: one passes and one fails.
func TestFailureIsNotRecorded(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("no make")
	}
	w := newWorld(t)
	require.NoError(t, os.WriteFile(filepath.Join(w.dir, "Makefile"), []byte("good:\n\t@true\nbad:\n\t@false\n"), 0o644))
	w.commit("a/1")
	err := run(w.repository, []step{{name: "bad", run: []string{"bad"}}, {name: "good", run: []string{"good"}}})
	require.EqualError(t, err, "failed: bad")
	for name, want := range map[string]int{"bad": 0, "good": 1} {
		runs, err := w.records(name, "HEAD")
		require.NoError(t, err)
		require.Len(t, runs, want, name)
	}
}

// TestLanes has two targets that wait for each other, so they pass only when
// they run at the same time, and a third one that needs both to have ended.
func TestLanes(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("no make")
	}
	w := newWorld(t)
	meet := func(own, other string) string {
		return own + ":\n\t@touch " + own + ".on; for i in $$(seq 100); do test -e " + other + ".on && break; sleep 0.1; done; test -e " + other + ".on; touch " + own + ".end\n"
	}
	require.NoError(t, os.WriteFile(filepath.Join(w.dir, "Makefile"), []byte(
		meet("dev-e2e", "gates-test")+meet("gates-test", "dev-e2e")+
			"kind-e2e: dev-e2e.end\n\t@true\nscan: gates-test.end\n\t@true\npilot-test: dev-e2e.end gates-test.end\n\t@true\n"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(w.dir, ".gitignore"), []byte("*.on\n*.end\n"), 0o644))
	w.commit("a/1")
	names := []string{"pilot-test", "dev-e2e", "kind-e2e", "gates-test", "scan"}
	var steps []step
	for _, name := range names {
		steps = append(steps, step{name: name, run: []string{name}})
	}
	require.NoError(t, run(w.repository, steps))
	for _, name := range names {
		runs, err := w.records(name, "HEAD")
		require.NoError(t, err)
		require.Len(t, runs, 1, name)
	}
}

// TestFullRun replaces the two suites, because only the owner starts them.
func TestFullRun(t *testing.T) {
	w := newWorld(t)
	makefile := func(kind string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(w.dir, "Makefile"), []byte("dev-e2e:\n\t@true\nkind-e2e:\n\t@"+kind+"\n"), 0o644))
	}
	count := func(name string) int {
		t.Helper()
		runs, err := w.records(name, "HEAD")
		require.NoError(t, err)
		return len(runs)
	}
	makefile("false")
	require.ErrorContains(t, full(w.repository), "commit your changes first")
	w.commit("a/1")
	require.ErrorContains(t, full(w.repository), "kind-e2e")
	require.Zero(t, count(fullRun), "a failed run")
	makefile("true")
	w.commit("a/1")
	require.NoError(t, full(w.repository))
	for _, name := range []string{fullRun, "dev-e2e", "kind-e2e", "protected paths on kind"} {
		require.Equal(t, 1, count(name), name)
	}
	require.Zero(t, count("scan"), "a full run does not scan")
}

// TestBroadChangeAfterARunIsRecommended: a run counts as far as the files that
// changed since then only recommend the check.
func TestBroadChangeAfterARunIsRecommended(t *testing.T) {
	w := newWorld(t)
	s := selector{checks: []check{{name: "a", paths: []string{"a/"}, broad: []string{"shared/"}}}}
	level := func() level {
		t.Helper()
		own, err := w.own()
		require.NoError(t, err)
		steps, err := s.plan(own, func(string) []string {
			runs, err := w.records("a", "HEAD")
			require.NoError(t, err)
			var commits []string
			for _, run := range runs {
				commits = append(commits, run.commit)
			}
			return commits
		}, w.since)
		require.NoError(t, err)
		if steps[0].passed != "" {
			return unaffected
		}
		return steps[0].level
	}
	require.NoError(t, w.record("a", w.commit("a/1"), time.Now()))
	require.Equal(t, unaffected, level())
	w.commit("shared/1")
	require.Equal(t, recommended, level())
	w.commit("a/2")
	require.Equal(t, required, level())
}

func TestMakefileChangesCountByTarget(t *testing.T) {
	w := newWorld(t)
	write := func(content string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(w.dir, makefile), []byte(content), 0o644))
	}
	w.do("checkout", "--quiet", "main")
	write("A = 1\n\na:\n\t@echo a\n\nb:\n\t@echo b\n")
	w.do("add", makefile)
	w.do("commit", "--quiet", "--message", "makefile")
	w.main()
	w.do("checkout", "--quiet", "branch")
	w.do("merge", "--quiet", "--no-edit", "main")
	write("A = 1\n\na:\n\t@echo a\n\nb:\n\t@echo changed\n")
	own, err := w.own()
	require.NoError(t, err)
	require.Equal(t, []string{"b"}, own.targets)
	w.do("commit", "--quiet", "--all", "--message", "b")
	write("A = 2\n\na:\n\t@echo a\n\nb:\n\t@echo changed\n")
	w.do("commit", "--quiet", "--all", "--message", "A")
	between, err := w.diff("main", "HEAD")
	require.NoError(t, err)
	require.Equal(t, []string{"b", makeVariables}, between.targets)
}

func TestReminderNamesSkippedChecks(t *testing.T) {
	w := newWorld(t)
	s := selector{checks: []check{{name: "a", paths: []string{"a/"}, broad: []string{"shared/"}}}}
	now := time.Now()
	require.NoError(t, w.record(fullRun, w.do("rev-parse", "origin/main"), now))
	remind := func() string {
		t.Helper()
		text, err := w.reminder(now.Add(25*time.Hour), s)
		require.NoError(t, err)
		return text
	}
	// A branch that ran the recommended check, merged as one commit.
	w.commit("shared/1")
	require.NoError(t, w.record("a", w.do("rev-parse", "HEAD"), now.Add(-time.Hour)))
	w.mergeMain("shared/1")
	require.NotContains(t, remind(), "skipped")
	// One that did not.
	w.mergeMain("shared/2")
	merged := w.do("rev-parse", "--short=7", "main")
	require.Contains(t, remind(), "These merges skipped recommended checks")
	require.Contains(t, remind(), merged+" test: a")
}

func TestReminderNamesSkippedRequiredChecks(t *testing.T) {
	w := newWorld(t)
	s := selector{checks: []check{{name: "a", paths: []string{"a/"}, broad: []string{"shared/"}}}}
	now := time.Now()
	remind := func(at time.Time) string {
		t.Helper()
		text, err := w.reminder(at, s)
		require.NoError(t, err)
		return text
	}
	const skipped = "these merges skipped required checks"
	// A branch that ran the check, merged as one commit.
	require.NoError(t, w.record("a", w.commit("a/1"), now.Add(-time.Hour)))
	w.mergeMain("a/1")
	require.NoError(t, w.record(fullRun, w.do("rev-parse", "origin/main"), now))
	require.Empty(t, remind(now))
	// One that did not. A full run a moment ago does not hide it.
	w.mergeMain("a/2")
	merged := w.do("rev-parse", "--short=7", "main")
	require.NoError(t, w.record(fullRun, w.do("rev-parse", "origin/main"), now))
	require.Contains(t, remind(now), skipped)
	require.Contains(t, remind(now), merged+" test: a\n")
	require.Equal(t, 1, strings.Count(remind(now), ": a\n"))
	// Another check that passed later says nothing about this one.
	later := w.commit("b/1")
	require.NoError(t, w.record("b", later, now.Add(time.Hour)))
	require.Contains(t, remind(now), skipped)
	// The check itself does, on any commit that contains the merge.
	require.NoError(t, w.record("a", later, now.Add(time.Hour)))
	require.Empty(t, remind(now))
	// After a while, nobody needs to hear of it any more.
	w.mergeMain("a/3")
	require.Contains(t, remind(now), skipped)
	require.NotContains(t, remind(now.Add(covering+time.Hour)), skipped)
	// A recommended check is not among them.
	w = newWorld(t)
	w.mergeMain("shared/1")
	require.NotContains(t, remind(now), skipped)
}
