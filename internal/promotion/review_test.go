package promotion

import (
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/gates"
	"tada/internal/gen/db"
)

func TestReviewMessage(t *testing.T) {
	warned := []db.ListResultsForTreeRow{{Gate: "tests", Outcome: string(gates.Passed)}, {Gate: "changed_lines", Outcome: string(gates.Warned)}}
	shown := reviewMessage(record(), reviewBlocked, warned, []string{"lint", inSpiteOfFinding})
	require.Equal(t, reviewBlocked, shown.Result)
	require.Equal(t, inSpiteOfFinding, shown.InSpiteOf)
	require.Len(t, shown.Warnings, 1)
	require.False(t, shown.Warnings[0].Answered)

	require.Nil(t, reviewMessage(nil, "", warned, nil), "a pipeline without a reviewer")
	for _, result := range []string{reviewNone, "", "unknown"} {
		require.Equal(t, reviewNone, reviewMessage(record(), result, warned, []string{inSpiteOfNoReview}).Result)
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
