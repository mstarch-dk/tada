//go:build postgres

// Tests with a real Postgres: `make scoreboard-test` starts a throwaway one. No
// real model has made these runs.
package scoreboard

import (
	"os"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/promotion"
)

type world struct {
	*testing.T
	pool       *pgxpool.Pool
	person     uuid.UUID
	repository string
}

func newWorld(t *testing.T, repository string) world {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL")) // prepares what no service may do
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	w := world{t, pool, uuid.New(), repository}
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $1::uuid::text, 'owner')", w.person)
	w.exec("INSERT INTO repositories (staging_name, product_name) VALUES ($1, $1 || '-product')", repository)
	return w
}

func (w world) exec(sql string, args ...any) {
	w.Helper()
	_, err := w.pool.Exec(w.Context(), sql, args...)
	require.NoError(w, err, sql)
}

func (w world) item() uuid.UUID {
	w.Helper()
	id := uuid.New()
	w.exec("INSERT INTO work_items (id, repository_id, type, title, body, state) SELECT $1, id, 'bug', 't', 'b', 'in_progress' FROM repositories WHERE staging_name = $2", id, w.repository)
	return id
}

type runOf struct {
	mode, pipeline, kind, status string
	daysAgo                      int
	change                       bool
}

func (w world) run(item uuid.UUID, r runOf) uuid.UUID {
	w.Helper()
	id := uuid.New()
	tree := ""
	if r.change {
		tree = "a"
	}
	w.exec(`INSERT INTO runs (id, work_item_id, title, body, started_by, base_commit, cost_limit_microeuro, settings, status, work_type, created_at, ended_at, staging_commit, staging_tree)
		VALUES ($1, $2, 't', 'b', $3, repeat('a', 40), 1, jsonb_build_object('gateway_mode', $4::text, 'pipeline', $5::text), $6::text, nullif($7::text, ''),
			now() - make_interval(days => $8::int) - interval '1 hour', CASE WHEN $6::text <> 'running' THEN now() - make_interval(days => $8::int) END, nullif(repeat($9::text, 40), ''), nullif(repeat($9::text, 40), ''))`,
		id, item, w.person, r.mode, r.pipeline, r.status, r.kind, r.daysAgo, tree)
	return id
}

// step adds one of ten minutes. Without a model, it is one of the gates.
func (w world) step(run uuid.UUID, name, model, mode, executor string, cost int) uuid.UUID {
	w.Helper()
	id := uuid.New()
	w.exec("INSERT INTO steps (id, run_id, name, attempt, status, started_at, ended_at) SELECT $1, $2, $3, count(*) + 1, 'succeeded', now() - interval '10 minutes', now() FROM steps WHERE run_id = $2", id, run, name)
	if model == "" {
		return id
	}
	if name == "review" {
		w.exec("INSERT INTO agent_runs (step_id, executor, reason, output_file, ended_at) VALUES ($1, $2, 'failed', 'findings.json', now())", id, executor)
	} else {
		w.exec("INSERT INTO agent_runs (step_id, executor, reason, output_tool, ended_at) VALUES ($1, $2, 'finished', 'x', now())", id, executor)
	}
	w.exec(`INSERT INTO run_manifests (step_id, tada_version, executor, executor_version, model, gateway_mode, data_level, image_digest, environment_sha256, prompt_sha256)
		VALUES ($1, 'abc', $2, '1', $3, $4, 'eu', 'x', repeat('a', 64), repeat('a', 64))`, id, executor, model, mode)
	w.exec("INSERT INTO model_calls (step_id, provider, endpoint, model, status, ended_at, cost_microeuro) VALUES ($1, 'p', 'e', $2, 'succeeded', now(), $3)", id, model, cost)
	return id
}

func (w world) merge(run uuid.UUID, edited *bool, reverted bool) {
	w.Helper()
	approval, promoted := uuid.New(), uuid.New()
	w.exec("INSERT INTO approvals (id, run_id, tree_hash, decision, is_exception, decided_by) VALUES ($1, $2, repeat('a', 40), 'approved', false, $3)", approval, run, w.person)
	w.exec(`INSERT INTO promotions (id, run_id, approval_id, tree_hash, staging_commit, repository_id, status, pull_request_number, merge_commits, merged_at)
		SELECT $1, $2, $3, repeat('a', 40), repeat('a', 40), id, 'merged', 1, ARRAY[repeat('b', 40)], now() FROM repositories WHERE staging_name = $4`, promoted, run, approval, w.repository)
	w.exec("INSERT INTO outcome_metrics (promotion_id, code_edited) VALUES ($1, $2)", promoted, edited)
	if reverted {
		w.exec("WITH e AS (INSERT INTO events (type, service) VALUES ('promotion.reverted', 'test') RETURNING id) UPDATE outcome_metrics SET reverted_at = now(), revert_event_id = (SELECT id FROM e) WHERE promotion_id = $1", promoted)
	}
}

func (w world) class(run uuid.UUID, class, step any) {
	w.Helper()
	w.exec("INSERT INTO run_classifications (run_id, class, source, step_id, person_id) VALUES ($1, $2, 'person', $3, $4)", run, class, step, w.person)
}

func (w world) scores(days int32) *tadav1.GetScoreboardResponse {
	w.Helper()
	api, err := pgxpool.New(w.Context(), os.Getenv("API_DATABASE_URL"))
	require.NoError(w, err)
	defer api.Close()
	answer, err := API{Pool: api}.GetScoreboard(w.Context(), connect.NewRequest(&tadav1.GetScoreboardRequest{Repository: w.repository, Days: days}))
	require.NoError(w, err)
	return answer.Msg
}

// TestWorkOfModels: criteria 1 to 5 on rows as the services write them.
func TestWorkOfModels(t *testing.T) {
	w := newWorld(t, "acme/work-"+uuid.NewString())
	work := runOf{mode: "live", pipeline: "work", kind: "small_feature", status: "succeeded", change: true}
	failed := work
	failed.status, failed.change = "failed", false

	// Two tries, a review and gates in the run that was merged. Another model
	// failed before, long ago, and then the provider did.
	item := w.item()
	old := failed
	old.daysAgo = 100
	first := w.run(item, old)
	w.class(first, "wrong_approach", w.step(first, "implement", "model-a", "live", "openhands", 40))
	outage := w.run(item, failed)
	w.class(outage, "provider_outage", w.step(outage, "implement", "model-b", "live", "openhands", 5))
	good := w.run(item, work)
	w.step(good, "implement", "model-b", "live", "openhands", 100)
	w.step(good, "gates", "", "", "", 0)
	w.step(good, "implement", "model-b", "live", "openhands", 50)
	w.step(good, "review", "model-c", "live", "openhands", 10)
	w.merge(good, new(false), false)

	for _, m := range []struct {
		edited   *bool
		reverted bool
	}{{new(true), false}, {nil, false}, {new(false), true}} {
		run := w.run(w.item(), work)
		w.step(run, "implement", "model-b", "record", "openhands", 100)
		w.merge(run, m.edited, m.reverted)
	}
	// A person took this one over and changed it, before a pull request that
	// nobody changed. A takeover without a change of theirs says nothing.
	for number, landed := range map[int]bool{1: true, 2: false} {
		run := w.run(w.item(), work)
		step := w.step(run, "implement", "model-d", "live", "openhands", 100)
		w.exec("INSERT INTO run_waits (run_id, number, step_id, kind, asked_by) VALUES ($1, $2, $3, 'takeover', $4)", run, number, step, w.person)
		w.exec(`INSERT INTO takeovers (run_id, number, ready_at, base_commit, tree, change, handed, handed_tree, landed_at)
			SELECT $1, $2, now(), 'a', 'b', 'x', h.handed, CASE WHEN h.handed IS NOT NULL THEN 'c' END, CASE WHEN h.handed IS NOT NULL THEN now() END FROM (SELECT CASE WHEN $3::boolean THEN 'y'::bytea END AS handed) h`, run, number, landed)
		w.merge(run, new(false), false)
	}
	closed := w.run(w.item(), work)
	w.step(closed, "implement", "model-b", "live", "openhands", 100)
	w.exec("UPDATE runs SET withdrawn_at = now(), withdrawn_reason = $2 WHERE id = $1", closed, promotion.ClosedOnGitHub)
	unknown := w.run(w.item(), failed)
	w.step(unknown, "implement", "model-b", "live", "openhands", 100)
	wrongReview := w.run(w.item(), failed)
	w.step(wrongReview, "implement", "model-b", "live", "openhands", 100)
	w.class(wrongReview, "reviewer_miss", w.step(wrongReview, "review", "model-c", "live", "openhands", 10))
	running := work
	running.status, running.change = "running", false
	w.step(w.run(w.item(), running), "implement", "model-b", "live", "openhands", 100)
	bug := work
	bug.kind = "bug_fix"
	w.step(w.run(w.item(), bug), "implement", "model-b", "live", "openhands", 100)

	answer := w.scores(30)
	require.Len(t, answer.Scores, 5)
	a := find(t, answer.Scores, implementer, "model-a", "small_feature")
	assert.Equal(t, []int64{1, 40}, []int64{int64(a.NotFinished), a.CostMicroeuro}, "older than 30 days, but the item is not")

	d := find(t, answer.Scores, implementer, "model-d", "small_feature")
	assert.Equal(t, []int32{1, 1, 0}, []int32{d.Unchanged, d.Edited, d.EditUnknown}, "criterion 4 of TASK-21.18")

	b := find(t, answer.Scores, implementer, "model-b", "small_feature")
	assert.Equal(t, []int32{1, 1, 1, 1, 1, 0}, []int32{b.Unchanged, b.Edited, b.EditUnknown, b.Reverted, b.Closed, b.NotFinished})
	assert.Equal(t, []int32{1, 1, 1}, []int32{b.Open, b.Unclear, b.Apart})
	assert.Equal(t, int64(160+3*100+100+100), b.CostMicroeuro, "with the review, and without what is open or stands apart")
	assert.Equal(t, int64(5+110), b.CostApartMicroeuro)
	assert.InDelta(t, 0.6, b.Accepted.Value, 0.001)
	assert.InDelta(t, 660.0/3, b.CostPerAccepted.Value, 0.001)
	assert.InDelta(t, 600*(4+5)/3, b.SecondsPerAccepted.Value, 0.1)
	assert.Equal(t, int32(1), find(t, answer.Scores, implementer, "model-b", "bug_fix").Open)

	c := find(t, answer.Scores, reviewer, "model-c", "small_feature")
	assert.Equal(t, []int32{1, 1}, []int32{c.Unchanged, c.NotFinished}, "its mistake counts for it")
	assert.InDelta(t, 20, c.CostPerAccepted.Value, 0, "only its own calls")

	assert.Empty(t, answer.Rankings[0].ByAccepted)
	empty := newWorld(t, "acme/other-"+uuid.NewString())
	assert.Empty(t, empty.scores(0).Scores, "another repository")
}

// TestNoRealModel: criterion 7.
func TestNoRealModel(t *testing.T) {
	w := newWorld(t, "acme/made-up-"+uuid.NewString())
	work := runOf{mode: "live", pipeline: "work", kind: "bug_fix", status: "succeeded", change: true}
	for _, mode := range []string{"fake", "replay"} {
		r := work
		r.mode = mode
		w.step(w.run(w.item(), r), "implement", "model-a", mode, "openhands", 1)
		w.step(w.run(w.item(), work), "implement", "model-a", mode, "openhands", 1) // only its manifest says so
	}
	script := w.run(w.item(), work)
	w.step(script, "implement", "model-a", "live", "openhands", 1)
	w.step(script, "review", "model-b", "live", "fake:review", 1)
	assert.Empty(t, w.scores(0).Scores)

	evaluation := newWorld(t, "eval-"+uuid.NewString())
	evaluation.step(evaluation.run(evaluation.item(), work), "implement", "model-a", "live", "openhands", 1)
	assert.Empty(t, evaluation.scores(0).Scores)
}

// TestPlans: a plan counts once a person approved it.
func TestPlans(t *testing.T) {
	w := newWorld(t, "acme/plans-"+uuid.NewString())
	plan := func() (specification, epic uuid.UUID) {
		specification, epic = w.item(), w.item()
		w.step(w.run(specification, runOf{mode: "live", pipeline: "planner", status: "succeeded"}), "plan", "model-a", "live", "openhands", 10)
		w.exec("INSERT INTO plans (epic_id, specification_id, specification) VALUES ($1, $2, 's')", epic, specification)
		return specification, epic
	}
	_, approved := plan()
	w.exec("UPDATE plans SET approved_at = now(), approved_by = $2 WHERE epic_id = $1", approved, w.person)
	_, declined := plan()
	w.exec("UPDATE work_items SET state = 'declined', decline_reason = 'x' WHERE id = $1", declined)
	plan()
	s := find(t, w.scores(0).Scores, planner, "model-a", "plan")
	assert.Equal(t, []int32{1, 1, 1}, []int32{s.EditUnknown, s.Closed, s.Open})
}

// TestProvidersAndVersions: TASK-48.4. One provider with two models, one of which
// changed its version, also in the middle of a run.
func TestProvidersAndVersions(t *testing.T) {
	w := newWorld(t, "acme/providers-"+uuid.NewString())
	work := runOf{mode: "live", pipeline: "work", kind: "bug_fix", status: "succeeded", change: true}
	const deepseek = "deepseek/deepseek-v4.1-flash"
	call := func(step uuid.UUID, model, version, status, problem string, seconds, retries, cost int) {
		w.exec(`INSERT INTO model_calls (step_id, provider, endpoint, model, model_version, status, error, started_at, ended_at, retries, input_tokens, cache_read_tokens, output_tokens, cost_microeuro)
			VALUES ($1, 'openscale', 'e', $2, $3, $4, nullif($5, ''), now() - make_interval(secs => $6::int), now(), $7, 100, 300, 10, $8)`, step, model, version, status, problem, seconds, retries, cost)
	}
	step := func(run uuid.UUID, model string, ago int) uuid.UUID {
		id := w.step(run, "implement", model, "live", "openhands", 0)
		w.exec("DELETE FROM model_calls WHERE step_id = $1", id)
		w.exec("UPDATE steps SET started_at = now() - make_interval(mins => $2) WHERE id = $1", id, ago)
		return id
	}
	changed := w.run(w.item(), work)
	first, second := step(changed, deepseek, 30), step(changed, deepseek, 20)
	call(first, deepseek, "V-1", "succeeded", "", 10, 0, 1000)
	call(second, deepseek, "V-2", "succeeded", "", 20, 1, 1000)
	call(second, deepseek, "", "succeeded", "", 5, 0, 1000) // just after a restart of the gateway
	w.merge(changed, new(false), false)
	other := w.run(w.item(), work)
	last := step(other, "other/model", 10)
	call(last, "other/model", "", "failed", "status 503: busy", 5, 2, 0)
	call(last, "other/model", "", "failed", "status 400: no", 5, 0, 0)
	call(last, "other/model", "", "succeeded", "", 40, 0, 500)
	call(last, "other/model", "", "refused", "no money", 0, 0, 0)
	w.exec("INSERT INTO model_calls (step_id, provider, endpoint, model, status, ended_at) VALUES ($1, 'fake', 'e', $2, 'succeeded', now())", last, "other/model")

	answer := w.scores(30)
	s := find(t, answer.Scores, implementer, deepseek, "bug_fix")
	assert.Equal(t, []string{"openscale", "V-2"}, []string{s.Provider, s.Version}, "the last version made the result")
	assert.Equal(t, int64(3000), s.CostMicroeuro)
	require.Len(t, answer.Scores, 2)

	require.Len(t, answer.Providers, 1)
	p := answer.Providers[0]
	assert.Equal(t, "openscale", p.Provider)
	assert.Equal(t, []int64{6, 1, 1, 3, 3500}, []int64{p.Total.Calls, p.Total.Outages, p.Total.OtherFailures, p.Total.Retries, p.Total.CostMicroeuro})
	assert.InDelta(t, 0.75, p.Total.Cached, 0.001)
	assert.InDelta(t, 15, p.Total.MedianSeconds, 0.1)
	var names []string
	var calls int64
	for _, m := range p.Models {
		names = append(names, m.Model+" "+m.Version)
		calls += m.Use.Calls
	}
	assert.Equal(t, []string{deepseek + " ", deepseek + " V-1", deepseek + " V-2", "other/model "}, names)
	assert.Equal(t, p.Total.Calls, calls)
	assert.True(t, p.Models[0].VersionUnknown)
}
