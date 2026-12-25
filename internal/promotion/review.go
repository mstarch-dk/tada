package promotion

import (
	"slices"

	"tada/internal/artifact"
	"tada/internal/gates"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// reviewMessage is what a person sees of the reviewer. result is runs.review, and
// found what the reviewer wrote, or nil if that is not stored. Nil if the run has
// neither a result nor a record that asks for one.
func reviewMessage(required *Requirements, result string, found *artifact.ReviewFindings, results []db.ListResultsForTreeRow, open []string) *tadav1.Review {
	if result == "" && (required == nil || !required.Reviewer) {
		return nil
	}
	if result != reviewPassed && result != reviewBlocked {
		result, found = reviewNone, nil // never shown as a pass
	}
	if found == nil {
		found = &artifact.ReviewFindings{}
	}
	review := &tadav1.Review{Result: result, Tree: found.Tree, Summary: found.Summary, NotChecked: found.NotChecked, InSpiteOf: openReview(open)}
	for _, f := range found.Findings {
		review.Findings = append(review.Findings, &tadav1.ReviewFinding{
			Severity: f.Severity, Blocks: f.Blocks, Title: f.Title, Explanation: f.Explanation, File: f.File, Line: int32(f.Line), //nolint:gosec // of a file of at most 10 MB
		})
	}
	slices.SortStableFunc(review.Findings, func(a, b *tadav1.ReviewFinding) int {
		switch {
		case a.Blocks == b.Blocks:
			return 0
		case a.Blocks:
			return -1
		}
		return 1
	})
	for _, r := range results {
		if gates.Outcome(r.Outcome) != gates.Warned {
			continue
		}
		answer := &tadav1.WarningAnswer{Gate: r.Gate}
		if at := slices.IndexFunc(found.Warnings, func(w artifact.WarningReview) bool { return w.Gate == r.Gate }); at >= 0 {
			answer.Answered, answer.Acceptable, answer.Explanation = true, found.Warnings[at].Acceptable, found.Warnings[at].Explanation
		}
		review.Warnings = append(review.Warnings, answer)
	}
	return review
}

func notAppliedMessage(required *Requirements) (all []*tadav1.SkippedGate) {
	if required == nil {
		return nil
	}
	for _, g := range required.NotApplied {
		all = append(all, &tadav1.SkippedGate{Gate: g.Gate, When: g.When, Why: g.Why})
	}
	return all
}
