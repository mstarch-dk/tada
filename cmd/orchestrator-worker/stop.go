package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/gen/db"
)

// stopAllRuns is the command stop-all-runs, for an administrator on the server
// when nobody can log in (ADR-0019). It needs only the database: without an
// active run, model-gateway refuses its token and the clean-up of credentials
// blocks its Forgejo user. docs/runbooks/stop-all-runs.md
func stopAllRuns(args []string) error {
	reason := strings.TrimSpace(strings.Join(args, " "))
	if reason == "" || strings.HasPrefix(reason, "-") {
		return errors.New(`usage: orchestrator-worker stop-all-runs "who you are, and why"`)
	}
	if r := []rune(reason); len(r) > 1900 {
		return errors.New("the reason is too long")
	}
	if os.Getenv("DATABASE_URL") == "" {
		return errors.New("DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	stopped, err := db.New(conn).StopAllRuns(ctx, "stopped on the server: "+reason)
	if err != nil {
		return fmt.Errorf("no run was stopped: %w", err)
	}
	for _, id := range stopped {
		fmt.Println(uuid.UUID(id.Bytes))
	}
	fmt.Printf("stopped %d runs\n", len(stopped))
	return nil
}
