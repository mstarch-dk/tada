package review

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
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
	"tada/internal/redact"
	"tada/internal/rpc"
)

// What one review of an assistant may have, in characters, and how many there are
// for one change. What is longer is refused and not cut, so that nobody reads half
// a finding.
const (
	mostHandedIn           = 20
	mostHandedInFindings   = 30
	mostHandedInNotChecked = 20
	mostTitle              = 200
	mostFile               = 500
	mostWords              = 2000 // of a summary and an explanation
	mostHandedInNote       = 500
)

var severities = []string{"critical", "high", "medium", "low"}

// handedIn is a finding as the database has it.
type handedIn struct {
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Explanation string `json:"explanation"`
	File        string `json:"file,omitempty"`
	Line        int32  `json:"line,omitempty"`
}

// HandInReview implements tadav1connect.ChangeServiceHandler. What it stores is
// advice for the approver (ADR-0037): only this package reads it, and only the
// service api has the right to, so it can decide nothing.
func (a ChangeAPI) HandInReview(ctx context.Context, req *connect.Request[tadav1.HandInReviewRequest]) (*connect.Response[tadav1.HandInReviewResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	run, err := uuid.Parse(req.Msg.RunId)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the id is not valid"))
	}
	row, count, err := toStore(req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	row.RunID, row.PersonID, row.Assistant = pg.UUID(run), pg.UUID(caller.ID), caller.Assistant
	err = pgx.BeginFunc(ctx, a.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if _, err := q.LockChange(ctx, row.RunID); errors.Is(err, pgx.ErrNoRows) {
			return connect.NewError(connect.CodeNotFound, errors.New("there is no such run"))
		} else if err != nil {
			return err
		}
		change, err := q.GetChangeToAdviseOn(ctx, row.RunID)
		if err != nil {
			return err
		}
		switch {
		case !change.Waits:
			return connect.NewError(connect.CodeFailedPrecondition, errors.New("this run has no change that waits for a decision, so nobody would read the review"))
		case row.TreeHash != change.Tree:
			return connect.NewError(connect.CodeFailedPrecondition, fmt.Errorf("the change has the tree %s and not the one that you name; look at it again", change.Tree))
		case change.HandedIn >= mostHandedIn:
			return connect.NewError(connect.CodeResourceExhausted, fmt.Errorf("this change has %d reviews of assistants already, which is the most", change.HandedIn))
		}
		if err := q.CreateHandedInReview(ctx, row); err != nil {
			return err
		}
		about, err := json.Marshal(map[string]any{"tree": row.TreeHash, "assistant": caller.Assistant, "findings": count})
		if err != nil {
			return err
		}
		return q.WriteEvent(ctx, db.WriteEventParams{
			Type: "change.review_handed_in", Service: "api", PersonID: row.PersonID, RepositoryID: change.RepositoryID,
			WorkItemID: change.WorkItemID, RunID: row.RunID, Data: about,
		})
	})
	if err != nil {
		return nil, rpc.Internal("changes: hand in a review", err)
	}
	return connect.NewResponse(&tadav1.HandInReviewResponse{}), nil
}

// toStore checks a review and takes secrets of a known form out of it. The check in
// front of the handlers has refused them already, unless a person confirmed them: that
// is meant for their own words, and not for those of an assistant.
func toStore(r *tadav1.HandInReviewRequest) (row db.CreateHandedInReviewParams, findings int, err error) {
	clean := func(what, text string, most int, needed bool) string {
		text = strings.TrimSpace(pg.Clean(redact.Text(text, nil)))
		switch n := utf8.RuneCountInString(text); {
		case n == 0 && needed:
			err = errors.Join(err, fmt.Errorf("%s is missing", what))
		case n > most:
			err = errors.Join(err, fmt.Errorf("%s has %d characters, and at most %d are allowed", what, n, most))
		}
		return text
	}
	row = db.CreateHandedInReviewParams{TreeHash: r.Tree, Summary: clean("the summary", r.Summary, mostWords, true), NotChecked: []string{}}
	if len(r.Findings) > mostHandedInFindings {
		return row, 0, fmt.Errorf("there are %d findings, and at most %d are allowed: keep those that matter for the decision", len(r.Findings), mostHandedInFindings)
	}
	if len(r.NotChecked) > mostHandedInNotChecked {
		return row, 0, fmt.Errorf("not_checked has %d entries, and at most %d are allowed", len(r.NotChecked), mostHandedInNotChecked)
	}
	all := make([]handedIn, 0, len(r.Findings))
	for i, f := range r.Findings {
		name := fmt.Sprintf("finding %d: ", i+1)
		if !slices.Contains(severities, f.Severity) {
			err = errors.Join(err, fmt.Errorf("%sthe severity must be critical, high, medium or low", name))
		}
		if f.Line < 0 || f.Line > 0 && f.File == "" {
			err = errors.Join(err, fmt.Errorf("%sa line needs a file, and cannot be negative", name))
		}
		all = append(all, handedIn{
			Severity: f.Severity, Title: clean(name+"the title", f.Title, mostTitle, true), Explanation: clean(name+"the explanation", f.Explanation, mostWords, true),
			File: clean(name+"the file", f.File, mostFile, false), Line: f.Line,
		})
	}
	for i, text := range r.NotChecked {
		row.NotChecked = append(row.NotChecked, clean(fmt.Sprintf("not_checked, entry %d", i+1), text, mostHandedInNote, true))
	}
	if err != nil {
		return row, 0, err
	}
	// The worst first, whatever the order of the assistant was.
	slices.SortStableFunc(all, func(a, b handedIn) int {
		return slices.Index(severities, a.Severity) - slices.Index(severities, b.Severity)
	})
	row.Findings, err = json.Marshal(all)
	return row, len(all), err
}

// addHandedIn adds to a change what assistants found in exactly its tree.
func (a ChangeAPI) addHandedIn(ctx context.Context, id string, to *tadav1.GetChangeResponse) error {
	if to.Tree == "" {
		return nil
	}
	run, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	rows, err := db.New(a.Pool).ListHandedInReviews(ctx, db.ListHandedInReviewsParams{RunID: pg.UUID(run), TreeHash: to.Tree})
	if err != nil {
		return err
	}
	for _, row := range rows {
		var findings []handedIn
		if err := json.Unmarshal(row.Findings, &findings); err != nil {
			return err
		}
		review := &tadav1.HandedInReview{
			Person: row.Login, Assistant: row.Assistant.String, HandedInAt: timestamppb.New(row.CreatedAt.Time), Summary: row.Summary, NotChecked: row.NotChecked,
		}
		for _, f := range findings {
			review.Findings = append(review.Findings, &tadav1.HandedInFinding{Severity: f.Severity, Title: f.Title, Explanation: f.Explanation, File: f.File, Line: f.Line})
		}
		to.HandedIn = append(to.HandedIn, review)
	}
	return nil
}
