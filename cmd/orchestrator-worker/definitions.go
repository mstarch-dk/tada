package main

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/definitions"
	"tada/internal/agentrun"
	"tada/internal/gitclone"
	"tada/internal/platformconfig"
)

// definitionVersions copies the versions of platform-config into Postgres, and
// finds those that a run used. The definitions themselves still come with this
// binary.
type definitionVersions struct {
	sync *platformconfig.Sync // nil without DEFINITION_SIGNERS
}

// newDefinitions reads DEFINITION_SIGNERS, a file with who may sign (ADR-0036),
// and DEFINITION_REPOSITORY, by default tada/platform-config.
func newDefinitions(pool *pgxpool.Pool, getenv func(string) string) (definitionVersions, error) {
	name := getenv("DEFINITION_SIGNERS")
	if name == "" {
		return definitionVersions{}, nil
	}
	content, err := os.ReadFile(name) //nolint:gosec // from whoever deploys tada
	if err != nil {
		return definitionVersions{}, err
	}
	signers, err := platformconfig.ParseSigners(string(content))
	if err != nil {
		return definitionVersions{}, fmt.Errorf("%s: %w", name, err)
	}
	var interval time.Duration
	if text := getenv("DEFINITION_INTERVAL"); text != "" {
		if interval, err = time.ParseDuration(text); err != nil || interval <= 0 {
			return definitionVersions{}, fmt.Errorf("DEFINITION_INTERVAL %q is not a time such as 1m", text)
		}
	}
	return definitionVersions{&platformconfig.Sync{
		Store: platformconfig.Store{Pool: pool, Signers: signers},
		Remote: gitclone.Remote{
			URL:    getenv("FORGEJO_URL") + "/" + cmp.Or(getenv("DEFINITION_REPOSITORY"), "tada/platform-config") + ".git",
			Branch: "main", User: "tada-bot", Token: getenv("FORGEJO_TOKEN"),
		},
		Interval: interval,
	}}, nil
}

func (d definitionVersions) used(ctx context.Context, pipeline string) ([]agentrun.Definition, error) {
	var store *platformconfig.Store
	if d.sync != nil {
		store = &d.sync.Store
	}
	return store.Used(ctx, definitions.Files, pipeline)
}
