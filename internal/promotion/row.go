package promotion

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/pg"
	"tada/internal/producthost"
	"tada/internal/runcreds"
)

// The prepared row (TASK-30.2, ADR-0010). The open changes of a repository stand
// in the order in which tada expects them to be merged, each on the main that is
// foreseen after the merges before it. The worker runs the gates for each of these
// states (internal/pipeline/row.go). So after a merge, the next pull request only
// has to be brought up to date: its tree has been tested already.

// candidate is the branch on Forgejo with the last state of the row, so the main
// that is presumed. Nothing starts there and nothing is promoted from there.
const candidate = "candidate"

// The states of a place, as in row_places.
const (
	rowTesting  = "testing"
	rowPassed   = "passed"
	rowReady    = "ready"
	rowConflict = "conflict"
	rowRefused  = "refused"
	rowBroken   = "broken"
)

// rowTries is how often the gates have to refuse a state of the row. A test can be
// unstable, and nobody repairs the change here.
const rowTries = 2

// member is a change that can stand in the row.
type member struct {
	run  uuid.UUID
	item string
	// head is the end of its branch, with what people have pushed there, and
	// delivered the tree that the run itself has shown to be good.
	head, delivered string
	branch          string // of its pull request; empty before there is one
}

// step is a member on a foreseen main.
type step struct {
	member
	base, commit gitclone.Commit // commit is the head itself if that contains base
	files        []string        // in conflict; then there is no commit
	apart        bool            // nothing in common with main; then there is no commit either
}

// place is what row_places says about a change.
type place struct {
	step
	state, reason string
}

// prepare makes the row, publishes it for the gates, and brings its first pull
// request up to date if the gates let that go on.
func (r round) prepare(ctx context.Context, active []db.ListActivePromotionsRow, waiting []pgtype.UUID) error {
	if r.pulls.merged {
		return nil // the next look has the new main
	}
	members, problem := r.members(ctx, active, waiting)
	places, err := r.places(ctx, members)
	if err != nil {
		return errors.Join(problem, err)
	}
	if err := r.publish(ctx, places); err != nil {
		return errors.Join(problem, err)
	}
	if err := r.store(ctx, places); err != nil {
		return errors.Join(problem, err)
	}
	// Only the first one: the others would need another update after each merge,
	// and each takes an approval on GitHub away.
	if at := slices.IndexFunc(places, place.stands); at >= 0 {
		if first := places[at]; first.state == rowPassed && first.branch != "" {
			return errors.Join(problem, about(pg.UUID(first.run), r.update(ctx, first.step)))
		}
	}
	return problem
}

// stands says whether the changes after this one are tested together with it.
func (p place) stands() bool {
	return p.state == rowTesting || p.state == rowPassed || p.state == rowReady
}

// members returns the changes for the row, in its order: the open pull requests,
// then those that become one, then those that a person can approve as they are. A
// change with a problem on its way is left out, and the others go on.
func (r round) members(ctx context.Context, active []db.ListActivePromotionsRow, waiting []pgtype.UUID) (members []member, problems error) {
	add := func(run pgtype.UUID, pull *producthost.Pull, branch string) error {
		change, err := Load(ctx, db.New(r.Pool), run.Bytes)
		if err != nil {
			return err
		}
		// While a run answers what was said about a pull request, its end must not
		// move. And a follow-up that waits is no other change.
		f, err := followupOf(ctx, db.New(r.Pool), run)
		if err != nil {
			return err
		}
		if pull != nil && r.busy[pull.Number] || pull == nil && f != nil {
			return nil
		}
		m := member{run: run.Bytes, item: change.ItemNumber, head: change.StagingCommit.String, delivered: change.StagingTree.String}
		if f != nil && pull.Draft {
			return nil // it was a draft before the follow-up, and still is one
		}
		if change.AsDraft || change.Draft && change.Went {
			// Until a person says that it is ready. The gates did not pass for the
			// tree of its delivery, so the row must ask them.
			if pull == nil || pull.Draft {
				return nil
			}
			m.delivered = ""
		}
		if pull == nil {
			accepted := change.Approval != nil && change.Approval.Decision == "approved" && sameGates(change.Approval.InSpiteOf, change.Open)
			if len(change.Problems) > 0 || len(change.Open) > 0 && !accepted {
				return nil // it cannot become a pull request as it is
			}
			if _, err = r.clone.Fetch(ctx, r.staging(r.repository, runcreds.Branch(run.Bytes)), "refs/row/"+m.run.String()); err != nil {
				return err
			}
		} else {
			if change.WithdrawnReason.Valid {
				return nil // the next look closes it
			}
			m.branch, m.head = branch, pull.Head
			if !validHash.MatchString(m.head) || !has(ctx, r.clone, m.head) {
				remote, err := r.Host.Remote(ctx, r.repository.ProductName, branch)
				if err != nil {
					return err
				}
				if m.head, err = r.clone.Fetch(ctx, remote, "refs/row/"+m.run.String()); err != nil {
					return err
				}
			}
		}
		members = append(members, m)
		return nil
	}
	for _, p := range active {
		if pull, ok := r.pulls.open[p.RunID]; ok {
			problems = errors.Join(problems, about(p.RunID, add(p.RunID, &pull, p.Branch)))
		}
	}
	var rest []pgtype.UUID
	for _, p := range active {
		if p.Status == "opening" && !p.Withdrawn {
			rest = append(rest, p.RunID)
		}
	}
	for _, run := range append(rest, waiting...) {
		problems = errors.Join(problems, about(run, add(run, nil, "")))
	}
	return members, problems
}

// places puts the members in a row on main and says what is known about each.
func (r round) places(ctx context.Context, members []member) ([]place, error) {
	main, err := r.clone.Read(ctx, r.main)
	if err != nil {
		return nil, err
	}
	var places []place
	var before []string // items in the row so far
	base := main
	for _, m := range members {
		made, err := bring(ctx, r.clone, base, m)
		if err != nil {
			return nil, about(pg.UUID(m.run), err)
		}
		p := place{step: made}
		switch {
		case made.apart:
			p.state, p.reason = rowConflict, "its branch has no commit in common with main, because somebody replaced it; close its pull request"
		case len(made.files) > 0:
			p.state = rowConflict
			alone := made
			if len(before) > 0 {
				if alone, err = bring(ctx, r.clone, main, m); err != nil {
					return nil, about(pg.UUID(m.run), err)
				}
			}
			with := "main"
			if len(alone.files) == 0 {
				with = "the changes before it in the row, " + strings.Join(before, ", ")
			}
			p.reason = fmt.Sprintf("it does not fit together with %s; both changed %q", with, made.files)
		case made.commit.Tree == base.Tree:
			p.state, p.reason = rowRefused, "main, with the changes before it in the row, already has all of it"
		default:
			if p.state, p.reason, err = r.verdict(ctx, made); err != nil {
				return nil, err
			}
			switch p.state {
			case rowRefused:
				with := "the main of now"
				if len(before) > 0 {
					with = strings.Join(before, ", ")
				}
				p.reason = fmt.Sprintf("the gates refuse it together with %s: %s", with, p.reason)
			case rowBroken:
				p.reason = "the main that is foreseen before it does not pass its own checks: " + p.reason
			case rowPassed:
				if m.branch != "" && base.Hash == main.Hash && made.commit.Hash == m.head {
					p.state = rowReady
				}
			}
		}
		if p.stands() {
			base = made.commit
			before = append(before, m.item)
		}
		places = append(places, p)
	}
	return places, nil
}

// bring merges a foreseen main into a change. The commit has the old head as its
// first parent, so nothing of the branch is lost when it is published, and it
// needs no force. The same input always gives the same commit.
func bring(ctx context.Context, clone *gitclone.Clone, main gitclone.Commit, m member) (step, error) {
	head, err := clone.Read(ctx, m.head)
	if err != nil {
		return step{}, err
	}
	if current, err := clone.IsAncestor(ctx, main.Hash, head.Hash); err != nil || current {
		return step{member: m, base: main, commit: head}, err
	}
	base, err := clone.Run(ctx, "merge-base", main.Hash, head.Hash)
	if failed, ok := errors.AsType[*gitclone.Error](err); ok && failed.Code == 1 { // there is none
		return step{member: m, base: main, apart: true}, nil
	}
	if err != nil {
		return step{}, err
	}
	tree, files, err := clone.Merge(ctx, strings.TrimSpace(base), main.Hash, head.Hash)
	if err != nil || len(files) > 0 {
		return step{member: m, base: main, files: slices.Compact(files)}, err
	}
	hash, err := clone.Write(ctx, tree, updateMessage(m.run, m.item), main.Date, main.Date, head.Hash, main.Hash)
	if err != nil {
		return step{}, err
	}
	commit, err := clone.Read(ctx, hash)
	return step{member: m, base: main, commit: commit}, err
}

// verdict is what the gates have said about a state of the row. The newest
// snapshot of the environment counts. A tree that passed counts in any order of
// the row. A refusal counts only for this change on this main: it is not known
// whose fault it is.
func (r round) verdict(ctx context.Context, s step) (state, reason string, err error) {
	if s.commit.Tree == s.delivered {
		return rowPassed, "", nil
	}
	checks, err := db.New(r.Pool).ListRowChecks(ctx, db.ListRowChecksParams{RepositoryID: r.repository.ID, Trees: []string{s.commit.Tree, s.base.Tree}})
	if err != nil {
		return "", "", err
	}
	environment, last, no := "", "", map[string]int{}
	for _, c := range checks {
		own := c.RunID == pg.UUID(s.run) && c.BaseTree == s.base.Tree && c.TreeHash == s.commit.Tree
		switch {
		case c.Status == rowPassed && c.TreeHash == s.commit.Tree:
		case (c.Status == rowRefused || c.Status == "error") && own:
		case c.Status == rowBroken && c.BaseTree == s.base.Tree:
		default:
			continue
		}
		if environment = cmp.Or(environment, c.Environment); c.Environment != environment {
			continue
		}
		switch last = cmp.Or(last, c.Reason); c.Status {
		case rowPassed:
			return rowPassed, "", nil
		case rowRefused, rowBroken:
			if no[c.Status]++; no[c.Status] >= rowTries {
				return c.Status, last, nil
			}
		}
	}
	return rowTesting, last, nil
}

// publish puts the last state of the row on the branch candidate. All the others
// are in its history, where the worker finds them. It gets one new commit on top of
// the old one each time, so it needs no force, also when a change was rejected.
func (r round) publish(ctx context.Context, places []place) error {
	remote := r.staging(r.repository, candidate)
	old, err := r.clone.Fetch(ctx, remote, "refs/row/candidate")
	if errors.Is(err, gitclone.ErrNoBranch) {
		if len(places) == 0 {
			return nil
		}
		old, err = "", nil
	}
	if err != nil {
		return err
	}
	tip, items := r.main, []string{"main"}
	for _, p := range places {
		if p.stands() {
			tip, items = p.commit.Hash, append(items, p.item)
		}
	}
	next, err := presumed(ctx, r.clone, old, tip, items)
	if err != nil || next == old {
		return err
	}
	return r.clone.Push(ctx, remote, next)
}

// presumed makes the next commit of candidate, or returns the old one if nothing
// changed.
func presumed(ctx context.Context, clone *gitclone.Clone, old, tip string, items []string) (string, error) {
	last, err := clone.Read(ctx, tip)
	if err != nil {
		return "", err
	}
	parents := []string{tip}
	if old != "" {
		before, err := clone.Read(ctx, old)
		if err != nil {
			return "", err
		}
		if within, err := clone.IsAncestor(ctx, tip, old); err != nil {
			return "", err
		} else if within && before.Tree == last.Tree {
			return old, nil
		}
		parents = []string{old, tip}
	}
	return clone.Write(ctx, last.Tree, "Candidate: "+strings.Join(items, ", "), last.Date, last.Date, parents...)
}

func (r round) store(ctx context.Context, places []place) error {
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		staying := make([]pgtype.UUID, len(places))
		for i, p := range places {
			staying[i] = pg.UUID(p.run)
			row := db.SetRowPlaceParams{RunID: staying[i], RepositoryID: r.repository.ID, Position: int32(i + 1), State: p.state, Reason: shorten(p.reason, 2000)}
			if p.state != rowConflict {
				text := func(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
				row.BaseCommit, row.BaseTree, row.CommitHash, row.TreeHash = text(p.base.Hash), text(p.base.Tree), text(p.commit.Hash), text(p.commit.Tree)
			}
			if err := q.SetRowPlace(ctx, row); err != nil {
				return err
			}
		}
		return q.LeaveRow(ctx, db.LeaveRowParams{RepositoryID: r.repository.ID, Staying: staying})
	})
}

// update brings an open pull request to the main of now, with the tree that the
// gates have let go on. The commit adds nothing but what main has already, so the
// approval of the change stays. If a person pushed meanwhile, their commit stays,
// and the next look makes the row again with it.
func (r round) update(ctx context.Context, s step) error {
	if err := r.reach(updating); err != nil {
		return err
	}
	if held, err := r.held(ctx, r.repository, s.run); err != nil || held {
		return err
	}
	change, err := db.New(r.Pool).GetChange(ctx, pg.UUID(s.run))
	if err != nil || change.WithdrawnReason.Valid {
		return err // an approver took it back
	}
	product := r.repository.ProductName
	remote, err := r.Host.Remote(ctx, product, s.branch)
	if err != nil {
		return err
	}
	err = r.advance(ctx, remote, s.run, s.commit)
	if errors.Is(err, gitclone.ErrMoved) {
		log.Printf("promotion: %s was not brought up to date, because somebody pushed to it; the row is made again", s.branch)
		return nil
	}
	if err != nil {
		return err
	}
	return event(ctx, db.New(r.Pool), change, "promotion.updated", map[string]any{"main": s.base.Hash, "tree": s.commit.Tree})
}

// advance puts a commit on top of a branch of the product, and never forces. If
// somebody pushed meanwhile, the error is gitclone.ErrMoved.
func (r round) advance(ctx context.Context, remote gitclone.Remote, run uuid.UUID, commit gitclone.Commit) error {
	signer, ok := r.Host.(producthost.Signer)
	if !ok {
		return r.clone.Push(ctx, remote, commit.Hash)
	}
	// The host makes the commit, so that it is signed. It needs the files first. They
	// come with a ref that is no branch: on the branch itself, the signed commit could
	// only replace the unsigned one by force.
	ref := "update/" + run.String()
	if err := r.clone.Upload(ctx, remote, ref, commit.Hash); err != nil {
		return err
	}
	defer func() {
		if failed := r.clone.Upload(context.WithoutCancel(ctx), remote, ref, ""); failed != nil {
			log.Printf("promotion: refs/tada/%s stays on the product: %v", ref, failed)
		}
	}()
	signed, err := signer.Sign(ctx, r.repository.ProductName, commit)
	if err != nil {
		return err
	}
	return signer.MoveBranch(ctx, r.repository.ProductName, remote.Branch, signed)
}
