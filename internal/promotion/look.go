package promotion

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/producthost"
)

// Whether a repository may work without an approval in tada (ADR-0040). Only this
// service has a credential for the host, so it looks at the conditions again and
// again and stores what it saw. internal/runcontrol decides with that.

// mostObstacles and the length of one: more only hides what matters.
const mostObstacles, obstacleText = 20, 400

// look stores what forbids unattended work in a repository. It never stops a
// round: if it fails, the last look becomes too old and the permission does not
// count any more.
func (k *Keeper) look(ctx context.Context, repository db.ListRepositoriesRow, clone *gitclone.Clone) {
	q := db.New(k.Pool)
	since := pgtype.Timestamptz{Time: time.Now().Add(-cmp.Or(k.Look, 5*time.Minute)), Valid: true}
	if recent, err := q.HasProductLookSince(ctx, db.HasProductLookSinceParams{RepositoryID: repository.ID, Since: since}); err != nil || recent {
		if err != nil {
			log.Printf("conditions of %s: %v", repository.ProductName, err)
		}
		return
	}
	// From before the first question, so that a change meanwhile is seen again.
	seen := db.SetProductLookParams{RepositoryID: repository.ID, LookedAt: pgtype.Timestamptz{Time: time.Now(), Valid: true}}
	err := k.conditions(ctx, repository.ProductName, clone, &seen)
	if err != nil {
		log.Printf("conditions of %s: %v", repository.ProductName, err)
		// The error can have a text of the host, which is not for everybody.
		err = q.SetProductLookFailed(ctx, db.SetProductLookFailedParams{RepositoryID: repository.ID, Failure: lookFailure(k.Host, err)})
	} else {
		err = k.seen(ctx, seen)
	}
	if err != nil {
		log.Printf("conditions of %s: %v", repository.ProductName, err)
	}
}

func lookFailure(host producthost.Host, err error) string {
	if status, ok := errors.AsType[*producthost.StatusError](err); ok {
		return fmt.Sprintf("%s answered with the status %d", host.Title(), status.Status)
	}
	return "it could not read everything; the log of integrations says why"
}

// seen stores a look, with an event if it changes what a permission is worth.
func (k *Keeper) seen(ctx context.Context, look db.SetProductLookParams) error {
	return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.SetProductLook(ctx, look)
		if err != nil || !row.Allowed || slices.Equal(row.Before, look.Obstacles) {
			return err
		}
		return event(ctx, q, db.GetChangeRow{RepositoryID: look.RepositoryID}, "unattended.conditions_changed", map[string]any{"obstacles": look.Obstacles})
	})
}

// conditions fills in what the host says now.
func (k *Keeper) conditions(ctx context.Context, product string, clone *gitclone.Clone, look *db.SetProductLookParams) error {
	look.Obstacles = []string{}
	found, err := k.Host.Conditions(ctx, product, clone)
	if err != nil {
		return err
	}
	look.Private = found.Private
	look.RulesChangedAt = pgtype.Timestamptz{Time: found.RulesChanged, Valid: !found.RulesChanged.IsZero()}
	for _, obstacle := range found.Obstacles[:min(len(found.Obstacles), mostObstacles)] {
		look.Obstacles = append(look.Obstacles, shorten(obstacle, obstacleText))
	}
	return nil
}
