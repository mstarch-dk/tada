// Command integrations is the only service with a credential for GitHub. It
// keeps staging and the products in step, and opens a pull request for a change
// that a person approved (internal/promotion).
//
//	integrations          the service
//	integrations check    whether GitHub answers and takes the key of the app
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
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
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
	tokens, err := credential(os.Getenv)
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
	if err := usable(ctx, promotion.GitHub{API: os.Getenv("GITHUB_API_URL"), Git: os.Getenv("GITHUB_GIT_URL"), Tokens: tokens}, names); err != nil {
		return err
	}
	log.Printf("GitHub answers and takes the credential, also for %d repositories", len(names))
	return nil
}

// usable looks at everything, also after an error.
func usable(ctx context.Context, github promotion.GitHub, repositories []string) error {
	if app, ok := github.Tokens.(*promotion.App); ok {
		if err := app.Check(ctx); err != nil {
			return err // then nothing else works either
		}
	}
	var failed error
	for _, repository := range repositories {
		if err := github.Check(ctx, repository); err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", repository, err))
			continue
		}
		// Not a failure: everything else works, and tada still answers comments.
		if _, err := github.Tokens.Reader(ctx, repository); errors.Is(err, promotion.ErrNoChecks) {
			log.Printf("%s: tada cannot answer failed checks: %v", repository, err)
		} else if err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", repository, err))
		}
	}
	return failed
}

func run() error {
	env, err := service.Env("DATABASE_URL", "FORGEJO_URL", "FORGEJO_TOKEN", "GITHUB_API_URL", "GITHUB_GIT_URL", "CLONES")
	if err != nil {
		return err
	}
	tokens, err := credential(os.Getenv)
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
		GitHub: promotion.GitHub{API: env["GITHUB_API_URL"], Git: env["GITHUB_GIT_URL"], Tokens: tokens},
	}
	log.Printf("integrations promotes to %s", env["GITHUB_GIT_URL"])
	keeper.Run(ctx)
	return nil
}

// credential returns the GitHub App (ADR-0025), or the fixed token of the
// stand-in. A fixed token for GitHub itself would belong to a person, who may do
// more than tada should.
func credential(getenv func(string) string) (promotion.Tokens, error) {
	api, token, app := getenv("GITHUB_API_URL"), getenv("GITHUB_TOKEN"), getenv("GITHUB_APP_ID")
	switch {
	case (token == "") == (app == ""):
		return nil, errors.New("set either GITHUB_APP_ID, or GITHUB_TOKEN for a stand-in")
	case token != "":
		if strings.Contains(strings.ToLower(api+getenv("GITHUB_GIT_URL")), "github.com") {
			return nil, errors.New("GITHUB_TOKEN is only for a stand-in; GitHub itself needs GITHUB_APP_ID (docs/adr/0025)")
		}
		return promotion.Fixed(token), nil
	}
	installation, file := getenv("GITHUB_APP_INSTALLATION"), getenv("GITHUB_APP_KEY")
	if installation == "" || file == "" {
		return nil, errors.New("GITHUB_APP_ID needs GITHUB_APP_INSTALLATION and GITHUB_APP_KEY, the file with the private key")
	}
	key := func() ([]byte, error) { return os.ReadFile(file) }
	if _, err := key(); err != nil { // to notice a mistake early
		return nil, err
	}
	return &promotion.App{API: api, ID: app, Installation: installation, Key: key}, nil
}
