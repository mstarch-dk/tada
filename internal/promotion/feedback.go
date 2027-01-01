package promotion

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/redact"
)

// The follow-up of an open pull request (TASK-21.19). This file keeps what people
// with write access and CI say about it, and whether it fits together with main. orchestrator-worker sees that in the
// database and starts a run, which this service cannot. The change of the run comes
// back here like every other one, and goes on top of the pull request (renew).
// Nothing here waits: each look does what can be done now.

const (
	// checksAgain is how often CI is asked about a commit until it has ended. After
	// an hour without a change of the pull request, it probably has none.
	checksAgain, checksLater = time.Minute, 10 * time.Minute
	// mostRemark of a comment is kept.
	mostRemark = 10000
)

// PullRef is where Forgejo has the end of a pull request, for a run that begins
// there. Each commit has a name of its own, because people can also force a push.
// It is no branch (gitclone.Upload): the rule for all branches lets nobody delete
// one. Whoever reads it must compare the commit.
func PullRef(number int32, commit string) string { return fmt.Sprintf("pull/%d/%s", number, commit) }

// listen keeps what is new about an open pull request.
func (r round) listen(ctx context.Context, run pgtype.UUID, pull Pull, branch string) error {
	q, id := db.New(r.Pool), r.repository.ID
	if err := q.StartPullWatch(ctx, db.StartPullWatchParams{RepositoryID: id, PullRequestNumber: pull.Number}); err != nil {
		return err
	}
	watch, err := q.GetPullWatch(ctx, db.GetPullWatchParams{RepositoryID: id, PullRequestNumber: pull.Number})
	if err != nil {
		return err
	}
	if watch.ExhaustedAt.Valid {
		return nil // nothing starts any more
	}
	head, err := r.keepHead(ctx, watch, pull, branch)
	if err != nil {
		return fmt.Errorf("the branch of pull request %d: %w", pull.Number, err)
	}
	var failed error
	// Every comment changes this time, so without a change nothing is asked.
	if !watch.ReadUntil.Valid || pull.UpdatedAt.After(watch.ReadUntil.Time) {
		if err := r.readRemarks(ctx, watch, pull); err != nil {
			failed = fmt.Errorf("the comments on pull request %d: %w", pull.Number, err)
		}
	}
	// tada leaves a draft to the person who finishes it, except when they ask.
	if !pull.Draft && watch.ChecksCommit.String != head {
		wait := checksAgain
		if time.Since(pull.UpdatedAt) > time.Hour {
			wait = checksLater
		}
		if time.Since(watch.ChecksSeenAt.Time) >= wait {
			if err := r.readChecks(ctx, watch, pull, head); err != nil {
				failed = errors.Join(failed, fmt.Errorf("the checks of pull request %d: %w", pull.Number, err))
			}
		}
	}
	// A run that works for it merges main itself, if it has to.
	if !pull.Draft && !r.busy[pull.Number] && r.main != "" {
		if err := r.meet(ctx, watch, run, branch, head); err != nil {
			failed = errors.Join(failed, fmt.Errorf("pull request %d and main: %w", pull.Number, err))
		}
	}
	return failed
}

// meet keeps that the pull request does not fit together with main, once for each
// end of its branch. Somebody has to repair that: an agent, or a person if no agent
// may.
func (r round) meet(ctx context.Context, watch db.PullWatch, run pgtype.UUID, branch, head string) error {
	q, id, number := db.New(r.Pool), watch.RepositoryID, watch.PullRequestNumber
	if !has(ctx, r.clone, head) { // the clone is new
		remote, err := r.GitHub.Remote(ctx, r.repository.ProductName, branch)
		if err != nil {
			return err
		}
		if now, err := r.clone.Fetch(ctx, remote, "refs/sync/pull"); err != nil || now != head {
			return err // the next look has the newer one
		}
	}
	clash, err := Meet(ctx, r.clone, r.repository.ProductName, r.main, head)
	if err != nil {
		return err
	}
	if len(clash.Files) == 0 {
		return q.DropConflict(ctx, db.DropConflictParams{RepositoryID: id, PullRequestNumber: number})
	}
	row := db.AddConflictParams{RepositoryID: id, PullRequestNumber: number, HeadCommit: head, Counts: clash.Hopeless == ""}
	if row.Counts {
		row.Text = shorten(strings.Join(clash.Files, "\n"), mostRemark)
		count, err := q.AddConflict(ctx, row)
		if err == nil && count > 0 {
			log.Printf("promotion: pull request %d of %s does not fit together with main, and tada repairs it", number, r.repository.StagingName)
		}
		return err
	}
	known, err := q.ListKnownFeedback(ctx, db.ListKnownFeedbackParams{RepositoryID: id, PullRequestNumber: number, Kind: kindConflict})
	if err != nil || slices.Contains(known, head) {
		return err
	}
	text := fmt.Sprintf("**This pull request does not fit together with `main`, and tada does not repair it.** Both changed %s, and %s. The item waits for a person. Merge `main` into this branch yourself, or close the pull request.\n",
		allQuoted(clash.Files), clash.Hopeless)
	if _, err := r.say(ctx, number, fmt.Sprintf("<!-- tada conflict %s -->", head), text); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.AddConflict(ctx, row)
		if err != nil || count == 0 {
			return err
		}
		change, err := q.GetChange(ctx, run)
		if err != nil {
			return err
		}
		return errors.Join(q.GiveToPerson(ctx, run), event(ctx, q, change, "promotion.conflict", map[string]any{"pull_request": number, "files": len(clash.Files)}))
	})
}

// keepHead brings the end of the pull request to Forgejo, where a run can begin.
func (r round) keepHead(ctx context.Context, watch db.PullWatch, pull Pull, branch string) (string, error) {
	if watch.HeadCommit.Valid && watch.HeadCommit.String == pull.Head.SHA {
		return pull.Head.SHA, nil
	}
	remote, err := r.GitHub.Remote(ctx, r.repository.ProductName, branch)
	if err != nil {
		return "", err
	}
	head, err := r.clone.Fetch(ctx, remote, "refs/sync/pull")
	if err != nil {
		return "", err
	}
	if head == watch.HeadCommit.String {
		return head, nil // GitHub was slower with its own answer
	}
	if err := r.clone.Upload(ctx, r.staging(r.repository, "main"), PullRef(pull.Number, head), head); err != nil {
		return "", err
	}
	if err := db.New(r.Pool).SetPullHead(ctx, db.SetPullHeadParams{RepositoryID: watch.RepositoryID, PullRequestNumber: pull.Number, HeadCommit: head}); err != nil {
		return "", err
	}
	if old := watch.HeadCommit.String; old != "" && !r.busy[pull.Number] { // a run that begins now can still need it
		if err := r.clone.Upload(ctx, r.staging(r.repository, "main"), PullRef(pull.Number, old), ""); err != nil {
			log.Printf("promotion: the old copy of pull request %d stays on Forgejo: %v", pull.Number, err)
		}
	}
	return head, nil
}

func (r round) readRemarks(ctx context.Context, watch db.PullWatch, pull Pull) error {
	began := time.Now()
	all, err := r.GitHub.remarks(ctx, r.repository.ProductName, pull.Number)
	if err != nil {
		return err
	}
	q := db.New(r.Pool)
	known := map[string][]string{}
	for _, kind := range []string{kindComment, kindLine, kindReview} {
		if known[kind], err = q.ListKnownFeedback(ctx, db.ListKnownFeedbackParams{RepositoryID: watch.RepositoryID, PullRequestNumber: pull.Number, Kind: kind}); err != nil {
			return err
		}
	}
	can := map[string]bool{} // by login, as GitHub says now
	for _, c := range all {
		if slices.Contains(known[c.kind], c.id) || watch.CountsFrom.Valid && c.at.Before(watch.CountsFrom.Time) {
			continue
		}
		row := db.AddFeedbackParams{RepositoryID: watch.RepositoryID, PullRequestNumber: pull.Number, Kind: c.kind, SourceID: c.id}
		if !r.GitHub.byProgram(c.author, pull) {
			may, asked := can[c.author.Login]
			if !asked {
				if may, err = r.GitHub.CanWrite(ctx, r.repository.ProductName, c.author.Login); err != nil {
					return err
				}
				can[c.author.Login] = may
			}
			if row.Counts = may; may {
				row.Author, row.About, row.Text = c.author.Login, shorten(c.about, 1000), shorten(redact.Text(c.text, nil), mostRemark)
			}
		}
		count, err := q.AddFeedback(ctx, row)
		if err != nil {
			return err
		}
		if count > 0 && row.Counts {
			log.Printf("promotion: %s wrote on pull request %d of %s, and tada answers it", row.Author, pull.Number, r.repository.StagingName)
		}
	}
	if began.Sub(pull.UpdatedAt) < 10*time.Second {
		return nil // another one of the same second would not change the time, so look again
	}
	return q.SetPullRead(ctx, db.SetPullReadParams{RepositoryID: watch.RepositoryID, PullRequestNumber: pull.Number, ReadUntil: pgtype.Timestamptz{Time: pull.UpdatedAt, Valid: true}})
}

// readChecks keeps what failed on the newest commit, as soon as all of CI has
// ended there. What fails on main too is not the fault of the change.
func (r round) readChecks(ctx context.Context, watch db.PullWatch, pull Pull, head string) error {
	q, product := db.New(r.Pool), r.repository.ProductName
	seen := db.SetPullChecksParams{RepositoryID: watch.RepositoryID, PullRequestNumber: pull.Number}
	checks, err := r.GitHub.checks(ctx, product, head)
	if errors.Is(err, ErrNoChecks) {
		return q.SetPullChecks(ctx, seen) // integrations check says so
	}
	if err != nil {
		return err
	}
	if len(checks) == 0 || slices.ContainsFunc(checks, func(c ciCheck) bool { return !c.ended }) {
		return q.SetPullChecks(ctx, seen)
	}
	failed := func(c ciCheck) bool { return c.failed }
	var onMain []ciCheck
	if slices.ContainsFunc(checks, failed) {
		if onMain, err = r.GitHub.checks(ctx, product, r.main); err != nil {
			return err
		}
	}
	for _, check := range checks {
		if !check.failed || watch.CountsFrom.Valid && check.at.Before(watch.CountsFrom.Time) ||
			slices.ContainsFunc(onMain, func(m ciCheck) bool { return m.failed && m.name == check.name }) {
			continue
		}
		count, err := q.AddFeedback(ctx, db.AddFeedbackParams{
			RepositoryID: watch.RepositoryID, PullRequestNumber: pull.Number, Kind: kindCheck, SourceID: shorten(head+" "+check.name, 200), Counts: true,
			About: shorten(check.name, 300), Text: shorten(redact.Text(r.GitHub.why(ctx, product, check), nil), 19000), CommitSha: pgtype.Text{String: head, Valid: true},
		})
		if err != nil {
			return err
		}
		if count > 0 {
			log.Printf("promotion: a check failed on pull request %d of %s, and tada answers it", pull.Number, r.repository.StagingName)
		}
	}
	seen.Judged = pgtype.Text{String: head, Valid: true}
	return q.SetPullChecks(ctx, seen)
}

// tidy ends what belongs to pull requests that are not open any more: a change that
// still waits to go there, what nobody answered, and the copy of the branch.
func (r round) tidy(ctx context.Context) error {
	q, id := db.New(r.Pool), r.repository.ID
	left, err := q.ListFollowupsWithoutPull(ctx, id)
	if err != nil {
		return err
	}
	for _, run := range left {
		change, err := q.GetChange(ctx, run)
		if err == nil {
			err = r.withdraw(ctx, change, "the pull request that it was made for is not open any more")
		}
		if err != nil {
			return err
		}
	}
	if err := q.ForgetPullFeedback(ctx, id); err != nil {
		return err
	}
	ended, err := q.ListEndedWatches(ctx, id)
	if err != nil {
		return err
	}
	for _, watch := range ended {
		if watch.HeadCommit != "" {
			if err := r.clone.Upload(ctx, r.staging(r.repository, "main"), PullRef(watch.PullRequestNumber, watch.HeadCommit), ""); err != nil {
				return err
			}
		}
		if err := q.EndPullWatch(ctx, db.EndPullWatchParams{RepositoryID: id, PullRequestNumber: watch.PullRequestNumber}); err != nil {
			return err
		}
	}
	return nil
}

// followupOf returns nil for a run that answers no pull request.
func followupOf(ctx context.Context, q *db.Queries, run pgtype.UUID) (*db.PullFollowup, error) {
	f, err := q.GetFollowup(ctx, run)
	if isNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// renew puts the change of a follow-up on its pull request: one commit, on top of
// the end that the run began at. After a conflict, main is its second parent. It never forces. If a person has pushed since then,
// their commit stays, and another run begins there with the same remarks.
func (r round) renew(ctx context.Context, change Change, f db.PullFollowup, promotion, permission pgtype.UUID, tree, branch string) error {
	if change.WithdrawnReason.Valid {
		return nil // the next look ends it
	}
	pull, err := r.GitHub.Pull(ctx, r.repository.ProductName, f.PullRequestNumber)
	if err != nil {
		return err
	}
	if pull.State != "open" || pull.Base.Ref != "main" {
		return r.closed(ctx, change.GetChangeRow, promotion, "the pull request that it was made for is not open any more")
	}
	there, tip, err := r.present(ctx, change.GetChangeRow, f, tree, branch)
	if err != nil {
		return err
	}
	if !there {
		obstacles := change.obstacles(permission)
		if len(obstacles) > 0 && permission.Valid {
			return r.needsApproval(ctx, change.GetChangeRow, promotion, obstacles)
		} else if len(obstacles) > 0 {
			return fmt.Errorf("the change %s is not promoted: %q", uuid.UUID(change.ID.Bytes), obstacles)
		}
		if held, err := r.held(ctx, r.repository, change.ID.Bytes); err != nil || held {
			return err
		}
		if tip != f.HeadCommit {
			return r.tooLate(ctx, change.GetChangeRow, promotion)
		}
		// Again, because this can be a later round than the one that began.
		if why, err := r.fits(ctx, change.GetChangeRow, false); err != nil {
			return err
		} else if why != "" {
			return r.closed(ctx, change.GetChangeRow, promotion, why)
		}
		if err := r.putOnTop(ctx, change, f, tree, branch); errors.Is(err, gitclone.ErrMoved) {
			return r.tooLate(ctx, change.GetChangeRow, promotion)
		} else if err != nil {
			return err
		}
		if there, _, err = r.present(ctx, change.GetChangeRow, f, tree, branch); err != nil {
			return err
		} else if !there {
			return fmt.Errorf("%w: the branch %s does not have the commit that was put there", errOther, branch)
		}
	}
	if err := r.reach(answered); err != nil {
		return err
	}
	return r.takeOver(ctx, change.GetChangeRow, f, promotion, tree, permission.Valid)
}

// takeOver says that the pull request has the change of this run now.
func (r round) takeOver(ctx context.Context, change db.GetChangeRow, f db.PullFollowup, promotion pgtype.UUID, tree string, without bool) error {
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.OpenPromotion(ctx, db.OpenPromotionParams{ID: promotion, PullRequestNumber: pgtype.Int4{Int32: f.PullRequestNumber, Valid: true}})
		if err != nil || count == 0 {
			return err
		}
		if _, err := q.ReplacePromotion(ctx, f.RunID); err != nil {
			return err
		}
		return event(ctx, q, change, "promotion.answered", map[string]any{"pull_request": f.PullRequestNumber, "round": f.Number, "tree": tree, "without_approval": without})
	})
}

// present says whether the branch on the product has the commit of the follow-up,
// also below one of a person, and returns its end.
func (r round) present(ctx context.Context, change db.GetChangeRow, f db.PullFollowup, tree, branch string) (bool, string, error) {
	remote, err := r.GitHub.Remote(ctx, r.repository.ProductName, branch)
	if err != nil {
		return false, "", err
	}
	tip, err := r.clone.Fetch(ctx, remote, "refs/sync/promotion")
	if err != nil {
		return false, "", err
	}
	out, err := r.clone.Run(ctx, "log", "--max-count=1000", "--format=%T %P %s", "--end-of-options", tip)
	if err != nil {
		return false, "", err
	}
	ours := tree + " " + strings.Join(parents(change, f), " ") + " " + commitMessage(change.ID.Bytes, change.ItemNumber)
	for line := range strings.Lines(out) {
		if strings.TrimSpace(line) == ours {
			return true, tip, nil
		}
	}
	return false, tip, nil
}

// parents are those of the commit of a follow-up. If it repaired a conflict, it is a
// merge with the main that the gates compared it with.
func parents(change db.GetChangeRow, f db.PullFollowup) []string {
	if len(f.ConflictFiles) > 0 {
		return []string{f.HeadCommit, change.BaseCommit.String}
	}
	return []string{f.HeadCommit}
}

func (r round) putOnTop(ctx context.Context, change Change, f db.PullFollowup, tree, branch string) error {
	head, err := r.clone.Read(ctx, change.StagingCommit.String)
	if err != nil {
		return err
	}
	hash, err := r.clone.Write(ctx, tree, commitMessage(change.ID.Bytes, change.ItemNumber), head.Date, head.Date, parents(change.GetChangeRow, f)...)
	if err != nil {
		return err
	}
	commit, err := r.clone.Read(ctx, hash)
	if err != nil {
		return err
	}
	remote, err := r.GitHub.Remote(ctx, r.repository.ProductName, branch)
	if err != nil {
		return err
	}
	if err := r.reach(answering); err != nil {
		return err
	}
	return r.advance(ctx, remote, change.ID.Bytes, commit)
}

// tooLate ends a follow-up for a pull request that somebody pushed to meanwhile.
// Nothing was wrong, so no person has to look: what it answered is open again.
func (r round) tooLate(ctx context.Context, change db.GetChangeRow, promotion pgtype.UUID) error {
	log.Printf("promotion: somebody pushed to the pull request that the run %s answers, so another run begins there", uuid.UUID(change.ID.Bytes))
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.ClosePromotion(ctx, promotion)
		if err != nil || count == 0 {
			return err
		}
		const why = "somebody pushed to the pull request while tada worked, so a new run begins with their commit"
		if _, err := q.WithdrawChange(ctx, db.WithdrawChangeParams{ID: change.ID, Reason: why}); err != nil {
			return err
		}
		return errors.Join(q.FreeFeedback(ctx, change.ID), q.SetFollowupTold(ctx, change.ID), event(ctx, q, change, "change.withdrawn", map[string]any{"reason": why}))
	})
}

// tell writes on each pull request what became of the runs that answered it, once
// for each run. A comment that is there already, from before a stop, is enough.
func (r round) tell(ctx context.Context) (problems error) {
	q := db.New(r.Pool)
	ended, err := q.ListFollowupsToTell(ctx, r.repository.ID)
	if err != nil {
		return err
	}
	for _, f := range ended {
		if f.StillOpen {
			text, closing, err := answerText(f)
			said := false
			if err == nil {
				said, err = r.say(ctx, f.PullRequestNumber, fmt.Sprintf("<!-- tada run %s -->", uuid.UUID(f.RunID.Bytes)), text)
			}
			if err == nil && said {
				err = keepShown(ctx, q, f.RunID, closing)
			}
			if err != nil {
				problems = errors.Join(problems, about(f.RunID, err))
				continue
			}
			if err := r.reach(told); err != nil {
				return err
			}
		}
		problems = errors.Join(problems, about(f.RunID, q.SetFollowupTold(ctx, f.RunID)))
	}
	exhausted, err := q.ListExhaustedPulls(ctx, r.repository.ID)
	if err != nil {
		return errors.Join(problems, err)
	}
	for _, p := range exhausted {
		_, err := r.say(ctx, p.PullRequestNumber, "<!-- tada rounds -->", "**tada does not go on here by itself.** It has answered as often as it may on one pull request. The pull request stays open, and its item waits for a person. Finish it here with commits of your own, or close it.\n")
		if err == nil {
			err = pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
				q := db.New(tx)
				change, err := q.GetChange(ctx, p.RunID)
				if err != nil {
					return err
				}
				count, err := q.SetPullExhausted(ctx, db.SetPullExhaustedParams{RepositoryID: r.repository.ID, PullRequestNumber: p.PullRequestNumber})
				if err != nil || count == 0 {
					return err
				}
				return errors.Join(q.GiveToPerson(ctx, p.RunID), event(ctx, q, change, "promotion.exhausted", map[string]any{"pull_request": p.PullRequestNumber}))
			})
		}
		problems = errors.Join(problems, about(p.RunID, err))
	}
	return problems
}

// say writes a comment, unless the pull request is not open any more.
func (r round) say(ctx context.Context, number int32, mark, text string) (said bool, err error) {
	pull, err := r.GitHub.Pull(ctx, r.repository.ProductName, number)
	if err != nil || pull.State != "open" {
		return false, err
	}
	err = r.GitHub.comment(ctx, r.repository.ProductName, pull, mark, text)
	return err == nil, err
}

// answerText is the comment about a run that has ended. The words are of tada. What
// an agent says is only in the part of Notes, which cleans it. closing is the
// closing note, if the text has it.
func answerText(f db.ListFollowupsToTellRow) (text string, closing *Closing, err error) {
	notes, err := readNotes(f.Notes)
	if err != nil {
		return "", nil, err
	}
	if notes != nil && f.StagingTree != "" && notes.Tree != f.StagingTree {
		notes = nil
	}
	var said []string
	for _, c := range []struct {
		count     int64
		one, many string
	}{{f.Comments, "comment", "comments"}, {f.Checks, "failed check", "failed checks"}} {
		switch {
		case c.count == 1:
			said = append(said, "1 "+c.one)
		case c.count > 1:
			said = append(said, fmt.Sprintf("%d %s", c.count, c.many))
		}
	}
	if len(f.ConflictFiles) > 0 {
		said = append([]string{"the conflict with `main` in " + allQuoted(f.ConflictFiles)}, said...)
	}
	about := cmp.Or(strings.Join(said, " and "), "a conflict with `main`, which was gone already")
	var b strings.Builder
	switch {
	case f.Promoted:
		fmt.Fprintf(&b, "**tada has added a commit** about %s. The gates of tada judged the whole change again. ", about)
		if f.Decision == "approved" {
			b.WriteString("A person approved exactly this state in tada.\n\n")
		} else {
			b.WriteString("Nobody has looked at it in tada.\n\n")
		}
	case f.EndKind == "question":
		fmt.Fprintf(&b, "**tada has changed nothing yet, because its agent has a question** about %s. Answer in a comment here.\n\n", about)
	case f.EndKind != "":
		fmt.Fprintf(&b, "**tada has changed nothing.** Its agent looked at %s and says why.\n\n", about)
	case f.Decision == "rejected":
		fmt.Fprintf(&b, "**The pull request stays as it was.** tada made a change about %s, and a person rejected it in tada.\n\n", about)
	case f.Status == "stopped":
		fmt.Fprintf(&b, "**The pull request stays as it was.** Somebody stopped the work of tada on %s. The item waits for a person.\n\n", about)
	default:
		fmt.Fprintf(&b, "**The pull request stays as it was.** tada could not make a change about %s that is good enough. The item waits for a person, and tada shows them the reason.\n\n", about)
		if len(f.FailedGates) > 0 {
			fmt.Fprintf(&b, "These gates did not pass: `%s`.\n\n", strings.Join(f.FailedGates, "`, `"))
		}
	}
	if notes != nil && (f.Promoted || f.EndKind != "") {
		b.WriteString(pullNotes(notes, notes.Tree))
	}
	if f.Number >= f.Rounds {
		fmt.Fprintf(&b, "This was the last time that tada answers here: it does so at most %d times on one pull request.\n", f.Rounds)
	} else {
		b.WriteString("A comment of somebody who may push to this repository makes tada work on it again.\n")
	}
	if notes != nil && f.Promoted {
		b.WriteString(pullClosing(notes, notes.Tree, f.NoteMayShow, f.Decision == "approved", b.String()))
		closing = shownClosing(notes, notes.Tree, b.String())
	}
	return b.String(), closing, nil
}
