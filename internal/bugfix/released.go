package bugfix

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/backlog"
	"tada/internal/gen/db"
	"tada/internal/runcontrol"
	"tada/internal/tracing"
)

const workerService = "orchestrator-worker"

// startReleased starts released items, the most important first, as long as the
// limits and the pauses allow it. Several workers can do this at the same time:
// runcontrol.Next lets only one look at a time, and what it starts is in progress
// before the next one looks. A problem with one item does not hold up the others.
func startReleased(ctx context.Context, pool *pgxpool.Pool) (runs []uuid.UUID, err error) {
	var seen []uuid.UUID
	for {
		item, run, failed := runcontrol.Next(ctx, pool, seen, func(ctx context.Context, q *db.Queries, item db.ListStartableItemsRow) (uuid.UUID, error) {
			return startOne(ctx, pool, q, item)
		})
		if run != uuid.Nil {
			runs = append(runs, run)
		}
		if item == uuid.Nil {
			return runs, errors.Join(err, failed)
		}
		if failed != nil {
			err = errors.Join(err, fmt.Errorf("item %s: %w", item, failed))
		}
		seen = append(seen, item)
	}
}

// startOne makes the run of a released item, as the person who released it. It
// returns no run if the item cannot start any more.
func startOne(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, item db.ListStartableItemsRow) (uuid.UUID, error) {
	releaser, err := backlog.Backlog{Pool: pool, Service: workerService}.Starter(ctx, q, item.RepositoryID, item.ID)
	if err != nil || releaser == nil {
		return uuid.Nil, err
	}
	settings, err := parseSettings(item.StartSettings)
	if err != nil {
		return uuid.Nil, err
	}
	run, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	ctx, end := tracing.Run(ctx, run, "worker: start a released item")
	_, err = start(ctx, q, beginning{Service: workerService, Person: *releaser, Item: item.ID.Bytes, Run: run, Released: true, Settings: settings})
	end(err)
	if err != nil {
		return uuid.Nil, err
	}
	return run, nil
}

// SetAutoStart says with which settings tada starts released items of a
// repository by itself. nil: it starts none there. Runs that work go on.
func SetAutoStart(ctx context.Context, pool *pgxpool.Pool, repository string, settings *Settings, by runcontrol.By, reason string) error {
	var stored []byte
	return runcontrol.ChangeRepository(ctx, pool, repository, "repository.auto_start", by, func(q *db.Queries, row db.GetRepositoryByNameRow) (map[string]any, error) {
		if settings != nil {
			// A recorded run answers one item, and not the next one.
			if settings.RecordedRun != nil {
				return nil, errors.New("tada cannot start items with a recorded run")
			}
			if err := settings.check(row.DataLevel); err != nil {
				return nil, err
			}
			var err error
			if stored, err = json.Marshal(settings); err != nil {
				return nil, err
			}
		}
		_, err := q.SetStartSettings(ctx, db.SetStartSettingsParams{ID: row.ID, Settings: stored})
		return map[string]any{"settings": settings, "reason": reason, "command": by.Command}, err
	})
}

// ParseAutoStart reads the arguments of the command: executor=, model=, mode= and
// script=, or off.
func ParseAutoStart(args []string) (*Settings, error) {
	if len(args) == 1 && args[0] == "off" {
		return nil, nil //nolint:nilnil // off is not an error
	}
	s := Settings{Executor: "openhands", GatewayMode: "live"}
	for _, arg := range args {
		name, value, _ := strings.Cut(arg, "=")
		to, ok := map[string]*string{"executor": &s.Executor, "model": &s.Model, "mode": &s.GatewayMode, "script": &s.FakeScript}[name]
		if !ok {
			return nil, fmt.Errorf("%q is not known: use model=, mode=, executor= and script=, or off", arg)
		}
		*to = value
	}
	return &s, nil
}
