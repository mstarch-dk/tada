// Command model-gateway passes the model calls of runs on to the providers.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/modelgateway"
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

	env := map[string]string{}
	for _, name := range []string{"DATABASE_URL", "RUN_TOKEN_KEYS", "PROVIDER_KEYS"} {
		if env[name] = os.Getenv(name); env[name] == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	mux.Handle("/", &modelgateway.Gateway{
		Store:     modelgateway.Postgres{Pool: pool},
		RunTokens: env["RUN_TOKEN_KEYS"],
		Keys:      env["PROVIDER_KEYS"],
		Client:    modelgateway.NewClient(),
		Backoff:   2 * time.Second,
	})

	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		// Calls that are under way have to be paid for, so let them end.
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("model-gateway listens on %s", server.Addr)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-stopped // ListenAndServe returns before Shutdown has waited
	return nil
}
