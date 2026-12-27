//go:build e2e

package e2e

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/client"

	"tada/internal/auditlog"
	"tada/internal/hello"
	"tada/internal/modelgateway"
	"tada/internal/temporalclient"
)

// TestTemporalNeedsACertificate connects like api, and like a service that can
// reach Temporal but has no certificate for it (threat T24).
func TestTemporalNeedsACertificate(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	address, certificates := env(t, "TEMPORAL_ADDRESS"), env(t, "TEMPORAL_CERTIFICATES")

	t.Setenv("TEMPORAL_TLS", filepath.Join(certificates, "api"))
	temporal, err := temporalclient.Dial(ctx)
	if err != nil {
		t.Fatalf("with the certificate of api: %v", err)
	}
	temporal.Close()

	pem, err := os.ReadFile(filepath.Join(certificates, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(pem)
	// Where localhost is ::1 too, the error can be that nothing listens there.
	if port, ok := strings.CutPrefix(address, "localhost:"); ok {
		address = "127.0.0.1:" + port
	}
	for name, test := range map[string]struct {
		config *tls.Config
		want   string
	}{
		"no certificate": {&tls.Config{MinVersion: tls.VersionTLS13, RootCAs: roots, ServerName: "temporal"}, "certificate required"},
		"no TLS":         {nil, ""},
	} {
		short, cancel := context.WithTimeout(ctx, 10*time.Second)
		temporal, err := client.DialContext(short, client.Options{
			HostPort: address, ConnectionOptions: client.ConnectionOptions{TLS: test.config, TLSDisabled: test.config == nil},
		})
		cancel()
		if err == nil {
			temporal.Close()
			t.Errorf("%s: Temporal accepted the connection", name)
		} else if !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: refused with %q, want %q", name, err, test.want)
		}
	}
}

// TestObjectStorageRights tries with the credentials of each service what it
// needs and what it does not.
func TestObjectStorageRights(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	storage := func(user, secret string) *s3.Client {
		return s3.New(s3.Options{
			BaseEndpoint: aws.String(env(t, "S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
			Credentials: credentials.NewStaticCredentialsProvider(user, secret, ""),
		})
	}
	run := "e2e-rights-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	key := aws.String(run + "/step/model_request.json")
	administrator := storage(env(t, "S3_ACCESS_KEY"), env(t, "S3_SECRET_KEY"))
	buckets := []string{hello.Bucket, modelgateway.Bucket, auditlog.Bucket, "transcripts", "snapshots"}
	for _, bucket := range buckets {
		if _, err := administrator.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: key, Body: strings.NewReader("x")}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = administrator.DeleteObject(context.Background(), &s3.DeleteObjectInput{Bucket: aws.String(bucket), Key: key})
		})
	}

	// The worker stores the events of agents next to the calls of models, which
	// it cannot change.
	events := &s3.PutObjectInput{Bucket: aws.String(modelgateway.Bucket), Key: aws.String(run + "/agent-events/1.jsonl"), Body: strings.NewReader("x")}
	if _, err := storage("orchestrator-worker", "orchestrator-worker-minio").PutObject(ctx, events); err != nil {
		t.Errorf("orchestrator-worker cannot store the events of an agent: %v", err)
	}
	_, _ = administrator.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: events.Bucket, Key: events.Key})

	// The local passwords, equal in compose.yaml and values-kind.yaml.
	for service, allowed := range map[string]map[string]bool{
		// It deletes what has expired, and cannot read or change recordings.
		"orchestrator-worker": {
			"write " + hello.Bucket: true, "read " + hello.Bucket: true, "list " + hello.Bucket: true, "delete " + hello.Bucket: true,
			"list " + modelgateway.Bucket: true, "delete " + modelgateway.Bucket: true,
		},
		"model-gateway": {"write " + modelgateway.Bucket: true, "read " + modelgateway.Bucket: true},
		// It reads only what an approver sees, which make promotion-test shows.
		"api":          {},
		"audit-copier": {"write " + auditlog.Bucket: true, "read " + auditlog.Bucket: true},
	} {
		objects := storage(service, service+"-minio")
		for _, name := range buckets {
			bucket := aws.String(name)
			// Go's maps have no fixed order: orchestrator-worker may have deleted
			// it before model-gateway reads it.
			if name == modelgateway.Bucket {
				if _, err := administrator.PutObject(ctx, &s3.PutObjectInput{Bucket: bucket, Key: key, Body: strings.NewReader("x")}); err != nil {
					t.Fatal(err)
				}
			}
			for action, try := range map[string]func() error{
				"write": func() error {
					_, err := objects.PutObject(ctx, &s3.PutObjectInput{Bucket: bucket, Key: key, Body: strings.NewReader("x")})
					return err
				},
				"read": func() error {
					out, err := objects.GetObject(ctx, &s3.GetObjectInput{Bucket: bucket, Key: key})
					if err == nil {
						_ = out.Body.Close()
					}
					return err
				},
				"list": func() error {
					_, err := objects.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: bucket})
					return err
				},
				"delete": func() error {
					_, err := objects.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: bucket, Key: key})
					return err
				},
			} {
				err := try()
				var answer smithy.APIError
				denied := errors.As(err, &answer) && answer.ErrorCode() == "AccessDenied"
				if want := allowed[action+" "+name]; want && err != nil || !want && !denied {
					t.Errorf("%s, %s %s: %v, want allowed %t", service, action, name, err, want)
				}
			}
		}
	}
}

// TestDatabaseRights connects with the role of each service. make migrations-test
// tries much more, on a database of its own; this shows that the environment has
// the same roles. That each service can do its work with its role is shown by
// the other tests, because the running services use them.
func TestDatabaseRights(t *testing.T) {
	for role, more := range map[string][]string{
		"API":                 {"INSERT INTO gate_results DEFAULT VALUES", "INSERT INTO promotions DEFAULT VALUES"},
		"ORCHESTRATOR_WORKER": {"INSERT INTO approvals DEFAULT VALUES", "SELECT FROM sessions"},
		"INTEGRATIONS":        {"INSERT INTO approvals DEFAULT VALUES", "INSERT INTO gate_results DEFAULT VALUES", "SELECT FROM sessions"},
		"BACKLOG_TOOLS":       {"INSERT INTO approvals DEFAULT VALUES", "SELECT FROM sessions", "SELECT FROM agent_events"},
		"MCP_GATEWAY":         {"UPDATE tools SET approved_by = NULL", "SELECT FROM people", "SELECT FROM agent_events"},
		"MODEL_GATEWAY":       {"INSERT INTO approvals DEFAULT VALUES", "SELECT FROM people", "SELECT FROM events"},
	} {
		t.Run(role, func(t *testing.T) { testRights(t, env(t, role+"_DATABASE_URL"), more) })
	}
}

func testRights(t *testing.T, address string, more []string) {
	t.Helper()
	service, err := pgx.Connect(t.Context(), address)
	require.NoError(t, err)
	defer func() { _ = service.Close(context.Background()) }()
	var role string
	require.NoError(t, service.QueryRow(t.Context(), "SELECT current_user").Scan(&role))
	require.NotEqual(t, "tada_service", role)
	var super bool
	require.NoError(t, service.QueryRow(t.Context(), "SELECT rolsuper FROM pg_roles WHERE rolname = current_user").Scan(&super))
	require.False(t, super)
	denied := func(what string, err error) {
		t.Helper()
		var answer *pgconn.PgError
		if !errors.As(err, &answer) || answer.Code != "42501" {
			t.Errorf("%s: %v, want a refusal for lack of rights", what, err)
		}
	}
	for _, table := range []string{"events", "approvals", "gate_results", "run_manifests"} {
		for _, sql := range []string{"DELETE FROM " + table + " WHERE false", "TRUNCATE " + table} {
			_, err := service.Exec(t.Context(), sql)
			denied(sql, err)
		}
	}
	_, err = service.Exec(t.Context(), "UPDATE events SET data = '{}' WHERE false")
	denied("UPDATE events", err)
	for _, sql := range more {
		_, err := service.Exec(t.Context(), sql)
		denied(sql, err)
	}
	for _, database := range []string{"temporal", "temporal_visibility", "forgejo", "github_standin", "postgres"} {
		config := service.Config().Copy()
		config.Database = database
		other, err := pgx.ConnectConfig(t.Context(), config)
		if err == nil {
			_ = other.Close(t.Context())
		}
		denied("the database "+database, err)
	}
}

// TestAuditLogIsCopied waits until the running audit-copier has stored an event
// where nobody can change it.
func TestAuditLogIsCopied(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute) // it may still be compiling
	defer cancel()
	service, err := pgx.Connect(ctx, env(t, "DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = service.Close(context.Background()) }()
	mark := "e2e-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	_, err = service.Exec(ctx, "INSERT INTO events (type, service, data) VALUES ('test.event', 'api', jsonb_build_object('mark', $1::text))", mark)
	require.NoError(t, err)

	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(env(t, "S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(env(t, "S3_ACCESS_KEY"), env(t, "S3_SECRET_KEY"), ""),
	})
	start := time.Now().Add(-time.Minute)
	for ; ; time.Sleep(time.Second) {
		pages := s3.NewListObjectsV2Paginator(objects, &s3.ListObjectsV2Input{Bucket: aws.String(auditlog.Bucket), Prefix: aws.String("events/")})
		for pages.HasMorePages() {
			page, err := pages.NextPage(ctx)
			require.NoError(t, err, "no copy of the event")
			for _, object := range page.Contents {
				if object.LastModified.Before(start) {
					continue
				}
				out, err := objects.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(auditlog.Bucket), Key: object.Key})
				require.NoError(t, err)
				content, err := io.ReadAll(out.Body)
				_ = out.Body.Close()
				require.NoError(t, err)
				if strings.Contains(string(content), mark) {
					require.True(t, out.ObjectLockRetainUntilDate != nil && out.ObjectLockRetainUntilDate.After(time.Now().Add(24*time.Hour)), "the copy can be deleted")
					return
				}
			}
		}
	}
}

// TestForgejoRights tries with the token of orchestrator-worker what it does
// not need. TestHelloPath shows that it can make a branch.
func TestForgejoRights(t *testing.T) {
	for _, request := range []struct{ method, path, body string }{
		{http.MethodGet, "/admin/users", ""},
		{http.MethodGet, "/orgs/acme/teams", ""},
		{http.MethodPost, "/repos/" + repository + "/issues", `{"title": "e2e"}`},
		{http.MethodGet, "/repos/" + repository + "/hooks", ""},
		{http.MethodPost, "/repos/" + repository + "/branch_protections", `{"rule_name": "e2e"}`},
		{http.MethodPost, "/user/repos", `{"name": "e2e"}`},
	} {
		req, err := http.NewRequestWithContext(t.Context(), request.method, env(t, "FORGEJO_URL")+"/api/v1"+request.path, strings.NewReader(request.body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "token "+env(t, "FORGEJO_TOKEN"))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want 403", request.method, request.path, resp.StatusCode)
		}
	}
}
