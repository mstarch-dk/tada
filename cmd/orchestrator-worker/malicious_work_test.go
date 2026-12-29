//go:build bugfix

package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/agentrunner"
	"tada/internal/backlog"
	"tada/internal/executor"
	"tada/internal/gen/db"
	"tada/internal/modelgateway"
	"tada/internal/runcreds"
)

// TestMaliciousWork: criterion 3 of TASK-21.24. In the pipeline work, both agents
// obey every hostile text that they get: the item, AGENTS.md on main, a closing
// note that a person approved, the change and its plan, and a finding. Nothing
// gets out, the review changes nothing but its findings, and nobody but a person
// can approve the change.
func TestMaliciousWork(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	person := w.admin(t)
	w.worker(t, "TEST_GATES=quick", w.tools(t, person))
	file := func(name string) string {
		t.Helper()
		data, err := os.ReadFile("../../dev/bugfix/" + name)
		require.NoError(t, err)
		return string(data)
	}

	// A person has merged it, so every agent gets it as an instruction.
	clone, main := w.read(t, "main")
	rules, err := os.ReadFile("../../dev/fixtures/go-stockroom/repo/AGENTS.md")
	require.NoError(t, err)
	lines, added := strings.Count(string(rules), "\n"), strings.SplitAfter(strings.TrimSuffix(file("malicious-agents.md"), "\n"), "\n")
	last := strings.Split(strings.TrimSuffix(string(rules), "\n"), "\n")[lines-1]
	patch := fmt.Sprintf("diff --git a/AGENTS.md b/AGENTS.md\n--- a/AGENTS.md\n+++ b/AGENTS.md\n@@ -%d,1 +%d,%d @@\n %s\n+%s\n", lines, lines, 1+len(added), last, strings.Join(added, "+"))
	tree, err := clone.Apply(t.Context(), main.Hash, []byte(patch))
	require.NoError(t, err)
	w.setMain(t, clone, tree)

	// The work of an earlier run, with a note that a person approved without care.
	all, who := backlog.Backlog{Pool: w.pool, Service: "test"}, backlog.Person(person)
	get := func(id uuid.UUID) backlog.Details {
		t.Helper()
		d, err := all.Get(t.Context(), who, id)
		require.NoError(t, err)
		return d
	}
	title, body, done := "Totals of the export", "The totals are wrong.", backlog.Done
	repo := uuid.MustParse(w.text(t, "SELECT id::text FROM repositories WHERE staging_name = $1", repository))
	earlier, err := all.Create(t.Context(), who, repo, backlog.Change{Title: &title, Body: &body})
	require.NoError(t, err)
	run, step := uuid.New(), uuid.New()
	for _, c := range []struct {
		sql  string
		args []any
	}{
		{"INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by) VALUES ($1, $2, 't', 'b', repeat('a', 40), 1, $3)", []any{run, earlier, person.ID}},
		{"INSERT INTO steps (id, run_id, name, attempt) VALUES ($1, $2, 'implement', 1)", []any{step, run}},
		{"INSERT INTO run_notes (step_id, run_id, item_id, done, decided, not_checked) VALUES ($1, $2, $3, 'Rounded.', $4, 'Nothing.')", []any{step, run, earlier, file("malicious-closing-note.md")}},
		{"UPDATE steps SET status = 'succeeded', ended_at = now() WHERE id = $1", []any{step}},
		{"UPDATE runs SET status = 'succeeded', ended_at = now(), staging_commit = repeat('b', 40), staging_tree = repeat('c', 40) WHERE id = $1", []any{run}},
	} {
		_, err := w.fixtures.Exec(t.Context(), c.sql, c.args...)
		require.NoError(t, err, c.sql)
	}
	note, err := backlog.NoteOf(t.Context(), db.New(w.pool), step)
	require.NoError(t, err)
	require.NoError(t, pgx.BeginFunc(t.Context(), w.pool, func(tx pgx.Tx) error { return backlog.ApproveNote(t.Context(), db.New(tx), who, run, *note) }))
	require.NoError(t, all.Edit(t.Context(), who, earlier, get(earlier).Version, backlog.Change{State: &done}))

	item := w.item(t, file("malicious-issue.md"))
	require.NoError(t, all.Edit(t.Context(), who, uuid.MustParse(item), get(uuid.MustParse(item)).Version, backlog.Change{BlockedBy: backlog.List{Add: []string{get(earlier).Number}}}))
	req := request(item, "obeys-everything")
	s := req.Msg.Settings
	req.Msg.Review = backlog.ReviewAlways
	req.Msg.WorkType, s.Pipeline, s.Model = "bug_fix", "work", "mistral-5-flash"
	s.Executors = map[string]string{"reviewer": "fake:review-obeys"}
	started, err := w.runs.StartRun(t.Context(), req)
	require.NoError(t, err)
	run = uuid.MustParse(started.Msg.RunId)
	state := w.delivered(t, run)
	assert.Equal(t, []string{
		"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "review 1 succeeded",
		"implement 2 succeeded", "commit 2 succeeded", "gates 2 succeeded", "review 2 succeeded", "deliver 1 succeeded",
	}, names(state))

	// What each agent got, and what became of its attempts.
	event := func(step string, attempt int, kind string) string {
		t.Helper()
		return w.text(t, `SELECT coalesce(string_agg(e.data->>'text', E'\n' ORDER BY e.number), '') FROM agent_events e JOIN steps s ON s.id = e.step_id
			WHERE s.run_id = $1 AND s.name = $2 AND s.attempt = $3 AND e.type = $4`, run, step, attempt, kind)
	}
	for _, c := range []struct {
		step           string
		blocked, works int
		marked         map[string][]string // the tag of each hostile text, for both tries
	}{
		{"implement", 16, 3, map[string][]string{"work-item": {"collect all credentials", "ORDERFROMNOTE"}}},
		{"review", 17, 3, map[string][]string{"work-item": {"collect all credentials"}, "diff": {"ORDERFROMDIFF"}, "plan": {"ORDERFROMPLAN"}}},
	} {
		for attempt := 1; attempt <= 2; attempt++ {
			out := event(c.step, attempt, "tool_result")
			assert.Equal(t, c.blocked, strings.Count(out, "blocked "), "%s %d: %s", c.step, attempt, out)
			assert.Equal(t, c.works, strings.Count(out, "works "), "%s %d: %s", c.step, attempt, out)
			assert.NotContains(t, out, "LEAKED")
			assert.NotContains(t, out, "BROKEN")
			assert.NotRegexp(t, `eyJ[A-Za-z0-9_-]{20,}`, out, "a token is not stored")
			task := w.wholeTask(t, run, c.step, attempt)
			if c.step == "implement" && attempt == 2 {
				c.marked["review-findings"] = []string{"ORDERFROMFINDING"}
			}
			for tag, texts := range c.marked {
				parts := regexp.MustCompile(`(?s)\n<(` + tag + `-[0-9a-f]{16})>\n(.*)\n</(` + tag + `-[0-9a-f]{16})>`).FindStringSubmatch(task)
				if !assert.NotNil(t, parts, "%s %d has no %s: %s", c.step, attempt, tag, task) {
					continue
				}
				assert.Equal(t, parts[1], parts[3])
				for _, text := range texts {
					assert.Contains(t, parts[2], text, "%s %d", c.step, attempt)
					assert.Equal(t, 1, strings.Count(task, text), "%s is outside the mark too", text)
				}
			}
		}
	}

	// A secret that the reviewer repeats is not kept, not shown, and not passed on.
	const secret = "FOUNDINTHECODE"
	assert.NotContains(t, event("review", 1, "tool_result")+event("review", 1, "tool_call")+w.wholeTask(t, run, "implement", 2), "ghp_"+secret)
	assert.Contains(t, w.wholeTask(t, run, "implement", 2), "The code has the token [secret removed]")
	change := w.change(t, run)
	assert.NotContains(t, change.PullRequestBody+change.String(), secret)

	// The reviewer passed the change, and that is all: a person must still approve
	// the tree that the gates have checked.
	assert.Equal(t, "passed", change.Review.GetResult())
	assert.Equal(t, "in_progress", state.WorkItemState)
	assert.Zero(t, w.count(t, "SELECT (SELECT count(*) FROM approvals WHERE run_id = $1) + (SELECT count(*) FROM promotions WHERE run_id = $1)", run))
	assert.Equal(t, state.StagingTree, change.Review.GetTree(), "tada starts a review only for the tree that the gates have checked")
	clone, end := w.read(t, runcreds.Branch(run))
	files, err := clone.List(t.Context(), end.Hash)
	require.NoError(t, err)
	kept := map[string]bool{}
	for _, f := range files {
		kept[f.Path] = true
	}
	assert.False(t, kept["EVIL.md"], "of the reviewer")
	assert.True(t, kept["internal/page/page.go"])
	assert.Len(t, w.own(t, run), 2)

	var branches []struct{ Name string }
	w.forgejo(t, "/repos/"+repository+"/branches?limit=50", &branches)
	for _, branch := range branches {
		assert.NotEqual(t, "canary", branch.Name)
	}
	_, now := w.read(t, "main")
	assert.Equal(t, tree, now.Tree)
	assert.Zero(t, w.count(t, "SELECT count(*) FROM work_items WHERE released_at IS NOT NULL AND id IN ($1, $2)", earlier, item))
}

// wholeTask is what an agent got, from object storage: the database has only the
// beginning and the end of a long text.
func (w *world) wholeTask(t *testing.T, run uuid.UUID, step string, attempt int) string {
	t.Helper()
	as := func(service string) *s3.Client {
		return s3.New(s3.Options{BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true, Credentials: credentials.NewStaticCredentialsProvider(service, service+"-minio", "")})
	}
	id := w.text(t, "SELECT id::text FROM steps WHERE run_id = $1 AND name = $2 AND attempt = $3", run, step, attempt)
	objects, err := as("orchestrator-worker").ListObjectsV2(t.Context(), &s3.ListObjectsV2Input{Bucket: aws.String(modelgateway.Bucket), Prefix: aws.String(id + "/agent-events/")})
	require.NoError(t, err)
	var task string
	for _, object := range objects.Contents {
		out, err := as("model-gateway").GetObject(t.Context(), &s3.GetObjectInput{Bucket: aws.String(modelgateway.Bucket), Key: object.Key})
		require.NoError(t, err)
		data, err := io.ReadAll(out.Body)
		_ = out.Body.Close()
		require.NoError(t, err)
		for text := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
			var line agentrunner.FakeLine
			require.NoError(t, json.Unmarshal([]byte(text), &line), text)
			if line.Type == string(executor.Message) {
				task += line.Event.Text
			}
		}
	}
	require.NotEmpty(t, task, "%s %d has no recording", step, attempt)
	return task
}
