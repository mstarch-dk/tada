//go:build e2e

package e2e

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/runtoken"
)

// TestModelGateway shows that the gateway checks run tokens and the data level,
// and records what it refuses. The repository has the level none, so this never
// reaches a provider, also when the stack has keys.
func TestModelGateway(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, env(t, "DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	pem, err := os.ReadFile(env(t, "RUN_TOKEN_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil {
		t.Fatal(err)
	}

	id := uuid.New() // of every row
	exec := func(sql ...string) {
		t.Helper()
		for _, statement := range sql {
			if _, err := conn.Exec(context.Background(), statement, id); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
	}
	defer exec(
		"DELETE FROM model_calls WHERE step_id = $1", "DELETE FROM steps WHERE id = $1", "DELETE FROM runs WHERE id = $1",
		"DELETE FROM work_items WHERE id = $1", "DELETE FROM repositories WHERE id = $1", "DELETE FROM people WHERE id = $1")
	exec(
		"INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'e2e', $1::uuid::text, 'e2e')",
		"INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)",
		"INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 'e2e', '', $1)",
		`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
			VALUES ($1, $1, 'running', 'e2e', '', repeat('a', 40), 1000000, $1)`,
		"INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')")

	const model = "mistral-5-flash"
	ask := func(audience string) (int, string) {
		t.Helper()
		token, err := runtoken.Sign(key, audience, time.Minute, runtoken.Claims{RunID: id, StepID: id, Models: []string{model}})
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, env(t, "MODEL_GATEWAY_URL")+"/v1/messages",
			strings.NewReader(`{"model":"`+model+`","max_tokens":1,"messages":[{"role":"user","content":"a"}]}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Api-Key", token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(body)
	}
	if status, body := ask("another-service"); status != http.StatusUnauthorized {
		t.Errorf("token for another service: status %d: %s", status, body)
	}
	if status, body := ask(runtoken.ModelGateway); status != http.StatusForbidden || !strings.Contains(body, "data level none") {
		t.Errorf("data level none: status %d: %s", status, body)
	}
	var calls, refused int
	if err := conn.QueryRow(ctx, "SELECT count(*), count(*) FILTER (WHERE status = 'refused') FROM model_calls WHERE step_id = $1", id).
		Scan(&calls, &refused); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || refused != 1 {
		t.Errorf("%d calls are recorded, %d of them refused, want 1 and 1", calls, refused)
	}
}
