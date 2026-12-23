// Command mcp-gateway decides which tools the agents of a run can use.
// agentgateway asks it about each request and each result.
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

	"tada/internal/definition"
	"tada/internal/mcpgateway"
	"tada/internal/runtoken"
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

	env := map[string]string{}
	for _, name := range []string{"DATABASE_URL", "RUN_TOKEN_KEYS", "HOOK_KEY", "MCP_TARGETS"} {
		if env[name] = os.Getenv(name); env[name] == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	servers, err := mcpgateway.ParseServers(env["MCP_TARGETS"])
	if err != nil {
		return err
	}
	most, err := mcpgateway.ParseMaxArguments(os.Getenv("MAX_ARGUMENT_BYTES"))
	if err != nil {
		return fmt.Errorf("MAX_ARGUMENT_BYTES: %w", err)
	}
	interval := time.Minute
	if v := os.Getenv("LOOK_INTERVAL"); v != "" {
		if interval, err = time.ParseDuration(v); err != nil || interval < time.Second || interval > time.Hour {
			return fmt.Errorf("LOOK_INTERVAL %q is not a time from 1s to 1h", v)
		}
	}
	stopTraces, err := tracing.Start(ctx, "mcp-gateway")
	if err != nil {
		return err
	}
	defer stopTraces()
	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()
	gateway := &mcpgateway.Gateway{Pool: pool, Servers: servers, Tools: definition.Known.Tools, MaxArguments: most}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(http.ResponseWriter, *http.Request) {})
	// Public keys only, so everybody can read them. agentgateway does so again
	// after a minute, and learns of a new key without a restart.
	mux.HandleFunc("GET /jwks.json", func(w http.ResponseWriter, _ *http.Request) {
		set, err := runtoken.KeySet(env["RUN_TOKEN_KEYS"])
		if err != nil {
			log.Printf("the public keys: %v", err)
			http.Error(w, "the keys cannot be read", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "max-age=60")
		_, _ = w.Write(set)
	})
	mux.Handle(mcpgateway.Hook{Gateway: gateway, KeyFile: env["HOOK_KEY"]}.Handler())

	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 10 * time.Second, Protocols: new(http.Protocols)}
	server.Protocols.SetHTTP1(true)
	server.Protocols.SetUnencryptedHTTP2(true) // gRPC
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		gateway.Watch(ctx, interval)
	}()
	log.Printf("mcp-gateway listens on %s, for %d MCP servers", server.Addr, len(servers))
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-stopped // ListenAndServe returns before Shutdown has waited
	<-watched
	return nil
}
