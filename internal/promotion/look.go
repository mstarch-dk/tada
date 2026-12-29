package promotion

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/environment"
	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/protection"
)

// Whether a repository may work without an approval in tada (ADR-0040). Only this
// service has a credential for GitHub, so it looks at the conditions again and
// again and stores what it saw. internal/runcontrol decides with that.

const (
	// branches is what the name of each branch that tada pushes begins with.
	branches = environment.Branches
	// workflowSize is more than any workflow needs.
	workflowSize = 1 << 20
	// mostObstacles and the length of one: more only hides what matters.
	mostObstacles, obstacleText = 20, 400
)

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
		// The error can have a text of GitHub, which is not for everybody.
		err = q.SetProductLookFailed(ctx, db.SetProductLookFailedParams{RepositoryID: repository.ID, Failure: lookFailure(err)})
	} else {
		err = k.seen(ctx, seen)
	}
	if err != nil {
		log.Printf("conditions of %s: %v", repository.ProductName, err)
	}
}

func lookFailure(err error) string {
	if status, ok := errors.AsType[*StatusError](err); ok {
		return fmt.Sprintf("GitHub answered with the status %d", status.Status)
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

// conditions fills in what GitHub says now.
func (k *Keeper) conditions(ctx context.Context, product string, clone *gitclone.Clone, look *db.SetProductLookParams) error {
	look.Obstacles = []string{}
	obstacle := func(format string, args ...any) {
		if len(look.Obstacles) < mostObstacles {
			look.Obstacles = append(look.Obstacles, shorten(fmt.Sprintf(format, args...), obstacleText))
		}
	}
	if k.GitHub.standIn() {
		obstacle("the product is on a stand-in for GitHub, which has no rules that hold back tada")
		return nil
	}

	about, err := k.GitHub.About(ctx, product)
	if err != nil {
		return err
	}
	look.Private = about.Private && about.Visibility != "internal"
	if about.DefaultBranch != "main" { // the rules are for the default branch
		obstacle("its default branch is %s and not main", about.DefaultBranch)
	}

	if err := k.rules(ctx, product, look, obstacle); err != nil {
		return err
	}
	return k.workflows(ctx, product, clone, obstacle)
}

// rules looks whether the app of tada cannot merge or push a tag (ADR-0025).
func (k *Keeper) rules(ctx context.Context, product string, look *db.SetProductLookParams, obstacle func(string, ...any)) error {
	products, err := protection.Products()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(products, func(p protection.Product) bool { return strings.EqualFold(p.Repository, product) })
	if i < 0 {
		obstacle("it has no file in definitions/products, so tada does not know which checks main must have")
		return nil
	}
	token, err := k.GitHub.Tokens.Token(ctx, product)
	if err != nil {
		return err
	}
	state, err := protection.GitHub{API: k.GitHub.API, Token: token}.Check(ctx, products[i])
	if err != nil {
		return err
	}
	for _, d := range state.Differences {
		obstacle("the rules at GitHub are not complete: %s", d.What)
	}
	for _, name := range state.Exempt {
		obstacle("the app of tada has an exception from the ruleset %q", name)
	}
	for _, changed := range state.Changed {
		if !look.RulesChangedAt.Valid || changed.After(look.RulesChangedAt.Time) {
			look.RulesChangedAt = pgtype.Timestamptz{Time: changed, Valid: true}
		}
	}
	return nil
}

// workflows looks at what the code of an agent could reach in GitHub Actions. A
// branch of tada has the workflows of main: they are protected paths, and the app
// has no right to push others.
func (k *Keeper) workflows(ctx context.Context, product string, clone *gitclone.Clone, obstacle func(string, ...any)) error {
	remote, err := k.GitHub.Remote(ctx, product, "main")
	if err != nil {
		return err
	}
	main, err := clone.Fetch(ctx, remote, "refs/sync/look")
	if err != nil {
		return err
	}
	files, err := clone.List(ctx, main)
	if err != nil {
		return err
	}
	for _, file := range files {
		if ext := path.Ext(file.Path); path.Dir(file.Path) != ".github/workflows" || ext != ".yml" && ext != ".yaml" {
			continue
		}
		content, err := clone.Content(ctx, file, workflowSize)
		if errors.Is(err, gitclone.ErrRefused) {
			obstacle("the workflow %s cannot be read: it is too large, or no normal file", file.Path)
			continue
		}
		if err != nil {
			return err
		}
		reach, err := environment.WorkflowReach([]byte(content), branches)
		if err != nil {
			obstacle("the workflow %s cannot be judged: %v", file.Path, err)
		}
		if len(reach) > 0 {
			obstacle("a branch or pull request of tada can start the workflow %s, which reaches: %s", file.Path, strings.Join(reach, ", "))
		}
	}
	return nil
}
