package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// pushedWorld is a branch that a stand-in for GitHub has too.
func pushedWorld(t *testing.T) (world, string) {
	t.Helper()
	w := newWorld(t)
	origin := t.TempDir()
	w.do("init", "--quiet", "--bare", origin)
	w.do("remote", "add", "origin", origin)
	commit := w.commit("a/1")
	w.do("push", "--quiet", "origin", "branch")
	return w, commit
}

func suites(names ...string) (steps []step) {
	for _, name := range names {
		steps = append(steps, step{name: name, run: []string{name}})
	}
	return steps
}

// answers plays gh: it starts run 7, and then gives one answer after the
// other, and the last one again and again.
func answers(started *[]string, looks ...string) github {
	return github{limit: time.Minute, run: func(args ...string) (string, error) {
		if args[0] == "workflow" {
			*started = args
			return "https://github.com/o/r/actions/runs/7\n", nil
		}
		if args[2] != "7" {
			return "", fmt.Errorf("another run: %v", args)
		}
		look := looks[0]
		if len(looks) > 1 {
			looks = looks[1:]
		}
		if look == "" {
			return "", errors.New("no connection")
		}
		return look, nil
	}}
}

// look is an answer of gh. A job is its name and conclusion, or its name alone
// while it runs.
func look(commit, status string, jobs ...string) string {
	var list []string
	for _, job := range jobs {
		name, conclusion, ended := strings.Cut(job, "=")
		state := "in_progress"
		if ended {
			state = "completed"
		}
		list = append(list, fmt.Sprintf(`{"name":%q,"status":%q,"conclusion":%q}`, name, state, conclusion))
	}
	return fmt.Sprintf(`{"status":%q,"headSha":%q,"jobs":[%s]}`, status, commit, strings.Join(list, ","))
}

func (w world) recorded(name string) int {
	w.t.Helper()
	runs, err := w.records(name, "HEAD")
	require.NoError(w.t, err)
	return len(runs)
}

func TestRemoteRecordsWhatPassed(t *testing.T) {
	w, commit := pushedWorld(t)
	var started []string
	g := answers(&started, look(commit, "queued"), "", look(commit, "in_progress", "choose=success", "gates-test=success", "dev-e2e"),
		look(commit, "completed", "choose=success", "gates-test=success", "dev-e2e=success"))
	steps := append(suites("gates-test", "kind-e2e", "scan"),
		step{name: "dev-e2e", run: []string{"dev-e2e", "PROTECTED_PATHS=no"}},
		step{name: "protected paths on compose", run: []string{"dev-e2e", "TESTS=no"}})
	require.NoError(t, remote(w.repository, g, steps))
	require.Equal(t, []string{"workflow", "run", "e2e.yml", "--ref", "branch", "--field", "suites=gates-test dev-e2e"}, started)
	for name, want := range map[string]int{"gates-test": 1, "dev-e2e": 1, "protected paths on compose": 1, "kind-e2e": 0, "scan": 0} {
		require.Equal(t, want, w.recorded(name), name)
	}
}

// TestRemoteRecordsNothingElse: only a job that ended with success counts, and
// the others do not stop it.
func TestRemoteRecordsNothingElse(t *testing.T) {
	for _, bad := range []string{"gates-test=failure", "gates-test=cancelled", "gates-test=timed_out", "gates-test=skipped", "gates-test=", "gates-test", "another=success"} {
		t.Run(bad, func(t *testing.T) {
			w, commit := pushedWorld(t)
			var started []string
			err := remote(w.repository, answers(&started, look(commit, "completed", bad, "pilot-test=success")), suites("gates-test", "pilot-test"))
			require.ErrorContains(t, err, "failed on GitHub: gates-test")
			require.Zero(t, w.recorded("gates-test"))
			require.Equal(t, 1, w.recorded("pilot-test"))
		})
	}
}

func TestRemoteOfAnotherCommit(t *testing.T) {
	w, _ := pushedWorld(t)
	var started []string
	err := remote(w.repository, answers(&started, look(strings.Repeat("a", 40), "completed", "gates-test=success")), suites("gates-test"))
	require.ErrorContains(t, err, "nothing is recorded")
	require.Zero(t, w.recorded("gates-test"))
}

// TestRemoteNeedsThePushedCommit: nothing starts for another state than the
// one that GitHub has.
func TestRemoteNeedsThePushedCommit(t *testing.T) {
	for name, one := range map[string]struct {
		change func(w world)
		want   string
	}{
		"changed file": {func(w world) {
			require.NoError(t, os.WriteFile(filepath.Join(w.dir, "new"), nil, 0o644))
		}, "commit and push"},
		"not pushed":   {func(w world) { w.commit("a/2") }, "push first"},
		"other branch": {func(w world) { w.do("checkout", "--quiet", "-b", "other") }, "push first"},
		"no branch":    {func(w world) { w.do("checkout", "--quiet", "--detach") }, "check out a branch"},
	} {
		t.Run(name, func(t *testing.T) {
			w, commit := pushedWorld(t)
			one.change(w)
			var started []string
			err := remote(w.repository, answers(&started, look(commit, "completed", "gates-test=success")), suites("gates-test"))
			require.ErrorContains(t, err, one.want)
			require.Empty(t, started)
			require.Zero(t, w.recorded("gates-test"))
		})
	}
}

func TestRemoteGivesUp(t *testing.T) {
	w, commit := pushedWorld(t)
	var started []string
	require.ErrorContains(t, remote(w.repository, answers(&started, ""), suites("gates-test")), "no connection")
	slow := answers(&started, look(commit, "in_progress", "gates-test"))
	slow.limit = 0
	require.ErrorContains(t, remote(w.repository, slow, suites("gates-test")), "did not end")
	silent := github{run: func(...string) (string, error) { return "", nil }}
	require.ErrorContains(t, remote(w.repository, silent, suites("gates-test")), "which run")
	require.Zero(t, w.recorded("gates-test"))
}

func TestRemoteWithNothingToDo(t *testing.T) {
	var started []string
	require.NoError(t, remote(newWorld(t).repository, answers(&started), suites("kind-e2e")))
	require.Empty(t, started)
}

// TestWorkflowHasTheSuites compares the list with that of the workflow, which
// also has kind-e2e, to start by hand.
func TestWorkflowHasTheSuites(t *testing.T) {
	content, err := os.ReadFile(filepath.Join(root, ".github/workflows", workflow))
	require.NoError(t, err)
	var there []string
	for _, line := range regexp.MustCompile(`(?m)^ +([a-z0-9-]+(?: \| [a-z0-9-]+)+)\)`).FindAllStringSubmatch(string(content), -1) {
		there = append(there, strings.Split(line[1], " | ")...)
	}
	require.ElementsMatch(t, append([]string{"kind-e2e"}, onGitHub...), there)
	for _, name := range onGitHub {
		require.NotEmpty(t, func() (found []string) {
			for _, c := range checks {
				if c.run[0] == name {
					found = append(found, c.name)
				}
			}
			return found
		}(), name)
	}
}
