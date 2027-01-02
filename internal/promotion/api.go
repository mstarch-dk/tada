package promotion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/language"
	"tada/internal/pg"
	"tada/internal/redact"
	"tada/internal/rpc"
	"tada/internal/runcontrol"
	"tada/internal/untrusted"
)

// API implements tada.v1.ChangeService. internal/auth refuses people without the
// right before it is called.
type API struct {
	// For HandInReview: this package writes to GitHub, so it never gets what an
	// assistant found. review.ChangeAPI has it.
	tadav1connect.UnimplementedChangeServiceHandler
	Pool    *pgxpool.Pool
	Objects Objects
}

// internal hides what went wrong from the client.
func internal(err error) error { return rpc.Internal("changes", err) }

func refuse(code connect.Code, message string) error {
	return connect.NewError(code, errors.New(message))
}

func parseRun(id string) (uuid.UUID, error) {
	run, err := uuid.Parse(id)
	if err != nil {
		return run, refuse(connect.CodeInvalidArgument, "the id is not valid")
	}
	return run, nil
}

func load(ctx context.Context, q *db.Queries, run uuid.UUID) (Change, error) {
	c, err := Load(ctx, q, run)
	if isNoRows(err) {
		return c, refuse(connect.CodeNotFound, "there is no such run")
	}
	return c, err
}

// GetChange implements tadav1connect.ChangeServiceHandler.
func (a API) GetChange(ctx context.Context, req *connect.Request[tadav1.GetChangeRequest]) (*connect.Response[tadav1.GetChangeResponse], error) {
	run, err := parseRun(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	q := db.New(a.Pool)
	c, err := load(ctx, q, run)
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.GetChangeResponse{
		Repository: c.StagingName, Product: c.ProductName, Title: c.Title, SourceUrl: c.SourceUrl.String,
		Tree: c.StagingTree.String, Problems: c.Stopped(), OpenGates: openGates(c.Open), CostMicroeuro: c.CostMicroeuro,
	}
	if !c.StagingTree.Valid {
		return connect.NewResponse(answer), nil
	}
	answer.PullRequestTitle, answer.PullRequestBody = pullRequest(c)
	for _, r := range c.Results {
		answer.Gates = append(answer.Gates, &tadav1.GateResult{Gate: r.Gate, Outcome: r.Outcome, Summary: r.Summary, NotChecked: r.NotChecked})
	}
	answer.Review = reviewMessage(c.required, c.Review.String, c.Results, c.Open)
	if answer.Review != nil && c.ReviewPolicy != "" {
		answer.Review.Policy = &tadav1.ReviewPolicy{Policy: c.ReviewPolicy, From: c.ReviewFrom}
	}
	if answer.Review.GetResult() == reviewNotDue && c.tier != nil && c.tier.Tier.Tier == definition.HighTier {
		answer.Review.Advice = "Its risk tier is high, and nobody but the gates has looked at it. Go through it with your own assistant before you approve it."
	}
	answer.NotApplied = notAppliedMessage(c.required)
	answer.Tier = tierMessage(c.tier)
	answer.RequiredChecks = checksMessage(c.checks, c.compared)
	if c.evidence.ObjectKey != "" {
		evidence, err := a.Objects.Evidence(ctx, c)
		if err != nil {
			return nil, internal(err)
		}
		answer.Explanation, answer.Diff = evidence.Explanation, evidence.Diff
		if n := evidence.Note; n != nil {
			answer.ClosingNote = &tadav1.ClosingNote{Done: n.Done, Decided: n.Decided, NotChecked: n.NotChecked}
		}
		if d := evidence.Dependencies; d != nil {
			answer.Dependencies = &tadav1.Dependencies{}
			for _, p := range d.Changed {
				answer.Dependencies.Packages = append(answer.Dependencies.Packages, &tadav1.Dependency{
					System: p.System, Name: p.Name, Version: p.Version, Before: p.Before, Direct: p.Direct,
					Licence: p.Licence, Published: p.Published, Vulnerabilities: p.Vulnerabilities, Repairs: p.Fixes,
				})
			}
		}
		if found := evidence.TestIntegrity; found != nil {
			answer.ChangedTests = &tadav1.ChangedTests{}
			for _, t := range found.Changed {
				answer.ChangedTests.Tests = append(answer.ChangedTests.Tests, &tadav1.ChangedTest{
					File: t.File, Name: t.Name, How: t.How, Cause: t.Cause, Criterion: int32(t.Criterion), Reason: t.Reason, //nolint:gosec // at most 10000
				})
			}
			for _, r := range found.Renames {
				answer.ChangedTests.Renames = append(answer.ChangedTests.Renames, &tadav1.Rename{Old: r.Old, New: r.New, File: r.File})
			}
			for _, f := range found.Unread {
				answer.ChangedTests.Unread = append(answer.ChangedTests.Unread, &tadav1.UnreadTestFile{File: f.File, How: f.How, Language: f.Language, NotRun: f.NotRun})
			}
			for _, l := range found.Levels {
				answer.ChangedTests.Levels = append(answer.ChangedTests.Levels, &tadav1.TestLevel{Language: l.Language, Level: l.Level, Means: language.Means(language.TestChanges, language.Level(l.Level))})
			}
		}
		answer.Criteria = criteriaMessage(c.mode(), evidence.Criteria)
		for _, f := range evidence.Files {
			answer.Files = append(answer.Files, &tadav1.ChangedFile{
				Path: f.Path, Kind: f.Kind, AddedLines: int32(f.Added), RemovedLines: int32(f.Removed), Binary: f.Binary, //nolint:gosec // of files of at most 10 MB
				OldSize: f.OldSize, Size: f.Size, Type: f.Type, Program: f.Program, NotShown: string(f.NotShown), Unseen: f.Unseen(), Sha256: f.SHA256,
			})
		}
	}
	if approval := c.Approval; approval != nil {
		answer.Decision = &tadav1.Decision{
			Decision: approval.Decision, Reason: approval.Reason.String, Login: approval.Login,
			DecidedAt: timestamppb.New(approval.DecidedAt.Time), Exception: approval.IsException, InSpiteOf: approval.InSpiteOf,
		}
	}
	if c.Mode == backlog.ModeAuto || c.Mode == backlog.ModePlan {
		answer.WithoutApproval = &tadav1.WithoutApproval{NeedsPerson: c.NeedsPerson}
	}
	promotion, err := q.GetPromotion(ctx, pg.UUID(run))
	if err == nil {
		answer.Promotion = &tadav1.Promotion{Status: promotion.Status, PullRequestNumber: promotion.PullRequestNumber.Int32}
	} else if !isNoRows(err) {
		return nil, internal(err)
	}
	return connect.NewResponse(answer), nil
}

// criteriaMessage is nil if no gate looked at the criteria.
func criteriaMessage(mode string, found *Criteria) *tadav1.Criteria {
	if found == nil {
		return nil
	}
	all := &tadav1.Criteria{ToConfirm: int32(toConfirm(mode, found))} //nolint:gosec // an item has at most some hundreds
	for _, n := range found.Unknown {
		all.Unknown = append(all.Unknown, int32(n)) //nolint:gosec // the schema of a plan has a limit
	}
	for _, c := range found.Criteria {
		one := &tadav1.ShownCriterion{Number: int32(c.Number), Text: c.Text, Shown: c.Shown, Why: c.Why, Said: c.Said} //nolint:gosec // as above
		for _, t := range c.Tests {
			one.Tests = append(one.Tests, &tadav1.CriterionTest{File: t.File, Name: t.Name, Result: t.Result, Why: t.Why, OnMain: t.OnMain})
		}
		if c.Review != nil {
			one.Review = &tadav1.CriterionReview{Fits: c.Review.Fits, Explanation: c.Review.Explanation}
		}
		all.Criteria = append(all.Criteria, one)
	}
	return all
}

// GetChangedFile implements tadav1connect.ChangeServiceHandler.
func (a API) GetChangedFile(ctx context.Context, req *connect.Request[tadav1.GetChangedFileRequest]) (*connect.Response[tadav1.GetChangedFileResponse], error) {
	run, err := parseRun(req.Msg.RunId)
	if err != nil {
		return nil, err
	}
	c, err := load(ctx, db.New(a.Pool), run)
	if err != nil {
		return nil, internal(err)
	}
	if err := sameTree(c, req.Msg.Tree); err != nil {
		return nil, err
	}
	if c.evidence.ObjectKey == "" {
		return nil, refuse(connect.CodeNotFound, "the difference is not stored")
	}
	evidence, err := a.Objects.Evidence(ctx, c)
	if err != nil {
		return nil, internal(err)
	}
	at := slices.IndexFunc(evidence.Files, func(f File) bool { return f.Path == req.Msg.Path && f.Unseen() })
	if at < 0 {
		return nil, refuse(connect.CodeNotFound, "the change has no such file, or the difference shows it")
	}
	content, err := a.Objects.File(ctx, run, evidence.Files[at])
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.GetChangedFileResponse{Content: content, IsDifference: evidence.Files[at].Difference}), nil
}

func sameTree(c Change, tree string) error {
	if !c.StagingTree.Valid || tree != c.StagingTree.String {
		return refuse(connect.CodeFailedPrecondition, "the change has the tree "+c.StagingTree.String+" and not the one that you name; look at it again")
	}
	return nil
}

// ApproveChange implements tadav1connect.ChangeServiceHandler.
func (a API) ApproveChange(ctx context.Context, req *connect.Request[tadav1.ApproveChangeRequest]) (*connect.Response[tadav1.ApproveChangeResponse], error) {
	exception, err := a.decide(ctx, req.Msg.RunId, req.Msg.Tree, req.Msg.Reason, true, confirmed{int(req.Msg.Unseen), int(req.Msg.NotShown), req.Msg.InSpiteOf})
	if err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.ApproveChangeResponse{Exception: exception}), nil
}

// RejectChange implements tadav1connect.ChangeServiceHandler.
func (a API) RejectChange(ctx context.Context, req *connect.Request[tadav1.RejectChangeRequest]) (*connect.Response[tadav1.RejectChangeResponse], error) {
	if _, err := a.decide(ctx, req.Msg.RunId, req.Msg.Tree, req.Msg.Reason, false, confirmed{}); err != nil {
		return nil, internal(err)
	}
	return connect.NewResponse(&tadav1.RejectChangeResponse{}), nil
}

// confirmed is what an approver takes: files that the difference does not show,
// criteria that no test shows, and gates that failed or a review that did not pass.
type confirmed struct {
	unseen, notShown int
	inSpiteOf        []string
}

// decision is what a person says about a change: a yes to it, or a no, which also
// takes back a yes.
type decision struct {
	caller   auth.Caller
	run      uuid.UUID
	tree     string
	reason   string
	approved bool
	taken    confirmed
}

func (a API) decide(ctx context.Context, id, tree, reason string, approved bool, taken confirmed) (exception bool, err error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return false, refuse(connect.CodeUnauthenticated, "who are you?")
	}
	run, err := parseRun(id)
	if err != nil {
		return false, err
	}
	reason = strings.TrimSpace(reason)
	switch {
	case !approved && reason == "":
		return false, refuse(connect.CodeInvalidArgument, "a rejection needs a reason")
	case utf8.RuneCountInString(reason) > 1900 || strings.ContainsRune(reason, 0):
		return false, refuse(connect.CodeInvalidArgument, "the reason is too long: at most 1900 characters")
	}
	d := decision{caller, run, tree, reason, approved, taken}
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		// First this, as whoever ends a run or begins a round of a review does.
		if _, err := q.LockControls(ctx); err != nil {
			return err
		}
		if _, err := q.LockChange(ctx, pg.UUID(run)); isNoRows(err) {
			return refuse(connect.CodeNotFound, "there is no such run")
		} else if err != nil {
			return err
		}
		// A decision ends a review that somebody asked for. If the decision is refused,
		// so is this.
		if err := runcontrol.StopRound(ctx, q, run, runcontrol.By{Service: "api", Person: caller.ID}, "a person decided about the change before the review ended"); err != nil {
			return err
		}
		c, err := load(ctx, q, run)
		if err != nil {
			return err
		}
		if err := d.possible(c); err != nil {
			return err
		}
		if promotion, err := q.GetPromotion(ctx, c.ID); err == nil && promotion.Status == "replaced" {
			return refuse(connect.CodeFailedPrecondition, "a later run has the pull request of this change now; decide about that one")
		} else if err != nil && !isNoRows(err) {
			return err
		}
		event := "change.rejected"
		switch {
		case approved:
			event = "change.approved"
			exception, err = a.approve(ctx, tx, d, c)
		case c.Approval != nil:
			// The approval stays in the history. integrations closes the pull
			// request, if there is one.
			event = "change.approval_taken_back"
			if err = caller.May(auth.Approve); err == nil {
				err = d.withdraw(ctx, q)
			}
		default:
			if exception, err = d.store(ctx, tx); err == nil {
				err = d.withdraw(ctx, q)
			}
		}
		if err != nil {
			return err
		}
		return d.write(ctx, q, c, event, exception)
	})
	return exception, err
}

// possible refuses a decision that the state of the change does not allow.
func (d decision) possible(c Change) error {
	if !c.StagingTree.Valid || c.WithdrawnReason.Valid || c.Status != "succeeded" {
		return refuse(connect.CodeFailedPrecondition, strings.Join(c.Problems, " "))
	}
	if err := sameTree(c, d.tree); err != nil {
		return err
	}
	if c.Approval != nil && (d.approved || c.Approval.Decision != "approved") {
		return refuse(connect.CodeFailedPrecondition, "somebody has decided about this change already")
	}
	if !d.approved {
		return nil
	}
	if c.byPermission() {
		return refuse(connect.CodeFailedPrecondition, "this change goes to GitHub without an approval; decide about it there, or reject it here")
	}
	if stopped := c.Stopped(); len(stopped) > 0 {
		return refuse(connect.CodeFailedPrecondition, strings.Join(stopped, " "))
	}
	return accepts(c.Open, d.taken.inSpiteOf, d.reason)
}

// approve stores a yes, to exactly what the approver saw.
func (a API) approve(ctx context.Context, tx pgx.Tx, d decision, c Change) (exception bool, err error) {
	// What the approver saw, and not what is in the database now.
	evidence, err := a.Objects.Evidence(ctx, c)
	if err != nil {
		return false, err
	}
	if count := evidence.Unseen(); count != d.taken.unseen {
		return false, refuse(connect.CodeFailedPrecondition, fmt.Sprintf("the difference does not show %d files of this change, and you confirmed %d; look at it again", count, d.taken.unseen))
	}
	if count := toConfirm(c.mode(), evidence.Criteria); count != d.taken.notShown {
		return false, refuse(connect.CodeFailedPrecondition, fmt.Sprintf("no test shows %d acceptance criteria of this change, and you confirmed %d; look at it again", count, d.taken.notShown))
	}
	if exception, err = d.store(ctx, tx); err != nil || evidence.Note == nil {
		return exception, err
	}
	return exception, backlog.ApproveNote(ctx, db.New(tx), backlog.Person(d.caller), d.run, *evidence.Note)
}

// store writes the decision, if the rules on approvals allow it to this person.
func (d decision) store(ctx context.Context, tx pgx.Tx) (exception bool, err error) {
	_, exception, err = auth.Decide(ctx, tx, d.caller, auth.Decision{RunID: d.run, TreeHash: d.tree, Approved: d.approved, Reason: d.reason, InSpiteOf: d.taken.inSpiteOf})
	return exception, err
}

// withdraw takes the change away, and gives its item back to a person.
func (d decision) withdraw(ctx context.Context, q *db.Queries) error {
	count, err := q.WithdrawChange(ctx, db.WithdrawChangeParams{ID: pg.UUID(d.run), Reason: Rejected + d.reason})
	if err != nil {
		return err
	}
	if count == 0 {
		return refuse(connect.CodeFailedPrecondition, "the change is on the product already")
	}
	return errors.Join(q.ActAs(ctx, db.ActAsParams{Kind: "person", PersonID: pg.UUID(d.caller.ID)}), q.GiveToPerson(ctx, pg.UUID(d.run)))
}

// write puts the decision into the audit log.
func (d decision) write(ctx context.Context, q *db.Queries, c Change, event string, exception bool) error {
	about, err := json.Marshal(map[string]any{"tree": d.tree, "reason": shorten(d.reason, 1000), "exception": exception,
		"unseen": d.taken.unseen, "not_shown": d.taken.notShown, "in_spite_of": append([]string{}, d.taken.inSpiteOf...)})
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{
		Type: event, Service: "api", PersonID: pg.UUID(d.caller.ID), RepositoryID: c.RepositoryID,
		WorkItemID: c.WorkItemID, RunID: pg.UUID(d.run), Data: about,
	})
}

// accepts refuses an approval that does not name exactly what is open: the gates
// that failed, and a review that did not pass.
func accepts(open, named []string, reason string) error {
	switch {
	case !sameGates(named, open) && len(open) == 0:
		return refuse(connect.CodeFailedPrecondition, "nothing failed that you could accept; look at the change again")
	case !sameGates(named, open):
		return refuse(connect.CodeFailedPrecondition, openText(open)+". An approval has to name exactly them; look at the change again")
	case len(open) > 0 && reason == "":
		return refuse(connect.CodeInvalidArgument, "an approval in spite of a gate or the reviewer needs a reason")
	case len(open) > 0 && redact.Text(reason, nil) != reason:
		return refuse(connect.CodeInvalidArgument, "the reason looks as if it has a secret in it, and it would be on the pull request")
	}
	return nil
}

func shorten(s string, most int) string { return untrusted.Shorten(pg.Clean(s), most) }
