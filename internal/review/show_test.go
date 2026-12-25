package review

import (
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

func TestShow(t *testing.T) {
	found := artifact.ReviewFindings{
		Tree: "aaaa", Summary: "s", Findings: []artifact.Finding{{Severity: "low", Title: "small"}, {Severity: "high", Blocks: true, Title: "wrong", File: "a.go", Line: 3}},
		Warnings: []artifact.WarningReview{{Gate: "changed_lines", Acceptable: true, Explanation: "one piece"}},
	}
	message := func(result string) *tadav1.Review {
		return &tadav1.Review{Result: result, Warnings: []*tadav1.WarningAnswer{{Gate: "changed_lines"}, {Gate: "only_tests"}}}
	}
	shown := message("blocked")
	Show(shown, found)
	require.Len(t, shown.Findings, 2)
	require.Equal(t, "wrong", shown.Findings[0].Title, "what blocks comes first")
	require.Equal(t, "aaaa", shown.Tree)
	require.True(t, shown.Warnings[0].Acceptable)
	require.False(t, shown.Warnings[1].Answered, "a missing answer is no yes")

	for _, result := range []string{"none", "", "unknown"} {
		shown = message(result)
		Show(shown, found)
		require.Empty(t, shown.Findings)
		require.False(t, shown.Warnings[0].Answered)
	}
	Show(nil, found)
}
