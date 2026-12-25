package promotion

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/stagingsync"
)

// stagingBranch is bugfix.StagingBranch.
const stagingBranch = "staging/main"

// Keeper keeps staging and product in step, and promotes what a person approved.
// Its state is in Postgres and on the two hosts, so it can stop at any point
// and go on with the next round.
type Keeper struct {
	Pool   *pgxpool.Pool
	GitHub GitHub
	// Forgejo is the address of staging, and Token that of tada-bot.
	Forgejo, Token string
	// Dir has one clone for each repository. It can be deleted at any time.
	Dir string
	// Interval between two rounds; one minute if it is zero.
	Interval time.Duration
	// Watch is how often the product is read for reverts and blames; one hour
	// if it is zero (ADR-0018).
	Watch time.Duration
	// Items is how often merged pull requests are read for lines about items of
	// the backlog; five minutes if it is zero (ADR-0038). Something may wait for
	// a completed item, so an hour would be long.
	Items time.Duration
	// Look is how often GitHub is asked whether a repository may work without an
	// approval; five minutes if it is zero (ADR-0040).
	Look time.Duration

	// at is for tests, which change something or stop at the last moment.
	at func(point) error
}

// point is a moment in a promotion.
type point string

const (
	recorded point = "recorded" // the promotion is in the database
	pushed   point = "pushed"   // the branch is on the product
	opened   point = "opened"   // the pull request is open, and the database does not know it
)

func (k *Keeper) reach(p point) error {
	if k.at == nil {
		return nil
	}
	return k.at(p)
}

// Run works until the context ends. A problem in one repository does not stop
// the others.
func (k *Keeper) Run(ctx context.Context) {
	for {
		if err := k.Round(ctx); err != nil && ctx.Err() == nil {
			log.Printf("promotion: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cmp.Or(k.Interval, time.Minute)):
		}
	}
}

// Round looks at each repository once.
func (k *Keeper) Round(ctx context.Context) error {
	repositories, err := db.New(k.Pool).ListRepositories(ctx)
	for _, repository := range repositories {
		limited, cancel := context.WithTimeout(ctx, 10*time.Minute)
		if failed := k.repository(limited, repository); failed != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", repository.ProductName, failed))
		}
		cancel()
	}
	return err
}

// repository does one round for one repository, unless another process does.
func (k *Keeper) repository(ctx context.Context, repository db.ListRepositoriesRow) error {
	conn, err := k.Pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()
	id := uuid.UUID(repository.ID.Bytes)
	if free, err := db.New(conn).TryLockRepository(ctx, id.String()); err != nil || !free {
		return err
	}
	defer func() {
		// A connection that keeps the lock must not go back to the pool.
		if err := db.New(conn).UnlockRepository(context.WithoutCancel(ctx), id.String()); err != nil {
			_ = conn.Conn().Close(context.WithoutCancel(ctx))
		}
	}()

	dir := filepath.Join(k.Dir, id.String())
	if about, err := os.Stat(dir); err == nil && time.Since(created(dir, about)) > 24*time.Hour {
		_ = os.RemoveAll(dir) // nothing else removes old objects
	}
	err = k.round(ctx, repository, dir)
	if err != nil {
		_ = os.RemoveAll(dir) // perhaps the clone is what is wrong
	}
	return err
}

// created is when the clone was made: git does not write its description again.
func created(dir string, about os.FileInfo) time.Time {
	if first, err := os.Stat(filepath.Join(dir, "born")); err == nil {
		return first.ModTime()
	}
	return about.ModTime()
}

func (k *Keeper) round(ctx context.Context, repository db.ListRepositoriesRow, dir string) (err error) {
	q := db.New(k.Pool)
	product, err := k.GitHub.Remote(ctx, repository.ProductName, "main")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if f, err := os.OpenFile(filepath.Join(dir, "born"), os.O_CREATE|os.O_EXCL, 0o600); err == nil {
		_ = f.Close()
	}
	syncer, err := stagingsync.Open(ctx, dir, gitclone.Remote{
		URL: k.Forgejo + "/" + repository.StagingName + ".git", Branch: stagingBranch, User: "tada-bot", Token: k.Token,
	}, product)
	if err != nil {
		return err
	}
	k.look(ctx, repository, syncer.Clone())
	// After the promotions, and also when one of them failed: what became of the
	// merged changes (outcome.go), and which items people have finished (items.go).
	defer func() {
		if failed := k.watch(ctx, repository, syncer.Clone()); failed != nil {
			err = errors.Join(err, fmt.Errorf("outcomes: %w", failed))
		}
		if failed := k.items(ctx, repository); failed != nil {
			err = errors.Join(err, fmt.Errorf("items of merged pull requests: %w", failed))
		}
	}()

	// The list comes before staging: a change that arrives in between is then
	// not taken for one that has left.
	expected, err := q.ListWaitingChanges(ctx, repository.ID)
	if err != nil {
		return err
	}
	result, err := syncer.Sync(ctx, func(ctx context.Context, id string) (stagingsync.Promotion, error) {
		return k.lookup(ctx, repository, syncer, id)
	})
	if errors.Is(err, stagingsync.ErrNoBranch) {
		had, failed := q.HadStaging(ctx, repository.ID)
		if failed != nil || had {
			return errors.Join(err, failed) // docs/runbooks/repair-staging.md
		}
		// Before the first run, so that it starts at the product of now.
		_, err := syncer.Create(ctx)
		return err
	}
	if errors.Is(err, stagingsync.ErrDamaged) || errors.Is(err, stagingsync.ErrProductRewritten) {
		// A person must repair this. Until then, close at least what is withdrawn.
		promotion, failed := q.GetActivePromotion(ctx, repository.ID)
		if failed == nil && promotion.Withdrawn {
			failed = k.giveUp(ctx, repository, syncer, promotion)
		}
		if isNoRows(failed) {
			failed = nil
		}
		return errors.Join(err, failed)
	}
	if err != nil {
		return err
	}
	for _, change := range expected {
		if err := k.compare(ctx, change, result); err != nil {
			return err
		}
	}
	busy, err := k.active(ctx, repository, syncer)
	if err != nil || busy {
		return err
	}
	return k.next(ctx, repository, syncer, result.After)
}

// lookup says what became of a change, for the synchronisation. It asks GitHub
// each time, because only the state of now may take a change out of staging.
func (k *Keeper) lookup(ctx context.Context, repository db.ListRepositoriesRow, syncer *stagingsync.Syncer, id string) (stagingsync.Promotion, error) {
	waiting, closed := stagingsync.Promotion{}, stagingsync.Promotion{State: stagingsync.Closed}
	run, err := uuid.Parse(id)
	if err != nil {
		return waiting, nil
	}
	q := db.New(k.Pool)
	change, err := q.GetChange(ctx, pgUUID(run))
	if isNoRows(err) {
		// Not in this database. It stays, and nothing after it is promoted.
		log.Printf("promotion: %s has the change %s in staging, which tada does not know", repository.StagingName, id)
		return waiting, nil
	}
	if err != nil {
		return waiting, err
	}
	promotion, err := q.GetPromotion(ctx, pgUUID(run))
	if err != nil && !isNoRows(err) {
		return waiting, err
	}
	if err == nil && promotion.Status == "open" {
		pull, err := k.GitHub.Pull(ctx, repository.ProductName, promotion.PullRequestNumber.Int32)
		if err != nil {
			return waiting, err
		}
		why := ""
		switch {
		case pull.Merged && pull.Base.Ref == "main":
			return k.merged(ctx, repository, syncer, change, promotion.ID, pull)
		case pull.Merged:
			why = "the pull request was merged into the branch " + pull.Base.Ref + " and not into main"
		case pull.State == "closed":
			why = "the pull request was closed on GitHub without a merge"
		case pull.Base.Ref != "main":
			why = "somebody changed the pull request to the branch " + pull.Base.Ref
			// The next step of this round closes it.
			err := pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error { return withdraw(ctx, db.New(tx), change, why) })
			return closed, err
		}
		if why != "" {
			if err := k.remove(ctx, repository.ProductName, syncer, promotion.Branch); err != nil {
				return waiting, err
			}
			return closed, k.closed(ctx, change, promotion.ID, why)
		}
	}
	switch {
	case err == nil && promotion.Status == "merged":
		return stagingsync.Promotion{State: stagingsync.Merged, MergeCommit: promotion.MergeCommits[len(promotion.MergeCommits)-1]}, nil
	case change.WithdrawnReason.Valid, change.EndedAt.Valid && change.Status != "succeeded":
		return closed, nil
	}
	return waiting, nil
}

// merged records the end that everybody wants.
// Every commit that the merge put on main is recorded, so that a revert of any
// of them is linked to the promotion (outcome.go).
func (k *Keeper) merged(ctx context.Context, repository db.ListRepositoriesRow, syncer *stagingsync.Syncer, change db.GetChangeRow, promotion pgtype.UUID, pull Pull) (stagingsync.Promotion, error) {
	if pull.MergeCommit == "" || pull.MergedAt == nil {
		return stagingsync.Promotion{}, fmt.Errorf("pull request %d was merged, but GitHub does not say where", pull.Number)
	}
	commits, err := k.mergeCommits(ctx, syncer.Clone(), repository.ProductName, pull)
	if err != nil {
		return stagingsync.Promotion{}, err
	}
	err = pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.MergePromotion(ctx, db.MergePromotionParams{
			ID: promotion, PullRequestNumber: pgtype.Int4{Int32: pull.Number, Valid: true}, MergeCommits: commits,
			MergedAt: pgtype.Timestamptz{Time: *pull.MergedAt, Valid: true},
		})
		if err != nil || count == 0 {
			return err
		}
		return errors.Join(q.FinishWorkItem(ctx, change.ID), q.StartOutcome(ctx, promotion),
			event(ctx, q, change, "promotion.merged", map[string]any{"pull_request": pull.Number, "merge_commit": pull.MergeCommit, "commits": len(commits)}))
	})
	return stagingsync.Promotion{State: stagingsync.Merged, MergeCommit: pull.MergeCommit}, err
}

// closed ends a promotion without a merge, and gives the change to a person.
func (k *Keeper) closed(ctx context.Context, change db.GetChangeRow, promotion pgtype.UUID, why string) error {
	return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.ClosePromotion(ctx, promotion)
		if err != nil {
			return err
		}
		if count > 0 {
			if err := event(ctx, q, change, "promotion.closed", map[string]any{"reason": shorten(why, 1000)}); err != nil {
				return err
			}
		}
		return withdraw(ctx, q, change, why)
	})
}

func withdraw(ctx context.Context, q *db.Queries, change db.GetChangeRow, why string) error {
	count, err := q.WithdrawChange(ctx, db.WithdrawChangeParams{ID: change.ID, Reason: shorten(why, 2000)})
	if err != nil || count == 0 {
		return err
	}
	return errors.Join(q.GiveToPerson(ctx, change.ID), event(ctx, q, change, "change.withdrawn", map[string]any{"reason": shorten(why, 1000)}))
}

func event(ctx context.Context, q *db.Queries, change db.GetChangeRow, kind string, data map[string]any) error {
	about, err := json.Marshal(data)
	if err != nil {
		return err
	}
	return q.WriteEvent(ctx, db.WriteEventParams{
		Type: kind, Service: "integrations", RepositoryID: change.RepositoryID, WorkItemID: change.WorkItemID, RunID: change.ID, Data: about,
	})
}

// compare withdraws a change that is no longer what the gates judged. Its
// results and its approval belong to another tree.
func (k *Keeper) compare(ctx context.Context, expected db.ListWaitingChangesRow, result stagingsync.Result) error {
	id := uuid.UUID(expected.ID.Bytes).String()
	is := func(c stagingsync.Change) bool { return c.ID == id }
	if slices.ContainsFunc(result.Merged, is) || slices.ContainsFunc(result.Closed, is) {
		return nil
	}
	why := ""
	if at := slices.IndexFunc(result.After.Changes, is); at >= 0 {
		if result.After.Changes[at].Tree == expected.StagingTree {
			return nil
		}
		why = "the product or a change before this one moved, so the gates have not seen what is in staging now (tree " + result.After.Changes[at].Tree + "); start a new run"
	} else {
		why = "the change is no longer in staging, although nobody merged it; a branch conflict/" + id + "/ on Forgejo says whether it did not fit"
		for _, conflict := range result.Conflicts {
			if conflict.ID == id {
				why = fmt.Sprintf("the change does not fit on the product any more; both changed %q, see the branch %s on Forgejo", conflict.Files, conflict.Branch)
			}
		}
		if slices.ContainsFunc(result.Empty, is) {
			why = "the product already has the same change"
		}
	}
	return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		change, err := q.GetChange(ctx, expected.ID)
		if err != nil {
			return err
		}
		return withdraw(ctx, q, change, why)
	})
}

// active goes on with the promotion of the repository, if it has one. While it
// is there, no other one begins.
func (k *Keeper) active(ctx context.Context, repository db.ListRepositoriesRow, syncer *stagingsync.Syncer) (bool, error) {
	promotion, err := db.New(k.Pool).GetActivePromotion(ctx, repository.ID)
	if isNoRows(err) {
		return false, nil
	}
	if err != nil {
		return true, err
	}
	if promotion.Withdrawn {
		return true, k.giveUp(ctx, repository, syncer, promotion)
	}
	if promotion.Status == "opening" {
		return true, k.promote(ctx, repository, syncer, promotion.RunID.Bytes, promotion.ID, promotion.TreeHash, promotion.Branch)
	}
	return true, nil // a person merges or closes it
}

// giveUp closes what is on GitHub for a change that has left staging.
func (k *Keeper) giveUp(ctx context.Context, repository db.ListRepositoriesRow, syncer *stagingsync.Syncer, promotion db.GetActivePromotionRow) error {
	change, err := db.New(k.Pool).GetChange(ctx, promotion.RunID)
	if err != nil {
		return err
	}
	branch := promotion.Branch
	pull, err := k.pull(ctx, repository.ProductName, branch, promotion.PullRequestNumber)
	if err != nil {
		return err
	}
	switch {
	case pull == nil:
	case pull.Merged && pull.Base.Ref == "main":
		// A person was faster. The product has it, so that is what counts.
		_, err := k.merged(ctx, repository, syncer, change, promotion.ID, *pull)
		return err
	case pull.State == "open":
		if err := k.GitHub.ClosePull(ctx, repository.ProductName, *pull, promotion.WithdrawnReason.String); err != nil {
			return err
		}
	}
	if err := k.remove(ctx, repository.ProductName, syncer, branch); err != nil {
		return err
	}
	return k.closed(ctx, change, promotion.ID, promotion.WithdrawnReason.String)
}

// remove deletes the branch of a change that is not promoted. Without it, nobody
// can open its pull request again, which tada would not notice.
func (k *Keeper) remove(ctx context.Context, product string, syncer *stagingsync.Syncer, branch string) error {
	remote, err := k.GitHub.Remote(ctx, product, branch)
	if err != nil {
		return err
	}
	return syncer.Clone().Replace(ctx, remote, "")
}

func (k *Keeper) pull(ctx context.Context, product, branch string, number pgtype.Int4) (*Pull, error) {
	if !number.Valid {
		return k.GitHub.FindPull(ctx, product, branch)
	}
	pull, err := k.GitHub.Pull(ctx, product, number.Int32)
	return &pull, err
}

// next begins the promotion of the first change, if a person approved it. The
// later ones wait: their trees contain this one.
func (k *Keeper) next(ctx context.Context, repository db.ListRepositoriesRow, syncer *stagingsync.Syncer, staging stagingsync.Staging) error {
	if len(staging.Changes) == 0 {
		return nil
	}
	first := staging.Changes[0]
	run, err := uuid.Parse(first.ID)
	if err != nil {
		return nil // reported by lookup
	}
	q := db.New(k.Pool)
	approval, err := q.GetApproval(ctx, db.GetApprovalParams{RunID: pgUUID(run), TreeHash: first.Tree})
	if isNoRows(err) || err == nil && approval.Decision != "approved" {
		return nil
	}
	if err != nil {
		return err
	}
	change, err := Load(ctx, q, run)
	if err != nil {
		return err
	}
	if obstacles := change.obstacles(); len(obstacles) > 0 {
		// api did not allow the approval with these, so something has changed.
		return fmt.Errorf("the approved change %s is not promoted: %q", run, obstacles)
	}
	if held, err := k.held(ctx, repository, run); err != nil || held {
		return err
	}
	if err := q.CreatePromotion(ctx, db.CreatePromotionParams{StagingCommit: first.Commit, Branch: Branch(run, change.ItemNumber), ApprovalID: approval.ID}); err != nil {
		return err
	}
	promotion, err := q.GetPromotion(ctx, pgUUID(run))
	if err != nil {
		return err // also when the change was withdrawn just now
	}
	return k.promote(ctx, repository, syncer, run, promotion.ID, promotion.TreeHash, promotion.Branch)
}

// promote opens the pull request for the approved tree. Every step can be
// repeated. Before the approval, nothing here runs, so that nothing of a change
// reaches GitHub.
func (k *Keeper) promote(ctx context.Context, repository db.ListRepositoriesRow, syncer *stagingsync.Syncer, run uuid.UUID, promotion pgtype.UUID, tree, branch string) error {
	q := db.New(k.Pool)
	change, err := Load(ctx, q, run)
	if err != nil {
		return err
	}
	if obstacles := change.obstacles(); change.StagingTree.String != tree || len(obstacles) > 0 {
		return fmt.Errorf("the change %s is not promoted: %q", run, obstacles)
	}
	if err := k.reach(recorded); err != nil {
		return err
	}
	pull, err := k.GitHub.FindPull(ctx, repository.ProductName, branch)
	if err != nil {
		return err
	}
	if pull == nil {
		if held, err := k.held(ctx, repository, run); err != nil || held {
			return err
		}
		if err := k.push(ctx, repository.ProductName, syncer, run, branch, tree, commitMessage(run, change.ItemNumber)); err != nil {
			return stale(run, err)
		}
		if err := k.reach(pushed); err != nil {
			return err
		}
		// The last look: at the product, at staging, and at what is on GitHub.
		if err := k.check(ctx, repository.ProductName, syncer, run, branch, tree); err != nil {
			return stale(run, err)
		}
		if now, err := q.GetChange(ctx, pgUUID(run)); err != nil || now.WithdrawnReason.Valid {
			return err // an approver took it back; the next round cleans up
		}
		if held, err := k.held(ctx, repository, run); err != nil || held {
			return err // the branch stays, and a round after the pause goes on
		}
		title, body := pullRequest(change)
		made, err := k.GitHub.OpenPull(ctx, repository.ProductName, branch, title, body)
		if err != nil {
			return err
		}
		pull = &made
	} else if pull.State == "open" {
		// From before a stop, or a person opened it from tada's branch.
		err := k.check(ctx, repository.ProductName, syncer, run, branch, tree)
		if err == nil && pull.Base.Ref != "main" {
			err = fmt.Errorf("%w: its pull request goes to the branch %s", errOther, pull.Base.Ref)
		}
		if errors.Is(err, errOther) {
			// The next round closes it.
			return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
				return withdraw(ctx, db.New(tx), change.GetChangeRow, "somebody opened a pull request that is not what was approved: "+err.Error())
			})
		}
		if err != nil {
			return stale(run, err)
		}
	}
	if err := k.reach(opened); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.OpenPromotion(ctx, db.OpenPromotionParams{ID: promotion, PullRequestNumber: pgtype.Int4{Int32: pull.Number, Valid: true}})
		if err != nil || count == 0 {
			return err
		}
		return event(ctx, q, change.GetChangeRow, "promotion.opened", map[string]any{"pull_request": pull.Number, "tree": tree})
	})
}

// held says whether a pause of the repository or of everything keeps a change
// from the product. Only what begins something there asks this: staging stays in
// step, open pull requests are followed, and withdrawn ones are closed.
func (k *Keeper) held(ctx context.Context, repository db.ListRepositoriesRow, run uuid.UUID) (bool, error) {
	pause, err := db.New(k.Pool).GetPause(ctx, repository.ID)
	if err == nil && pause.Paused {
		log.Printf("promotion: the change %s waits: %s is paused: %s", run, repository.StagingName, pause.Reason)
	}
	return pause.Paused, err
}

// stale is no problem of the service: the next round synchronises, and gives the
// change to a person if its tree is another one.
func stale(run uuid.UUID, err error) error {
	if errors.Is(err, stagingsync.ErrStale) || errors.Is(err, stagingsync.ErrNotFirst) {
		log.Printf("promotion: the change %s waits: %v", run, err)
		return nil
	}
	return err
}

// push puts one commit with the approved tree on a branch of the product.
func (k *Keeper) push(ctx context.Context, product string, syncer *stagingsync.Syncer, run uuid.UUID, branch, tree, message string) error {
	commit, err := syncer.Prepare(ctx, run.String(), tree, message)
	if err != nil {
		return err
	}
	remote, err := k.GitHub.Remote(ctx, product, branch)
	if err != nil {
		return err
	}
	if err := syncer.Clone().Replace(ctx, remote, commit.Hash); err != nil || !k.GitHub.Tokens.Signs() {
		return err
	}
	signed, err := k.GitHub.Sign(ctx, product, commit)
	if err != nil {
		return err
	}
	return k.GitHub.SetBranch(ctx, product, branch, signed)
}

// errOther means that GitHub has something else than what was approved.
var errOther = errors.New("not the approved change")

// check compares again, now with what GitHub has.
func (k *Keeper) check(ctx context.Context, product string, syncer *stagingsync.Syncer, run uuid.UUID, branch, tree string) error {
	want, err := syncer.Prepare(ctx, run.String(), tree, "Compare") // only its parents
	if err != nil {
		return err
	}
	remote, err := k.GitHub.Remote(ctx, product, branch)
	if err != nil {
		return err
	}
	hash, err := syncer.Clone().Fetch(ctx, remote, "refs/sync/promotion")
	if err != nil {
		return err
	}
	got, err := syncer.Clone().Read(ctx, hash)
	if err != nil {
		return err
	}
	if got.Tree != tree || !slices.Equal(got.Parents, want.Parents) {
		return fmt.Errorf("%w: the branch %s has the tree %s on %v, and not the approved tree %s on %v", errOther, branch, got.Tree, got.Parents, tree, want.Parents)
	}
	return nil
}
