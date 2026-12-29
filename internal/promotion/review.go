package promotion

import (
	"tada/internal/gates"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// reviewMessage is what this package knows of the reviewer: the result, and which
// warnings need an answer. This code writes to GitHub, so it never gets the
// findings (threat T20). review.Show adds them for a person, in the service api.
// Nil if the run has neither a result nor a record that asks for one.
func reviewMessage(required *Requirements, result string, results []db.ListResultsForTreeRow, open []string) *tadav1.Review {
	if result == "" && (required == nil || !required.Reviewer) {
		return nil
	}
	if required != nil && required.NotDue {
		review := &tadav1.Review{Result: reviewNotDue}
		for _, r := range results {
			if gates.Outcome(r.Outcome) == gates.Warned {
				review.Warnings = append(review.Warnings, &tadav1.WarningAnswer{Gate: r.Gate})
			}
		}
		return review
	}
	if result != reviewPassed && result != reviewBlocked {
		result = reviewNone // never shown as a pass
	}
	review := &tadav1.Review{Result: result, InSpiteOf: openReview(open)}
	if required != nil {
		review.Wanted, review.Done = int32(required.Reviews), int32(required.Reviewed) //nolint:gosec // at most 2
	}
	for _, r := range results {
		if gates.Outcome(r.Outcome) == gates.Warned {
			review.Warnings = append(review.Warnings, &tadav1.WarningAnswer{Gate: r.Gate})
		}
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
