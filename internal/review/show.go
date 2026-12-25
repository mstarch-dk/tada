package review

import (
	"slices"

	"tada/internal/artifact"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// Show adds the words of the reviewer to what the approver sees. It is here and
// not in internal/promotion, because nothing that writes to GitHub can read
// findings (threat T20). A change that no reviewer has looked at gets none.
func Show(to *tadav1.Review, found artifact.ReviewFindings) {
	if to == nil || to.Result != "passed" && to.Result != "blocked" {
		return
	}
	to.Tree, to.Summary, to.NotChecked = found.Tree, found.Summary, found.NotChecked
	to.Findings = nil
	for _, blocks := range []bool{true, false} { // what blocks comes first
		for _, f := range found.Findings {
			if f.Blocks == blocks {
				to.Findings = append(to.Findings, &tadav1.ReviewFinding{
					Severity: f.Severity, Blocks: f.Blocks, Title: f.Title, Explanation: f.Explanation, File: f.File, Line: int32(f.Line), //nolint:gosec // of a file of at most 10 MB
				})
			}
		}
	}
	for _, answer := range to.Warnings {
		if at := slices.IndexFunc(found.Warnings, func(w artifact.WarningReview) bool { return w.Gate == answer.Gate }); at >= 0 {
			answer.Answered, answer.Acceptable, answer.Explanation = true, found.Warnings[at].Acceptable, found.Warnings[at].Explanation
		}
	}
}
