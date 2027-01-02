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
	"tada/internal/runcontrol"
)

// Whether tada may deliver anything to a repository (ADR-0054), and whether that may
// be without an approval in tada (ADR-0040). Only this service has a credential for
// the host, so it looks at the conditions again and again and stores what it saw.
// refused decides with that about the first, and internal/runcontrol about the second.

// mostObstacles and the length of one: more only hides what matters.
const mostObstacles, obstacleText = 20, 400

// look stores what forbids work in a repository, or work without an approval. It
// never stops a round: if it fails, nothing new goes to the product until one has
// seen everything again, and the permission ends to count when the last one is too old.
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

// seen stores a look, with an event if it changes whether tada may deliver anything,
// or what a permission is worth.
func (k *Keeper) seen(ctx context.Context, look db.SetProductLookParams) error {
	return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		row, err := q.SetProductLook(ctx, look)
		if err != nil {
			return err
		}
		if !slices.Equal(row.RefusedBefore, look.Refusals) {
			if err := event(ctx, q, db.GetChangeRow{RepositoryID: look.RepositoryID}, "repository.minimum_changed", map[string]any{"refusals": look.Refusals}); err != nil {
				return err
			}
		}
		if !row.Allowed || slices.Equal(row.Before, look.Obstacles) {
			return nil
		}
		return event(ctx, q, db.GetChangeRow{RepositoryID: look.RepositoryID}, "unattended.conditions_changed", map[string]any{"obstacles": look.Obstacles})
	})
}

// conditions fills in what the host says now.
func (k *Keeper) conditions(ctx context.Context, product string, clone *gitclone.Clone, look *db.SetProductLookParams) error {
	found, err := k.Host.Conditions(ctx, product, clone)
	if err != nil {
		return err
	}
	look.Private = found.Private
	look.RulesChangedAt = pgtype.Timestamptz{Time: found.RulesChanged, Valid: !found.RulesChanged.IsZero()}
	verdict := found.Judge()
	look.Refusals, look.Obstacles, look.Lacks = few(verdict.Refused), few(verdict.Approval), few(verdict.Shown)
	return nil
}

// few is never nil, because the columns take no NULL for "nothing".
func few(all []string) []string {
	kept := []string{}
	for _, one := range all[:min(len(all), mostObstacles)] {
		kept = append(kept, shorten(one, obstacleText))
	}
	return kept
}

// refused says why tada puts nothing on a product now, also not what a person has
// approved: its account could merge, push to main or push tags there, or nobody can
// see that it could not. Nothing: it may.
func (k *Keeper) refused(ctx context.Context, repository db.ListRepositoriesRow) ([]string, error) {
	since := pgtype.Timestamptz{Time: time.Now().Add(-runcontrol.LookAge), Valid: true}
	minimum, err := db.New(k.Pool).GetMinimum(ctx, db.GetMinimumParams{RepositoryID: repository.ID, Since: since})
	switch {
	case err != nil && !isNoRows(err):
		return nil, err
	case err != nil || !minimum.Known:
		return append(minimum.Refusals, "tada cannot see now whether its account could merge, push to main or push tags"), nil
	}
	return minimum.Refusals, nil
}
