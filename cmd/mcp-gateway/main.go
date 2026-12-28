// Command mcp-gateway decides which tools the agents of a run can use.
// agentgateway asks it about each request and each result.
//
// "mcp-gateway check" says with its exit code whether the one in the same
// container answers. Its image has no other program that could.
package main

import (
	"context"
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
	"tada/internal/service"
	"tada/internal/tracing"
)

func main() {
	command := run
	if len(os.Args) > 1 && os.Args[1] == "check" {
		command = check
	}
	if err := command(); err != nil {
		log.Fatal(err)
	}
}

func check() error {
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://127.0.0.1:8080/healthz") //nolint:noctx // the client has a limit
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}

// run serves on port 8080 until it is told to stop.
func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	env, err := service.Env("DATABASE_URL", "RUN_TOKEN_KEYS", "HOOK_KEY", "MCP_TARGETS")
	if err != nil {
		return err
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
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		gateway.Watch(ctx, interval)
	}()
	log.Printf("mcp-gateway listens on %s, for %d MCP servers", server.Addr, len(servers))
	if err := service.Serve(ctx, server, 20*time.Second); err != nil {
		return err
	}
	<-watched
	return nil
}
