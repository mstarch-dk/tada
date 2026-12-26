package promotion

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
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
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/modelgateway"
)

// API implements tada.v1.ChangeService. internal/auth refuses people without the
// right before it is called.
type API struct {
	Pool    *pgxpool.Pool
	Objects Objects
}

// internal hides what went wrong from the client.
func internal(err error) error {
	if connect.CodeOf(err) != connect.CodeUnknown {
		return err
	}
	log.Printf("changes: %v", err)
	return connect.NewError(connect.CodeInternal, errors.New("the server has a problem; its log says more"))
}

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
		Tree: c.StagingTree.String, Problems: c.Problems, OpenGates: openGates(c.Open), CostMicroeuro: c.CostMicroeuro,
	}
	if !c.StagingTree.Valid {
		return connect.NewResponse(answer), nil
	}
	answer.PullRequestTitle, answer.PullRequestBody = pullRequest(c)
	for _, r := range c.Results {
		answer.Gates = append(answer.Gates, &tadav1.GateResult{Gate: r.Gate, Outcome: r.Outcome, Summary: r.Summary, NotChecked: r.NotChecked})
	}
	answer.Review = reviewMessage(c.required, c.Review.String, c.Results, c.Open)
	answer.NotApplied = notAppliedMessage(c.required)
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
					Licence: p.Licence, Published: p.Published, Vulnerabilities: p.Vulnerabilities,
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
	if c.WithoutApproval {
		answer.WithoutApproval = &tadav1.WithoutApproval{NeedsPerson: c.NeedsPerson}
	}
	promotion, err := q.GetPromotion(ctx, pgUUID(run))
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
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.LockChange(ctx, pgUUID(run)); isNoRows(err) {
			return refuse(connect.CodeNotFound, "there is no such run")
		} else if err != nil {
			return err
		}
		c, err := load(ctx, q, run)
		if err != nil {
			return err
		}
		if !c.StagingTree.Valid || c.WithdrawnReason.Valid || c.Status != "succeeded" {
			return refuse(connect.CodeFailedPrecondition, strings.Join(c.Problems, " "))
		}
		if err := sameTree(c, tree); err != nil {
			return err
		}
		decided := c.Approval != nil
		if decided && (approved || c.Approval.Decision != "approved") {
			return refuse(connect.CodeFailedPrecondition, "somebody has decided about this change already")
		}
		if approved && c.byPermission() {
			return refuse(connect.CodeFailedPrecondition, "this change goes to GitHub without an approval; decide about it there, or reject it here")
		}
		if approved && len(c.Problems) > 0 {
			return refuse(connect.CodeFailedPrecondition, strings.Join(c.Problems, " "))
		}
		if approved {
			if err := accepts(c.Open, taken.inSpiteOf, reason); err != nil {
				return err
			}
		}
		var evidence Evidence
		if approved {
			// What the approver saw, and not what is in the database now.
			if evidence, err = a.Objects.Evidence(ctx, c); err != nil {
				return err
			}
			if count := evidence.Unseen(); count != taken.unseen {
				return refuse(connect.CodeFailedPrecondition, fmt.Sprintf("the difference does not show %d files of this change, and you confirmed %d; look at it again", count, taken.unseen))
			}
			if count := toConfirm(c.mode(), evidence.Criteria); count != taken.notShown {
				return refuse(connect.CodeFailedPrecondition, fmt.Sprintf("no test shows %d acceptance criteria of this change, and you confirmed %d; look at it again", count, taken.notShown))
			}
		}
		event := "change.approved"
		if decided {
			// The approval stays in the history. integrations closes the pull
			// request, if there is one.
			event = "change.approval_taken_back"
			if err := caller.May(auth.Approve); err != nil {
				return err
			}
		} else if _, exception, err = auth.Decide(ctx, tx, caller, auth.Decision{RunID: run, TreeHash: tree, Approved: approved, Reason: reason, InSpiteOf: taken.inSpiteOf}); err != nil {
			return err
		}
		if approved {
			if evidence.Note != nil {
				if err := backlog.ApproveNote(ctx, q, backlog.Person(caller), run, *evidence.Note); err != nil {
					return err
				}
			}
		} else {
			if !decided {
				event = "change.rejected"
			}
			count, err := q.WithdrawChange(ctx, db.WithdrawChangeParams{ID: pgUUID(run), Reason: Rejected + reason})
			if err != nil {
				return err
			}
			if count == 0 {
				return refuse(connect.CodeFailedPrecondition, "the change is on the product already")
			}
			if err := errors.Join(q.ActAs(ctx, db.ActAsParams{Kind: "person", PersonID: pgUUID(caller.ID)}), q.GiveToPerson(ctx, pgUUID(run))); err != nil {
				return err
			}
		}
		about, err := json.Marshal(map[string]any{"tree": tree, "reason": shorten(reason, 1000), "exception": exception,
			"unseen": taken.unseen, "not_shown": taken.notShown, "in_spite_of": append([]string{}, taken.inSpiteOf...)})
		if err != nil {
			return err
		}
		return q.WriteEvent(ctx, db.WriteEventParams{
			Type: event, Service: "api", PersonID: pgUUID(caller.ID), RepositoryID: c.RepositoryID,
			WorkItemID: c.WorkItemID, RunID: pgUUID(run), Data: about,
		})
	})
	return exception, err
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
	case len(open) > 0 && modelgateway.Redact(reason, nil) != reason:
		return refuse(connect.CodeInvalidArgument, "the reason looks as if it has a secret in it, and it would be on the pull request")
	}
	return nil
}

func shorten(s string, most int) string {
	s = strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "")
	if runes := []rune(s); len(runes) > most {
		return string(runes[:most-1]) + "…"
	}
	return s
}
