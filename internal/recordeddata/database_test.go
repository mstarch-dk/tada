//go:build recordeddata

// Tests on a real Postgres and MinIO, with the rights that the services have.
// Run them with `make recorded-data-test`, which starts throwaway ones.
package recordeddata

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/agentrun"
	"tada/internal/auth"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/modelgateway"
)

type world struct {
	*testing.T
	service, api, admin *pgxpool.Pool
	objects             *s3.Client // of the administrator
	keeper              *Keeper
	repository          uuid.UUID
}

func storage(user, secret string) *s3.Client {
	return s3.New(s3.Options{
		BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(user, secret, ""),
	})
}

func newWorld(t *testing.T) *world {
	t.Helper()
	pool := func(variable string) *pgxpool.Pool {
		p, err := pgxpool.New(t.Context(), os.Getenv(variable))
		require.NoError(t, err)
		t.Cleanup(p.Close)
		return p
	}
	w := &world{T: t, service: pool("ORCHESTRATOR_WORKER_DATABASE_URL"), api: pool("API_DATABASE_URL"), admin: pool("ADMIN_DATABASE_URL"), objects: storage("tada", "tada-minio")}
	w.keeper = &Keeper{Pool: w.service, Objects: storage("orchestrator-worker", "orchestrator-worker-minio")}
	w.exec("DELETE FROM data_rules WHERE repository_id IS NOT NULL")
	w.repository = w.newRepository()
	return w
}

func (w *world) exec(sql string, args ...any) {
	w.Helper()
	_, err := w.admin.Exec(w.Context(), sql, args...)
	require.NoError(w, err, sql)
}

func (w *world) count(sql string, args ...any) (n int) {
	w.Helper()
	require.NoError(w, w.admin.QueryRow(w.Context(), "SELECT count(*) FROM "+sql, args...).Scan(&n))
	return n
}

func (w *world) newRepository() uuid.UUID {
	w.Helper()
	id := uuid.New()
	w.exec(`INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $1::uuid::text, 'somebody')`, id)
	w.exec(`INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)`, id)
	return id
}

func (w *world) put(bucket, key string) {
	w.Helper()
	_, err := w.objects.PutObject(w.Context(), &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(key), Body: strings.NewReader("x")})
	require.NoError(w, err)
}

// left has the objects whose keys contain the id.
func (w *world) left(id uuid.UUID) (keys []string) {
	w.Helper()
	for _, bucket := range []string{modelgateway.Bucket, agentrun.Bucket} {
		pages := s3.NewListObjectsV2Paginator(w.objects, &s3.ListObjectsV2Input{Bucket: aws.String(bucket)})
		for pages.HasMorePages() {
			page, err := pages.NextPage(w.Context())
			require.NoError(w, err)
			for _, o := range page.Contents {
				if strings.Contains(*o.Key, id.String()) {
					keys = append(keys, bucket+"/"+strings.ReplaceAll(*o.Key, id.String(), "ID"))
				}
			}
		}
	}
	slices.Sort(keys)
	return keys
}

// run makes a run with everything that it can leave behind, all of it days old.
// Its step and work item have the same id.
func (w *world) run(repository uuid.UUID, days int) uuid.UUID {
	w.Helper()
	id := uuid.New()
	for _, sql := range []string{
		`INSERT INTO work_items (id, repository_id, type, title, body, created_by, updated_at) VALUES ($1, $3, 'bug_fix', 't', 'b', $3, now() - make_interval(days => $2))`,
		`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by, ended_at)
			SELECT $1, $1, 'failed', 't', 'b', repeat('a', 40), 1, $3, now() - make_interval(days => $2)`,
		`INSERT INTO steps (id, run_id, name, status, ended_at) SELECT $1, $1, 'implement', 'succeeded', now() WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO run_manifests (step_id, tada_version, executor, executor_version, model, gateway_mode, data_level, image_digest, environment_sha256, prompt_sha256, created_at)
			SELECT $1, 'v', 'e', '1', 'm', 'fake', 'none', 'd', repeat('a', 64), repeat('a', 64), now() - make_interval(days => $2) WHERE $3::uuid IS NOT NULL`,
		`INSERT INTO model_calls (id, step_id, provider, endpoint, model, status, ended_at) SELECT $1, $1, 'fake', 'e', 'm', 'succeeded', now() WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO recorded_activities (step_id, model_call_id, kind, object_key, sha256, size_bytes, match_sha256)
			SELECT $1, $1, 'model_request', $1::uuid::text || '/' || $1::uuid::text || '/call/model_request.json', repeat('a', 64), 1, repeat('a', 64) WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO artifacts (id, step_id, type, object_key, sha256, size_bytes) SELECT $1, $1, 'patch', $1::uuid::text || '/patch/1.patch', repeat('a', 64), 1 WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO artifacts (step_id, type, object_key, sha256, size_bytes) SELECT $1, 'test_baseline', 'baselines/e/' || $1::uuid::text || '.json', repeat('a', 64), 1 WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO step_inputs (step_id, type, artifact_id) SELECT $1, 'plan', $1 WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO agent_runs (step_id, executor, reason, patch_artifact_id, ended_at) SELECT $1, 'fake', 'finished', $1, now() WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO agent_events (step_id, number, type, occurred_at, data) SELECT $1, 1, 'tool_call', now(), '{"tool": "terminal", "text": "ls"}' WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO tool_calls (step_id, server, tool, arguments, argument_bytes, status, trace_id) SELECT $1, 's', 't', '{"a": 1}', 8, 'pending', repeat('a', 32) WHERE $2::int > 0 AND $3::uuid IS NOT NULL`,
		`INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary, not_checked, evidence_artifact_id, created_at)
			SELECT $1, 'tests', repeat('a', 40), 'passed', 's', '{}', $1, now() - make_interval(days => $2) WHERE $3::uuid IS NOT NULL`,
		`INSERT INTO events (type, service, repository_id, work_item_id, run_id) SELECT 'run.started', 'api', $3, $1, $1 WHERE $2::int > 0`,
	} {
		w.exec(sql, id, days, repository)
	}
	for _, key := range []string{"%[1]s/%[1]s/call/model_request.json", "%[1]s/agent-events/1.jsonl", "%[1]s/agent-events/without-a-row.jsonl"} {
		w.put(modelgateway.Bucket, fmt.Sprintf(key, id))
	}
	for _, key := range []string{"%[1]s/patch/1.patch", "%[1]s/gates/without-a-row.json", "changes/%[1]s/1.json", "baselines/e/%[1]s.json"} {
		w.put(agentrun.Bucket, fmt.Sprintf(key, id))
	}
	return id
}

// approved adds a decision, and a promotion with this status.
func (w *world) approved(run uuid.UUID, days int, status string, merged int) {
	w.Helper()
	w.exec(`UPDATE runs SET status = 'succeeded', staging_commit = repeat('c', 40), staging_tree = repeat('a', 40) WHERE id = $1`, run)
	w.exec(`INSERT INTO approvals (id, run_id, tree_hash, decision, is_exception, decided_by, decided_at)
		SELECT $1, $1, repeat('a', 40), 'approved', true, started_by, now() - make_interval(days => $2) FROM runs WHERE id = $1`, run, days)
	if status == "" {
		return
	}
	w.exec(`INSERT INTO promotions (id, run_id, approval_id, tree_hash, staging_commit, repository_id, status, created_at, pull_request_number, merge_commits, merged_at)
		SELECT $1, $1, $1, repeat('a', 40), repeat('c', 40), repository_id, $2, now() - make_interval(days => $3), 1,
			CASE WHEN $2 = 'merged' THEN ARRAY[repeat('d', 40)] ELSE '{}' END, CASE WHEN $2 = 'merged' THEN now() - make_interval(days => $4) END
		FROM work_items WHERE id = $1`, run, status, days, merged)
	w.exec(`INSERT INTO outcome_metrics (promotion_id) VALUES ($1)`, run)
}

func (w *world) round() { w.Helper(); require.NoError(w, w.keeper.Round(w.Context())) }

const (
	everything = iota
	noTranscript
	nothing
)

// check looks for each kind of data of a run in the database and in storage.
func (w *world) check(name string, run uuid.UUID, want int) {
	w.Helper()
	rows := func(want int, froms ...string) {
		w.Helper()
		for _, from := range froms {
			if got := w.count(from+" = $1", run); (got > 0) != (want > 0) {
				w.Errorf("%s: %d rows in %s, want some: %t", name, got, from, want > 0)
			}
		}
	}
	keep := map[bool]int{true: 1}
	rows(keep[want == everything], "agent_events WHERE step_id", "recorded_activities WHERE step_id", "tool_calls WHERE arguments IS NOT NULL AND step_id")
	rows(keep[want != nothing], "runs WHERE id", "steps WHERE run_id", "artifacts WHERE step_id", "step_inputs WHERE step_id", "gate_results WHERE step_id",
		"run_manifests WHERE step_id", "model_calls WHERE step_id", "tool_calls WHERE step_id", "agent_runs WHERE step_id")
	rows(1, "work_items WHERE id") // the backlog stays
	var objects []string
	if want != nothing {
		objects = []string{"artifacts/ID/gates/without-a-row.json", "artifacts/ID/patch/1.patch", "artifacts/baselines/e/ID.json", "artifacts/changes/ID/1.json"}
	}
	if want == everything {
		objects = append(objects, "recorded-activities/ID/ID/call/model_request.json", "recorded-activities/ID/agent-events/1.jsonl", "recorded-activities/ID/agent-events/without-a-row.jsonl")
	}
	require.Equal(w, objects, w.left(run), name)
	// The audit log keeps what it had, and says what was deleted.
	require.Equal(w, 1, w.count("events WHERE type = 'run.started' AND run_id = $1", run), name)
	require.Equal(w, keep[want != everything], w.count("events WHERE type = 'transcript.deleted' AND run_id = $1", run), name)
	require.Equal(w, keep[want == nothing], w.count("events WHERE type = 'run.deleted' AND run_id = $1", run), name)
}

func TestExpiry(t *testing.T) {
	w := newWorld(t)
	strict := w.newRepository()
	w.exec("INSERT INTO data_rules (repository_id, transcript_days, run_days) VALUES ($1, 5, 45)", strict)

	type test struct {
		name string
		run  uuid.UUID
		want int
	}
	var tests []test
	add := func(name string, repository uuid.UUID, days, want int) uuid.UUID {
		run := w.run(repository, days)
		tests = append(tests, test{name, run, want})
		return run
	}
	add("29 days", w.repository, 29, everything)
	add("31 days", w.repository, 31, noTranscript)
	add("179 days", w.repository, 179, noTranscript)
	add("181 days", w.repository, 181, nothing)
	add("own rule, 4 days", strict, 4, everything)
	add("own rule, 6 days", strict, 6, noTranscript)
	add("own rule, 46 days", strict, 46, nothing)
	w.approved(add("waits for a person", w.repository, 400, noTranscript), 400, "", 0)
	w.approved(add("merged lately", w.repository, 400, noTranscript), 400, "merged", 31)
	w.approved(add("merged long ago", w.repository, 400, nothing), 400, "merged", 181)
	open := w.newRepository() // it can have one open promotion
	w.approved(add("open pull request", open, 400, noTranscript), 400, "open", 0)
	// A service that is compromised can change when a run ended, but not when
	// the gates judged it.
	dated := add("dated back", w.repository, 20, noTranscript)
	w.exec("UPDATE runs SET ended_at = now() - interval '400 days' WHERE id = $1", dated)
	// It can use the results of the tests of main of the old run.
	busy := w.newRepository()
	waits := add("the repository is busy", busy, 400, noTranscript)
	active := w.run(busy, 1)
	w.exec("UPDATE runs SET status = 'running', ended_at = NULL, admitted_at = now(), deadline = now() WHERE id = $1", active)

	var before string
	log := "SELECT string_agg(to_jsonb(e.*)::text, '' ORDER BY id) FROM events e WHERE id <= $1"
	last := w.count("events")
	require.NoError(t, w.admin.QueryRow(t.Context(), "SELECT max(id) FROM events").Scan(&last))
	require.NoError(t, w.admin.QueryRow(t.Context(), log, last).Scan(&before))
	for range 2 { // the second round finds nothing
		w.round()
		for _, test := range tests {
			w.check(test.name, test.run, test.want)
		}
		w.check("active", active, everything)
	}
	var after string
	require.NoError(t, w.admin.QueryRow(t.Context(), log, last).Scan(&after))
	require.Equal(t, before, after, "an entry of the audit log changed")

	w.exec("UPDATE runs SET status = 'failed', ended_at = now() WHERE id = $1", active)
	w.round()
	w.check("the repository is free again", waits, nothing)
}

// TestCrash: the rows stay until the objects are gone, so nothing is forgotten.
func TestCrash(t *testing.T) {
	w := newWorld(t)
	run := w.run(w.repository, 400)
	broken := &Keeper{Pool: w.service, Objects: storage("audit-copier", "audit-copier-minio")}
	require.ErrorContains(t, broken.Round(t.Context()), "AccessDenied")
	w.check("without the storage", run, everything)
	w.round()
	w.check("later", run, nothing)
}

// TestWorkItems: the items are a backlog and stay, with and without runs
// (ADR-0038). Their runs go as before.
func TestWorkItems(t *testing.T) {
	w := newWorld(t)
	item := func(days int) uuid.UUID {
		id := uuid.New()
		w.exec(`INSERT INTO work_items (id, repository_id, type, title, body, created_by, updated_at)
			VALUES ($1, $2, 'bug_fix', 't', 'b', $2, now() - make_interval(days => $3))`, id, w.repository, days)
		return id
	}
	fresh, old := item(179), item(1000)
	run := w.run(w.repository, 400)
	w.round()
	w.check("an expired run", run, nothing)
	for _, id := range []uuid.UUID{fresh, old, run} { // the item of the run has its id
		require.Equal(t, 1, w.count("work_items WHERE id = $1", id))
		require.Equal(t, 0, w.count("events WHERE type = 'work_item.deleted' AND work_item_id = $1", id))
	}
}

// TestServiceCannotDeleteEarly tries what a compromised service could.
func TestServiceCannotDeleteEarly(t *testing.T) {
	w := newWorld(t)
	run := w.run(w.repository, 20)
	var deleted bool
	require.NoError(t, w.service.QueryRow(t.Context(), "SELECT delete_expired_run($1)", run).Scan(&deleted))
	require.False(t, deleted)
	for _, sql := range []string{
		"UPDATE data_rules SET run_days = 45", "DELETE FROM data_rules", "INSERT INTO data_rules (repository_id, run_days) SELECT id, 45 FROM repositories",
		"DELETE FROM gate_results", "DELETE FROM approvals", "DELETE FROM run_manifests",
		// A function or table of its own would be used with the rights of the owner.
		"CREATE FUNCTION now() RETURNS timestamptz LANGUAGE sql RETURN 'infinity'::timestamptz", "CREATE TEMP TABLE runs (id uuid)",
	} {
		_, err := w.service.Exec(t.Context(), sql)
		require.ErrorContains(t, err, "SQLSTATE 42501", sql)
	}
	_, err := w.admin.Exec(t.Context(), "UPDATE data_rules SET run_days = 44")
	require.ErrorContains(t, err, "data_rules_run_days_check")
	w.check("20 days", run, everything)
}

func TestTranscript(t *testing.T) {
	w := newWorld(t)
	method, err := auth.NewMethod(func(name string) string { return map[string]string{"AUTH": "dev", "ENVIRONMENT": "dev"}[name] })
	require.NoError(t, err)
	sessions := &auth.Sessions{Pool: w.api, Issuer: method.Issuer()}
	options := connect.WithInterceptors(sessions.Check())
	mux := http.NewServeMux()
	mux.Handle(method.Handler(sessions, options))
	mux.Handle(tadav1connect.NewTranscriptServiceHandler(API{Pool: w.api}, options))
	server := httptest.NewServer(mux)
	defer server.Close()
	client := tadav1connect.NewTranscriptServiceClient(http.DefaultClient, server.URL)
	tokens := map[string]string{}
	read := func(user string, run uuid.UUID) (*tadav1.GetTranscriptResponse, error) {
		t.Helper()
		request := connect.NewRequest(&tadav1.GetTranscriptRequest{RunId: run.String()})
		if user != "" && tokens[user] == "" {
			login, err := tadav1connect.NewDevLoginServiceClient(http.DefaultClient, server.URL).DevLogin(t.Context(), connect.NewRequest(&tadav1.DevLoginRequest{User: user}))
			require.NoError(t, err)
			tokens[user] = login.Msg.SessionToken
		}
		if user != "" {
			request.Header().Set("Authorization", "Bearer "+tokens[user])
		}
		answer, err := client.GetTranscript(t.Context(), request)
		if err != nil {
			return nil, err
		}
		return answer.Msg, nil
	}
	refused := func(code connect.Code, user string, run uuid.UUID) {
		t.Helper()
		entries := w.count("events WHERE type = 'transcript.read'")
		_, err := read(user, run)
		require.Equal(t, code, connect.CodeOf(err), "%s: %v", user, err)
		require.Equal(t, entries, w.count("events WHERE type = 'transcript.read'"))
	}

	run := w.run(w.repository, 1)
	refused(connect.CodeUnauthenticated, "", run)
	refused(connect.CodePermissionDenied, "viewer", run)
	refused(connect.CodeNotFound, "admin", uuid.New())

	answer, err := read("operator", run)
	require.NoError(t, err)
	require.Len(t, answer.Events, 1)
	require.Equal(t, "implement tool_call terminal ls", strings.Join([]string{answer.Events[0].Step, answer.Events[0].Type, answer.Events[0].Tool, answer.Events[0].Text}, " "))
	entry := func() (login string, repository, item uuid.UUID) {
		t.Helper()
		require.NoError(t, w.admin.QueryRow(t.Context(), `SELECT p.login, e.repository_id, e.work_item_id FROM events e JOIN people p ON p.id = e.person_id
			WHERE e.type = 'transcript.read' AND e.run_id = $1 AND e.service = 'api' ORDER BY e.id DESC LIMIT 1`, run).Scan(&login, &repository, &item))
		return login, repository, item
	}
	login, repository, item := entry()
	require.Contains(t, login, "operator")
	require.Equal(t, []uuid.UUID{w.repository, run}, []uuid.UUID{repository, item})

	// Without the entry, nobody gets the text.
	w.exec("REVOKE INSERT (type) ON events FROM tada_api")
	_, err = read("operator", run)
	w.exec("GRANT INSERT (type) ON events TO tada_api")
	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))

	// The rule of this repository, and not of another one.
	w.exec("INSERT INTO data_rules (repository_id, transcript_role) VALUES ($1, 'approver')", w.repository)
	refused(connect.CodePermissionDenied, "operator", run)
	_, err = read("approver", run)
	require.NoError(t, err)
	_, err = read("operator", w.run(w.newRepository(), 1))
	require.NoError(t, err)

	expired := w.run(w.repository, 31)
	w.round()
	refused(connect.CodeNotFound, "admin", expired)
	_, err = read("admin", expired)
	require.ErrorContains(t, err, "the transcript was deleted on ")
}
