package pipeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gen/db"
	"tada/internal/runcontrol"
	"tada/internal/tracing"
)

const workerService = "orchestrator-worker"

// startReleased starts released items, the most important first, as long as the
// limits and the pauses allow it. Several workers can do this at the same time:
// runcontrol.Next lets only one look at a time, and what it starts is in progress
// before the next one looks. A problem with one item does not hold up the others.
func startReleased(ctx context.Context, pool *pgxpool.Pool, set *definition.Set) (runs []uuid.UUID, err error) {
	var seen []uuid.UUID
	for {
		item, run, failed := runcontrol.Next(ctx, pool, seen, func(ctx context.Context, q *db.Queries, item db.ListStartableItemsRow) (uuid.UUID, error) {
			return startOne(ctx, pool, q, set, item)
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
func startOne(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, set *definition.Set, item db.ListStartableItemsRow) (uuid.UUID, error) {
	released, err := backlog.Backlog{Pool: pool, Service: workerService}.Starter(ctx, q, item.RepositoryID, item.ID)
	if err != nil || released == nil {
		return uuid.Nil, err
	}
	settings, err := startSettings(item.StartSettings)
	if err != nil {
		return uuid.Nil, err
	}
	run, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, err
	}
	ctx, end := tracing.Run(ctx, run, "worker: start a released item")
	_, _, err = start(ctx, q, set, beginning{Service: workerService, Person: released.Person, Mode: released.Mode, Item: item.ID.Bytes, Run: run, Released: true, Settings: settings})
	end(err)
	if err != nil {
		return uuid.Nil, err
	}
	return run, nil
}

// startSettings reads repositories.start_settings. The model in it is from before
// TASK-21.30, whose migration made it the one of the implementer.
func startSettings(data []byte) (Settings, error) {
	s, err := parseSettings(data)
	s.Model = ""
	return s, err
}

// SetAutoStart says with which settings tada starts released items of a
// repository by itself. nil: it starts none there. Runs that work go on. The models
// are those that are set for the roles, also when they change later. It returns the
// items whose release ended, because the pipeline does not do their type of work.
func SetAutoStart(ctx context.Context, pool *pgxpool.Pool, versions Versions, repository string, settings *Settings, by runcontrol.By, reason string) (ended []string, err error) {
	var stored []byte
	var set *definition.Set
	if settings != nil { // nobody needs definitions to switch it off
		if set, err = newestSet(ctx, versions); err != nil {
			return nil, err
		}
	}
	err = runcontrol.ChangeRepository(ctx, pool, repository, "repository.auto_start", by, func(q *db.Queries, row db.GetRepositoryByNameRow) (map[string]any, error) {
		if settings != nil {
			// A recorded run answers one item, and not the next one.
			if settings.RecordedRun != nil {
				return nil, errors.New("tada cannot start items with a recorded run")
			}
			if err := settings.check(row.DataLevel, row.RealModelInWork); err != nil {
				return nil, err
			}
			if plans(settings.Pipeline) {
				return nil, errors.New("tada makes no plan by itself")
			}
			// A rule or a choice for one item is checked at its release.
			policy, err := q.GetDefaultReview(ctx, row.ID)
			if err != nil {
				return nil, err
			}
			if _, err := settings.choose(ctx, q, set, row.ID, row.DataLevel, canReview(policy)); err != nil {
				return nil, err
			}
			if stored, err = json.Marshal(settings); err != nil {
				return nil, err
			}
			if ended, err = (backlog.Backlog{Pool: pool, Service: by.Service}).EndOtherReleases(ctx, q, row.ID, stored); err != nil {
				return nil, err
			}
		}
		_, err := q.SetStartSettings(ctx, db.SetStartSettingsParams{ID: row.ID, Settings: stored})
		return map[string]any{"settings": settings, "reason": reason, "command": by.Command, "releases_ended": ended}, err
	})
	if err != nil {
		return nil, err
	}
	return ended, nil
}

// ParseAutoStart reads the arguments of the command: on, pipeline=, mode=,
// executor= and script=, or off. The last two can name a role, as in
// script=reviewer=<script>.
func ParseAutoStart(args []string) (*Settings, error) {
	if len(args) == 1 && args[0] == "off" {
		return nil, nil //nolint:nilnil // off is not an error
	}
	s := Settings{Executor: "openhands", GatewayMode: "live"}
	for _, arg := range args {
		if arg == "on" {
			continue
		}
		name, value, _ := strings.Cut(arg, "=")
		if name == "pipeline" {
			switch value {
			case workName:
				s.Pipeline = workName
			case pipelineName, "bug":
				s.Pipeline = ""
			default:
				return nil, fmt.Errorf("there is no pipeline %q for released items: use %s or %s", value, workName, pipelineName)
			}
			continue
		}
		roles := map[string]*map[string]string{"executor": &s.Executors, "script": &s.FakeScripts}[name]
		if role, own, ok := strings.Cut(value, "="); ok && roles != nil {
			if role == "" || own == "" {
				return nil, fmt.Errorf("%q: want %s=<value> or %s=<role>=<value>", arg, name, name)
			}
			if *roles == nil {
				*roles = map[string]string{}
			}
			(*roles)[role] = own
			continue
		}
		to, ok := map[string]*string{"executor": &s.Executor, "mode": &s.GatewayMode, "script": &s.FakeScript}[name]
		if name == "model" {
			return nil, errors.New("the model is not set here any more, but for each role: tada models set <role> <model> [<owner/name>]")
		}
		if !ok {
			return nil, fmt.Errorf("%q is not known: use on, pipeline=, mode=, executor= and script=, or off", arg)
		}
		*to = value
	}
	return &s, nil
}
