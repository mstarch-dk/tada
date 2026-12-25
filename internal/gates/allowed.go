package gates

import (
	"slices"
	"strings"

	"tada/internal/artifact"
)

// Work is what a change was made for. The type and the criteria are from the
// backlog, where only people change them. The plan is a claim of the agent.
type Work struct {
	// Type of the item, such as bug_fix. Empty: nobody has said it.
	Type string
	// Criteria are the numbers of the acceptance criteria of the item.
	Criteria []int
	// Texts of the criteria by their number, for people and the reviewer.
	Texts map[int]string
	// Plan that the agent left with the change. Nil: none.
	Plan *artifact.Plan
}

const refactoring = "refactoring"

// AllowedTest is a test from before a change that the change may alter, because
// a criterion asks for it.
type AllowedTest = artifact.ChangedTest

// AllowedTests is the only rule by which a plan loosens a check (ADR-0039): an
// existing test may change if the plan names it with a criterion that the item
// has. There is none for a refactoring, whether the item or the plan says that
// it is one, and none without a plan that can be used. why says so then.
//
// Each check has to find out itself that a test is the one that is named. What
// the plan says about it, such as the reason, proves nothing.
func AllowedTests(w Work) (allowed []AllowedTest, why string) {
	switch {
	case w.Plan == nil:
		return nil, "There is no plan."
	case w.Plan.Problem != "":
		return nil, "tada cannot use the plan: " + w.Plan.Problem
	case w.Plan.End != artifact.EndChange:
		return nil, "The plan is not about a change."
	case w.Type == "":
		return nil, "The item has no type."
	case w.Type == refactoring || slices.Contains(w.Plan.Types, refactoring):
		return nil, "A refactoring changes no test that exists."
	case len(w.Criteria) == 0:
		return nil, "The item has no acceptance criteria, so none can ask for another test."
	}
	for _, t := range w.Plan.ChangedTests {
		if t.Criterion > 0 && slices.Contains(w.Criteria, t.Criterion) && t.File != "" {
			allowed = append(allowed, t)
		}
	}
	if len(allowed) == 0 {
		why = "The plan names no test together with a criterion of the item."
	}
	return allowed, why
}

// allows returns the entry for a test. An empty name is a file that only counts
// as a whole, and only an entry without a name means it.
func allows(allowed []AllowedTest, file, name string) (AllowedTest, bool) {
	at := slices.IndexFunc(allowed, func(t AllowedTest) bool { return t.File == file && sameTest(t.File, t.Name, name) })
	if at < 0 {
		return AllowedTest{}, false
	}
	return allowed[at], true
}

// sameTest compares the name in a plan with the one that tada found, such as
// TestClass::test_x. A plan can write it as pytest or as Python does. A part of a
// name is another test: the plan has to say which one it means.
func sameTest(file, claimed, name string) bool {
	claimed = strings.TrimPrefix(claimed, file+"::")
	return claimed == name || strings.Contains(name, "::") && claimed == strings.ReplaceAll(name, "::", ".")
}
