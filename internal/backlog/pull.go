package backlog

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// MergedPull is a line of a merged pull request that names an item. It has no
// other text of the pull request.
type MergedPull struct {
	Number   int32
	Address  string // made by tada, and never taken from the pull request
	Author   string // empty: not known, so without write access
	CanWrite bool   // GitHub says that the author may push to the repository
	MergedAt time.Time

	Item      string // such as MR-12
	Completes bool   // or only names it
}

// What a line did, in item_pulls.
const (
	pullLinked    = "linked"
	pullCompleted = "completed"
	pullWaits     = "waits"
	pullDeclined  = "declined"
	pullNoItem    = "no_item"
	pullNoAccess  = "no_write_access"
)

// RecordPull links a merged pull request to the item that it names, and makes
// the item done if it says so. Each line counts once: later calls change
// nothing, also after a person has opened the item again.
func (b Backlog) RecordPull(ctx context.Context, a Actor, repository uuid.UUID, p MergedPull) error {
	if a.kind != tada {
		return refuse(ErrForbidden, "only tada records merged pull requests, and this is %s", a.what())
	}
	return b.write(ctx, a, repository, func(q *db.Queries, _ db.Backlog) error {
		result, item := pullNoAccess, pgtype.UUID{}
		if p.CanWrite && p.Author != "" {
			var err error
			switch item, err = byNumber(ctx, q, pg.UUID(repository), p.Item); {
			case errors.Is(err, ErrNotFound):
				result = pullNoItem
			case err != nil:
				return err
			case p.Completes:
				result = pullWaits // until complete says something else
			default:
				result = pullLinked
			}
		}
		count, err := q.AddItemPull(ctx, db.AddItemPullParams{
			RepositoryID: pg.UUID(repository), PullRequestNumber: p.Number, ItemNumber: p.Item, Completes: p.Completes,
			Author: pg.Text(p.Author), MergedAt: pgtype.Timestamptz{Time: p.MergedAt, Valid: true}, Result: result,
		})
		if err != nil || count == 0 || !item.Valid {
			return err
		}
		now, err := q.LockItem(ctx, item)
		if err != nil {
			return err
		}
		if !slices.Contains(now.References, p.Address) {
			if err := b.edit(ctx, q, a, now, Change{References: List{Add: []string{p.Address}}}); err != nil {
				return err
			}
		}
		if !p.Completes {
			return nil
		}
		return b.complete(ctx, q, a, item, p.Number, p.Item, p.Author)
	})
}

// CompleteWaiting makes the items done that a merged pull request completes, and
// that tada worked on at that time.
func (b Backlog) CompleteWaiting(ctx context.Context, a Actor, repository uuid.UUID) error {
	if a.kind != tada {
		return refuse(ErrForbidden, "only tada records merged pull requests, and this is %s", a.what())
	}
	if rows, err := db.New(b.Pool).ListWaitingItemPulls(ctx, pg.UUID(repository)); err != nil || len(rows) == 0 {
		return err // most of the time, without a lock
	}
	return b.write(ctx, a, repository, func(q *db.Queries, _ db.Backlog) error {
		rows, err := q.ListWaitingItemPulls(ctx, pg.UUID(repository))
		if err != nil {
			return err
		}
		for _, row := range rows {
			item, err := byNumber(ctx, q, pg.UUID(repository), row.ItemNumber)
			if errors.Is(err, ErrNotFound) { // deleted meanwhile
				err = q.SetItemPullResult(ctx, db.SetItemPullResultParams{
					RepositoryID: pg.UUID(repository), PullRequestNumber: row.PullRequestNumber, ItemNumber: row.ItemNumber, Result: pullNoItem,
				})
			} else if err == nil {
				err = b.complete(ctx, q, a, item, row.PullRequestNumber, row.ItemNumber, row.Author.String)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// complete makes an item done because of a merge, and keeps the result.
func (b Backlog) complete(ctx context.Context, q *db.Queries, a Actor, id pgtype.UUID, pull int32, number, author string) error {
	item, err := q.LockItem(ctx, id)
	if err != nil {
		return err
	}
	result := pullCompleted
	switch item.State {
	case Done:
	case Declined:
		result = pullDeclined // a person decided that, and must take it back
	case InProgress:
		// The change of a run would be left without its item.
		busy := true
		if item.TakenBy.Valid {
			holder, err := q.GetActor(ctx, item.TakenBy)
			if err != nil {
				return err
			}
			busy = holder.Kind == tada || holder.Kind == run
		}
		if busy {
			return nil // it waits
		}
	}
	if result == pullCompleted && item.State != Done {
		done := Done
		// Force: whoever merged it has decided. Open criteria stay open to see.
		if err := b.edit(ctx, q, a, item, Change{State: &done, Force: true}); err != nil {
			return err
		}
		if err := b.audit(ctx, q, a, "work_item.completed", item.RepositoryID, item.ID, map[string]any{"number": number, "pull_request": pull, "author": author}); err != nil {
			return err
		}
	}
	return q.SetItemPullResult(ctx, db.SetItemPullResultParams{RepositoryID: item.RepositoryID, PullRequestNumber: pull, ItemNumber: number, Result: result})
}
