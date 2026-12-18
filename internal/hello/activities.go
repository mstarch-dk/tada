package hello

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"

	"tada/internal/gen/db"
)

// Bucket is the bucket that gets the object.
const Bucket = "artifacts"

// ObjectKey returns the key of the object that a workflow writes.
func ObjectKey(workflowID string) string { return "hello/" + workflowID + ".txt" }

// BranchName returns the branch that a workflow creates from main.
func BranchName(workflowID string) string { return "tada/" + workflowID }

// Activities holds the clients that the activity uses.
type Activities struct {
	Queries *db.Queries
	Objects *s3.Client
	Forgejo Forgejo
}

// Record writes a row and an object and creates a branch, all named after the
// workflow. It can be repeated: what exists already is kept.
func (a *Activities) Record(ctx context.Context, in Input) error {
	id := activity.GetInfo(ctx).WorkflowExecution.ID
	greeting := fmt.Sprintf("hello %s", in.Name)

	if err := a.Queries.SaveHelloRun(ctx, db.SaveHelloRunParams{WorkflowID: id, Greeting: greeting}); err != nil {
		return fmt.Errorf("save row: %w", err)
	}
	if _, err := a.Objects.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(Bucket),
		Key:         aws.String(ObjectKey(id)),
		Body:        strings.NewReader(greeting),
		ContentType: aws.String("text/plain; charset=utf-8"),
	}); err != nil {
		return fmt.Errorf("write object: %w", err)
	}
	if err := a.Forgejo.CreateBranch(ctx, in.Repository, BranchName(id), "main"); err != nil {
		return fmt.Errorf("create branch: %w", err)
	}
	return nil
}

// Forgejo is a client for the one call that the hello path makes.
type Forgejo struct {
	URL   string
	Token string
}

// CreateBranch creates a branch in repository (owner/name), unless it exists.
func (f Forgejo) CreateBranch(ctx context.Context, repository, branch, from string) error {
	body, err := json.Marshal(map[string]string{"new_branch_name": branch, "old_ref_name": from})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		f.URL+"/api/v1/repos/"+repository+"/branches", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+f.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusCreated, resp.StatusCode == http.StatusConflict:
		return nil
	case resp.StatusCode >= 500, resp.StatusCode == http.StatusTooManyRequests:
		return fmt.Errorf("forgejo: %s", resp.Status)
	default:
		// The same request would fail again, for example on a wrong token.
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return temporal.NewNonRetryableApplicationError(
			fmt.Sprintf("forgejo: %s: %s", resp.Status, detail), "ForgejoRequest", nil)
	}
}
