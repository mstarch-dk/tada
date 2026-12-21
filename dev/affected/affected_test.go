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

// selected returns the names of the checks that the files affect.
func selected(s selector, files ...string) []string {
	var names []string
	for _, c := range s.checks {
		if s.reason(c, changes{files: files}) != "" {
			names = append(names, c.name)
		}
	}
	return names
}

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
	patterns := slices.Clone(quick)
	for _, c := range checks {
		patterns = append(patterns, c.paths...)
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
		files, want []string
	}{
		{[]string{"README.md", "docs/dev-setup.md", "backlog/config.yml"}, nil},
		{[]string{"internal/modelgateway/gateway.go"}, []string{"gateway-test", "dev-e2e", "agentrun-test"}},
		{[]string{"internal/hello/workflow.go"}, []string{"dev-e2e"}},
		{[]string{"internal/hello/hello_test.go"}, nil},
		{[]string{"docs/runbooks/repair-staging.md"}, []string{"staging-test"}}, // it runs these commands
		{[]string{"internal/gen/db/models.go"}, []string{"dev-e2e"}},
		{[]string{"internal/auth/dev.go"}, []string{"auth-test", "dev-e2e"}},
		{[]string{"dev/e2e/login_test.go"}, []string{"dev-e2e"}},
		{[]string{"cmd/api/main.go"}, []string{"dev-e2e", "kind-e2e"}},
		{[]string{"deploy/helm/tada/values.yaml"}, []string{"kind-e2e"}},
		{[]string{"definitions/protected-paths/common.txt"}, []string{
			"dev-e2e", "protected paths on compose", "protected paths on kind", "staging-test", "promotion-test", "protection-test", "credentials-test", "gates-test",
		}},
		{[]string{"something/new.conf"}, []string{"dev-e2e", "protected paths on compose", "kind-e2e", "protected paths on kind"}},
	} {
		require.Equal(t, test.want, selected(s, test.files...), test.files)
	}
}

func TestNewImageSelectsItsChecks(t *testing.T) {
	const file = "dev/mirror/some.yaml" // only for mirror-test
	chosen := func(diff string) (names []string) {
		for _, c := range checks {
			if (selector{checks: checks}).reason(c, changes{files: []string{file}, images: images(diff)}) != "" {
				names = append(names, c.name)
			}
		}
		return names
	}
	const header = "diff --git a/" + file + " b/" + file + "\n--- a/" + file + "\n+++ b/" + file + "\n@@ -1 +1 @@\n"
	require.Equal(t, []string{"mirror-test"}, chosen(header+"+x\n\n+strings.Contains(line, \"@sha256:\")"))
	digest := "@sha256:" + strings.Repeat("a1", 32)
	require.Equal(t, []string{"mirror-test", "scan"}, chosen(header+"-image: redis:1"+digest))
	require.Equal(t, []string{"staging-test", "promotion-test", "protection-test", "mirror-test", "scan", "credentials-test"},
		chosen(header+"+image: codeberg.org/forgejo/forgejo:15"+digest))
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
		if one.reason != "" && one.passed == "" {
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
		text, err := w.reminder(at)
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
	err := run(w.repository, []step{{check: check{name: "bad", run: []string{"bad"}}}, {check: check{name: "good", run: []string{"good"}}}})
	require.EqualError(t, err, "failed: bad")
	for name, want := range map[string]int{"bad": 0, "good": 1} {
		runs, err := w.records(name, "HEAD")
		require.NoError(t, err)
		require.Len(t, runs, want, name)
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
