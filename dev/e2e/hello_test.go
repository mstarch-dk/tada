//go:build e2e

// Package e2e tests a running environment from outside, through published or
// forwarded ports. Run it with `make dev-e2e` (compose) or `make kind-e2e`.
package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/client"

	"tada/internal/gen/db"
	"tada/internal/hello"
	"tada/internal/temporalclient"
)

const repository = "acme/go-stockroom" // a fixture that the seed loads

// env returns a required variable; the make targets set them all.
func env(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	if value == "" {
		t.Fatalf("%s is not set; run this through make", name)
	}
	return value
}

// TestHelloPath starts the workflow in Temporal, and looks for the row, the object
// and the branch directly in Postgres, MinIO and Forgejo.
func TestHelloPath(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute) // a cold worker may still be compiling
	defer cancel()

	conn, err := pgx.Connect(ctx, env(t, "DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(env(t, "S3_ENDPOINT")),
		Region:       "us-east-1",
		Credentials:  credentials.NewStaticCredentialsProvider(env(t, "S3_ACCESS_KEY"), env(t, "S3_SECRET_KEY"), ""),
		UsePathStyle: true,
	})
	forgejo, token := env(t, "FORGEJO_URL"), env(t, "FORGEJO_TOKEN")
	mainCommit, err := branchCommit(ctx, forgejo, token, repository, "main")
	if err != nil {
		t.Fatalf("the repository is not seeded: %v", err)
	}

	start := time.Now()
	name := fmt.Sprintf("e2e %d", start.UnixNano()) // so that old data cannot pass
	// As orchestrator-worker, the only service that may use Temporal (ADR-0049).
	temporal, err := temporalclient.Dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer temporal.Close()
	id := "hello-" + uuid.NewString()
	if _, err := temporal.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: id, TaskQueue: hello.TaskQueue},
		hello.Workflow, hello.Input{Name: name, Repository: repository}); err != nil {
		t.Fatal(err)
	}
	t.Logf("started workflow %s", id)
	want := "hello " + name

	eventually(ctx, t, "the row", func() (string, error) {
		row, err := db.New(conn).GetHelloRun(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", errMissing
		}
		return row.Greeting, err
	}, want)
	eventually(ctx, t, "the object", func() (string, error) {
		object, err := objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(hello.Bucket), Key: aws.String(hello.ObjectKey(id))})
		if missing := (*types.NoSuchKey)(nil); errors.As(err, &missing) {
			return "", errMissing
		}
		if err != nil {
			return "", err
		}
		defer func() { _ = object.Body.Close() }()
		body, err := io.ReadAll(object.Body)
		return string(body), err
	}, want)
	eventually(ctx, t, "the branch", func() (string, error) {
		return branchCommit(ctx, forgejo, token, repository, hello.BranchName(id))
	}, mainCommit)

	t.Logf("row, object and branch exist %.2f s after the start", time.Since(start).Seconds())
}

var errMissing = errors.New("does not exist")

// eventually waits until get returns a value instead of errMissing, and compares it.
func eventually(ctx context.Context, t *testing.T, what string, get func() (string, error), want string) {
	t.Helper()
	for {
		got, err := get()
		switch {
		case err == nil && got == want:
			return
		case err == nil:
			t.Fatalf("%s is %q, want %q", what, got, want)
		case !errors.Is(err, errMissing):
			t.Fatalf("%s: %v", what, err)
		}
		select {
		case <-ctx.Done():
			t.Fatalf("%s does not exist after the time limit; see the log of orchestrator-worker", what)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// branchCommit returns the commit a branch points to, or errMissing.
func branchCommit(ctx context.Context, forgejo, token, repository, branch string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		forgejo+"/api/v1/repos/"+repository+"/branches/"+url.PathEscape(branch), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "token "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return "", errMissing
	default:
		return "", fmt.Errorf("forgejo: %s", resp.Status)
	}
	var body struct {
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	err = json.NewDecoder(resp.Body).Decode(&body)
	return body.Commit.ID, err
}
