package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	"tada/internal/runcreds"
	"tada/internal/runtoken"
)

// keepCredentials starts the clean-up of the Forgejo users of runs. The first
// workflow that starts a run (TASK-12.10) gets the same Keeper.
func keepCredentials(ctx context.Context, pool *pgxpool.Pool, interval time.Duration) error {
	env := map[string]string{}
	for _, name := range []string{"FORGEJO_URL", "FORGEJO_TOKEN", "FORGEJO_RUN_ADMIN_TOKEN", "RUN_TOKEN_SIGNING_KEY"} {
		if env[name] = os.Getenv(name); env[name] == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	// It is read again for each token. Here, only to notice a mistake early.
	if _, err := runtoken.ReadSigningKey(env["RUN_TOKEN_SIGNING_KEY"]); err != nil {
		return err
	}
	keeper := &runcreds.Keeper{
		Queries:    db.New(pool),
		Admin:      runcreds.Forgejo{URL: env["FORGEJO_URL"], Token: env["FORGEJO_RUN_ADMIN_TOKEN"]},
		Bot:        runcreds.Forgejo{URL: env["FORGEJO_URL"], Token: env["FORGEJO_TOKEN"]},
		SigningKey: env["RUN_TOKEN_SIGNING_KEY"],
		Interval:   interval,
	}
	go keeper.Run(ctx)
	return nil
}

// cleanUpInterval reads CLEAN_UP_INTERVAL, which makes the worker look more
// often for what runs left behind, so that development and tests do not wait.
// It cannot be longer than the default, because credentials would then outlive
// their run for longer than documented. Empty means the defaults.
func cleanUpInterval(value string) (time.Duration, error) {
	if value == "" {
		return 0, nil
	}
	interval, err := time.ParseDuration(value)
	if err != nil || interval < time.Second || interval > runcreds.SweepInterval {
		return 0, fmt.Errorf("CLEAN_UP_INTERVAL is %q, want a duration from 1s to %s", value, runcreds.SweepInterval)
	}
	return interval, nil
}
