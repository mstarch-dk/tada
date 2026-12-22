package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	"tada/internal/runcreds"
	"tada/internal/runtoken"
)

// keepCredentials starts the clean-up of the Forgejo users of runs, and returns
// what makes them.
func keepCredentials(ctx context.Context, pool *pgxpool.Pool, interval time.Duration) (*runcreds.Keeper, error) {
	// It is read again for each token. Here, only to notice a mistake early.
	key := os.Getenv("RUN_TOKEN_SIGNING_KEY")
	if key == "" {
		return nil, errors.New("RUN_TOKEN_SIGNING_KEY is not set")
	}
	if _, err := runtoken.ReadSigningKey(key); err != nil {
		return nil, err
	}
	keeper, err := newKeeper(os.Getenv, pool)
	if err != nil {
		return nil, err
	}
	keeper.SigningKey, keeper.Interval = key, interval
	go keeper.Run(ctx)
	return keeper, nil
}

// newKeeper can end credentials, and not make them.
func newKeeper(getenv func(string) string, pool *pgxpool.Pool) (*runcreds.Keeper, error) {
	for _, name := range []string{"FORGEJO_URL", "FORGEJO_TOKEN", "FORGEJO_RUN_ADMIN_TOKEN"} {
		if getenv(name) == "" {
			return nil, fmt.Errorf("%s is not set", name)
		}
	}
	return &runcreds.Keeper{
		Queries: db.New(pool),
		Pool:    pool,
		Admin:   runcreds.Forgejo{URL: getenv("FORGEJO_URL"), Token: getenv("FORGEJO_RUN_ADMIN_TOKEN")},
		Bot:     runcreds.Forgejo{URL: getenv("FORGEJO_URL"), Token: getenv("FORGEJO_TOKEN")},
	}, nil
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
