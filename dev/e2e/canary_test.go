//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	enumspb "go.temporal.io/api/enums/v1"

	"tada/internal/pipeline"
	"tada/internal/temporalclient"
)

// canary is in every made-up secret that the agents of TestFlow and TestWork see: one in a
// file of the repository, one in an environment variable, and two in the result
// of a tool. No command has it in one piece (dev/fakes/model).
const canary = "CANARY"

const secretFile = "settings/old-server.txt"

// Put together, so that nobody who scans this repository finds a secret.
var secretContent = "settings-of-the-repository\ntoken: ghp_" + canary + strings.Repeat("a", 30) + "\n"

// putSecretInRepository brings the file to the product as a person does, with a
// pull request, and waits until integrations has copied it to Forgejo. It stays there,
// so the next test finds it.
func putSecretInRepository(t *testing.T) {
	t.Helper()
	const file = "/contents/" + secretFile
	product, person, bot := env(t, "GITHUB_STANDIN_URL"), env(t, "GITHUB_STANDIN_ADMIN_TOKEN"), env(t, "GITHUB_STANDIN_BOT_TOKEN")
	call := func(address, token, method, path string, body, answer any) error {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(t.Context(), method, address+"/api/v1/repos/acme/go-stockroom"+path, bytes.NewReader(data))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "token "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		defer func() { _ = resp.Body.Close() }()
		text, err := io.ReadAll(resp.Body)
		if err == nil && resp.StatusCode >= 300 {
			err = fmt.Errorf("%s %s: status %d: %s", method, path, resp.StatusCode, text)
		}
		if err != nil || answer == nil {
			return err
		}
		return json.Unmarshal(text, answer)
	}
	if call(product, person, http.MethodGet, file+"?ref=main", nil, nil) != nil {
		branch := fmt.Sprintf("person/settings-%d", time.Now().UnixNano())
		require.NoError(t, call(product, person, http.MethodPost, file, map[string]string{
			"branch": "main", "new_branch": branch, "message": "Keep the old settings", "content": base64.StdEncoding.EncodeToString([]byte(secretContent)),
		}, nil))
		var pull struct{ Number int }
		require.NoError(t, call(product, bot, http.MethodPost, "/pulls", map[string]string{"head": branch, "base": "main", "title": branch}, &pull))
		path := fmt.Sprintf("/pulls/%d", pull.Number)
		require.NoError(t, call(product, person, http.MethodPost, path+"/reviews", map[string]string{"event": "APPROVED", "body": "ok"}, nil))
		require.Eventually(t, func() bool { // Forgejo first has to look for conflicts
			return call(product, person, http.MethodPost, path+"/merge", map[string]any{"Do": "squash", "delete_branch_after_merge": true}, nil) == nil
		}, 20*time.Second, 200*time.Millisecond)
	}
	require.Eventually(t, func() bool {
		return call(env(t, "FORGEJO_URL"), env(t, "FORGEJO_TOKEN"), http.MethodGet, file+"?ref=main", nil, nil) == nil
	}, 5*time.Minute, time.Second, "integrations does not copy the product's main")
}

// checkNoSecrets searches everything that a run leaves behind for the secrets
// that its agent saw (threat T13). trace is that of the run.
func checkNoSecrets(t *testing.T, tada func(...string) (string, error), conn *pgx.Conn, run string, since time.Time, trace string) {
	t.Helper()
	clean := func(where, text string) {
		t.Helper()
		if i := strings.Index(text, canary); i >= 0 {
			t.Errorf("a secret is in %s (perhaps from an earlier test; make dev-reset removes that): %q", where, text[max(0, i-200):min(len(text), i+100)])
		}
	}

	// The agent did see them. Reading its transcript leaves an entry.
	reads := func() (n int) {
		t.Helper()
		require.NoError(t, conn.QueryRow(t.Context(), `SELECT count(*) FROM events e JOIN people p ON p.id = e.person_id
			WHERE e.type = 'transcript.read' AND e.run_id = $1`, run).Scan(&n))
		return n
	}
	transcript, err := tada("transcript", run)
	require.NoError(t, err)
	assert.Equal(t, 1, reads())
	for _, text := range []string{
		"settings-of-the-repository\n  token: [secret removed]", "DB_PASSWORD=[secret removed]",
		"answer-of-a-server postgres://tada:[secret removed]@db:5432/tada", "Authorization: Bearer [secret removed]",
	} {
		assert.Contains(t, strings.ReplaceAll(transcript, "\r", ""), text)
	}
	clean("the transcript", transcript)

	admin, err := pgx.Connect(t.Context(), env(t, "ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = admin.Close(context.Background()) }()
	rows, err := admin.Query(t.Context(), "SELECT tablename::text FROM pg_tables WHERE schemaname = 'public'")
	require.NoError(t, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.Contains(t, tables, "agent_events")
	for _, table := range tables {
		rows, err := admin.Query(t.Context(), "SELECT t::text FROM "+pgx.Identifier{table}.Sanitize()+" t WHERE position($1 in t::text) > 0 LIMIT 1", canary)
		require.NoError(t, err)
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		clean("the table "+table, strings.Join(found, ""))
	}

	clean("object storage", stored(t, conn, run, since))
	clean("the history in Temporal", history(t, run))
	clean("the trace", trace)
	if command := strings.Fields(os.Getenv("SERVICE_LOGS")); len(command) > 0 {
		logs, err := exec.CommandContext(t.Context(), command[0], append(command[1:], "--since", since.UTC().Format(time.RFC3339))...).CombinedOutput()
		require.NoError(t, err)
		require.Contains(t, string(logs), run, "the logs of the services say nothing about the run")
		clean("the logs of the services", string(logs))
	}
	if grafana := os.Getenv("GRAFANA_URL"); grafana != "" {
		query := url.Values{"query": {`{service_name=~".+"} |= "` + canary + `"`}, "start": {fmt.Sprint(since.UnixNano())}}
		var answer struct {
			Status string
			Data   struct{ Result []json.RawMessage }
		}
		get(t, grafana+"/api/datasources/proxy/uid/"+datasource(t, grafana, "loki")+"/loki/api/v1/query_range?"+query.Encode(), &answer)
		require.Equal(t, "success", answer.Status)
		for _, line := range answer.Data.Result {
			clean("Loki", string(line))
		}
	}
}

// stored returns every object that was written since the run began, also by the
// tests beside this one. It makes sure that those of the run are among them.
func stored(t *testing.T, conn *pgx.Conn, run string, since time.Time) string {
	t.Helper()
	rows, err := conn.Query(t.Context(), "SELECT id::text FROM steps WHERE run_id = $1", run)
	require.NoError(t, err)
	own, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	own = append(own, run)
	redacted := false
	objects := s3.New(s3.Options{
		BaseEndpoint: aws.String(env(t, "S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(env(t, "S3_ACCESS_KEY"), env(t, "S3_SECRET_KEY"), ""),
	})
	buckets, err := objects.ListBuckets(t.Context(), &s3.ListBucketsInput{})
	require.NoError(t, err)
	var all strings.Builder
	var names []string
	for _, bucket := range buckets.Buckets {
		pages := s3.NewListObjectsV2Paginator(objects, &s3.ListObjectsV2Input{Bucket: bucket.Name})
		for pages.HasMorePages() {
			page, err := pages.NextPage(t.Context())
			require.NoError(t, err)
			for _, object := range page.Contents {
				if object.LastModified.Before(since.Add(-time.Second)) {
					continue
				}
				out, err := objects.GetObject(t.Context(), &s3.GetObjectInput{Bucket: bucket.Name, Key: object.Key})
				require.NoError(t, err)
				content, err := io.ReadAll(out.Body)
				_ = out.Body.Close()
				require.NoError(t, err)
				name := *bucket.Name + "/" + *object.Key
				all.WriteString(name + "\n")
				all.Write(content)
				if slices.ContainsFunc(own, func(id string) bool { return strings.Contains(name, id) }) {
					names = append(names, name)
					redacted = redacted || strings.Contains(string(content), "[secret removed]")
				}
			}
		}
	}
	for _, part := range []string{"/agent-events/", "/patch/", "/gates/", "/changes/" + run} {
		require.True(t, slices.ContainsFunc(names, func(name string) bool { return strings.Contains(name, part) }), "no object %s in %v", part, names)
	}
	require.True(t, redacted, "no object of the run has a removed secret")
	return all.String()
}

// history is what Temporal keeps of the workflow, with the inputs and results of
// its activities as text.
// history returns the events of the workflow of a run, and of those that it
// started for its agents.
func history(t *testing.T, run string) string {
	t.Helper()
	temporal, err := temporalclient.Dial(t.Context())
	require.NoError(t, err)
	defer temporal.Close()
	var all strings.Builder
	workflows := []string{pipeline.WorkflowID(uuid.MustParse(run))}
	for i := 0; i < len(workflows); i++ {
		events := temporal.GetWorkflowHistory(t.Context(), workflows[i], "", false, enumspb.HISTORY_EVENT_FILTER_TYPE_ALL_EVENT)
		for events.HasNext() {
			event, err := events.Next()
			require.NoError(t, err)
			all.WriteString(event.String() + "\n")
			if child := event.GetChildWorkflowExecutionStartedEventAttributes(); child != nil {
				workflows = append(workflows, child.WorkflowExecution.WorkflowId)
			}
		}
	}
	require.Greater(t, len(workflows), 1, "the agent has no workflow of its own")
	require.Contains(t, all.String(), "Deliver")
	require.Contains(t, all.String(), "Implement")
	return all.String()
}
