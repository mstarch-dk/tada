package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	"tada/internal/runcreds"
	"tada/internal/runtoken"
)

// keepCredentials starts the clean-up of the Forgejo users of runs. The first
// workflow that starts a run (TASK-12.10) gets the same Keeper.
func keepCredentials(ctx context.Context, pool *pgxpool.Pool) error {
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
	}
	go keeper.Run(ctx)
	return nil
}
