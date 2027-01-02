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
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/backlog"
	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/pg"
	"tada/internal/producthost"
	"tada/internal/runcreds"
)

// ErrProductRewritten: the product's main no longer contains the commits that
// its copy on Forgejo has. A person must say what is right.
var ErrProductRewritten = errors.New("the history of the product was rewritten")

// Why a change is withdrawn, if a person did not want it. internal/scoreboard tells
// these from the other reasons, and the next run on the item gets them.
const (
	ClosedOnGitHub = backlog.ClosedOnGitHub
	Rejected       = backlog.Rejected
)

// Keeper copies the product's main to Forgejo, where runs start, promotes what a
// person approved or what may go without that, and follows the open pull requests. Each change stands alone.
// Its state is in Postgres and on the two hosts, so it can stop at any point
// and go on with the next round.
type Keeper struct {
	Pool *pgxpool.Pool
	// Host has the products, and people merge there. The keeper works only on the
	// repositories that have its Name.
	Name string
	Host producthost.Host
	// Forgejo has the branches of the runs. Token is that of tada-bot.
	Forgejo, Token string
	// Dir has one clone for each repository. It can be deleted at any time.
	Dir string
	// Interval between two rounds; one minute if it is zero. A repository with an
	// open pull request is looked at more often: pace.
	Interval time.Duration
	// Watch is how often the product is read for reverts and blames; one hour
	// if it is zero (ADR-0018).
	Watch time.Duration
	// Items is how often merged pull requests are read for lines about items of
	// the backlog; five minutes if it is zero (ADR-0038). Something may wait for
	// a completed item, so an hour would be long.
	Items time.Duration
	// Look is how often the host is asked whether a repository may work without an
	// approval; five minutes if it is zero (ADR-0040).
	Look time.Duration

	// counted has the commit whose languages are stored, by repository. It begins
	// empty, so a new version of tada counts again with its providers.
	counted map[pgtype.UUID]string

	// at is for tests, which change something or stop at the last moment.
	at func(point) error
}

// point is a moment in a promotion.
type point string

const (
	recorded point = "recorded" // the promotion is in the database
	pushed   point = "pushed"   // the branch is on the product
	opened   point = "opened"   // the pull request is open, and the database does not know it
	updating point = "updating" // the row is made, and a pull request gets the main of now

	answering point = "answering" // the commit of a follow-up is made, and goes to its pull request now
	answered  point = "answered"  // it is there, and the database does not know it
	told      point = "told"      // the comment about it is there, and the database does not know it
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
	interval := cmp.Or(k.Interval, time.Minute)
	seen := map[pgtype.UUID]time.Time{}
	for {
		open, err := k.openPulls(ctx)
		began := time.Now()
		err = errors.Join(err, k.visit(ctx, func(repository pgtype.UUID) bool {
			if open[repository] == 0 && began.Sub(seen[repository]) < interval {
				return false
			}
			seen[repository] = began
			return true
		}))
		if err != nil && ctx.Err() == nil {
			log.Printf("promotion: %v", err)
		}
		open, _ = k.openPulls(ctx) // without an answer, the usual interval
		var pulls int64
		for _, count := range open {
			pulls += count
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(pace(pulls, interval)):
		}
	}
}

// pace is how long Run waits until the next look. After a merge, a person waits
// for it. Each open pull request is one call of GitHub, which allows 5000 in an
// hour, and this never takes more than 1800 of them.
func pace(pulls int64, interval time.Duration) time.Duration {
	if pulls == 0 {
		return interval
	}
	return min(interval, max(quickLook, time.Duration(pulls)*2*time.Second))
}

const quickLook = 10 * time.Second

func (k *Keeper) openPulls(ctx context.Context) (map[pgtype.UUID]int64, error) {
	rows, err := db.New(k.Pool).CountOpenPulls(ctx, k.Name)
	open := map[pgtype.UUID]int64{}
	for _, row := range rows {
		open[row.RepositoryID] = row.OpenPulls
	}
	return open, err
}

// Round looks at each repository of the host once.
func (k *Keeper) Round(ctx context.Context) error {
	return k.visit(ctx, func(pgtype.UUID) bool { return true })
}

func (k *Keeper) visit(ctx context.Context, due func(repository pgtype.UUID) bool) error {
	repositories, err := db.New(k.Pool).ListRepositories(ctx)
	for _, repository := range repositories {
		if repository.ProductHost != k.Name || !due(repository.ID) {
			continue
		}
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
	product, err := k.Host.Remote(ctx, repository.ProductName, "main")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if f, err := os.OpenFile(filepath.Join(dir, "born"), os.O_CREATE|os.O_EXCL, 0o600); err == nil {
		_ = f.Close()
	}
	clone, err := gitclone.Open(ctx, dir, product, k.staging(repository, "main"))
	if err != nil {
		return err
	}
	k.look(ctx, repository, clone)
	// After the promotions, and also when one of them failed: what became of the
	// merged changes (outcome.go), and which items people have finished (items.go).
	defer func() {
		if failed := k.watch(ctx, repository, clone); failed != nil {
			err = errors.Join(err, fmt.Errorf("outcomes: %w", failed))
		}
		if failed := k.items(ctx, repository); failed != nil {
			err = errors.Join(err, fmt.Errorf("items of merged pull requests: %w", failed))
		}
	}()

	main, copied := k.copyMain(ctx, repository, clone, product)
	if main != "" {
		k.countLanguages(ctx, repository, clone, main)
	}
	// Also if main was rewritten: a merge or a rejection still counts.
	active, err := q.ListActivePromotions(ctx, repository.ID)
	if err != nil {
		return errors.Join(copied, err)
	}
	r := round{k, repository, clone, main, &pulls{open: map[pgtype.UUID]producthost.Pull{}}, map[int32]bool{}}
	problems := []error{copied, r.markBusy(ctx)}
	for _, promotion := range active {
		if promotion.Status == "opening" && !promotion.Withdrawn && copied != nil {
			continue
		}
		problems = append(problems, about(promotion.RunID, r.follow(ctx, promotion)))
	}
	if err := r.tidy(ctx); err != nil {
		problems = append(problems, fmt.Errorf("what was said about ended pull requests: %w", err))
	}
	if copied != nil {
		return errors.Join(problems...)
	}
	ready, err := k.sideBySide(ctx, repository)
	if err != nil || !ready {
		return errors.Join(append(problems, err)...)
	}
	waiting, err := q.ListWaitingChanges(ctx, repository.ID)
	problems = append(problems, err)
	for _, run := range waiting {
		problems = append(problems, about(run, r.next(ctx, run.Bytes)))
	}
	if err := r.tell(ctx); err != nil {
		problems = append(problems, err)
	}
	problems = append(problems, r.markBusy(ctx))
	// The row has the order of the pull requests, also of those from just now.
	begun, failed := q.ListActivePromotions(ctx, repository.ID)
	if err = errors.Join(err, failed); failed != nil {
		problems = append(problems, failed)
	}
	place := func(run pgtype.UUID) int {
		if at := slices.IndexFunc(begun, func(p db.ListActivePromotionsRow) bool { return p.RunID == run }); at >= 0 {
			return at
		}
		return len(begun)
	}
	slices.SortStableFunc(waiting, func(a, b pgtype.UUID) int { return cmp.Compare(place(a), place(b)) })
	if err == nil {
		problems = append(problems, r.prepare(ctx, active, waiting))
	}
	return errors.Join(problems...)
}

// round is one look at one repository.
type round struct {
	*Keeper
	repository db.ListRepositoriesRow
	clone      *gitclone.Clone
	main       string // of the product
	pulls      *pulls
	// busy are the numbers of the pull requests that a run of a follow-up answers now.
	busy map[int32]bool
}

func (r round) markBusy(ctx context.Context) error {
	numbers, err := db.New(r.Pool).ListBusyPulls(ctx, r.repository.ID)
	if err != nil {
		return err
	}
	clear(r.busy)
	for _, number := range numbers {
		r.busy[number] = true
	}
	return nil
}

// pulls is what this look has seen on the host of the product, for the row.
type pulls struct {
	open   map[pgtype.UUID]producthost.Pull // by run
	merged bool                             // one of them, so main is newer than round.main
}

// about names the run of a problem. One change does not stop the others.
func about(run pgtype.UUID, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("run %s: %w", uuid.UUID(run.Bytes), err)
}

func (k *Keeper) staging(repository db.ListRepositoriesRow, branch string) gitclone.Remote {
	return gitclone.Remote{URL: k.Forgejo + "/" + repository.StagingName + ".git", Branch: branch, User: "tada-bot", Token: k.Token}
}

// copyMain brings main on Forgejo to the commit of the product, and returns that.
// It never forces, so the copy only moves forward.
func (k *Keeper) copyMain(ctx context.Context, repository db.ListRepositoriesRow, clone *gitclone.Clone, product gitclone.Remote) (string, error) {
	tip, err := clone.Fetch(ctx, product, "refs/sync/product")
	if err != nil {
		return "", err
	}
	mirror := k.staging(repository, "main")
	switch old, err := clone.Fetch(ctx, mirror, "refs/sync/copy"); {
	case errors.Is(err, gitclone.ErrNoBranch): // a new repository
	case err != nil:
		return "", err
	case old == tip:
		return tip, nil
	default:
		if kept, err := clone.IsAncestor(ctx, old, tip); err != nil {
			return "", err
		} else if !kept {
			return "", fmt.Errorf("%w: %s on Forgejo is not in %s, see docs/runbooks/changes-side-by-side.md", ErrProductRewritten, old, tip)
		}
	}
	return tip, clone.Push(ctx, mirror, tip)
}

// sideBySide says whether each change of the repository stands alone. One from
// before that first has to finish what waits in staging/main.
func (k *Keeper) sideBySide(ctx context.Context, repository db.ListRepositoriesRow) (bool, error) {
	q := db.New(k.Pool)
	places, err := q.GetPlaces(ctx, repository.ID)
	if err != nil || places.SideBySide {
		return places.SideBySide, err
	}
	var count int64
	err = pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if count, err = q.GoSideBySide(ctx, repository.ID); err != nil || count == 0 {
			return err
		}
		return q.WriteEvent(ctx, db.WriteEventParams{Type: "repository.side_by_side", Service: "integrations", RepositoryID: repository.ID, Data: []byte("{}")})
	})
	if err != nil {
		return false, err
	}
	if count == 0 {
		log.Printf("promotion: %s: no run begins and nothing is promoted, because changes still wait in staging/main: %q", repository.StagingName, places.Waiting)
	}
	return count > 0, nil
}

// follow goes on with one promotion.
func (r round) follow(ctx context.Context, promotion db.ListActivePromotionsRow) error {
	switch {
	case promotion.Withdrawn:
		return r.giveUp(ctx, promotion)
	case promotion.Status == "opening":
		return r.promote(ctx, promotion.RunID.Bytes, promotion.ID, promotion.PermissionID, promotion.TreeHash, promotion.Branch)
	}
	pull, err := r.Host.Pull(ctx, r.repository.ProductName, promotion.PullRequestNumber.Int32)
	if err != nil {
		return err
	}
	change, err := db.New(r.Pool).GetChange(ctx, promotion.RunID)
	if err != nil {
		return err
	}
	why := ""
	switch {
	case pull.Merged && pull.Base == "main":
		return r.merged(ctx, change, promotion.ID, pull)
	case pull.Merged:
		why = "the pull request was merged into the branch " + pull.Base + " and not into main"
	case pull.State == producthost.Closed:
		why = ClosedOnGitHub
	case pull.Base != "main":
		// The next round closes it.
		return r.withdraw(ctx, change, "somebody changed the pull request to the branch "+pull.Base)
	default: // a person merges or closes it, and the row brings it up to date
		r.pulls.open[promotion.RunID] = pull
		return r.listen(ctx, promotion.RunID, pull, promotion.Branch)
	}
	if err := r.remove(ctx, promotion.Branch); err != nil {
		return err
	}
	return r.closed(ctx, change, promotion.ID, why)
}

// merged records the end that everybody wants.
// Every commit that the merge put on main is recorded, so that a revert of any
// of them is linked to the promotion (outcome.go).
func (r round) merged(ctx context.Context, change db.GetChangeRow, promotion pgtype.UUID, pull producthost.Pull) error {
	if pull.MergeCommit == "" || pull.MergedAt == nil {
		return fmt.Errorf("pull request %d was merged, but %s does not say where", pull.Number, r.Host.Title())
	}
	r.pulls.merged = true
	commits, err := r.mergeCommits(ctx, r.clone, r.repository.ProductName, pull)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.MergePromotion(ctx, db.MergePromotionParams{
			ID: promotion, PullRequestNumber: pgtype.Int4{Int32: pull.Number, Valid: true}, MergeCommits: commits,
			MergedAt: pgtype.Timestamptz{Time: *pull.MergedAt, Valid: true},
		})
		if err != nil || count == 0 {
			return err
		}
		return errors.Join(q.FinishWorkItem(ctx, change.ID), q.StartOutcome(ctx, promotion), q.PassNotesOn(ctx, promotion),
			event(ctx, q, change, "promotion.merged", map[string]any{"pull_request": pull.Number, "merge_commit": pull.MergeCommit, "commits": len(commits)}))
	})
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

// withdraw gives a change to a person. If it has a pull request, a later step
// closes that.
func (k *Keeper) withdraw(ctx context.Context, change db.GetChangeRow, why string) error {
	return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error { return withdraw(ctx, db.New(tx), change, why) })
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

// fits says why a change cannot go to the main of now, or nothing if it can. Its
// results and its approval belong to its own tree, so they stay when main moves.
// A follow-up is not merged with main: its pull request is open already, and says
// itself whether it fits.
func (r round) fits(ctx context.Context, change db.GetChangeRow, merge bool) (string, error) {
	id := uuid.UUID(change.ID.Bytes)
	head, err := r.clone.Fetch(ctx, r.staging(r.repository, runcreds.Branch(id)), "refs/sync/run")
	if errors.Is(err, gitclone.ErrNoBranch) {
		return "the branch of the run is gone from Forgejo; start a new run", nil
	}
	if err != nil {
		return "", err
	}
	read, err := r.clone.Read(ctx, head)
	if err != nil {
		return "", err
	}
	if head != change.StagingCommit.String || read.Tree != change.StagingTree.String {
		return "the branch of the run is not what the gates have seen; start a new run", nil
	}
	base := change.BaseCommit.String
	for _, holder := range []string{r.main, head} {
		// A commit that is not here at all is an error with this code.
		if holds, err := r.clone.IsAncestor(ctx, base, holder); err != nil && !isMissing(err) {
			return "", err
		} else if !holds {
			return "the change was not made on the main of the product; start a new run", nil
		}
	}
	if !merge {
		return "", nil
	}
	tree, files, err := r.clone.Merge(ctx, base, r.main, head)
	if err != nil {
		return "", err
	}
	if len(files) > 0 {
		return fmt.Sprintf("the change does not fit on the product any more; both changed %q; start a new run", slices.Compact(files)), nil
	}
	now, err := r.clone.Read(ctx, r.main)
	if err != nil {
		return "", err
	}
	if tree == now.Tree {
		return "the product already has the same change", nil
	}
	return "", nil
}

func isMissing(err error) bool {
	var failed *gitclone.Error
	return errors.As(err, &failed) && failed.Code == 128
}

// giveUp closes what the host has for a change that was withdrawn.
func (r round) giveUp(ctx context.Context, promotion db.ListActivePromotionsRow) error {
	change, err := db.New(r.Pool).GetChange(ctx, promotion.RunID)
	if err != nil {
		return err
	}
	f, err := followupOf(ctx, db.New(r.Pool), promotion.RunID)
	if err != nil {
		return err
	}
	if f != nil && promotion.Status == "opening" {
		// The pull request has another change and stays, unless this one is there.
		there, _, err := r.present(ctx, change, *f, promotion.TreeHash, promotion.Branch)
		if errors.Is(err, gitclone.ErrNoBranch) { // it was closed or merged
			there, err = false, nil
		}
		if err != nil {
			return err
		}
		if there {
			return r.takeOver(ctx, change, *f, promotion.ID, promotion.TreeHash, promotion.PermissionID.Valid)
		}
		return r.closed(ctx, change, promotion.ID, promotion.WithdrawnReason.String)
	}
	pull, err := r.pull(ctx, promotion.Branch, promotion.PullRequestNumber)
	if err != nil {
		return err
	}
	switch {
	case pull == nil:
	case pull.Merged && pull.Base == "main":
		// A person was faster. The product has it, so that is what counts.
		return r.merged(ctx, change, promotion.ID, *pull)
	case pull.State == producthost.Open:
		if err := r.Host.ClosePull(ctx, r.repository.ProductName, *pull, promotion.WithdrawnReason.String); err != nil {
			return err
		}
	}
	if err := r.remove(ctx, promotion.Branch); err != nil {
		return err
	}
	return r.closed(ctx, change, promotion.ID, promotion.WithdrawnReason.String)
}

// remove deletes the branch of a change that is not promoted. Without it, nobody
// can open its pull request again, which tada would not notice.
func (r round) remove(ctx context.Context, branch string) error {
	remote, err := r.Host.Remote(ctx, r.repository.ProductName, branch)
	if err != nil {
		return err
	}
	return r.clone.Replace(ctx, remote, "")
}

func (r round) pull(ctx context.Context, branch string, number pgtype.Int4) (*producthost.Pull, error) {
	if !number.Valid {
		return r.Host.FindPull(ctx, r.repository.ProductName, branch)
	}
	pull, err := r.Host.Pull(ctx, r.repository.ProductName, number.Int32)
	return &pull, err
}

// next begins the promotion of a change, if a person approved it or it needs no
// approval.
func (r round) next(ctx context.Context, run uuid.UUID) error {
	q := db.New(r.Pool)
	change, err := Load(ctx, q, run)
	if err != nil {
		return err
	}
	f, err := followupOf(ctx, q, change.ID)
	if err != nil {
		return err
	}
	if why, err := r.fits(ctx, change.GetChangeRow, f == nil); err != nil {
		return err
	} else if why != "" {
		return r.withdraw(ctx, change.GetChangeRow, why)
	}
	var permission pgtype.UUID // none: an approval
	switch {
	case change.Approval != nil && change.Approval.Decision == "approved":
	case change.byPermission() && len(change.Problems) == 0:
		permission = change.Permission
	default:
		return nil // it waits for a person
	}
	if obstacles := change.obstacles(permission); len(obstacles) > 0 {
		// api did not allow the approval with these, so something has changed.
		return fmt.Errorf("the approved change is not promoted: %q", obstacles)
	}
	if held, err := r.held(ctx, r.repository, run); err != nil || held {
		return err
	}
	// Whoever lets a run begin counts this change already. This is for the case
	// that they did not.
	places, err := q.GetPlaces(ctx, r.repository.ID)
	if err != nil {
		return err
	}
	if places.Promotions >= int64(places.MostOpen) && f == nil {
		log.Printf("promotion: the change %s waits: %s has %d open pull requests", run, r.repository.StagingName, places.Promotions)
		return nil
	}
	branch := Branch(run, change.ItemNumber)
	if f != nil { // the one of its pull request
		if branch, err = q.GetBranchOfPull(ctx, db.GetBranchOfPullParams{RepositoryID: r.repository.ID, PullRequestNumber: pgtype.Int4{Int32: f.PullRequestNumber, Valid: true}}); isNoRows(err) {
			return nil // it is not open any more: tidy
		} else if err != nil {
			return err
		}
	}
	if permission.Valid {
		err = q.CreatePromotionWithoutApproval(ctx, db.CreatePromotionWithoutApprovalParams{RunID: change.ID, PermissionID: permission, Branch: branch})
	} else {
		err = q.CreatePromotion(ctx, db.CreatePromotionParams{StagingCommit: change.StagingCommit.String, Branch: branch, ApprovalID: change.Approval.ID})
	}
	if err != nil {
		return err
	}
	promotion, err := q.GetPromotion(ctx, pg.UUID(run))
	if err != nil {
		return err // also when the change was withdrawn or the permission ended just now
	}
	return r.promote(ctx, run, promotion.ID, promotion.PermissionID, promotion.TreeHash, promotion.Branch)
}

// promote opens the pull request for the tree that was approved, or that may go
// with this permission. Every step can be repeated. Before one of the two, nothing
// here runs, so that nothing of a change reaches the product.
func (r round) promote(ctx context.Context, run uuid.UUID, promotion, permission pgtype.UUID, tree, branch string) error {
	q := db.New(r.Pool)
	change, err := Load(ctx, q, run)
	if err != nil {
		return err
	}
	obstacles := change.obstacles(permission)
	if change.StagingTree.String != tree || len(obstacles) > 0 && !permission.Valid {
		return fmt.Errorf("the change %s is not promoted: %q", run, obstacles)
	}
	if err := r.reach(recorded); err != nil {
		return err
	}
	if f, err := followupOf(ctx, q, change.ID); err != nil {
		return err
	} else if f != nil {
		return r.renew(ctx, change, *f, promotion, permission, tree, branch)
	}
	pull, err := r.Host.FindPull(ctx, r.repository.ProductName, branch)
	if err != nil {
		return err
	}
	onHost := "" // the text of the pull request
	if pull == nil {
		if len(obstacles) > 0 {
			return r.takeBack(ctx, change.GetChangeRow, promotion, branch, obstacles)
		}
		if held, err := r.held(ctx, r.repository, run); err != nil || held {
			return err
		}
		// Again, because this can be a later round than the one that began.
		if why, err := r.fits(ctx, change.GetChangeRow, true); err != nil {
			return err
		} else if why != "" {
			return r.withdraw(ctx, change.GetChangeRow, why) // the next round cleans up
		}
		if err := r.push(ctx, change, branch, tree); err != nil {
			return err
		}
		if err := r.reach(pushed); err != nil {
			return err
		}
		// The last look, at what the host has.
		if err := r.check(ctx, change, branch, tree); err != nil {
			return err
		}
		if change, err = Load(ctx, q, run); err != nil || change.WithdrawnReason.Valid {
			return err // an approver took it back; the next round cleans up
		}
		if obstacles := change.obstacles(permission); len(obstacles) > 0 && permission.Valid {
			return r.takeBack(ctx, change.GetChangeRow, promotion, branch, obstacles)
		} else if len(obstacles) > 0 {
			return fmt.Errorf("the change %s is not promoted: %q", run, obstacles)
		}
		if held, err := r.held(ctx, r.repository, run); err != nil || held {
			return err // the branch stays, and a round after the pause goes on
		}
		title, body := pullRequest(change)
		onHost = body
		made, err := r.Host.OpenPull(ctx, r.repository.ProductName, branch, title, body, change.AsDraft)
		if errors.Is(err, producthost.ErrNoDrafts) { // never as a normal pull request
			return r.withdraw(ctx, change.GetChangeRow, "tada could not finish this change, and a draft is not possible: "+err.Error())
		}
		if err != nil {
			return err
		}
		pull = &made
	} else if pull.State == producthost.Open {
		// From before a stop, or a person opened it from tada's branch.
		onHost = pull.Body
		err := r.check(ctx, change, branch, tree)
		if err == nil && pull.Base != "main" {
			err = fmt.Errorf("%w: its pull request goes to the branch %s", errOther, pull.Base)
		}
		if err == nil && change.AsDraft && !pull.Draft {
			err = fmt.Errorf("%w: it is not finished, and its pull request is no draft", errOther)
		}
		if errors.Is(err, errOther) {
			// The next round closes it.
			return r.withdraw(ctx, change.GetChangeRow, "somebody opened a pull request that is not what was approved: "+err.Error())
		}
		if err != nil {
			return err
		}
	}
	if err := r.reach(opened); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.OpenPromotion(ctx, db.OpenPromotionParams{ID: promotion, PullRequestNumber: pgtype.Int4{Int32: pull.Number, Valid: true}})
		if err != nil || count == 0 {
			return err
		}
		if err := keepShown(ctx, q, change.ID, shownClosing(change.notes, tree, onHost)); err != nil {
			return err
		}
		return event(ctx, q, change.GetChangeRow, "promotion.opened", map[string]any{"pull_request": pull.Number, "tree": tree, "without_approval": permission.Valid, "draft": change.AsDraft})
	})
}

// takeBack ends a promotion without an approval that has no pull request yet,
// because something is missing now. The change stays, and waits for a person.
func (r round) takeBack(ctx context.Context, change db.GetChangeRow, promotion pgtype.UUID, branch string, why []string) error {
	if err := r.remove(ctx, branch); err != nil {
		return err
	}
	return r.needsApproval(ctx, change, promotion, why)
}

func (r round) needsApproval(ctx context.Context, change db.GetChangeRow, promotion pgtype.UUID, why []string) error {
	return pgx.BeginFunc(ctx, r.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		count, err := q.TakePromotionBack(ctx, promotion)
		if err != nil || count == 0 {
			return err
		}
		return event(ctx, q, change, "promotion.needs_approval", map[string]any{"reason": shorten(strings.Join(why, " "), 1000)})
	})
}

// held says whether something keeps a change from the product: a pause of the
// repository or of everything, or a host that does not hold back the account of tada
// (refused). Only what puts something there asks this: staging stays in step, open
// pull requests are followed, and withdrawn ones are closed.
func (k *Keeper) held(ctx context.Context, repository db.ListRepositoriesRow, run uuid.UUID) (bool, error) {
	pause, err := db.New(k.Pool).GetPause(ctx, repository.ID)
	if err == nil && pause.Paused {
		log.Printf("promotion: the change %s waits: %s is paused: %s", run, repository.StagingName, pause.Reason)
	}
	if err != nil || pause.Paused {
		return pause.Paused, err
	}
	why, err := k.refused(ctx, repository)
	if len(why) > 0 {
		log.Printf("promotion: the change %s waits: tada delivers nothing to %s: %s", run, repository.ProductName, strings.Join(why, "; "))
	}
	return len(why) > 0, err
}

// push puts one commit on a branch of the product: the approved tree, on the
// main that the change was made on. So its difference is what the person saw,
// also when main has moved since.
func (r round) push(ctx context.Context, change Change, branch, tree string) error {
	head, err := r.clone.Read(ctx, change.StagingCommit.String)
	if err != nil {
		return err
	}
	if head.Tree != tree {
		return fmt.Errorf("the change has the tree %s, and not the approved tree %s", head.Tree, tree)
	}
	// The same change always gives the same commit.
	hash, err := r.clone.Write(ctx, tree, commitMessage(change.ID.Bytes, change.ItemNumber), head.Date, head.Date, change.BaseCommit.String)
	if err != nil {
		return err
	}
	commit, err := r.clone.Read(ctx, hash)
	if err != nil {
		return err
	}
	remote, err := r.Host.Remote(ctx, r.repository.ProductName, branch)
	if err != nil {
		return err
	}
	if err := r.clone.Replace(ctx, remote, commit.Hash); err != nil {
		return err
	}
	signer, ok := r.Host.(producthost.Signer)
	if !ok {
		return nil
	}
	signed, err := signer.Sign(ctx, r.repository.ProductName, commit)
	if err != nil {
		return err
	}
	return signer.SetBranch(ctx, r.repository.ProductName, branch, signed)
}

// errOther means that the host has something else than what was approved.
var errOther = errors.New("not the approved change")

// check compares what the host has with what was approved.
func (r round) check(ctx context.Context, change Change, branch, tree string) error {
	remote, err := r.Host.Remote(ctx, r.repository.ProductName, branch)
	if err != nil {
		return err
	}
	hash, err := r.clone.Fetch(ctx, remote, "refs/sync/promotion")
	if err != nil {
		return err
	}
	got, err := r.clone.Read(ctx, hash)
	if err != nil {
		return err
	}
	if want := []string{change.BaseCommit.String}; got.Tree != tree || !slices.Equal(got.Parents, want) {
		return fmt.Errorf("%w: the branch %s has the tree %s on %v, and not the approved tree %s on %v", errOther, branch, got.Tree, got.Parents, tree, want)
	}
	return nil
}
