//go:build bugfix

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/bugfix"
	"tada/internal/gen/db"
)

func jsonInto(data []byte, to any) error { return json.Unmarshal(data, to) }

// quickGates look at one line and run nothing, so that a test of the flow does
// not wait for a minute at each step. The real ones have tests of their own.
type quickGates struct{ pool *pgxpool.Pool }

func (g quickGates) end(ctx context.Context, step uuid.UUID, status, reason string) error {
	return db.New(g.pool).EndStep(ctx, db.EndStepParams{
		ID: pgtype.UUID{Bytes: step, Valid: true}, Status: status, EndReason: pgtype.Text{String: reason, Valid: reason != ""},
	})
}

func (g quickGates) git(ctx context.Context, change bugfix.Change, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", append([]string{"--git-dir", change.Clone}, args...)...).Output()
	return strings.TrimSpace(string(out)), err
}

func (g quickGates) Baseline(ctx context.Context, change bugfix.Change) (string, error) {
	if _, err := g.git(ctx, change, "cat-file", "-e", change.Base); err != nil {
		return "", err
	}
	return "", g.end(ctx, change.Step, "succeeded", "")
}

const missing = "the last page is still missing"

func (g quickGates) Judge(ctx context.Context, change bugfix.Change) (bugfix.Verdict, error) {
	tree, err := g.git(ctx, change, "rev-parse", change.Commit+"^{tree}")
	if err != nil {
		return bugfix.Verdict{}, err
	}
	select { // long enough to be killed
	case <-ctx.Done():
		return bugfix.Verdict{}, ctx.Err()
	case <-time.After(time.Second):
	}
	// Until two runs are this far, for a test in which both want to staging.
	for since := os.Getenv("QUICK_GATES_BOTH_SINCE"); since != ""; time.Sleep(200 * time.Millisecond) {
		var runs int
		if err := g.pool.QueryRow(ctx, "SELECT count(DISTINCT run_id) FROM steps WHERE name = 'gates' AND started_at > $1::text::timestamptz", since).Scan(&runs); err != nil {
			return bugfix.Verdict{}, err
		}
		if runs >= 2 {
			break
		}
	}
	page, err := g.git(ctx, change, "show", change.Commit+":internal/page/page.go")
	if err != nil {
		return bugfix.Verdict{}, err
	}
	files, err := g.git(ctx, change, "ls-tree", "--name-only", change.Commit)
	if err != nil {
		return bugfix.Verdict{}, err
	}
	if !strings.Contains(page, "(total + size - 1) / size") && !strings.Contains(files, "NOTES.md") {
		return bugfix.Verdict{Tree: tree, Summary: missing}, g.end(ctx, change.Step, "failed", missing)
	}
	return bugfix.Verdict{Passed: true, Tree: tree}, g.end(ctx, change.Step, "succeeded", "")
}

func (g quickGates) Feedback(_ context.Context, step uuid.UUID) (string, error) {
	return fmt.Sprintf("%s (step %s)", missing, step), nil
}
