package promotion

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"tada/internal/gates"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// A change that tada could not finish becomes a draft on GitHub (ADR-0040), so
// that the work is not lost. Everything here decides what may never get there.

// Draft says whether a run that works now can end with a draft: what is missing in
// the change, and why it can be no draft. Nothing is missing: it is no draft but a
// finished change. orchestrator-worker asks before it ends the run, and Load asks
// everything again before something goes to GitHub.
func Draft(ctx context.Context, q *db.Queries, run uuid.UUID, required *Requirements, tree, review string, evidence Evidence) (missing, not []string, err error) {
	c, err := q.GetChange(ctx, pg.UUID(run))
	if err != nil {
		return nil, nil, err
	}
	if !c.WithoutApproval {
		return nil, []string{"the mode of the run asks for an approval"}, nil
	}
	results, err := q.ListResultsForTree(ctx, db.ListResultsForTreeParams{TreeHash: tree, RunID: pg.UUID(run)})
	if err != nil {
		return nil, nil, err
	}
	if not = NotSafe(required, tree, results); len(not) > 0 {
		return nil, not, nil
	}
	if missing = unfinished(required, review, results); len(missing) == 0 {
		return nil, nil, nil
	}
	now, err := q.GetUnattended(ctx, c.RepositoryID)
	if err != nil {
		return nil, nil, err
	}
	not = runcontrol.Unattended(now).MissingFor(time.Now(), c.CreatedAt.Time, c.Public)
	if c.ReadsElsewhere {
		not = append(not, "its agents had tools that read private data of elsewhere")
	}
	if evidence.Unseen() > 0 {
		not = append(not, "it has files that tada cannot show as text")
	}
	return missing, not, nil
}

// NotSafe says why a change that is not finished cannot be shown on GitHub.
// Nothing: it can. Only a check that passed for exactly this tree counts: not a
// warning, not one that did not run, and not one that another tree passed.
func NotSafe(required *Requirements, tree string, results []db.ListResultsForTreeRow) (why []string) {
	if required == nil {
		return []string{"nothing is stored about what it had to show"}
	}
	if tree == "" || required.Tree != tree {
		return []string{"the gates judged another tree"}
	}
	outcomes := map[string]gates.Outcome{}
	for _, r := range results {
		outcomes[r.Gate] = gates.Outcome(r.Outcome)
	}
	for _, check := range gates.Shown {
		ran, passed := false, true
		for _, g := range required.Gates {
			if g.Check == string(check) {
				ran, passed = true, passed && outcomes[g.Gate] == gates.Passed
			}
		}
		switch {
		case !ran:
			why = append(why, fmt.Sprintf("the check %s did not run", check))
		case !passed:
			why = append(why, fmt.Sprintf("the check %s did not pass", check))
		}
	}
	return why
}

// unfinished says what a draft lacks, in the words of tada. The names of gates
// are from the definitions, which only the owner changes.
func unfinished(required *Requirements, review string, results []db.ListResultsForTreeRow) (lines []string) {
	var failed []string
	for _, r := range results {
		if !gates.Outcome(r.Outcome).Good() {
			failed = append(failed, r.Gate)
		}
	}
	if len(failed) > 0 {
		lines = append(lines, "These gates failed: `"+strings.Join(failed, "`, `")+"`.")
	}
	if len(required.NotRun) > 0 {
		lines = append(lines, "These gates did not run, because one before them failed: `"+strings.Join(required.NotRun, "`, `")+"`.")
	}
	if required.NotDue { // no part of what is missing
		return lines
	}
	switch review {
	case reviewPassed:
		if required.lacksReview() {
			lines = append(lines, "Its risk tier asks for a second review, and there is only one.")
		}
	case reviewBlocked:
		lines = append(lines, "The reviewer, an agent, has findings that block it.")
	default:
		lines = append(lines, "No reviewer has looked at it.")
	}
	if len(required.Unaccepted) > 0 {
		lines = append(lines, "The reviewer, an agent, did not accept the warnings of these gates: `"+strings.Join(required.Unaccepted, "`, `")+"`.")
	}
	return lines
}

func unacceptedText(names []string, notDue bool) string {
	if notDue {
		return "these gates warned, and no reviewer has judged that: " + strings.Join(names, ", ")
	}
	return "the reviewer did not accept the warnings of these gates: " + strings.Join(names, ", ")
}
