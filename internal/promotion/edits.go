package promotion

import (
	"context"
	"errors"
	"log"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/runcreds"
)

// edits records for each merged change whether somebody changed its code between
// the approval and the merge (TASK-21.25). It belongs to the look at the product,
// and not to the promotion: a problem here must not hold back a merge. What
// cannot be compared stays unknown, and the next look tries it again.
func (k *Keeper) edits(ctx context.Context, repository db.ListRepositoriesRow, clone *gitclone.Clone) error {
	merges, err := db.New(k.Pool).ListMergesToCompare(ctx, repository.ID)
	if err != nil {
		return err
	}
	for _, merge := range merges {
		run := uuid.UUID(merge.RunID.Bytes)
		edited, err := k.edited(ctx, repository, clone, merge)
		if err != nil {
			log.Printf("outcome: nobody knows whether a person changed the code of run %s: %v", run, err)
			continue
		}
		err = pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
			q := db.New(tx)
			count, err := q.SetCodeEdited(ctx, db.SetCodeEditedParams{PromotionID: merge.ID, CodeEdited: edited})
			if err != nil || count == 0 {
				return err
			}
			_, err = outcomeEvent(ctx, q, merge.RunID, repository.ID, "promotion.compared", map[string]any{"code_edited": edited})
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// edited compares what the merge put on main with what the approved change alone
// gives on the same main. So it does not matter how the branch looked or how it
// was merged: "Update branch" brings in main, which is on both sides, and a
// commit of a person is only on one.
func (k *Keeper) edited(ctx context.Context, repository db.ListRepositoriesRow, clone *gitclone.Clone, merge db.ListMergesToCompareRow) (bool, error) {
	if len(merge.MergeCommits) == 0 || merge.BaseCommit == "" {
		return false, errors.New("its commits are not known")
	}
	result, err := clone.Read(ctx, merge.MergeCommits[len(merge.MergeCommits)-1])
	if err != nil {
		return false, err
	}
	before, err := mainBefore(ctx, clone, merge, result)
	if err != nil {
		return false, err
	}
	if !has(ctx, clone, merge.StagingCommit) {
		if _, err := clone.Fetch(ctx, k.staging(repository, runcreds.Branch(merge.RunID.Bytes)), "refs/sync/run"); err != nil {
			return false, err
		}
	}
	// A change from before 2026-12-25 can stand on others that were not merged.
	if holds, err := clone.IsAncestor(ctx, merge.BaseCommit, before); err != nil {
		return false, err
	} else if !holds {
		return false, errors.New("the change was not made on the main of the product")
	}
	tree, conflicts, err := clone.Merge(ctx, merge.BaseCommit, before, merge.StagingCommit)
	if err != nil {
		return false, err
	}
	// With a conflict, somebody had to decide what the code is.
	return len(conflicts) > 0 || tree != result.Tree, nil
}

// mainBefore returns the commit of main just before the merge of a change. It is
// not always the first parent: whoever updates the branch and then moves main
// forward to it leaves tada's commit there.
func mainBefore(ctx context.Context, clone *gitclone.Clone, merge db.ListMergesToCompareRow, result gitclone.Commit) (string, error) {
	// tada's commit, if it came to main as it was: the approved tree on its base.
	out, err := clone.Run(ctx, "log", "--max-count=10000", "--format=%H %T %P", "--end-of-options", result.Hash, "^"+merge.BaseCommit)
	if err != nil {
		return "", err
	}
	ours := ""
	for line := range strings.Lines(out) {
		if hash, about, _ := strings.Cut(strings.TrimSpace(line), " "); about == merge.TreeHash+" "+merge.BaseCommit {
			ours = hash
		}
	}
	at := result
	if len(result.Parents) == 1 { // after a rebase, the change can be several commits
		if at, err = clone.Read(ctx, merge.MergeCommits[0]); err != nil {
			return "", err
		}
	}
	for range maxCommits {
		if len(at.Parents) == 0 {
			break
		}
		for _, parent := range at.Parents {
			if ours == "" {
				return parent, nil
			}
			if holds, err := clone.IsAncestor(ctx, ours, parent); err != nil {
				return "", err
			} else if !holds {
				return parent, nil
			}
		}
		if at, err = clone.Read(ctx, at.Parents[0]); err != nil {
			return "", err
		}
	}
	return "", errors.New("the main of before the merge was not found")
}
