package promotion

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/environment"
	"tada/internal/gates"
	"tada/internal/gen/db"
)

const aTree = "aaaa"

// passedGates returns results that all passed.
func passedGates(names ...gates.Gate) (results []db.ListResultsForTreeRow) {
	for _, name := range names {
		results = append(results, db.ListResultsForTreeRow{Gate: string(name), Outcome: string(gates.Passed)})
	}
	return results
}

// record returns the requirements of a run in which these gates applied.
func record(names ...gates.Gate) *Requirements {
	r := &Requirements{Schema: requirementsSchema, Tree: aTree, Reviewer: true}
	for _, name := range names {
		r.Gates = append(r.Gates, RequiredGate{string(name), string(name)})
	}
	return r
}

func without(all []gates.Gate, gate gates.Gate) []gates.Gate {
	return slices.DeleteFunc(slices.Clone(all), func(g gates.Gate) bool { return g == gate })
}

func TestJudgeWithRecord(t *testing.T) {
	refactoring := append(slices.Clone(always), gates.TestIntegrity, gates.UnchangedTests)
	bug := append(slices.Clone(always), gates.Reproduction)

	problems, open := judge(record(refactoring...), aTree, "refactoring", reviewPassed, passedGates(refactoring...))
	require.Empty(t, problems, "no reproduction for a refactoring")
	require.Empty(t, open)
	problems, _ = judge(record(bug...), aTree, "bug_fix", reviewPassed, passedGates(bug...))
	require.Empty(t, problems)

	for _, gate := range refactoring {
		problems, open = judge(record(refactoring...), aTree, "refactoring", reviewPassed, passedGates(without(refactoring, gate)...))
		require.Equal(t, []string{"The gate " + string(gate) + " has not passed for this tree."}, problems, "it applied and has no result")
		require.Empty(t, open)
	}
	for _, gate := range always {
		less := without(refactoring, gate)
		problems, _ = judge(record(less...), aTree, "refactoring", reviewPassed, passedGates(less...))
		require.Len(t, problems, 1)
		require.Contains(t, problems[0], "The check "+string(gate)+" was not part of this run")
	}
	require.Contains(t, always, gates.Dependencies)
	problems, _ = judge(record(always...), aTree, "refactoring", reviewPassed, passedGates(always...))
	require.Empty(t, problems, "a definition may leave out test_integrity")
	for _, workType := range []string{"bug_fix", "", "something_new"} {
		problems, _ = judge(record(always...), aTree, workType, reviewPassed, passedGates(always...))
		require.Len(t, problems, 1, workType)
		require.Contains(t, problems[0], "The check reproduction")
	}

	renamed := record(always...)
	renamed.Gates[0].Check = string(gates.OnlyTests)
	problems, _ = judge(renamed, aTree, "refactoring", reviewPassed, passedGates(always...))
	require.Len(t, problems, 1, "a gate with the name of another check is not that check")
	problems, _ = judge(record(always...), "bbbb", "refactoring", reviewPassed, passedGates(always...))
	require.Len(t, problems, 1, "another tree")
}

func TestJudgeReview(t *testing.T) {
	look := func(r *Requirements, review string) (problems, open []string) {
		return judge(r, aTree, "refactoring", review, passedGates(always...))
	}
	for review, want := range map[string]string{reviewBlocked: inSpiteOfFinding, reviewNone: inSpiteOfNoReview, "": inSpiteOfNoReview, "unknown": inSpiteOfNoReview} {
		problems, open := look(record(always...), review)
		require.Empty(t, problems, review)
		require.Equal(t, []string{want}, open, review)
	}
	none := record(always...)
	none.Reviewer = false
	problems, open := look(none, "")
	require.Len(t, problems, 1, "a definition without a reviewer")
	require.Empty(t, open)
}

// TestJudgeSecondReview: a tier can only add. A change that lacks its second review
// is not finished, and with one it needs all that it needed before.
func TestJudgeSecondReview(t *testing.T) {
	two := func(done int) *Requirements {
		r := record(always...)
		r.Reviews, r.Reviewed = 2, done
		return r
	}
	problems, open := judge(two(2), aTree, "refactoring", reviewPassed, passedGates(always...))
	require.Empty(t, problems)
	require.Empty(t, open)
	for _, done := range []int{0, 1} {
		problems, open = judge(two(done), aTree, "refactoring", reviewPassed, passedGates(always...))
		require.Empty(t, problems)
		require.Equal(t, []string{inSpiteOfNoSecond}, open)
		require.Equal(t, inSpiteOfNoSecond, openReview(open))
	}
	require.ErrorContains(t, accepts(open, []string{inSpiteOfNoReview}, "why"), "the second review that its risk tier asks for is missing (reviewer:second)")
	require.NoError(t, accepts(open, []string{inSpiteOfNoSecond}, "why"))
	require.Contains(t, pullInSpiteOf(open, "x"), "The second review that the risk tier of this change asks for is missing, and a person accepted that")

	// Nothing that a record says about reviews makes up for a gate or a finding.
	for _, reviews := range []int{-1, 0, 1, 2} {
		r := two(5)
		r.Reviews = reviews
		for _, gate := range always {
			problems, _ = judge(r, aTree, "refactoring", reviewPassed, passedGates(without(always, gate)...))
			require.Len(t, problems, 1, gate)
			less := record(without(always, gate)...)
			less.Reviews, less.Reviewed = reviews, 5
			problems, _ = judge(less, aTree, "refactoring", reviewPassed, passedGates(always...))
			require.NotEmpty(t, problems, gate)
		}
		for review, want := range map[string]string{reviewBlocked: inSpiteOfFinding, reviewNone: inSpiteOfNoReview, "": inSpiteOfNoReview} {
			_, open = judge(r, aTree, "refactoring", review, passedGates(always...))
			require.Equal(t, []string{want}, open)
		}
	}
	require.Equal(t, []string{"Its risk tier asks for a second review, and there is only one."}, unfinished(two(1), reviewPassed, passedGates(always...)))
	require.Empty(t, unfinished(two(2), reviewPassed, passedGates(always...)))
	shown := reviewMessage(two(1), reviewPassed, nil, []string{inSpiteOfNoSecond})
	require.Equal(t, []any{reviewPassed, inSpiteOfNoSecond, int32(2), int32(1)}, []any{shown.Result, shown.InSpiteOf, shown.Wanted, shown.Done})
}

func TestJudgeOpenGates(t *testing.T) {
	failed := func(gate gates.Gate, forPerson bool) []db.ListResultsForTreeRow {
		return append(passedGates(without(always, gate)...), db.ListResultsForTreeRow{Gate: string(gate), Outcome: string(gates.Failed), ForPerson: forPerson})
	}
	problems, open := judge(record(always...), aTree, "refactoring", reviewBlocked, failed(gates.Lint, true))
	require.Empty(t, problems)
	require.Equal(t, []string{"lint", inSpiteOfFinding}, open)
	require.Equal(t, []string{"lint"}, openGates(open))
	require.Equal(t, inSpiteOfFinding, openReview(open))

	for gate, forPerson := range map[gates.Gate]bool{gates.Lint: false, gates.Secrets: true} {
		problems, open = judge(record(always...), aTree, "refactoring", reviewPassed, failed(gate, forPerson))
		require.Len(t, problems, 1)
		require.Empty(t, open)
	}
	extra := append(passedGates(always...), db.ListResultsForTreeRow{Gate: "criteria", Outcome: string(gates.Failed)})
	problems, _ = judge(record(always...), aTree, "refactoring", reviewPassed, extra)
	require.Len(t, problems, 1, "a failure that the record does not name")
}

// TestJudgeWithoutRecord: the bug-fix pipeline and older runs keep their rule.
func TestJudgeWithoutRecord(t *testing.T) {
	problems, open := judge(nil, aTree, "refactoring", "", passedGates(gates.All...))
	require.Empty(t, problems)
	require.Empty(t, open)
	for _, gate := range gates.All {
		problems, _ = judge(nil, aTree, "refactoring", "", passedGates(without(gates.All, gate)...))
		require.Equal(t, []string{"The gate " + string(gate) + " has not passed for this tree."}, problems)
	}
	for _, review := range []string{reviewNone, reviewBlocked} {
		problems, open = judge(nil, aTree, "", review, passedGates(gates.All...))
		require.Len(t, problems, 1)
		require.Empty(t, open, "nobody can accept it")
	}
}

func TestReadRequirements(t *testing.T) {
	r, err := readRequirements(nil)
	require.NoError(t, err)
	require.Nil(t, r)
	data, err := json.Marshal(record(always...))
	require.NoError(t, err)
	r, err = readRequirements(data)
	require.NoError(t, err)
	require.Equal(t, record(always...), r)
	for _, bad := range []string{"{", "{}", `{"schema": 2}`, "null"} {
		_, err = readRequirements([]byte(bad))
		require.Error(t, err, bad)
	}
}

// TestPullTexts: the pull request says what a person accepted and what was not
// asked for, and nothing in it mentions somebody or closes an issue.
func TestPullTexts(t *testing.T) {
	require.Empty(t, pullInSpiteOf(nil, "x"))
	require.Equal(t, "**A person accepted this change although these gates of tada failed:** `lint`, `reproduction`. Reason of the approver: `fixes no. 1 (at) mona`\n\n",
		pullInSpiteOf([]string{"lint", "reproduction"}, "fixes #1 @mona"), "as before this record")
	require.Contains(t, pullInSpiteOf([]string{inSpiteOfFinding}, "x"), "still has findings that block")
	require.Contains(t, pullInSpiteOf([]string{"lint", inSpiteOfNoReview}, "x"), "`lint`. **No reviewer has looked at this change")

	var c Change
	_, body := pullRequest(c)
	require.Contains(t, body, "An agent of tada made this change, and a person approved")
	c.ByPersonToo = true
	_, body = pullRequest(c)
	require.Contains(t, body, "An agent of tada and a person, who took the work over, made this change, and a person approved")

	require.Empty(t, pullDoubts(nil))
	require.Contains(t, pullDoubts(&Requirements{Doubted: []int{2, 11}}), "of the item: 2, 11.**")

	require.Contains(t, body, "| Can still fail here | Nobody has compared")
	c.compared, c.checks = true, []environment.Check{{Name: "Test Backend", NotCovered: []string{"Coverage | a", "Windows"}}}
	_, body = pullRequest(c)
	require.Contains(t, body, "| Can still fail here | `Test Backend`. tada does not check: Coverage / a. Windows |\n")
	c.checks = nil
	_, body = pullRequest(c)
	require.NotContains(t, body, "Can still fail")

	require.Empty(t, pullNotApplied(nil))
	require.Equal(t, "| Did not apply | `reproduction`, `only_tests`. The item is a refactoring / (at) x |\n| Did not apply | `criteria`. Other |\n", pullNotApplied(&Requirements{NotApplied: []SkippedGate{
		{Gate: "reproduction", Why: "The item is a refactoring | @x"}, {Gate: "only_tests", Why: "The item is a refactoring | @x"}, {Gate: "criteria", Why: "Other"},
	}}))
}

// TestJudgeNotDue: a change that needed no review by its policy lacks nothing, and
// everything else about it counts as before.
func TestJudgeNotDue(t *testing.T) {
	r := record(always...)
	r.NotDue = true
	problems, open := judge(r, aTree, "refactoring", "", passedGates(always...))
	require.Empty(t, problems)
	require.Empty(t, open)
	for _, gate := range always {
		problems, _ = judge(r, aTree, "refactoring", "", passedGates(without(always, gate)...))
		require.Len(t, problems, 1, gate)
	}
	problems, _ = judge(r, "bbbb", "refactoring", "", passedGates(always...))
	require.NotEmpty(t, problems, "another tree")
	none := record(always...)
	none.Reviewer, none.NotDue = false, true
	problems, _ = judge(none, aTree, "refactoring", "", passedGates(always...))
	require.Len(t, problems, 1, "a definition without a reviewer")

	require.False(t, r.alteredUnseen())
	r.ChangedTests = 1
	require.True(t, r.alteredUnseen())
	require.False(t, (*Requirements)(nil).alteredUnseen())
	require.Contains(t, pullNotReviewed(r), "No reviewer of tada has looked at this change")
	require.Empty(t, pullNotReviewed(record(always...)))
	require.Equal(t, reviewNotDue, reviewMessage(r, "", nil, nil).Result)
}
