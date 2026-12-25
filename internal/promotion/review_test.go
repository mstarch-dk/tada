package promotion

import (
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/gates"
	"tada/internal/gen/db"
)

func TestReviewMessage(t *testing.T) {
	found := &artifact.ReviewFindings{
		Tree: aTree, Summary: "s", Findings: []artifact.Finding{{Severity: "low", Title: "small"}, {Severity: "high", Blocks: true, Title: "wrong", File: "a.go", Line: 3}},
		Warnings: []artifact.WarningReview{{Gate: "changed_lines", Acceptable: true, Explanation: "one piece"}},
	}
	warned := []db.ListResultsForTreeRow{
		{Gate: "tests", Outcome: string(gates.Passed)}, {Gate: "changed_lines", Outcome: string(gates.Warned)}, {Gate: "only_tests", Outcome: string(gates.Warned)},
	}
	shown := reviewMessage(record(), reviewBlocked, found, warned, []string{"lint", inSpiteOfFinding})
	require.Equal(t, "wrong", shown.Findings[0].Title, "what blocks comes first")
	require.Equal(t, inSpiteOfFinding, shown.InSpiteOf)
	require.Len(t, shown.Warnings, 2)
	require.True(t, shown.Warnings[0].Acceptable)
	require.False(t, shown.Warnings[1].Answered, "a missing answer is no yes")

	require.Nil(t, reviewMessage(nil, "", nil, warned, nil), "a pipeline without a reviewer")
	for _, result := range []string{reviewNone, "", "unknown"} {
		shown = reviewMessage(record(), result, found, warned, []string{inSpiteOfNoReview})
		require.Equal(t, reviewNone, shown.Result)
		require.Empty(t, shown.Findings)
		require.False(t, shown.Warnings[0].Answered)
	}
	require.Nil(t, notAppliedMessage(nil))
	require.Len(t, notAppliedMessage(&Requirements{NotApplied: []SkippedGate{{Gate: "reproduction"}}}), 1)
}

// TestAccepts: an approval names exactly what is open, so a yes to a finding is
// no yes to a missing review.
func TestAccepts(t *testing.T) {
	open := []string{"lint", inSpiteOfFinding}
	require.NoError(t, accepts(open, []string{inSpiteOfFinding, "lint"}, "why"))
	require.NoError(t, accepts(nil, nil, ""))
	require.ErrorContains(t, accepts(nil, []string{inSpiteOfNoReview}, "why"), "nothing failed")
	for _, named := range [][]string{nil, {"lint"}, {inSpiteOfFinding}, {"lint", inSpiteOfNoReview}} {
		require.ErrorContains(t, accepts(open, named, "why"), "these gates failed: lint, and the reviewer has findings that block (reviewer:blocked). An approval has to name exactly them")
	}
	require.ErrorContains(t, accepts([]string{inSpiteOfNoReview}, nil, "why"), "no reviewer has looked")
	require.ErrorContains(t, accepts(open, open, ""), "needs a reason")
	require.ErrorContains(t, accepts(open, open, "ghp_a1B2a1B2a1B2a1B2a1B2a1B2a1B2a1B2a1B2"), "secret")
}
