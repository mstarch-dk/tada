package promotion

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/backlog"
	"tada/internal/gen/db"
	"tada/internal/producthost"
)

// Pull requests of people that name or complete items of the backlog (ADR-0038).
// As in outcome.go, only a fixed pattern is read, and only from authors who may
// write. No other text of a pull request leaves this file.

// A line of its own, such as "Item: MR-12" or "Completes: MR-12".
var namesItem = regexp.MustCompile(`(?m)^(Item|Completes): ([A-Z][A-Z0-9]*-[0-9]{1,9}(?:\.[0-9]{1,9})*)[ \t]*$`)

type itemLine struct {
	Item      string
	Completes bool
}

// itemLines are the items that a pull request names. One that it also completes
// is there once.
func itemLines(body string) []itemLine {
	var found []itemLine
	for _, match := range namesItem.FindAllStringSubmatch(normal(body), -1) {
		line := itemLine{match[2], match[1] == "Completes"}
		if len(line.Item) > 60 { // as in the table item_numbers
			continue
		}
		i := slices.IndexFunc(found, func(l itemLine) bool { return l.Item == line.Item })
		switch {
		case i >= 0:
			found[i].Completes = found[i].Completes || line.Completes
		case len(found) < maxTargets:
			found = append(found, line)
		}
	}
	return found
}

// items reads the pull requests that were merged since the last look, and tells
// the backlog which items they name. Unlike watch, it does not wait for the first
// promotion of tada: it is for work without tada. It runs in the round of the
// keeper, under the lock of the repository.
func (k *Keeper) items(ctx context.Context, repository db.ListRepositoriesRow) error {
	q := db.New(k.Pool)
	b := backlog.Backlog{Pool: k.Pool, Service: "integrations"}
	waiting := b.CompleteWaiting(ctx, backlog.Tada(), repository.ID.Bytes)

	state, err := q.GetItemPullWatch(ctx, repository.ID)
	first := isNoRows(err)
	if err != nil && !first {
		return errors.Join(waiting, err)
	}
	if !first && time.Since(state.WatchedAt.Time) < cmp.Or(k.Items, 5*time.Minute) {
		return waiting
	}
	// GitHub gives the time of a merge in whole seconds.
	started := time.Now().Add(-time.Second)
	if !first {
		// The lists overlap, because a line counts only once.
		pulls, err := k.Host.MergedPulls(ctx, repository.ProductName, state.PullsUntil.Time.Add(-10*time.Minute), maxPages)
		if err != nil {
			return errors.Join(waiting, err)
		}
		var failed error
		// The oldest first, as they were merged.
		slices.SortFunc(pulls, func(a, b producthost.Pull) int { return a.MergedAt.Compare(*b.MergedAt) })
		for _, pull := range pulls {
			if pull.MergedAt.Before(state.Since.Time) {
				continue // from before tada looked
			}
			if err := k.pullItems(ctx, b, repository, pull); err != nil {
				failed = errors.Join(failed, fmt.Errorf("pull request %d: %w", pull.Number, err))
			}
		}
		if failed != nil {
			return errors.Join(waiting, failed) // the next round reads them again
		}
	}
	return errors.Join(waiting, q.SetItemPullWatch(ctx, db.SetItemPullWatchParams{
		RepositoryID: repository.ID, PullsUntil: pgtype.Timestamptz{Time: started, Valid: true},
	}))
}

func (k *Keeper) pullItems(ctx context.Context, b backlog.Backlog, repository db.ListRepositoriesRow, pull producthost.Pull) error {
	lines := itemLines(pull.Body)
	if len(lines) == 0 {
		return nil
	}
	known, err := db.New(k.Pool).ListItemPulls(ctx, db.ListItemPullsParams{RepositoryID: repository.ID, PullRequestNumber: pull.Number})
	if err != nil {
		return err
	}
	lines = slices.DeleteFunc(lines, func(l itemLine) bool {
		return slices.Contains(known, db.ListItemPullsRow{ItemNumber: l.Item, Completes: l.Completes})
	})
	if len(lines) == 0 {
		return nil
	}
	author := pull.Author.Login
	if !k.Host.ValidLogin(author) {
		author = ""
	}
	can, err := k.Host.CanWrite(ctx, repository.ProductName, author)
	if err != nil {
		return err
	}
	for _, line := range lines {
		if err := b.RecordPull(ctx, backlog.Tada(), repository.ID.Bytes, backlog.MergedPull{
			Number: pull.Number, Address: k.Host.PullAddress(repository.ProductName, pull.Number), Author: author, CanWrite: can,
			MergedAt: *pull.MergedAt, Item: line.Item, Completes: line.Completes,
		}); err != nil {
			return err
		}
	}
	return nil
}
