// Command integrations is the only service with a credential for the product host. It
// keeps staging and the products in step, and opens a pull request for a change
// that a person approved (internal/promotion).
//
//	integrations          the service
//	integrations check    whether the host answers and takes the credential
//
// Nothing connects to the service, so on the pilot a timer runs the check in its
// container (deploy/pilot/platform/github.sh). It changes nothing.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	"tada/internal/producthost"
	"tada/internal/producthost/producthosts"
	"tada/internal/promotion"
	"tada/internal/service"
)

func main() {
	var err error
	switch args := os.Args[1:]; {
	case len(args) == 0:
		err = run()
	case len(args) == 1 && args[0] == "check":
		err = check()
	default:
		err = errors.New("want nothing, or check")
	}
	if err != nil {
		log.Fatal(err)
	}
}

// check looks at the app, and at every repository that tada promotes to.
func check() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	host, err := producthosts.Open(os.Getenv)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	repositories, err := db.New(pool).ListRepositories(ctx)
	if err != nil {
		return err
	}
	names := make([]string, len(repositories))
	for i, repository := range repositories {
		names[i] = repository.ProductName
	}
	if err := usable(ctx, host, names); err != nil {
		return err
	}
	log.Printf("%s answers and takes the credential, also for %d repositories", host.Title(), len(names))
	return nil
}

// usable looks at everything, also after an error.
func usable(ctx context.Context, host producthost.Host, repositories []string) error {
	if err := host.Ready(ctx); err != nil {
		return err // then nothing else works either
	}
	var failed error
	for _, repository := range repositories {
		if err := host.Check(ctx, repository); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", repository, err))
			continue
		}
		// Not a failure: everything else works, and tada still answers comments.
		if err := host.ReadsChecks(ctx, repository); errors.Is(err, producthost.ErrNoChecks) {
			log.Printf("%s: tada cannot answer failed checks: %v", repository, err)
		} else if err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", repository, err))
		}
	}
	return failed
}

func run() error {
	env, err := service.Env("DATABASE_URL", "FORGEJO_URL", "FORGEJO_TOKEN", "CLONES")
	if err != nil {
		return err
	}
	host, err := producthosts.Open(os.Getenv)
	if err != nil {
		return err
	}
	var interval time.Duration // the default of the keeper
	if value := os.Getenv("INTERVAL"); value != "" {
		if interval, err = time.ParseDuration(value); err != nil || interval < time.Second {
			return fmt.Errorf("INTERVAL is %q, want a duration of at least 1s", value)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	keeper := &promotion.Keeper{
		Pool: pool, Forgejo: env["FORGEJO_URL"], Token: env["FORGEJO_TOKEN"], Dir: env["CLONES"], Interval: interval,
		Host: host,
	}
	log.Printf("integrations promotes to %s", host.Address())
	keeper.Run(ctx)
	return nil
}
