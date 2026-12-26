package promotion

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/gates"
	"tada/internal/gen/db"
	"tada/internal/pg"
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

// TestPossible: which decision the state of a change allows. A no is possible for
// longer than a yes.
func TestPossible(t *testing.T) {
	change := func(edit func(*Change)) Change {
		c := Change{GetChangeRow: db.GetChangeRow{Status: "succeeded", StagingTree: pg.Text("tree")}}
		edit(&c)
		return c
	}
	for name, c := range map[string]struct {
		change  Change
		yes, no string // the refusal, or nothing
	}{
		"ready":       {change: change(func(*Change) {})},
		"no change":   {change(func(c *Change) { c.StagingTree = pgtype.Text{}; c.Problems = []string{"no change"} }), "no change", "no change"},
		"withdrawn":   {change(func(c *Change) { c.WithdrawnReason = pg.Text("x"); c.Problems = []string{"withdrawn"} }), "withdrawn", "withdrawn"},
		"failed":      {change(func(c *Change) { c.Status = "failed"; c.Problems = []string{"failed"} }), "failed", "failed"},
		"other tree":  {change(func(c *Change) { c.StagingTree = pg.Text("other") }), "look at it again", "look at it again"},
		"approved":    {change(func(c *Change) { c.Approval = &db.GetApprovalRow{Decision: "approved"} }), "decided about this change already", ""},
		"rejected":    {change(func(c *Change) { c.Approval = &db.GetApprovalRow{Decision: "rejected"} }), "decided about this change already", "decided about this change already"},
		"no approval": {change(func(c *Change) { c.WithoutApproval = true }), "without an approval", ""},
		"a problem":   {change(func(c *Change) { c.Problems = []string{"a gate is missing"} }), "a gate is missing", ""},
		"open gate":   {change(func(c *Change) { c.Open = []string{"lint"} }), "has to name exactly them", ""},
	} {
		t.Run(name, func(t *testing.T) {
			for approved, want := range map[bool]string{true: c.yes, false: c.no} {
				err := decision{tree: "tree", reason: "why", approved: approved}.possible(c.change)
				if want == "" {
					require.NoError(t, err, "approved: %t", approved)
				} else {
					require.ErrorContains(t, err, want, "approved: %t", approved)
				}
			}
		})
	}
}
