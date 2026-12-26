// Command model-gateway passes the model calls of runs on to the providers.
package main

import (
	"cmp"
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/modelgateway"
	"tada/internal/modelgateway/calltime"
	"tada/internal/runtoken"
	"tada/internal/service"
	"tada/internal/tracing"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run serves on port 8080 until it is told to stop.
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	env, err := service.Env("DATABASE_URL", "RUN_TOKEN_KEYS", "PROVIDER_KEYS")
	if err != nil {
		return err
	}
	gateway := &modelgateway.Gateway{
		RunTokens: env["RUN_TOKEN_KEYS"],
		Keys:      env["PROVIDER_KEYS"],
		Client:    modelgateway.NewClient(),
		Backoff:   2 * time.Second,
	}
	if err := setModes(gateway); err != nil {
		return err
	}
	stopTraces, err := tracing.Start(ctx, "model-gateway")
	if err != nil {
		return err
	}
	defer stopTraces()
	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	gateway.Store = modelgateway.Postgres{Pool: pool}
	mux.Handle("/", gateway)

	go gateway.WatchVersions(ctx, 10*time.Minute)

	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("model-gateway listens on %s; allowed modes: %s", server.Addr, strings.Join(gateway.Modes, ", "))
	// Calls that are under way have to be paid for, so let them end.
	return service.Serve(ctx, server, calltime.Stop)
}

// setModes reads GATEWAY_MODES, a list with commas, and what those modes need.
// Without it, only live is allowed: an environment that should also run without
// a model must say so.
func setModes(g *modelgateway.Gateway) error {
	g.Modes = strings.Split(cmp.Or(os.Getenv("GATEWAY_MODES"), runtoken.Live), ",")
	need := func(mode, name string) (string, error) {
		value := os.Getenv(name)
		if value == "" {
			return "", fmt.Errorf("%s is not set, and the mode %s needs it", name, mode)
		}
		return value, nil
	}
	for _, mode := range g.Modes {
		switch mode {
		case runtoken.Live:
		case runtoken.Fake:
			scripts, err := need(mode, "FAKE_SCRIPTS")
			if err != nil {
				return err
			}
			g.Scripts = scripts
		case runtoken.Record, runtoken.Replay:
			var values [3]string
			for i, name := range []string{"S3_ENDPOINT", "S3_ACCESS_KEY", "S3_SECRET_KEY"} {
				value, err := need(mode, name)
				if err != nil {
					return err
				}
				values[i] = value
			}
			g.Objects = modelgateway.S3{Client: service.Objects(values[0], values[1], values[2])}
		default:
			return fmt.Errorf("GATEWAY_MODES has the unknown mode %q", mode)
		}
	}
	return nil
}
