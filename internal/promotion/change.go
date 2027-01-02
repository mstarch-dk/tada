// Package promotion brings a change from Forgejo to the product on GitHub, after
// a person has approved exactly its tree, or without that if the owner allows it
// for the repository (threat T20, ADR-0040). API is for the person who decides
// and runs in the service api. Keeper runs in the service integrations, which
// alone holds the credential for GitHub. See README.md.
package promotion

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/backlog"
	"tada/internal/environment"
	"tada/internal/gates"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// Change is the change of a run with everything that decides whether it may go
// to the product.
type Change struct {
	db.GetChangeRow
	Results []db.ListResultsForTreeRow
	// Problems say why the change cannot be promoted, in words for a person.
	Problems []string
	// Refused is why tada delivers nothing to the product now, whatever the change is
	// (ADR-0054). It is no problem of the change: the keeper waits until it is gone.
	Refused []string
	// Open is what did not pass for this tree and a person can accept: gates, and
	// the review.
	Open []string
	// Approval is the decision about this tree, or nil.
	Approval *db.GetApprovalRow
	// Permission is that of the owner for pull requests without an approval, if the
	// mode of the run asks for none and the permission is there now.
	Permission pgtype.UUID
	// NeedsPerson says why such a change needs an approval after all.
	NeedsPerson []string
	// Went: it has a pull request without an approval, which stays when the
	// permission ends.
	Went bool
	// AsDraft: tada could not finish the change, and it goes to GitHub as a draft
	// without an approval. Unfinished then says what is missing, and Problems has
	// only what forbids that too.
	AsDraft    bool
	Unfinished []string
	evidence   db.GetEvidenceRow
	// required is what the change had to show. Nil: the fixed list of gates.
	required *Requirements
	notes    *Notes
	// tier of exactly this tree. Nil: the run is from before there were tiers.
	tier *Tier
	// checks of the git host that can fail after all gates passed, and whether anybody
	// has compared them.
	checks   []environment.Check
	compared bool
	// judged are those of the problems that a draft may have.
	judged []string
}

// Load reads a change and judges it. The approval and the promotion, also one
// without an approval, use it, so that nothing that changed in between is missed. There is no setting
// that makes it less strict.
func Load(ctx context.Context, q *db.Queries, run uuid.UUID) (Change, error) {
	var c Change
	var err error
	if c.GetChangeRow, err = q.GetChange(ctx, pg.UUID(run)); err != nil {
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

	spec, _, err := environment.Of(c.ProductHost, c.ProductName) // without one, nobody has compared the checks
	if err != nil {
		return c, err
	}
	c.checks, c.compared = spec.Uncovered()
	c.Results, err = q.ListResultsForTree(ctx, db.ListResultsForTreeParams{TreeHash: c.StagingTree.String, RunID: pg.UUID(run)})
	if err != nil {
		return c, err
	}
	if c.required, err = readRequirements(c.Requirements); err != nil {
		return c, err
	}
	if c.notes, err = readNotes(c.Notes); err != nil {
		return c, err
	}
	if c.tier, err = readTier(c.Tier); err != nil {
		return c, err
	}
	if c.tier != nil && c.tier.Tree != c.StagingTree.String {
		c.tier = nil
		problem("tada stored the risk tier of another tree than this one.")
	}
	c.judged, c.Open = judge(c.required, c.StagingTree.String, c.WorkType, c.Review.String, c.Results)
	c.Problems = append(c.Problems, c.judged...)

	switch approval, err := q.GetApproval(ctx, db.GetApprovalParams{RunID: pg.UUID(run), TreeHash: c.StagingTree.String}); {
	case err == nil:
		c.Approval = &approval
	case !isNoRows(err):
		return c, err
	}

	origin, err := q.GetOrigin(ctx, pg.UUID(run))
	if err != nil {
		return c, err
	}
	switch {
	case origin.MadeUpCalls > 0 || origin.MadeUpAgents > 0:
		problem("A script or a recording did a part of this work, and not a model. Such a run is only a test.")
	case origin.RealCalls == 0 || origin.Agents == 0:
		problem("No call to a model is recorded for this run, so it is not known who did the work.")
	}

	c.evidence, err = q.GetEvidence(ctx, db.GetEvidenceParams{RunID: pg.UUID(run), Types: []string{typeEvidence, typeEvidencePartly, typeEvidenceCut}})
	switch {
	case isNoRows(err):
		problem("The difference is not stored, so nobody can look at it.")
	case err != nil:
		return c, err
	case c.evidence.Type == typeEvidenceCut:
		problem("tada stored this change before it could say which files a person does not see. Start a new run.")
	}
	promotion, err := q.GetPromotion(ctx, c.ID)
	if err != nil && !isNoRows(err) {
		return c, err
	}
	there := err == nil && promotion.Status != "opening" // it has a pull request already
	now, err := q.GetUnattended(ctx, c.RepositoryID)
	if err != nil {
		return c, err
	}
	// For people. The keeper asks itself, and also refuses if nobody has looked (held).
	if !there {
		c.Refused = now.Refusals
	}
	if c.Mode == backlog.ModeAuto || c.Mode == backlog.ModePlan {
		c.without(now, there && promotion.PermissionID.Valid)
	}
	return c, nil
}

// without looks whether the change of a run in the mode auto or plan may go to
// GitHub without an approval now. Everything that a person would have to accept is
// a reason to ask one. went: it has a pull request without one.
func (c *Change) without(now db.GetUnattendedRow, went bool) {
	if went {
		c.Went = true
		c.draft()
		return
	}
	c.Permission = now.PermissionID
	c.NeedsPerson = runcontrol.Unattended(now).MissingFor(time.Now(), c.CreatedAt.Time, c.Public)
	if c.ReadsElsewhere {
		c.NeedsPerson = append(c.NeedsPerson, "its agents had tools that read private data of elsewhere, which a pull request could show")
	}
	if c.evidence.Type == typeEvidencePartly {
		c.NeedsPerson = append(c.NeedsPerson, "the change has files that tada cannot show as text, and a person must look at them")
	}
	if c.ReviewPolicy == backlog.ReviewByHand {
		c.NeedsPerson = append(c.NeedsPerson, "a person chose to review it by hand")
	}
	if c.ReviewAsked {
		c.NeedsPerson = append(c.NeedsPerson, "somebody asked for a review of it, and after that a person decides")
	}
	if c.required.alteredUnseen() {
		c.NeedsPerson = append(c.NeedsPerson, "it changes tests that were there before, and no reviewer has judged that")
	}
	if len(c.NeedsPerson) == 0 && c.Approval == nil && c.draft() {
		return
	}
	if c.unreadTests() {
		c.NeedsPerson = append(c.NeedsPerson, "it changes test files in which tada cannot tell tests apart, and a person must look at them")
	}
	if len(c.Open) > 0 {
		c.NeedsPerson = append(c.NeedsPerson, openText(c.Open))
	}
	if c.required != nil && len(c.required.Unaccepted) > 0 {
		c.NeedsPerson = append(c.NeedsPerson, unacceptedText(c.required.Unaccepted, c.required.NotDue))
	}
}

// draft makes the change a draft, if its run ended as one and it is safe to show.
// Then only what the gates and the reviewer say is no problem any more.
func (c *Change) draft() bool {
	if !c.Draft || len(NotSafe(c.required, c.StagingTree.String, c.Results)) > 0 {
		return false
	}
	c.AsDraft, c.Unfinished = true, unfinished(c.required, c.Review.String, c.Results)
	c.Problems = slices.DeleteFunc(c.Problems, func(p string) bool { return slices.Contains(c.judged, p) })
	return true
}

// NeedsNobody says that the change goes to GitHub by itself, without an approval.
func (c Change) NeedsNobody() bool { return len(c.Stopped()) == 0 && c.byPermission() }

// Stopped says why nobody can approve the change now: its problems, and what is wrong
// with the product.
func (c Change) Stopped() []string {
	if len(c.Refused) == 0 {
		return c.Problems
	}
	return append(slices.Clone(c.Problems), fmt.Sprintf("tada delivers nothing to %s, also not with an approval: %s. An administrator has to repair that there.", c.ProductName, strings.Join(c.Refused, "; ")))
}

// byPermission says that nobody has to approve the change in tada. As soon as
// somebody has decided, that counts.
func (c Change) byPermission() bool {
	return c.Went || c.WithoutApproval && c.Approval == nil && len(c.NeedsPerson) == 0
}

// obstacles say why the change cannot go to the product on the ground that its
// promotion names: this permission, or an approval if there is none. What an
// approver accepted must still be exactly what did not pass.
func (c Change) obstacles(permission pgtype.UUID) []string {
	switch {
	case permission.Valid && !c.WithoutApproval:
		return append(slices.Clone(c.Problems), "The mode of the run asks for an approval.")
	case permission.Valid && len(c.NeedsPerson) > 0:
		return append(slices.Clone(c.Problems), "It needs an approval: "+strings.Join(c.NeedsPerson, "; ")+".")
	case permission.Valid && c.Permission != permission:
		return append(slices.Clone(c.Problems), "The permission of the owner is not the one that it began with.")
	case permission.Valid:
		return c.Problems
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
func Branch(run uuid.UUID, item string) string {
	return environment.Branches + item + "-" + run.String()
}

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
// before the approval, apart from the reason to accept what did not pass. What
// needs attention comes first. A text of an agent is only in the part of Notes,
// which cleans it: elsewhere, it could mention people or close issues. The names
// of changed tests are from the product. A new name of something in the product is
// from the change: one word, shown as code.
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
	made, nobody := "An agent of tada made this change", "Nobody has looked at it in tada"
	if c.ByPersonToo {
		made, nobody = "An agent of tada and a person, who took the work over, made this change", "Nobody has approved it in tada"
	}
	switch {
	case c.AsDraft:
		b.WriteString(made + ". **This is a draft, because tada could not finish it.** " + nobody + ". It has no new secret, no protected file and no package that is not allowed, and the owner of tada allowed pull requests without an approval for this repository.\n\n**What is missing:**\n\n")
		for _, line := range c.Unfinished {
			b.WriteString("- " + line + "\n")
		}
		b.WriteString("\n")
	case c.byPermission():
		b.WriteString(made + ". **" + nobody + ":** its gates let it pass, and the owner of tada allowed pull requests without an approval for this repository. Whoever merges it is the first person to decide about it.\n\n")
	default:
		b.WriteString(made + ", and a person approved exactly this tree in tada.\n\n")
	}
	b.WriteString(pullTier(c.tier))
	var withTest, without, tests, unread, names, early string
	quoted := strings.NewReplacer("`", "'", "\n", " ", "\r", " ")
	for _, result := range c.Results {
		switch result.Gate {
		case string(gates.Criteria):
			// Only numbers: the texts of the backlog may not be for everybody who can
			// read this repository, and the agent chose the names of the tests.
			withTest, without = gates.CriteriaByTest(result.Summary)
		case string(gates.Dependencies):
			early = quoted.Replace(gates.EarlyPackages(result.Summary))
		case string(gates.TestIntegrity):
			tests, names = quoted.Replace(gates.ChangedTests(result.Summary)), quoted.Replace(gates.Renames(result.Summary))
			unread = quoted.Replace(gates.UnreadTests(result.Summary))
		}
	}
	if !c.AsDraft {
		reason := "the approver has to give one"
		if c.Approval != nil {
			reason = c.Approval.Reason.String
		}
		b.WriteString(pullInSpiteOf(c.Open, reason))
	}
	if unread != "" {
		fmt.Fprintf(&b, "**Look first at these test files of the product.** The change alters or deletes them, and tada compares tests in their language only by file. So no gate says whether a test is weaker or gone: `%s`\n\n", unread)
	}
	if tests != "" {
		fmt.Fprintf(&b, "**Look first at these tests of the product.** The change alters them, because its agent named an acceptance criterion that asks for it: `%s`\n\n", tests)
	}
	if names != "" {
		fmt.Fprintf(&b, "**New names in the tests of the product.** The change renamed these in the product and in its tests: `%s`\n\n", names)
	}
	if early != "" {
		fmt.Fprintf(&b, "**Look first at these new versions of packages.** They are newer than this repository wants. tada let them through because they repair a known vulnerability of the version before, and no older version does: `%s`\n\n", early)
	}
	if without != "" {
		fmt.Fprintf(&b, "**No test shows these acceptance criteria of the item: %s.** %s\n\n", without, whoTook(c.mode()))
	}
	b.WriteString(pullNotReviewed(c.required))
	b.WriteString(pullDoubts(c.required))
	b.WriteString(pullNotes(c.notes, c.StagingTree.String))
	fmt.Fprintf(&b, "| | |\n| --- | --- |\n| Item | %s |\n| Run | `%s` |\n| Tree | `%s` |\n", c.ItemNumber, uuid.UUID(c.ID.Bytes), c.StagingTree.String)
	if withTest != "" {
		fmt.Fprintf(&b, "| Acceptance criteria with a test that passed | %s |\n", withTest)
	}
	outcomes := map[string][]string{}
	for _, result := range c.Results {
		outcomes[result.Outcome] = append(outcomes[result.Outcome], "`"+result.Gate+"`")
	}
	fmt.Fprintf(&b, "| Passed in tada | %s |\n", strings.Join(outcomes[string(gates.Passed)], ", "))
	if quarantined := outcomes[string(gates.Quarantined)]; len(quarantined) > 0 {
		fmt.Fprintf(&b, "| Only a test that is known to be unstable failed | %s |\n", strings.Join(quarantined, ", "))
	}
	if warned := outcomes[string(gates.Warned)]; len(warned) > 0 {
		fmt.Fprintf(&b, "| Only warned, so look at it | %s |\n", strings.Join(warned, ", "))
	}
	b.WriteString(pullNotApplied(c.required))
	b.WriteString(pullChecks(c.checks, c.compared))
	if c.evidence.Type == typeEvidencePartly {
		b.WriteString("| Not everything was shown | The page of tada did not show the content of some files. The approver confirmed that |\n")
	}
	if c.AsDraft {
		b.WriteString("\nTo finish it, push to this branch and mark it as ready for review. From then on, tada tests it together with the other open pull requests. Or write in a comment what is missing: then an agent tries it. Only comments by people who may write to this repository count. While it is a draft, tada changes nothing in it without such a comment. If you do not want it, close it.\n")
	} else {
		b.WriteString("\nTo have something changed, write it in a comment, or on a line. An agent answers within minutes, and its change passes the same gates. It also tries to repair a check that fails here. Only comments by people who may write to this repository count.\n\nPlease do not push to this branch: nobody has tested or approved what comes after. tada tests the open pull requests together, in the order in which they were opened. After each merge it brings the next one up to date with `main`, so please merge them in this order. For another order, use the button of GitHub: then only GitHub's checks see both together.\n")
	}
	b.WriteString(pullClosing(c.notes, c.StagingTree.String, c.NoteMayShow, c.Approval != nil && c.Approval.Decision == "approved", b.String()))
	return "tada: " + title + " (" + c.ItemNumber + ")", b.String()
}

// whoTook says who let criteria without a test pass.
func whoTook(mode string) string {
	if toConfirm(mode, &Criteria{Criteria: make([]Criterion, 1)}) == 0 {
		return "Nobody confirmed that the change meets them."
	}
	return "The approver confirmed that the change may go on without one."
}
