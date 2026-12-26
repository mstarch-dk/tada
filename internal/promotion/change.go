// Package promotion brings a change from Forgejo to the product on GitHub, after
// a person has approved exactly its tree (threat T20). API is for that person
// and runs in the service api. Keeper runs in the service integrations, which
// alone holds the credential for GitHub. See README.md.
package promotion

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gates"
	"tada/internal/gen/db"
)

// Change is the change of a run with everything that decides whether it may go
// to the product.
type Change struct {
	db.GetChangeRow
	Results []db.ListResultsForTreeRow
	// Problems say why the change cannot be promoted, in words for a person.
	Problems []string
	// Open is what did not pass for this tree and a person can accept: gates, and
	// the review.
	Open []string
	// Approval is the decision about this tree, or nil.
	Approval *db.GetApprovalRow
	evidence db.GetEvidenceRow
	// required is what the change had to show. Nil: the fixed list of gates.
	required *Requirements
}

// Load reads a change and judges it. The approval and the promotion both use
// it, so that nothing that changed in between is missed. There is no setting
// that makes it less strict.
func Load(ctx context.Context, q *db.Queries, run uuid.UUID) (Change, error) {
	var c Change
	var err error
	if c.GetChangeRow, err = q.GetChange(ctx, pgUUID(run)); err != nil {
		return c, err
	}
	problem := func(format string, args ...any) { c.Problems = append(c.Problems, fmt.Sprintf(format, args...)) }
	switch {
	case c.WithdrawnReason.Valid:
		problem("The change was withdrawn: %s", c.WithdrawnReason.String)
	case c.Status != "succeeded":
		problem("The run is %s, so it has no finished change.", c.Status)
	case !c.StagingTree.Valid:
		problem("The run has no change.")
	case !c.SideBySide:
		problem("The change stands in staging/main, together with others, and tada promotes only changes that stand alone now. Reject it and start a new run.")
	case c.WorkItemState != "in_progress":
		problem("The work item is %s.", c.WorkItemState)
	}
	if !c.StagingTree.Valid {
		return c, nil
	}

	c.Results, err = q.ListResultsForTree(ctx, db.ListResultsForTreeParams{TreeHash: c.StagingTree.String, RunID: pgUUID(run)})
	if err != nil {
		return c, err
	}
	if c.required, err = readRequirements(c.Requirements); err != nil {
		return c, err
	}
	problems, open := judge(c.required, c.StagingTree.String, c.WorkType, c.Review.String, c.Results)
	c.Problems, c.Open = append(c.Problems, problems...), open

	switch approval, err := q.GetApproval(ctx, db.GetApprovalParams{RunID: pgUUID(run), TreeHash: c.StagingTree.String}); {
	case err == nil:
		c.Approval = &approval
	case !isNoRows(err):
		return c, err
	}

	origin, err := q.GetOrigin(ctx, pgUUID(run))
	if err != nil {
		return c, err
	}
	switch {
	case origin.MadeUpCalls > 0 || origin.MadeUpAgents > 0:
		problem("A script or a recording did a part of this work, and not a model. Such a run is only a test.")
	case origin.RealCalls == 0 || origin.Agents == 0:
		problem("No call to a model is recorded for this run, so it is not known who did the work.")
	}

	c.evidence, err = q.GetEvidence(ctx, db.GetEvidenceParams{RunID: pgUUID(run), Types: []string{typeEvidence, typeEvidencePartly, typeEvidenceCut}})
	switch {
	case isNoRows(err):
		problem("The difference is not stored, so nobody can look at it.")
	case err != nil:
		return c, err
	case c.evidence.Type == typeEvidenceCut:
		problem("tada stored this change before it could say which files a person does not see. Start a new run.")
	}
	return c, nil
}

// obstacles say why the approved change cannot go to the product. What the
// approver accepted must still be exactly what did not pass.
func (c Change) obstacles() []string {
	switch {
	case c.Approval == nil || c.Approval.Decision != "approved":
		return append(slices.Clone(c.Problems), "Nobody has approved this tree.")
	case !sameGates(c.Approval.InSpiteOf, c.Open):
		return append(slices.Clone(c.Problems), fmt.Sprintf("The approval accepts %q, and this did not pass: %q.", c.Approval.InSpiteOf, c.Open))
	}
	return c.Problems
}

// sameGates compares without the order.
func sameGates(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// Branch of a change on the product, with the number of its item. A promotion
// keeps it: older ones have another name.
func Branch(run uuid.UUID, item string) string { return branches + item + "-" + run.String() }

// commitMessage has no text of a person or an agent.
func commitMessage(run uuid.UUID, item string) string {
	return "Change of tada run " + run.String() + " for " + item
}

// updateMessage is that of the merge commit with which tada brings an open pull
// request up to date. The first line of commitMessage is another one on purpose:
// this commit has nothing of the change.
func updateMessage(run uuid.UUID, item string) string {
	return "Update of tada run " + run.String() + " for " + item + ": merge main"
}

// pullRequest is what others will see on GitHub. The person sees the same text
// before the approval, apart from the reason to accept what did not pass. It has
// no text of an agent, and so no finding of the reviewer: such a text could
// mention people or close issues. The names of changed tests are from the product. A new
// name of something in the product is from the change: one word, shown as code.
func pullRequest(c Change) (title, body string) {
	title = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, c.Title)), " ")
	if runes := []rune(title); len(runes) > 200 {
		title = string(runes[:199]) + "…"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "An agent of tada made this change, and a person approved exactly this tree in tada.\n\n")
	var withTest string
	for _, result := range c.Results {
		if result.Gate == string(gates.Criteria) {
			var without string
			// Only numbers: the texts of the backlog may not be for everybody who can
			// read this repository, and the agent chose the names of the tests.
			if withTest, without = gates.CriteriaByTest(result.Summary); without != "" {
				fmt.Fprintf(&b, "**No test shows these acceptance criteria of the item: %s.** %s\n\n", without, whoTook(c.mode()))
			}
		}
		if result.Gate != string(gates.TestIntegrity) {
			continue
		}
		quoted := strings.NewReplacer("`", "'", "\n", " ", "\r", " ")
		if tests := quoted.Replace(gates.ChangedTests(result.Summary)); tests != "" {
			fmt.Fprintf(&b, "**Look first at these tests of the product.** The change alters them, because its agent named an acceptance criterion that asks for it: `%s`\n\n", tests)
		}
		if names := quoted.Replace(gates.Renames(result.Summary)); names != "" {
			fmt.Fprintf(&b, "**New names in the tests of the product.** The change renamed these in the product and in its tests: `%s`\n\n", names)
		}
	}
	b.WriteString(pullDoubts(c.required))
	reason := "the approver has to give one"
	if c.Approval != nil {
		reason = c.Approval.Reason.String
	}
	b.WriteString(pullInSpiteOf(c.Open, reason))
	fmt.Fprintf(&b, "| | |\n| --- | --- |\n| Item | %s |\n| Run | `%s` |\n| Tree | `%s` |\n", c.ItemNumber, uuid.UUID(c.ID.Bytes), c.StagingTree.String)
	if withTest != "" {
		fmt.Fprintf(&b, "| Acceptance criteria with a test that passed | %s |\n", withTest)
	}
	names := map[string][]string{}
	for _, result := range c.Results {
		names[result.Outcome] = append(names[result.Outcome], "`"+result.Gate+"`")
	}
	fmt.Fprintf(&b, "| Passed in tada | %s |\n", strings.Join(names[string(gates.Passed)], ", "))
	if quarantined := names[string(gates.Quarantined)]; len(quarantined) > 0 {
		fmt.Fprintf(&b, "| Only a test that is known to be unstable failed | %s |\n", strings.Join(quarantined, ", "))
	}
	if warned := names[string(gates.Warned)]; len(warned) > 0 {
		fmt.Fprintf(&b, "| Only warned, so look at it | %s |\n", strings.Join(warned, ", "))
	}
	b.WriteString(pullNotApplied(c.required))
	if c.evidence.Type == typeEvidencePartly {
		b.WriteString("| Not everything was shown | The page of tada did not show the content of some files. The approver confirmed that |\n")
	}
	b.WriteString("\nPlease do not push to this branch: nobody has tested or approved what comes after. tada tests the open pull requests together, in the order in which they were opened. After each merge it brings the next one up to date with `main`, so please merge them in this order. For another order, use the button of GitHub: then only GitHub's checks see both together.\n")
	return "tada: " + title + " (" + c.ItemNumber + ")", b.String()
}

var (
	// reference is a number of an issue, such as GH-12, or of an item of tada.
	reference = regexp.MustCompile(`([A-Za-z])-([0-9])`)
	marks     = strings.NewReplacer("`", "'", "#", "no. ", "@", "(at) ", "://", ": ", "<", "(", ">", ")")
)

// harmless makes the reason of a person fit for code in the text of a pull
// request. A squash can make a commit message of that text, where code does not
// protect: so nothing in it mentions somebody, links, or closes an issue.
func harmless(reason string) string {
	reason = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, reason)
	return strings.Join(strings.Fields(reference.ReplaceAllString(marks.Replace(reason), "$1 $2")), " ")
}

// whoTook says who let criteria without a test pass.
func whoTook(mode string) string {
	if toConfirm(mode, &Criteria{Criteria: make([]Criterion, 1)}) == 0 {
		return "Nobody confirmed that the change meets them."
	}
	return "The approver confirmed that the change may go on without one."
}

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }
