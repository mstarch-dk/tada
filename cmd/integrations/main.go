// Command integrations is the only service with a credential for the product hosts. It
// keeps staging and the products in step, and opens a pull request for a change
// that a person approved (internal/promotion).
//
//	integrations          the service
//	integrations check    whether each host answers and takes the credential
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
	"sync"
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

// check looks at each product host, and at every repository that tada promotes to. A
// host that does not answer leaves the time of the others alone.
func check() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	hosts, err := producthosts.Open(os.Getenv)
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
	return usableAll(ctx, hosts, repositories)
}

func usableAll(ctx context.Context, hosts map[string]producthost.Host, repositories []db.ListRepositoriesRow) error {
	names, missing := byHost(hosts, repositories)
	answers := make(chan error)
	for name, host := range hosts {
		go func() {
			if err := usable(ctx, host, names[name]); err != nil {
				answers <- fmt.Errorf("the product host %s: %w", name, err)
				return
			}
			log.Printf("%s answers and takes the credential, also for %d repositories", host.Title(), len(names[name]))
			answers <- nil
		}()
	}
	for range hosts {
		missing = errors.Join(missing, <-answers)
	}
	return missing
}

// byHost returns the names of the repositories on each host. The error names those
// that tada cannot work on, because the configuration does not have their host.
func byHost(hosts map[string]producthost.Host, repositories []db.ListRepositoriesRow) (names map[string][]string, missing error) {
	names = map[string][]string{}
	for _, r := range repositories {
		if _, ok := hosts[r.ProductHost]; !ok {
			missing = errors.Join(missing, fmt.Errorf("%s is on the product host %s, which the configuration does not have", r.StagingName, r.ProductHost))
			continue
		}
		names[r.ProductHost] = append(names[r.ProductHost], r.ProductName)
	}
	return names, missing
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
	hosts, err := producthosts.Open(os.Getenv)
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
	config, err := pgxpool.ParseConfig(env["DATABASE_URL"])
	if err != nil {
		return err
	}
	// Each keeper holds one for its lock, and needs another one to work.
	for range hosts {
		config.MaxConns += 2
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return err
	}
	defer pool.Close()
	// The others go on. integrations check says it again.
	if repositories, err := db.New(pool).ListRepositories(ctx); err != nil {
		log.Printf("repositories: %v", err)
	} else if _, missing := byHost(hosts, repositories); missing != nil {
		log.Print(missing)
	}
	// One for each host, so that one that does not answer holds up no other.
	var keepers sync.WaitGroup
	for name, host := range hosts {
		keeper := &promotion.Keeper{
			Pool: pool, Forgejo: env["FORGEJO_URL"], Token: env["FORGEJO_TOKEN"], Dir: env["CLONES"], Interval: interval,
			Name: name, Host: host,
		}
		log.Printf("integrations promotes to %s", host.Address())
		keepers.Go(func() { keeper.Run(ctx) })
	}
	keepers.Wait()
	return nil
}
