// Command integrations is the only service with a credential for GitHub. It
// keeps staging and the products in step, and opens a pull request for a change
// that a person approved (internal/promotion).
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

	"tada/internal/promotion"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	env := map[string]string{}
	for _, name := range []string{"DATABASE_URL", "FORGEJO_URL", "FORGEJO_TOKEN", "GITHUB_API_URL", "GITHUB_GIT_URL", "CLONES"} {
		if env[name] = os.Getenv(name); env[name] == "" {
			return fmt.Errorf("%s is not set", name)
		}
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
