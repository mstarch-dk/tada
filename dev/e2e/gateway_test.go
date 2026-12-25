//go:build e2e

package e2e

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"tada/internal/modelgateway"
	"tada/internal/runtoken"
)

// TestModelGateway shows that the gateway checks run tokens and the data level,
// answers in the modes fake and replay, and records every call. The repository
// has the level none, so this never reaches a provider, also when the stack has
// keys.
func TestModelGateway(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	conn, err := pgx.Connect(ctx, env(t, "DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	cleaner, err := pgx.Connect(ctx, env(t, "ADMIN_DATABASE_URL")) // a service cannot delete a work item
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cleaner.Close(context.Background()) }()
	pem, err := os.ReadFile(env(t, "RUN_TOKEN_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil {
		t.Fatal(err)
	}

	id := uuid.New() // of every row
	execAs := func(conn *pgx.Conn, sql ...string) {
		t.Helper()
		for _, statement := range sql {
			if _, err := conn.Exec(context.Background(), statement, id); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
	}
	exec := func(sql ...string) { t.Helper(); execAs(conn, sql...) }
	defer execAs(cleaner,
		"DELETE FROM recorded_activities WHERE step_id = $1",
		"DELETE FROM model_calls WHERE step_id = $1", "DELETE FROM steps WHERE id = $1", "DELETE FROM runs WHERE id = $1",
		"DELETE FROM backlog_history WHERE repository_id = $1", "DELETE FROM work_items WHERE id = $1", "DELETE FROM item_numbers WHERE repository_id = $1",
		"DELETE FROM backlogs WHERE repository_id = $1", "DELETE FROM product_looks WHERE repository_id = $1", "DELETE FROM repositories WHERE id = $1", "DELETE FROM people WHERE id = $1")
	exec(
		"INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'e2e', $1::uuid::text, 'e2e')",
		"INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)",
		"INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 'e2e', '', $1)",
		`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
			VALUES ($1, $1, 'running', 'e2e', '', repeat('a', 40), 1000000, $1)`,
		"INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')")

	const model = "mistral-5-flash"
	ask := func(audience string, claims runtoken.Claims) (int, string) {
		t.Helper()
		claims.RunID, claims.StepID, claims.Models = id, id, []string{model}
		token, err := runtoken.Sign(key, audience, time.Minute, claims)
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
	if status, body := ask("another-service", runtoken.Claims{}); status != http.StatusUnauthorized {
		t.Errorf("token for another service: status %d: %s", status, body)
	}
	if status, body := ask(runtoken.ModelGateway, runtoken.Claims{}); status != http.StatusForbidden || !strings.Contains(body, "data level none") {
		t.Errorf("data level none: status %d: %s", status, body)
	}
	if status, body := ask(runtoken.ModelGateway, runtoken.Claims{Mode: runtoken.Fake, Script: "stockroom-fix"}); status != http.StatusOK || !strings.Contains(body, "cat internal/page/page.go") {
		t.Errorf("fake: status %d: %s", status, body)
	}

	// Nothing is recorded yet. The refusal names the hash that the request is
	// found by, so the test can make the recording itself, without a provider.
	replay := runtoken.Claims{Mode: runtoken.Replay, RecordedRun: id}
	status, body := ask(runtoken.ModelGateway, replay)
	match := regexp.MustCompile(`hash ([0-9a-f]{64})`).FindStringSubmatch(body)
	if status != http.StatusBadRequest || match == nil {
		t.Fatalf("not recorded: status %d: %s", status, body)
	}
	answer := `{"content":[{"type":"text","text":"from the recording"}],"usage":{"input_tokens":1,"output_tokens":1}}`
	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(env(t, "S3_ENDPOINT")),
		Region:       "us-east-1",
		Credentials:  credentials.NewStaticCredentialsProvider(env(t, "S3_ACCESS_KEY"), env(t, "S3_SECRET_KEY"), ""),
		UsePathStyle: true,
	})
	bucket, name := aws.String(modelgateway.Bucket), aws.String("e2e/"+id.String())
	if _, err := objects.PutObject(ctx, &s3.PutObjectInput{Bucket: bucket, Key: name, Body: strings.NewReader(answer)}); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = objects.DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: bucket, Key: name})
	}()
	exec(`INSERT INTO model_calls (id, step_id, provider, endpoint, model, status, ended_at) VALUES ($1, $1, 'e2e', 'e2e', 'e2e', 'succeeded', now())`)
	if _, err := conn.Exec(ctx, `INSERT INTO recorded_activities (step_id, model_call_id, kind, object_key, sha256, size_bytes, match_sha256)
		VALUES ($1, $1, 'model_request', $2::text || '/request', $4, 0, $4), ($1, $1, 'model_response', $2, $3, 0, NULL)`,
		id, *name, fmt.Sprintf("%x", sha256.Sum256([]byte(answer))), match[1]); err != nil {
		t.Fatal(err)
	}
	if status, body := ask(runtoken.ModelGateway, replay); status != http.StatusOK || !strings.Contains(body, "from the recording") {
		t.Errorf("replay: status %d: %s", status, body)
	}

	var calls string
	if err := conn.QueryRow(ctx, "SELECT string_agg(provider || ' ' || status, ', ' ORDER BY started_at, id) FROM model_calls WHERE step_id = $1 AND provider <> 'e2e'", id).
		Scan(&calls); err != nil {
		t.Fatal(err)
	}
	if want := "mistral refused, fake succeeded, replay failed, replay succeeded"; calls != want {
		t.Errorf("recorded calls: %s, want %s", calls, want)
	}
}
