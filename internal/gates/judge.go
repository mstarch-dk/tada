package gates

import (
	"fmt"
	"maps"
	"slices"

	"tada/internal/environment"
	"tada/internal/gates/rule"
)

// Baseline is how the tests of main went before the work began. It belongs to
// one tree in one environment, so all runs from there share it.
type Baseline struct {
	Schema      int             `json:"schema"`
	Environment string          `json:"environment"` // hash of the snapshot
	Commit      string          `json:"commit"`
	Tree        string          `json:"tree"`
	Commands    []BaselineTests `json:"commands"`
	// LintFailed are the linters that find something on main. Empty in a baseline
	// from before TASK-21.32: a main with findings had none then.
	LintFailed []string `json:"lint_failed,omitempty"`
}

// BaselineTests has the outcomes of each test in each round, in the order of the
// rounds; empty where the test was missing.
type BaselineTests struct {
	Run   string                           `json:"run"`
	Tests map[string][]environment.Outcome `json:"tests"`
}

// Known returns the tests that failed or were missing in at least one round. A
// change must not be blamed for them.
func (b Baseline) Known() []string {
	var known []string
	for _, command := range b.Commands {
		for _, name := range slices.Sorted(maps.Keys(command.Tests)) {
			if rounds := command.Tests[name]; slices.Contains(rounds, environment.Failed) || slices.Contains(rounds, "") {
				known = append(known, name)
			}
		}
	}
	return known
}

// Comparison of the tests of a change with those of main.
type Comparison = rule.Comparison

// compare the outcomes of a command with those of main. Only a failure of a test
// of main can be in quarantine: a listed test still has to report, and a new one
// with its name is not the one that a person listed. leftOut says which tests of
// main had no chance to report; nil: none.
func compare(base BaselineTests, outcomes environment.Outcomes, exitCode int, listed quarantine, leftOut func(string) bool) Comparison {
	var c Comparison
	for _, name := range slices.Sorted(maps.Keys(base.Tests)) {
		outcome := outcomes[name]
		_, unstable := listed[name]
		switch {
		case outcome == environment.Passed:
		case outcome == environment.Failed && unstable:
			c.Quarantined = append(c.Quarantined, name)
		case slices.Contains(base.Tests[name], outcome):
			if outcome == environment.Failed {
				c.Known = append(c.Known, name)
			}
		case outcome == environment.Failed:
			c.Failed = append(c.Failed, name)
		case outcome == environment.Skipped:
			c.Skipped = append(c.Skipped, name)
		case leftOut != nil && leftOut(name):
			c.LeftOut = append(c.LeftOut, name)
		default:
			c.Missing = append(c.Missing, name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(outcomes)) {
		if _, old := base.Tests[name]; old {
			continue
		}
		c.New = append(c.New, name)
		switch outcomes[name] {
		case environment.Failed:
			c.Failed = append(c.Failed, name)
		case environment.Skipped:
			c.Skipped = append(c.Skipped, name)
		}
	}
	switch {
	case exitCode == 124 || exitCode == 137:
		c.Unexplained = "the tests were ended, because they took too long or too much memory"
	case exitCode == noExit:
		c.Unexplained = "the sandbox ended during the tests"
	case exitCode != 0 && len(c.Failed)+len(c.Known)+len(c.Quarantined) == 0:
		c.Unexplained = fmt.Sprintf("the tests ended with %d, but no test in the report failed", exitCode)
	}
	return c
}

// problemsOf says what is wrong, for the agent and for people.
func problemsOf(c Comparison) []string {
	var problems []string
	for _, p := range []struct {
		text  string
		names []string
	}{
		{"Failed, but pass on main or are new", c.Failed},
		{"In the tests of main, but not in the report", c.Missing},
		{"Skipped, but not on main", c.Skipped},
	} {
		if len(p.names) > 0 {
			problems = append(problems, fmt.Sprintf("%s (%d): %s.", p.text, len(p.names), list(p.names)))
		}
	}
	if c.Unexplained != "" {
		problems = append(problems, "The command: "+c.Unexplained+".")
	}
	return problems
}
