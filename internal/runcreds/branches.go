package runcreds

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/protection"
)

// The branches of deleted runs (ADR-0029, threat T13). Forgejo deletes no
// branch that a rule matches, and the rule for all branches matches every one.
// So that rule goes away for a moment, but only while nobody whom it restrains
// can write to the repository, and under a lock that Issue takes too.

// everything is the rule for all branches (ADR-0016).
const everything = "**"

// candidate is the branch of internal/promotion/row.go.
const candidate = "candidate"

// ErrWriters means that the rule for all branches cannot go away now, because
// somebody whom it restrains can write to the repository. The next round tries
// again.
var ErrWriters = errors.New("somebody whom the rule for all branches restrains can write to the repository")

// conflictBranch is what versions of before migration 00044 made when a change of
// a run did not fit: it has the commits of the agent too.
var (
	runBranch      = regexp.MustCompile(`^run/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	conflictBranch = regexp.MustCompile(`^conflict/([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})/[0-9a-f]+$`)
)

// runOf returns the run of a branch that tada made for it.
func runOf(branch string) (uuid.UUID, bool) {
	for _, pattern := range []*regexp.Regexp{runBranch, conflictBranch} {
		if parts := pattern.FindStringSubmatch(branch); parts != nil {
			run, err := uuid.Parse(parts[1])
			return run, err == nil
		}
	}
	return uuid.UUID{}, false
}

// DeleteBranches deletes, in every staging repository, the branches of runs
// that the audit log names as deleted and that have no row any more, with
// their rules and pull requests. A branch of a run that the database does not
// know as deleted stays. It can be repeated, also after a crash in the middle.
func (k *Keeper) DeleteBranches(ctx context.Context) error {
	repositories, err := k.Queries.ListRepositories(ctx)
	if err != nil {
		return err
	}
	var failed []error
	for _, r := range repositories {
		if err := k.deleteBranches(ctx, r.StagingName); err != nil {
			failed = append(failed, fmt.Errorf("the branches of deleted runs in %s: %w", r.StagingName, err))
		}
	}
	return errors.Join(failed...)
}

type branch struct {
	Name   string
	Commit struct{ ID string }
}

type pull struct {
	Number int
	Head   struct {
		Ref  string
		Repo *struct {
			FullName string `json:"full_name"`
		}
	}
}

type account struct {
	Login string
	Admin bool `json:"is_admin"`
}

func (k *Keeper) deleteBranches(ctx context.Context, repository string) error {
	path := "/repos/" + repository
	var branches []branch
	if err := pages(ctx, k.Admin, path+"/branches", func(page []branch) { branches = append(branches, page...) }); err != nil {
		return err
	}
	var rules []struct {
		Name string `json:"rule_name"`
	}
	if err := k.Admin.call(ctx, nil, http.MethodGet, path+"/branch_protections", nil, &rules); err != nil {
		return err
	}
	// The rule of a run can be left without its branch by a crash.
	var names []string
	for _, b := range branches {
		names = append(names, b.Name)
	}
	for _, r := range rules {
		names = append(names, r.Name)
	}
	deleted, err := k.deleted(ctx, names)
	if err != nil || len(deleted) == 0 {
		return err
	}
	doomed := func(name string) bool { run, ok := runOf(name); return ok && deleted[run] }

	// A pull request keeps the commits under refs/pull, also without the branch.
	var pulls []pull
	if err := pages(ctx, k.Admin, path+"/pulls?state=all", func(page []pull) { pulls = append(pulls, page...) }); err != nil {
		return err
	}
	for _, p := range pulls {
		if doomed(p.Head.Ref) && (p.Head.Repo == nil || p.Head.Repo.FullName == repository) {
			if err := k.Admin.call(ctx, nil, http.MethodDelete, fmt.Sprintf("%s/issues/%d", path, p.Number), nil, nil); err != nil && !isNotFound(err) {
				return fmt.Errorf("delete the pull request %d of %s: %w", p.Number, p.Head.Ref, err)
			}
			log.Printf("deleted the pull request %d of %s in %s, whose run is deleted", p.Number, p.Head.Ref, repository)
		}
	}
	// Without the rule of the run, the rule for all branches protects the branch.
	for _, r := range rules {
		if doomed(r.Name) {
			if err := k.Admin.call(ctx, nil, http.MethodDelete, path+"/branch_protections/"+url.PathEscape(r.Name), nil, nil); err != nil && !isNotFound(err) {
				return err
			}
		}
	}
	var gone []branch
	for _, b := range branches {
		if doomed(b.Name) {
			gone = append(gone, b)
		}
	}
	if len(gone) == 0 {
		return nil
	}
	// The presumed main has the commits of every change that ever stood in the row.
	// integrations makes it again, without those that are gone. It goes first: after a
	// crash, the branches that are left bring the next round here again.
	if at := slices.IndexFunc(branches, func(b branch) bool { return b.Name == candidate }); at >= 0 {
		gone = append([]branch{branches[at]}, gone...)
	}
	return k.exclusive(ctx, repository, func() error {
		pushers, err := k.allBranches(ctx, repository)
		if err != nil {
			return err
		}
		writers, err := k.writers(ctx, repository, pushers)
		if err != nil {
			return err
		}
		if len(writers) > 0 {
			return fmt.Errorf("%w: %s; %d branches wait", ErrWriters, strings.Join(writers, ", "), len(gone))
		}
		if err := k.Admin.call(ctx, nil, http.MethodDelete, path+"/branch_protections/"+url.PathEscape(everything), nil, nil); err != nil && !isNotFound(err) {
			return err
		}
		failed := []error{k.withoutRule(ctx, repository, gone)}
		// Also after an error or an ended context. If this fails too, Issue
		// and the next round put it back before anything else.
		failed = append(failed, k.restore(context.WithoutCancel(ctx), repository))
		return errors.Join(failed...)
	})
}

// withoutRule deletes the branches while the rule for all branches is away.
func (k *Keeper) withoutRule(ctx context.Context, repository string, gone []branch) error {
	if k.window != nil {
		k.window()
	}
	for _, b := range gone {
		err := k.Admin.call(ctx, nil, http.MethodDelete, "/repos/"+repository+"/branches/"+url.PathEscape(b.Name), nil, nil)
		if isNotFound(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("delete %s: %w", b.Name, err)
		}
		run, ok := runOf(b.Name)
		if !ok {
			log.Printf("deleted the branch %s in %s, because it can have commits of deleted runs", b.Name, repository)
			continue
		}
		log.Printf("deleted the branch %s in %s, whose run is deleted", b.Name, repository)
		// After the deletion: an entry for a branch that is still there would
		// be wrong, a missing one only incomplete. Not in the transaction of
		// the lock, which a failure later on would roll back.
		if err := k.Queries.RecordBranchDeleted(ctx, db.RecordBranchDeletedParams{
			RunID: pg.UUID(run), Branch: b.Name, Commit: b.Commit.ID, Repository: repository,
		}); err != nil {
			return err
		}
	}
	return nil
}

// deleted returns the runs of these branches that the database names as deleted.
func (k *Keeper) deleted(ctx context.Context, branches []string) (map[uuid.UUID]bool, error) {
	var ids []pgtype.UUID
	for _, name := range branches {
		if run, ok := runOf(name); ok {
			ids = append(ids, pg.UUID(run))
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := k.Queries.ListDeletedRuns(ctx, ids)
	found := map[uuid.UUID]bool{}
	for _, row := range rows {
		found[row.Bytes] = true
	}
	return found, err
}

// exclusive holds the lock of the branches of a repository during work. It
// ends with the transaction, also when the worker dies.
func (k *Keeper) exclusive(ctx context.Context, repository string, work func() error) error {
	if k.Pool == nil {
		return errors.New("the keeper of credentials has no pool for its lock")
	}
	tx, err := k.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := db.New(tx).LockStagingBranches(ctx, repository); err != nil {
		return err
	}
	if err := work(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// allBranches returns who may push to all branches, and puts the rule back
// first if a crash left it away.
func (k *Keeper) allBranches(ctx context.Context, repository string) ([]string, error) {
	var rule struct {
		Pushers []string `json:"push_whitelist_usernames"`
	}
	err := k.Admin.call(ctx, nil, http.MethodGet, "/repos/"+repository+"/branch_protections/"+url.PathEscape(everything), nil, &rule)
	if isNotFound(err) {
		log.Printf("the rule %s of %s is missing, probably after a crash while branches were deleted: put it back", everything, repository)
		if err := k.restore(ctx, repository); err != nil {
			return nil, err
		}
		err = k.Admin.call(ctx, nil, http.MethodGet, "/repos/"+repository+"/branch_protections/"+url.PathEscape(everything), nil, &rule)
	}
	return rule.Pushers, err
}

func (k *Keeper) restore(ctx context.Context, repository string) error {
	if err := (protection.Forgejo{URL: k.Admin.URL, Token: k.Admin.Token}).Apply(ctx, repository); err != nil {
		return fmt.Errorf("put the rule %s of %s back: %w", everything, repository, err)
	}
	return nil
}

// writers are the users whom the rule for all branches restrains and who can
// write to the repository: not administrators of Forgejo or of the repository,
// who can change the rules anyway, and not those on the list of the rule. Any
// way counts: as collaborator, through a team, or blocked, for a push that is
// under way.
func (k *Keeper) writers(ctx context.Context, repository string, pushers []string) ([]string, error) {
	var users []account
	if err := pages(ctx, k.Admin, "/admin/users?sort=oldest", func(page []account) { users = append(users, page...) }); err != nil {
		return nil, err
	}
	var found []string
	for _, u := range users {
		if u.Admin || slices.Contains(pushers, u.Login) {
			continue
		}
		var access struct{ Permission string }
		err := k.Admin.call(ctx, nil, http.MethodGet, "/repos/"+repository+"/collaborators/"+url.PathEscape(u.Login)+"/permission", nil, &access)
		if isNotFound(err) {
			continue // deleted in between
		}
		if err != nil {
			return nil, err
		}
		if access.Permission == "write" {
			found = append(found, u.Login)
		}
	}
	return found, nil
}

// pages reads a list of Forgejo page by page.
func pages[T any](ctx context.Context, f Forgejo, path string, add func([]T)) error {
	const limit = 50 // the most that Forgejo gives
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	for page := 1; ; page++ {
		var answer []T
		if err := f.call(ctx, nil, http.MethodGet, fmt.Sprintf("%s%slimit=%d&page=%d", path, separator, limit, page), nil, &answer); err != nil {
			return err
		}
		add(answer)
		if len(answer) < limit {
			return nil
		}
	}
}
