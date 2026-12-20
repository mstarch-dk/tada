//go:build e2e

package e2e

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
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
	"go.temporal.io/sdk/client"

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
	buckets := []string{hello.Bucket, modelgateway.Bucket, "transcripts", "snapshots"}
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
		"orchestrator-worker": {"write " + hello.Bucket: true, "read " + hello.Bucket: true},
		"model-gateway":       {"write " + modelgateway.Bucket: true, "read " + modelgateway.Bucket: true},
	} {
		objects := storage(service, service+"-minio")
		for _, name := range buckets {
			bucket := aws.String(name)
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
