// Package stagingsync keeps staging on Forgejo in step with the product on
// GitHub (ADR-0010). The bug-fix flow uses AddTested, and the service
// integrations the rest (internal/promotion).
//
// Staging is always the product's main plus the changes that wait for their
// promotion, one commit for each. Forgejo refuses a force push, so a reset is a
// new commit on top of the old staging:
//
//	old staging ──────────── reset ── change A ── change B   staging/main
//	                        ╱
//	product's main ────────●
//
// The reset has the tree of the product, and the product's commit as its last
// parent. Nothing is lost from the history, and the list of waiting changes can
// be read from it. docs/architecture/promotion.md has the picture, and
// docs/runbooks/repair-staging.md says what to do when the branch is damaged.
package stagingsync

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"tada/internal/gitclone"
)

var (
	// ErrNoBranch: the branch does not exist. For staging, this is damage,
	// unless the repository is new.
	ErrNoBranch = gitclone.ErrNoBranch
	// ErrDamaged: staging contains something that this package did not write.
	ErrDamaged = errors.New("staging is damaged")
	// ErrProductRewritten: the product's main no longer contains the commit
	// that staging was made from. A person must say what is right.
	ErrProductRewritten = errors.New("the history of the product was rewritten")
	// ErrStale: the tree that was tested is not the tree to promote.
	ErrStale = errors.New("gate results are stale")
	// ErrNotFirst: another change is before this one in staging.
	ErrNotFirst = errors.New("another change must be promoted first")
	// ErrMoved: a branch kept changing while we worked.
	ErrMoved = errors.New("a branch moved at every attempt")
)

// The messages are the format of staging's history. A change has only its id
// and no text of an agent, which could imitate another message.
const (
	resetMessage  = "Staging: reset to the product"
	repairMessage = "Staging: repair"
	changePrefix  = "Staging: change "
	attempts      = 5
)

var validID = regexp.MustCompile(`^[0-9a-z][0-9a-z-]{0,63}$`)

// State is the state of the pull request that promotes a change.
type State int

const (
	Waiting State = iota // no pull request yet, or still open
	Merged               // MergeCommit is on the product's main
	Closed               // closed without a merge
)

// Promotion is what the product says about a change. Only the product knows
// this: after a squash or a rebase, no hash shows that a change arrived.
type Promotion struct {
	State       State
	MergeCommit string // the last commit that the merge put on main
}

// Lookup asks the product for the current state of a change.
type Lookup func(ctx context.Context, id string) (Promotion, error)

// Change is a change in staging. Gate results belong to its Tree.
type Change struct {
	ID     string
	Commit string
	Tree   string
}

// Staging is the state of the branch.
type Staging struct {
	Tip     string
	Product string // the commit of the product below the changes
	Changes []Change
}

// Conflict is a change that no longer fits. It has left staging, and a person
// decides. Branch is on staging: its first parent is our side with the product,
// its second parent is the change, and its files have markers.
type Conflict struct {
	ID      string
	Branch  string
	Commit  string
	Ours    string
	Theirs  string
	Product string
	Files   []string
}

// Result says what a synchronisation did.
type Result struct {
	Before, After Staging
	Merged        []Change   // promoted; Tree is the one that was in staging
	Closed        []Change   // left staging, because their pull request was closed
	Empty         []Change   // left staging, because the product already has the same
	Conflicts     []Conflict // left staging, for a person
}

// Remote is one branch of a repository on a git host.
type Remote = gitclone.Remote

// Syncer works on one repository.
type Syncer struct {
	git     *gitclone.Clone
	staging Remote
	product Remote
	pushing func() // for tests: runs just before a push
}

// Open prepares a clone in dir, which must be ours alone. It can be deleted at
// any time, because it holds nothing that the two hosts do not have.
func Open(ctx context.Context, dir string, staging, product Remote) (*Syncer, error) {
	g, err := gitclone.Open(ctx, dir, staging, product)
	if err != nil {
		return nil, err
	}
	return &Syncer{git: g, staging: staging, product: product, pushing: func() {}}, nil
}

// Create makes the staging branch of a new repository. It fails if the branch
// exists.
func (s *Syncer) Create(ctx context.Context) (Staging, error) {
	tip, err := s.git.Fetch(ctx, s.product, "refs/sync/product")
	if err != nil {
		return Staging{}, err
	}
	reset, err := s.reset(ctx, tip)
	if err != nil {
		return Staging{}, err
	}
	if err := s.push(ctx, reset+":"+s.staging.Ref()); err != nil {
		return Staging{}, err
	}
	return s.history(ctx, reset)
}

// Read returns the current state of staging.
func (s *Syncer) Read(ctx context.Context) (Staging, error) {
	tip, err := s.git.Fetch(ctx, s.staging, "refs/sync/staging")
	if err != nil {
		return Staging{}, err
	}
	return s.history(ctx, tip)
}

// Add puts the difference between base and head of a run's branch on top of
// staging, as one commit. A conflict changes nothing and returns its files.
func (s *Syncer) Add(ctx context.Context, id, branch, base string) (Change, []string, error) {
	return s.add(ctx, id, branch, base, "")
}

// AddTested is Add for a change whose gates passed for tree. If staging would
// get another tree, because another change was faster, it changes nothing and
// returns ErrStale. It can be repeated: a change that is in staging already with
// this tree is returned.
func (s *Syncer) AddTested(ctx context.Context, id, branch, base, tree string) (Change, []string, error) {
	if tree == "" {
		return Change{}, nil, errors.New("which tree was tested?")
	}
	return s.add(ctx, id, branch, base, tree)
}

func (s *Syncer) add(ctx context.Context, id, branch, base, tested string) (Change, []string, error) {
	if !validID.MatchString(id) {
		return Change{}, nil, fmt.Errorf("%q is not a valid id of a change", id)
	}
	for range attempts {
		now, err := s.Read(ctx)
		if err != nil {
			return Change{}, nil, err
		}
		if at := slices.IndexFunc(now.Changes, func(c Change) bool { return c.ID == id }); at >= 0 {
			if tested != "" && now.Changes[at].Tree == tested {
				return now.Changes[at], nil, nil
			}
			return Change{}, nil, fmt.Errorf("change %s is in staging already", id)
		}
		from := s.staging
		from.Branch = branch
		head, err := s.git.Fetch(ctx, from, "refs/sync/run")
		if err != nil {
			return Change{}, nil, err
		}
		tree, files, err := s.git.Merge(ctx, base, now.Tip, head)
		if err != nil || len(files) > 0 {
			return Change{}, files, err
		}
		if tested != "" && tree != tested {
			return Change{}, nil, fmt.Errorf("%w: staging would get tree %s, not %s", ErrStale, tree, tested)
		}
		last, err := s.git.Read(ctx, head)
		if err != nil {
			return Change{}, nil, err
		}
		hash, err := s.git.Write(ctx, tree, changePrefix+id, last.Date, last.Author, now.Tip)
		if err != nil {
			return Change{}, nil, err
		}
		moved, err := s.publish(ctx, now.Tip, hash+":"+s.staging.Ref())
		if err != nil {
			return Change{}, nil, err
		}
		if !moved {
			return Change{ID: id, Commit: hash, Tree: tree}, nil, nil
		}
	}
	return Change{}, nil, ErrMoved
}

// Sync brings the product's main to staging and replays what is not promoted
// yet. It changes nothing if both are in step. Everything is published in one
// push, so staging is never half done, and repeating it is safe.
//
// A caller that stopped between the push and the answer gets an empty Result at
// the repeat. It must therefore compare After.Changes with its own list: what is
// missing has left staging, and a branch conflict/<id>/ says that it did not fit.
func (s *Syncer) Sync(ctx context.Context, lookup Lookup) (Result, error) {
	for range attempts {
		result, done, err := s.try(ctx, lookup)
		if err != nil || done {
			return result, err
		}
	}
	return Result{}, ErrMoved
}

// try returns false if one of the branches moved and it must start again.
func (s *Syncer) try(ctx context.Context, lookup Lookup) (Result, bool, error) {
	before, err := s.Read(ctx)
	if err != nil {
		return Result{}, false, err
	}
	// The product comes before the pull requests: a merge in between is then
	// noticed, because its commit is missing here.
	product, err := s.git.Fetch(ctx, s.product, "refs/sync/product")
	if err != nil {
		return Result{}, false, err
	}
	if kept, err := s.git.IsAncestor(ctx, before.Product, product); err != nil {
		return Result{}, false, err
	} else if !kept {
		return Result{}, false, fmt.Errorf("%w: %s is not in %s", ErrProductRewritten, before.Product, product)
	}

	result := Result{Before: before, After: before}
	waiting := map[string]bool{}
	for _, change := range before.Changes {
		promotion, err := lookup(ctx, change.ID)
		if err != nil {
			return Result{}, false, err
		}
		switch promotion.State {
		case Waiting:
			waiting[change.ID] = true
		case Closed:
			result.Closed = append(result.Closed, change)
		case Merged:
			arrived, err := s.contains(ctx, product, promotion.MergeCommit)
			if err != nil || !arrived {
				return Result{}, false, err
			}
			result.Merged = append(result.Merged, change)
		default:
			return Result{}, false, fmt.Errorf("change %s: unknown state %d", change.ID, promotion.State)
		}
	}
	if product == before.Product && len(waiting) == len(before.Changes) {
		return result, true, nil
	}

	tip, err := s.reset(ctx, product, before.Tip)
	if err != nil {
		return Result{}, false, err
	}
	var refs []string
	for _, change := range before.Changes {
		if !waiting[change.ID] {
			continue
		}
		next, conflict, err := s.replay(ctx, change, tip, product)
		switch {
		case err != nil:
			return Result{}, false, err
		case conflict != nil:
			result.Conflicts = append(result.Conflicts, *conflict)
			refs = append(refs, conflict.Commit+":refs/heads/"+conflict.Branch)
		case next == tip:
			result.Empty = append(result.Empty, change)
		}
		tip = next
	}
	moved, err := s.publish(ctx, before.Tip, append(refs, tip+":"+s.staging.Ref())...)
	if err != nil || moved {
		return Result{}, false, err
	}
	result.After, err = s.history(ctx, tip)
	return result, true, err
}

// replay puts one change on a new tip. The tip stays the same if the change has
// no effect there or does not fit.
func (s *Syncer) replay(ctx context.Context, change Change, tip, product string) (string, *Conflict, error) {
	below, err := s.git.Read(ctx, tip)
	if err != nil {
		return "", nil, err
	}
	old, err := s.git.Read(ctx, change.Commit)
	if err != nil {
		return "", nil, err
	}
	tree, files, err := s.git.Merge(ctx, old.Parents[0], tip, change.Commit)
	if err != nil {
		return "", nil, err
	}
	if len(files) > 0 {
		hash, err := s.git.Write(ctx, tree, conflictMessage(change.ID, files), below.Date, old.Author, tip, change.Commit)
		return tip, &Conflict{
			ID: change.ID, Branch: "conflict/" + change.ID + "/" + tip[:12], Commit: hash,
			Ours: tip, Theirs: change.Commit, Product: product, Files: files,
		}, err
	}
	if tree == below.Tree {
		return tip, nil, nil
	}
	hash, err := s.git.Write(ctx, tree, changePrefix+change.ID, below.Date, old.Author, tip)
	return hash, nil, err
}

func conflictMessage(id string, files []string) string {
	return fmt.Sprintf(`Conflict: change %s does not fit on the product

First parent: staging with the current product, without this change.
Second parent: the change as it was. The files below have markers.

%q
`, id, files)
}

// Ready tells, just before a promotion, whether tree is still what would reach
// the product. It asks both hosts and does not rely on the last Sync.
//
// Only the first change can be promoted. The tree of a later one also contains
// the changes before it, so nobody tested it on its own.
func (s *Syncer) Ready(ctx context.Context, id, tree string) (Change, error) {
	now, err := s.ready(ctx, id, tree)
	if err != nil {
		return Change{}, err
	}
	return now.Changes[0], nil
}

func (s *Syncer) ready(ctx context.Context, id, tree string) (Staging, error) {
	now, err := s.Read(ctx)
	if err != nil {
		return Staging{}, err
	}
	product, err := s.git.Fetch(ctx, s.product, "refs/sync/product")
	if err != nil {
		return Staging{}, err
	}
	if product != now.Product {
		return Staging{}, fmt.Errorf("%w: the product moved from %s to %s", ErrStale, now.Product, product)
	}
	at := slices.IndexFunc(now.Changes, func(c Change) bool { return c.ID == id })
	switch {
	case at < 0:
		return Staging{}, fmt.Errorf("%w: change %s is not in staging", ErrStale, id)
	case now.Changes[at].Tree != tree:
		return Staging{}, fmt.Errorf("%w: change %s has tree %s, not %s", ErrStale, id, now.Changes[at].Tree, tree)
	case at > 0:
		return Staging{}, fmt.Errorf("%w: %s", ErrNotFirst, now.Changes[0].ID)
	}
	return now, nil
}

// Prepare makes the commit that promotes a change: exactly this tree, on top of
// the product. It checks what Ready checks, and publishes nothing. The same
// change on the same product always gives the same commit.
func (s *Syncer) Prepare(ctx context.Context, id, tree, message string) (gitclone.Commit, error) {
	now, err := s.ready(ctx, id, tree)
	if err != nil {
		return gitclone.Commit{}, err
	}
	change, err := s.git.Read(ctx, now.Changes[0].Commit)
	if err != nil {
		return gitclone.Commit{}, err
	}
	hash, err := s.git.Write(ctx, tree, message, change.Date, change.Date, now.Product)
	if err != nil {
		return gitclone.Commit{}, err
	}
	return s.git.Read(ctx, hash)
}

// Clone is where Prepare leaves its commit.
func (s *Syncer) Clone() *gitclone.Clone { return s.git }

// history reads the state of staging from its commits, and refuses everything
// that this package did not write.
func (s *Syncer) history(ctx context.Context, tip string) (Staging, error) {
	damaged := func(c gitclone.Commit, why string) (Staging, error) {
		return Staging{}, fmt.Errorf("%w: commit %s %s", ErrDamaged, c.Hash, why)
	}
	state := Staging{Tip: tip}
	seen := map[string]bool{}
	for next := tip; ; {
		c, err := s.git.Read(ctx, next)
		if err != nil {
			return Staging{}, err
		}
		id, isChange := strings.CutPrefix(c.Message, changePrefix)
		switch {
		case isChange:
			if len(c.Parents) != 1 || !validID.MatchString(id) || seen[id] {
				return damaged(c, "is not a valid change")
			}
			seen[id] = true
			state.Changes = append(state.Changes, Change{ID: id, Commit: c.Hash, Tree: c.Tree})
			next = c.Parents[0]
		case c.Message == resetMessage || c.Message == repairMessage:
			// Both take the tree of their last parent.
			if len(c.Parents) == 0 {
				return damaged(c, "has no parent")
			}
			source, err := s.git.Read(ctx, c.Parents[len(c.Parents)-1])
			if err != nil {
				return Staging{}, err
			}
			if source.Tree != c.Tree {
				return damaged(c, "does not have the tree of "+source.Hash)
			}
			if c.Message == resetMessage {
				state.Product = source.Hash
				slices.Reverse(state.Changes)
				return state, nil
			}
			next = source.Hash
		default:
			return damaged(c, "was not made by the synchronisation")
		}
	}
}

func (s *Syncer) reset(ctx context.Context, product string, old ...string) (string, error) {
	source, err := s.git.Read(ctx, product)
	if err != nil {
		return "", err
	}
	return s.git.Write(ctx, source.Tree, resetMessage, source.Date, source.Date, append(old, product)...)
}

// contains tells if a commit is in the history of tip. A commit that we do not
// have is not.
func (s *Syncer) contains(ctx context.Context, tip, hash string) (bool, error) {
	if hash == "" {
		return false, errors.New("a merged change has no merge commit")
	}
	known, err := s.git.Is(ctx, "cat-file", "-e", hash)
	if err != nil {
		var failed *gitclone.Error
		if errors.As(err, &failed) { // 128 for a hash that is not here
			return false, nil
		}
		return false, err
	}
	if !known {
		return false, nil
	}
	return s.git.IsAncestor(ctx, hash, tip)
}

// publish pushes everything or nothing. It returns true if staging is no longer
// at the commit that we started from.
func (s *Syncer) publish(ctx context.Context, from string, refs ...string) (moved bool, err error) {
	s.pushing()
	pushed := s.push(ctx, refs...)
	if pushed == nil {
		return false, nil
	}
	now, err := s.git.Fetch(ctx, s.staging, "refs/sync/staging")
	if err != nil {
		return false, errors.Join(pushed, err)
	}
	if now == from {
		return false, pushed // refused for another reason
	}
	return true, nil
}

// push never forces.
func (s *Syncer) push(ctx context.Context, refs ...string) error {
	_, err := s.git.Run(ctx, append([]string{"push", "--quiet", "--atomic", "--", s.staging.URL}, refs...)...)
	return err
}
