//go:build overview

// Tests on a real Postgres and object storage, with the rights that api has.
// Run them with `make overview-test`, which starts throwaway ones.
package overview

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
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
	tadav1 "tada/internal/gen/proto/tada/v1"
)

type world struct {
	*testing.T
	admin      *pgxpool.Pool
	worker     *s3.Client
	api        API
	person     uuid.UUID
	repository string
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
	w := &world{T: t, admin: pool("ADMIN_DATABASE_URL"), worker: storage("orchestrator-worker", "orchestrator-worker-minio"), person: uuid.New()}
	w.api = API{Pool: pool("DATABASE_URL"), Objects: storage("api", "api-minio"), Bucket: agentrun.Bucket}
	w.repository = "acme/" + w.person.String()
	w.exec("TRUNCATE people, repositories CASCADE")
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', 'a', 'somebody')", w.person)
	w.exec("INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $2, $2)", w.person, w.repository)
	return w
}

func (w *world) exec(sql string, args ...any) {
	w.Helper()
	_, err := w.admin.Exec(w.Context(), sql, args...)
	require.NoError(w, err, sql)
}

func (w *world) id() uuid.UUID {
	w.Helper()
	id, err := uuid.NewV7()
	require.NoError(w, err)
	return id
}

func (w *world) item(title string) uuid.UUID {
	w.Helper()
	id := w.id()
	w.exec("INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $2, 'bug_fix', $3, 'b', $2)", id, w.person, title)
	return id
}

// run makes a run that has ended, with a tree in staging unless it failed.
func (w *world) run(item uuid.UUID, status, settings string) uuid.UUID {
	w.Helper()
	id := w.id()
	w.exec(`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by, ended_at, settings, staging_commit, staging_tree)
		SELECT $1, $2, $3::text, 't', 'b', repeat('a', 40), 1, $4, now(), $5::jsonb, c, c FROM (SELECT CASE WHEN $3::text = 'succeeded' THEN repeat('a', 40) END AS c) x`,
		id, item, status, w.person, settings)
	return id
}

func (w *world) decide(run uuid.UUID, decision, promotion string) {
	w.Helper()
	w.exec(`INSERT INTO approvals (id, run_id, tree_hash, decision, reason, is_exception, decided_by) VALUES ($1, $1, repeat('a', 40), $2, 'why', true, $3)`, run, decision, w.person)
	if promotion != "" {
		w.exec(`INSERT INTO promotions (id, run_id, approval_id, tree_hash, staging_commit, repository_id, status, pull_request_number, merge_commits, merged_at)
			VALUES ($1, $1, $1, repeat('a', 40), repeat('c', 40), $2, $3, 1, CASE WHEN $3 = 'merged' THEN ARRAY[repeat('d', 40)] ELSE '{}' END, CASE WHEN $3 = 'merged' THEN now() END)`,
			run, w.person, promotion)
	}
}

func (w *world) runs(req *tadav1.ListRunsRequest) *tadav1.ListRunsResponse {
	w.Helper()
	answer, err := w.api.ListRuns(w.Context(), connect.NewRequest(req))
	require.NoError(w, err)
	return answer.Msg
}

func TestLists(t *testing.T) {
	w := newWorld(t)
	first, second := w.item("first"), w.item("second")
	want := map[string]string{}
	add := func(change, status string) uuid.UUID {
		id := w.run(first, status, `{"gateway_mode": "live", "executor": "openhands"}`)
		want[id.String()] = change
		return id
	}
	add("", "failed")
	undecided := add("undecided", "succeeded")
	w.decide(add("approved", "succeeded"), "approved", "")
	w.decide(add("rejected", "succeeded"), "rejected", "")
	w.decide(add("open", "succeeded"), "approved", "open")
	w.decide(add("merged", "succeeded"), "approved", "merged")
	back := add("withdrawn", "succeeded")
	w.decide(back, "approved", "closed")
	w.exec("UPDATE runs SET withdrawn_at = now(), withdrawn_reason = 'rejected: why' WHERE id = $1", back)

	got := map[string]string{}
	all := w.runs(&tadav1.ListRunsRequest{})
	for _, r := range all.Runs {
		got[r.Id] = r.Change
		require.Equal(t, w.repository, r.Repository)
		require.False(t, r.MadeUp)
	}
	require.Equal(t, want, got)
	require.False(t, all.More)
	require.Equal(t, back.String(), all.Runs[0].Id, "the newest first")

	open := w.runs(&tadav1.ListRunsRequest{Undecided: true})
	require.Len(t, open.Runs, 1)
	require.Equal(t, undecided.String(), open.Runs[0].Id)

	require.Empty(t, w.runs(&tadav1.ListRunsRequest{WorkItemId: second.String()}).Runs)
	last := w.run(second, "failed", `{"gateway_mode": "fake", "executor": "fake:good"}`)
	require.True(t, w.runs(&tadav1.ListRunsRequest{WorkItemId: second.String()}).Runs[0].MadeUp)

	items, err := w.api.ListWorkItems(t.Context(), connect.NewRequest(&tadav1.ListWorkItemsRequest{}))
	require.NoError(t, err)
	require.Len(t, items.Msg.WorkItems, 2)
	newest := items.Msg.WorkItems[0]
	require.Equal(t, []any{"second", int32(1), last.String(), "failed"}, []any{newest.Title, newest.Runs, newest.LastRunId, newest.LastRunStatus})
	require.Equal(t, int32(7), items.Msg.WorkItems[1].Runs)
	require.Regexp(t, `^[A-Z][A-Z0-9]*-2$`, newest.Number)
	require.Len(t, items.Msg.Repositories, 1)
	require.Equal(t, []any{w.repository, w.repository, int32(2), int32(0)},
		[]any{items.Msg.Repositories[0].Name, items.Msg.Repositories[0].Product, items.Msg.Repositories[0].OpenItems, items.Msg.Repositories[0].DoneItems})

	// The runs of an evaluation are nobody's work.
	w.exec("UPDATE repositories SET staging_name = 'evals', product_name = 'evals'")
	require.Empty(t, w.runs(&tadav1.ListRunsRequest{}).Runs)
	items, err = w.api.ListWorkItems(t.Context(), connect.NewRequest(&tadav1.ListWorkItemsRequest{}))
	require.NoError(t, err)
	require.Empty(t, items.Msg.WorkItems)
	require.Empty(t, items.Msg.Repositories)

	for _, bad := range []*tadav1.ListRunsRequest{{Before: "x"}, {WorkItemId: "x"}} {
		_, err := w.api.ListRuns(t.Context(), connect.NewRequest(bad))
		require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	}
}

// TestPagesOfAList: every row once, also with more rows than a page has.
func TestPagesOfAList(t *testing.T) {
	w := newWorld(t)
	for range pageSize + 3 {
		w.run(w.item("one of many"), "failed", "{}")
	}
	seen := map[string]bool{}
	before := ""
	for page := 0; ; page++ {
		require.Less(t, page, 3)
		answer := w.runs(&tadav1.ListRunsRequest{Before: before})
		for _, r := range answer.Runs {
			require.False(t, seen[r.Id])
			seen[r.Id] = true
			before = r.Id
		}
		if !answer.More {
			break
		}
	}
	require.Len(t, seen, pageSize+3)
	items, err := w.api.ListWorkItems(t.Context(), connect.NewRequest(&tadav1.ListWorkItemsRequest{}))
	require.NoError(t, err)
	require.True(t, items.Msg.More)
	rest, err := w.api.ListWorkItems(t.Context(), connect.NewRequest(&tadav1.ListWorkItemsRequest{Before: items.Msg.WorkItems[pageSize-1].Id}))
	require.NoError(t, err)
	require.Len(t, rest.Msg.WorkItems, 3)
	require.Empty(t, rest.Msg.Repositories, "the first page has them")
	require.False(t, rest.Msg.More)
}

func TestGateEvidence(t *testing.T) {
	w := newWorld(t)
	run := w.run(w.item("evidence"), "failed", "{}")
	const report = `{"results": [{"gate": "tests", "outcome": "failed", "commands": [{"run": "go test", "exit_code": 1, "output": "<b>no</b>"}]}]}`
	sum := sha256.Sum256([]byte(report))
	w.exec("INSERT INTO steps (id, run_id, name, status, ended_at) VALUES ($1, $1, 'gates', 'failed', now())", run)
	key := run.String() + "/gates/" + hex.EncodeToString(sum[:]) + ".json"
	put := func(key, body string) {
		_, err := w.worker.PutObject(t.Context(), &s3.PutObjectInput{Bucket: aws.String(agentrun.Bucket), Key: aws.String(key), Body: strings.NewReader(body)})
		require.NoError(t, err)
	}
	put(key, report)
	w.exec("INSERT INTO artifacts (id, step_id, type, object_key, sha256, size_bytes) VALUES ($1, $1, 'gate_report', $2, $3, $4)", run, key, hex.EncodeToString(sum[:]), len(report))
	w.exec("INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary, not_checked, evidence_artifact_id) VALUES ($1, 'tests', repeat('a', 40), 'failed', 's', '{}', $1)", run)
	get := func(step, gate string) (string, error) {
		answer, err := w.api.GetGateEvidence(t.Context(), connect.NewRequest(&tadav1.GetGateEvidenceRequest{StepId: step, Gate: gate}))
		if err != nil {
			return "", err
		}
		return answer.Msg.ResultJson, nil
	}
	got, err := get(run.String(), "tests")
	require.NoError(t, err)
	require.JSONEq(t, `{"gate": "tests", "outcome": "failed", "commands": [{"run": "go test", "exit_code": 1, "output": "<b>no</b>"}]}`, got)
	_, err = get(run.String(), "build")
	require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	_, err = get(uuid.NewString(), "tests")
	require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	// Something else is there now.
	put(key, `{"results": []}`)
	_, err = get(run.String(), "tests")
	require.Equal(t, connect.CodeInternal, connect.CodeOf(err))
	require.NotContains(t, err.Error(), key, "the client learns nothing about it")

	// api reads the reports, and no patches or baselines.
	for _, other := range []string{run.String() + "/patch/1.patch", "baselines/e/1.json"} {
		put(other, "x")
		_, err := w.api.Objects.GetObject(t.Context(), &s3.GetObjectInput{Bucket: aws.String(agentrun.Bucket), Key: aws.String(other)})
		require.ErrorContains(t, err, "AccessDenied", other)
	}
	// Too large to show.
	w.exec("UPDATE artifacts SET size_bytes = $2 WHERE id = $1", run, maxReport+1)
	_, err = get(run.String(), "tests")
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}
