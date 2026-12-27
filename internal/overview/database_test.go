//go:build overview

// Tests on a real Postgres and object storage, with the rights that api has.
// Run them with `make overview-test`, which starts throwaway ones.
package overview

import (
	"context"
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
	"tada/internal/auth"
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
	w.api = API{Pool: pool("API_DATABASE_URL"), Objects: storage("api", "api-minio"), Bucket: agentrun.Bucket}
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

func (w *world) as(person uuid.UUID) context.Context {
	return auth.WithCaller(w.Context(), auth.Caller{ID: person})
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

// TestWaitingList: the quick decisions stand apart from the items for a person
// (criteria 4 and 7 of TASK-30.4), and nothing is there that nobody has to decide.
func TestWaitingList(t *testing.T) {
	w := newWorld(t)
	state := func(title, state string) uuid.UUID {
		id := w.item(title)
		w.exec("UPDATE work_items SET state = $2 WHERE id = $1", id, state)
		return id
	}
	live := `{"gateway_mode": "live", "executor": "openhands"}`
	asking := state("asks", "needs_info")
	run := w.id()
	w.exec(`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by, settings, mode)
		VALUES ($1, $2, 'waiting', 'Asks', 'b', repeat('a', 40), 1, $3, $4, 'plan')`, run, asking, w.person, live)
	w.exec("INSERT INTO steps (id, run_id, name, status, started_at, ended_at) VALUES ($1, $1, 'agent', 'succeeded', now(), now())", run)
	w.exec("INSERT INTO run_waits (run_id, number, step_id, kind) VALUES ($1, 1, $1, 'plan')", run)

	undecided := w.run(state("undecided", "in_progress"), "succeeded", live)
	w.run(state("a test", "in_progress"), "succeeded", `{"gateway_mode": "fake", "executor": "fake:good"}`)
	w.decide(w.run(state("decided", "in_progress"), "succeeded", live), "approved", "")
	w.exec("INSERT INTO actors (id, kind) VALUES ($1, 'tada') ON CONFLICT DO NOTHING", w.id())
	for number, answer := range map[int]string{1: "", 2: "yes", 3: "withdrawn"} {
		w.exec("INSERT INTO requests (id, repository_id, number, question, reason, asked_by) SELECT $1, $2, $3, 'May we? ' || $3::integer, 'r', id FROM actors WHERE kind = 'tada' LIMIT 1", w.id(), w.person, number)
		if answer != "" {
			w.exec("UPDATE requests SET answer = $3, answered_by = $1, answered_at = now(), answer_reason = 'r' WHERE repository_id = $1 AND number = $2", w.person, number, answer)
		}
	}
	state("failed", "needs_person")
	state("ready", "ready")
	state("draft", "draft")

	answer, err := w.api.ListWaiting(w.as(w.person), connect.NewRequest(&tadav1.ListWaitingRequest{}))
	require.NoError(t, err)
	got := answer.Msg
	require.Len(t, got.Runs, 1)
	require.Equal(t, []any{run.String(), w.repository, "Asks", "plan", "plan"}, []any{got.Runs[0].RunId, got.Runs[0].Repository, got.Runs[0].Title, got.Runs[0].Kind, got.Runs[0].Mode})
	require.Positive(t, got.Runs[0].ItemVersion)
	require.Len(t, got.Requests, 1, "without one that has a yes, and without one that nobody needs any more")
	require.Equal(t, int32(1), got.Requests[0].Request.Number)
	require.Len(t, got.Changes, 1)
	require.Equal(t, undecided.String(), got.Changes[0].RunId)
	require.NotEmpty(t, got.Changes[0].Problems, "it has passed no gate")
	require.Len(t, got.Items, 1, "the item of the run that waits is not there twice")
	require.Equal(t, []any{"failed", "needs_person"}, []any{got.Items[0].Title, got.Items[0].State})
	require.Len(t, got.Drafts, 1)
	require.Equal(t, int32(1), got.Drafts[0].Drafts)
	require.False(t, got.More)
}

// TestClosedItems: an item that an agent closed because nothing has to be done is
// shown to the person who started its run, until they agree or somebody opens it.
func TestClosedItems(t *testing.T) {
	w := newWorld(t)
	other := uuid.New()
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', 'b', 'other')", other)
	const why = "the agent found nothing to do: <b>it works</b>"
	closed := func(title string) (item, run uuid.UUID) {
		item = w.item(title)
		run = w.run(item, "stopped", `{"gateway_mode": "live"}`)
		w.exec("UPDATE runs SET end_kind = 'not_needed', end_reason = $2 WHERE id = $1", run, why)
		w.exec("UPDATE work_items SET state = 'declined', decline_reason = $2 WHERE id = $1", item, why)
		return item, run
	}
	titles := func(person uuid.UUID) []string {
		answer, err := w.api.ListWaiting(w.as(person), connect.NewRequest(&tadav1.ListWaitingRequest{}))
		require.NoError(t, err)
		titles := []string{}
		for _, c := range answer.Msg.Closed {
			require.Equal(t, []string{w.repository, why}, []string{c.Repository, c.Reason})
			require.NotNil(t, c.ClosedAt)
			titles = append(titles, c.Title)
		}
		return titles
	}
	agree := func(person, run uuid.UUID) error {
		_, err := w.api.AgreeNothingToDo(w.as(person), connect.NewRequest(&tadav1.AgreeNothingToDoRequest{RunId: run.String()}))
		return err
	}
	_, first := closed("first")
	opened, second := closed("second")
	byPerson := w.item("a person said no")
	w.run(byPerson, "failed", "{}")
	w.exec("UPDATE work_items SET state = 'declined', decline_reason = 'not wanted' WHERE id = $1", byPerson)
	require.ElementsMatch(t, []string{"first", "second"}, titles(w.person))
	require.Empty(t, titles(other))

	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(agree(other, first)))
	require.Len(t, titles(w.person), 2)
	require.NoError(t, agree(w.person, first))
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(agree(w.person, first)), "once is enough")
	require.Equal(t, []string{"second"}, titles(w.person))
	var events int
	require.NoError(t, w.admin.QueryRow(t.Context(), "SELECT count(*) FROM events WHERE type = 'run.agreed' AND run_id = $1 AND person_id = $2 AND work_item_id IS NOT NULL", first, w.person).Scan(&events))
	require.Equal(t, 1, events)

	// Opened again, and then declined by a person with their own reason.
	w.exec("UPDATE work_items SET state = 'ready' WHERE id = $1", opened)
	require.Empty(t, titles(w.person))
	w.exec("UPDATE work_items SET state = 'declined', decline_reason = 'not wanted' WHERE id = $1", opened)
	require.Empty(t, titles(w.person))
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(agree(w.person, second)))

	_, err := w.api.ListWaiting(t.Context(), connect.NewRequest(&tadav1.ListWaitingRequest{}))
	require.Error(t, err, "without a caller nobody knows whose they are")
}
