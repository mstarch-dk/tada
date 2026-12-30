package main

import (
	"cmp"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gitclone"
	"tada/internal/pipeline"
	"tada/internal/platformconfig"
)

// newDefinitions reads DEFINITION_SIGNERS, a file with who may sign (ADR-0036),
// and DEFINITION_REPOSITORY, by default tada/platform-config. Runs follow the
// versions in Postgres, which Sync copies from there. Without DEFINITION_SIGNERS,
// nobody copies them, and no run begins.
func newDefinitions(pool *pgxpool.Pool, getenv func(string) string) (*platformconfig.Sync, error) {
	signers, err := platformconfig.ReadSigners(getenv("DEFINITION_SIGNERS"))
	if err != nil {
		return nil, err
	}
	var interval time.Duration
	if text := getenv("DEFINITION_INTERVAL"); text != "" {
		if interval, err = time.ParseDuration(text); err != nil || interval <= 0 {
			return nil, fmt.Errorf("DEFINITION_INTERVAL %q is not a time such as 1m", text)
		}
	}
	return &platformconfig.Sync{
		Pool: pool, Signers: signers, Supported: pipeline.Supported,
		Remote: gitclone.Remote{
			URL:    getenv("FORGEJO_URL") + "/" + cmp.Or(getenv("DEFINITION_REPOSITORY"), "tada/platform-config") + ".git",
			Branch: "main", User: "tada-bot", Token: getenv("FORGEJO_TOKEN"),
		},
		Interval: interval,
	}, nil
}
