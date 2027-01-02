//go:build postgres

// Tests with a real Postgres: `make failures-test` starts a throwaway one.
package failures

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/environment"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/runcontrol"
	"tada/internal/runtoken"
	"tada/internal/sandbox"
)

type world struct {
	*testing.T
	pool  *pgxpool.Pool // with the rights of the services
	admin *pgxpool.Pool // prepares what no service may do
}

var owner = uuid.New()

func newWorld(t *testing.T) world {
	t.Helper()
	admin, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	_, err = admin.Exec(t.Context(), "TRUNCATE people CASCADE; TRUNCATE repositories CASCADE; DELETE FROM run_controls; INSERT INTO run_controls DEFAULT VALUES; INSERT INTO data_rules DEFAULT VALUES")
	require.NoError(t, err)
	pool, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	w := world{t, pool, admin}
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', 'owner', 'owner')", owner)
	return w
}

func (w world) exec(sql string, args ...any) {
	w.Helper()
	_, err := w.admin.Exec(w.Context(), sql, args...)
	require.NoError(w, err, sql)
}

func (w world) text(sql string, args ...any) (s string) {
	w.Helper()
	require.NoError(w, w.pool.QueryRow(w.Context(), "SELECT coalesce(("+sql+")::text, '')", args...).Scan(&s), sql)
	return s
}

type runOf struct{ repository, mode, pipeline, status, reason, level string }

// run adds a run that has ended, or one that works if the status is running.
func (w world) run(r runOf) uuid.UUID {
	w.Helper()
	id := uuid.New()
	if r.repository == "" {
		r.repository = "acme/a"
	}
	if r.level == "" {
		r.level = "eu"
	}
	w.exec(`INSERT INTO repositories (staging_name, product_name, data_level, data_level_set_by, data_level_set_at, data_level_reason)
		VALUES ($1::text, $1::text, $2, 'x', now(), 'x') ON CONFLICT DO NOTHING`, r.repository, r.level)
	w.exec(`INSERT INTO work_items (id, repository_id, type, title, body, created_by, state)
		SELECT $1, id, 'bug_fix', 'The title', 'The body', $2, 'in_progress' FROM repositories WHERE staging_name = $3`, id, owner, r.repository)
	w.exec(`INSERT INTO runs (id, work_item_id, title, body, started_by, base_commit, cost_limit_microeuro, settings, status, end_reason, ended_at)
		VALUES ($1, $1, 'The title', 'The body', $2, repeat('a', 40), 1000000, jsonb_build_object('gateway_mode', $3::text, 'pipeline', $4::text), $5::text, nullif($6::text, ''), CASE WHEN $5::text <> 'running' THEN now() END)`,
		id, owner, r.mode, r.pipeline, r.status, r.reason)
	return id
}

// agent adds a step with an agent, and its last call.
func (w world) agent(run uuid.UUID, ended, model string, call Call) uuid.UUID {
	w.Helper()
	step := uuid.New()
	w.exec("INSERT INTO steps (id, run_id, name, attempt, started_at) SELECT $1, $2, 'implement', count(*) + 1, clock_timestamp() FROM steps WHERE run_id = $2", step, run)
	w.exec("INSERT INTO agent_runs (step_id, executor, reason, output_tool, ended_at) VALUES ($1, 'x', $2::text, 'x', now())", step, ended)
	w.exec(`INSERT INTO run_manifests (step_id, tada_version, executor, executor_version, model, gateway_mode, data_level, image_digest, environment_sha256, prompt_sha256, definitions)
		VALUES ($1, 'abc', 'x', '1', $2, 'live', 'eu', 'x', repeat('a', 64), repeat('a', 64), '[{"kind": "pipeline", "name": "bugfix", "version": 3}]')`, step, model)
	if call.Status != "" {
		w.exec("INSERT INTO model_calls (step_id, provider, endpoint, model, status, stop_reason, error, ended_at) VALUES ($1, 'mistral', 'eu', $2, $3, nullif($4, ''), nullif($5, ''), now())",
			step, model, call.Status, call.Stop, call.Error)
	}
	return step
}

const model = "mistral-5-flash"

func (w world) classOf(run uuid.UUID) string {
	w.Helper()
	return w.text("SELECT concat_ws(' ', class, cause, source, coalesce(rule, model)) FROM run_classes WHERE run_id = $1", run)
}

// provider answers in place of the sandbox and model-gateway.
type provider struct {
	sync.Mutex
	answer, stop string
	code         int
	unready      error
	asked        []map[string]any
	tokens       []string
	specs        []sandbox.Spec
	removed      int
}

func (p *provider) Ready(context.Context) error { return p.unready }
func (p *provider) Create(_ context.Context, _ string, spec sandbox.Spec) error {
	p.Lock()
	defer p.Unlock()
	p.specs = append(p.specs, spec)
	return nil
}

func (p *provider) Exec(_ context.Context, _ string, cmd sandbox.Command) (int, error) {
	p.Lock()
	defer p.Unlock()
	input, err := io.ReadAll(cmd.Stdin)
	if err != nil {
		return 0, err
	}
	token, request, _ := strings.Cut(string(input), "\n")
	var sent map[string]any
	if err := json.Unmarshal([]byte(request), &sent); err != nil {
		return 0, err
	}
	p.asked, p.tokens = append(p.asked, sent), append(p.tokens, token)
	if p.code != 0 {
		_, err = io.WriteString(cmd.Stdout, "refused")
		return p.code, err
	}
	stop := p.stop
	if stop == "" {
		stop = "end_turn"
	}
	return 0, json.NewEncoder(cmd.Stdout).Encode(map[string]any{"stop_reason": stop, "content": []map[string]string{{"type": "text", "text": p.answer}}})
}
func (p *provider) State(context.Context, string) (sandbox.State, error) { return sandbox.State{}, nil }
func (p *provider) Remove(context.Context, string) error                 { p.removed++; return nil }
func (p *provider) List(context.Context) ([]sandbox.Info, error)         { return nil, nil }

func (w world) keeper(p *provider, claims *[]runtoken.Claims) *Keeper {
	return &Keeper{Pool: w.pool, Asker: &Asker{
		Sandboxes: p, Gateway: "http://model-gateway:1",
		Sign: func(_ context.Context, c runtoken.Claims, _ time.Duration) (string, error) {
			*claims = append(*claims, c)
			return "the token", nil
		},
		Snapshot: func(_ context.Context, _, product string) (environment.Snapshot, error) {
			if product == "acme/unbuilt" {
				return environment.Snapshot{}, environment.ErrNoSnapshot
			}
			return environment.Snapshot{Image: "x"}, nil
		},
	}}
}

// TestRules: criteria 1 to 3. The rules classify failures, and an end that is no
// failure is not one.
func TestRules(t *testing.T) {
	w := newWorld(t)
	k := &Keeper{Pool: w.pool}
	outage := w.run(runOf{mode: "live", status: "failed", reason: "the agent did not finish (failed): x"})
	step := w.agent(outage, "failed", model, Call{Status: "failed", Error: "status 503: x"})
	limit := w.run(runOf{mode: "live", status: "failed", reason: "the agent did not finish (over_limit): x"})
	w.agent(limit, "over_limit", model, Call{Status: "succeeded", Stop: "tool_use"})
	early := w.run(runOf{mode: "live", status: "failed", reason: "there is no pipeline x"})
	unknown := w.run(runOf{mode: "live", status: "failed", reason: "the change was not good enough after 3 tries of the agent: x"})
	w.agent(unknown, "finished", model, answered)

	good := w.run(runOf{mode: "live", status: "succeeded"})
	plan := w.run(runOf{mode: "live", status: "succeeded", pipeline: "planner"})
	person := w.run(runOf{mode: "live", status: "stopped", reason: "wrong item"})
	interrupted := w.run(runOf{mode: "live", status: "failed", reason: "the agent did not finish (interrupted): x"})
	w.agent(interrupted, "interrupted", model, answered)
	question := w.run(runOf{mode: "live", status: "running"})
	require.NoError(t, runcontrol.GiveBack(t.Context(), w.pool, question, runcontrol.By{Service: "test"}, func(*db.Queries) (string, error) { return "it needs an answer to request 7", nil }))
	ends := map[uuid.UUID]string{good: "change", plan: "plan", person: "stopped", interrupted: "stopped", question: "question", outage: "failed", unknown: "failed"}
	for _, end := range []runcontrol.End{runcontrol.Split, runcontrol.NotNeeded, runcontrol.Draft} {
		run := w.run(runOf{mode: "live", status: "running"})
		_, err := runcontrol.FinishAs(t.Context(), w.pool, run, "failed", end, "x")
		require.Error(t, err, "no failure can have the end %s", end)
		_, err = runcontrol.FinishAs(t.Context(), w.pool, run, "stopped", end, "x")
		require.NoError(t, err)
		ends[run] = string(end)
	}
	elsewhere := w.run(runOf{repository: "eval:go", mode: "live", status: "failed", reason: "x"})

	require.NoError(t, k.Classify(t.Context()))
	require.NoError(t, k.Classify(t.Context()), "it can be repeated")
	assert.Equal(t, "provider_outage provider rule provider-outage", w.classOf(outage))
	assert.Equal(t, step.String(), w.text("SELECT step_id FROM run_classes WHERE run_id = $1", outage))
	assert.Equal(t, "budget_timeout model rule over-limit", w.classOf(limit))
	assert.Equal(t, "tada_error tada rule no-agent", w.classOf(early))
	assert.Empty(t, w.classOf(unknown))
	assert.Equal(t, "3", w.text("SELECT count(*) FROM run_classifications"), "nothing else failed")
	for run, want := range ends {
		assert.Equal(t, want, w.text("SELECT result FROM run_results WHERE run_id = $1", run))
	}
	assert.Empty(t, w.text("SELECT result FROM run_results WHERE run_id = $1", elsewhere))

	// New rules look again at a run without a class, and at no other.
	before := Rules
	defer func() { Rules = before }()
	Rules = append(slices.Clip(Rules), Rule{"later", ModelError, "x", func(Facts) bool { return true }})
	require.NoError(t, k.Classify(t.Context()))
	assert.Equal(t, "model_error model rule later", w.classOf(unknown))
	assert.Equal(t, "budget_timeout model rule over-limit", w.classOf(limit))
}

// TestQuestion: a model proposes a class for what no rule knows, once for each run.
func TestQuestion(t *testing.T) {
	w := newWorld(t)
	p := &provider{answer: `{"class": "spec_ambiguity", "reason": "The item has two meanings."}`}
	var claims []runtoken.Claims
	k := w.keeper(p, &claims)
	failed := func(r runOf) uuid.UUID {
		r.status, r.reason = "failed", "the gates refused the change: x"
		run := w.run(r)
		w.agent(run, "finished", model, answered)
		return run
	}
	work := func() {
		t.Helper()
		require.NoError(t, k.Classify(t.Context()))
		require.NoError(t, k.AskNext(t.Context()))
	}
	first := failed(runOf{mode: "live"})
	work()
	assert.Empty(t, p.asked, "nobody has set a model")

	w.exec("INSERT INTO role_models (role, model) VALUES ('classifier', $1)", model)
	replayed := failed(runOf{mode: "replay"})
	failed(runOf{repository: "acme/secret", level: "none", mode: "live"}) // no model may see it
	failed(runOf{repository: "acme/unbuilt", mode: "live"})
	paused := failed(runOf{repository: "acme/paused", mode: "live"})
	w.exec("UPDATE repositories SET paused_at = now(), paused_reason = 'x' WHERE staging_name = 'acme/paused'")
	p.unready = errors.New("not proven")
	require.NoError(t, k.Classify(t.Context()))
	require.Error(t, k.AskNext(t.Context()))
	p.unready = nil
	w.exec("UPDATE run_controls SET run_cost_microeuro = 1, day_cost_microeuro = 1")
	work()
	assert.Empty(t, p.asked, "over the limit for a day")
	w.exec("UPDATE run_controls SET day_cost_microeuro = 100000000, day_cost_ceiling_microeuro = 100000000")

	work()
	work()
	require.Len(t, p.asked, 1)
	assert.Equal(t, "spec_ambiguity item model "+model, w.classOf(first))
	assert.Equal(t, "true false", w.text("SELECT to_check || ' ' || settled FROM run_classes WHERE run_id = $1", first), "a person sees a proposal that frees the model")
	assert.Empty(t, w.classOf(replayed))
	assert.Empty(t, w.classOf(paused))
	assert.Equal(t, []string{"the token"}, p.tokens)
	assert.Equal(t, []string{"model-gateway"}, p.specs[0].Services)
	assert.Empty(t, p.specs[0].Env)
	assert.Equal(t, 1, p.removed)
	assert.Equal(t, runtoken.Live, claims[0].Mode)
	assert.Equal(t, []string{model}, claims[0].Models)
	asked := w.text("SELECT question_run_id FROM failure_checks WHERE run_id = $1", first)
	assert.Equal(t, claims[0].RunID.String(), asked)
	assert.Equal(t, "failures:eu eu succeeded", w.text(`SELECT concat_ws(' ', p.staging_name, p.data_level, r.status) FROM runs r
		JOIN work_items i ON i.id = r.work_item_id JOIN repositories p ON p.id = i.repository_id WHERE r.id = $1`, asked))

	// A run with a made-up model asks a made-up one.
	p.answer = "I do not know."
	fake := failed(runOf{mode: "fake"})
	work()
	require.Len(t, p.asked, 2)
	assert.Equal(t, runtoken.Fake, claims[1].Mode)
	assert.Equal(t, Script, claims[1].Script)
	assert.Empty(t, w.classOf(fake))
	assert.Equal(t, "the answer of the model has no class", w.text("SELECT problem FROM failure_checks WHERE run_id = $1", fake))

	p.code = 22
	broken := failed(runOf{mode: "live"})
	require.NoError(t, k.Classify(t.Context()))
	require.Error(t, k.AskNext(t.Context()))
	assert.Contains(t, w.text("SELECT problem FROM failure_checks WHERE run_id = $1", broken), "model-gateway: refused")
	p.code, p.stop = 0, "max_tokens"
	cut := failed(runOf{mode: "live"})
	work()
	assert.Contains(t, w.text("SELECT problem FROM failure_checks WHERE run_id = $1", cut), "not complete: max_tokens")
	work()
	assert.Len(t, p.asked, 4, "no run is asked about twice")
	assert.Equal(t, "0", w.text("SELECT count(*) FROM runs WHERE ended_at IS NULL"))
}

// TestTwoWorkers: they ask about a run only once together.
func TestTwoWorkers(t *testing.T) {
	w := newWorld(t)
	w.exec("INSERT INTO role_models (role, model) VALUES ('classifier', $1)", model)
	run := w.run(runOf{mode: "live", status: "failed", reason: "the gates refused the change: x"})
	w.agent(run, "finished", model, answered)
	p := &provider{answer: `{"class": "model_error"}`}
	require.NoError(t, (&Keeper{Pool: w.pool}).Classify(t.Context()))
	var wait sync.WaitGroup
	for range 8 {
		var claims []runtoken.Claims
		k := w.keeper(p, &claims)
		wait.Go(func() { assert.NoError(t, k.AskNext(t.Context())) })
	}
	wait.Wait()
	assert.Len(t, p.asked, 1)
	assert.Equal(t, "model_error model model "+model, w.classOf(run))
}

// TestLeftQuestion: a worker died while it asked.
func TestLeftQuestion(t *testing.T) {
	w := newWorld(t)
	run := w.run(runOf{mode: "live", status: "failed", reason: "x"})
	left := w.run(runOf{repository: "failures:eu", mode: "live", status: "running"})
	w.exec("UPDATE runs SET created_at = now() - interval '1 hour' WHERE id = $1", left)
	w.exec("INSERT INTO failure_checks (run_id, rules_sha256, asked_at, question_run_id) VALUES ($1, repeat('a', 64), now(), $2)", run, left)
	require.NoError(t, (&Keeper{Pool: w.pool}).AskNext(t.Context()))
	assert.Equal(t, "failed", w.text("SELECT status FROM runs WHERE id = $1", left))
	assert.Equal(t, "the worker ended before the answer", w.text("SELECT problem FROM failure_checks WHERE run_id = $1", run))
}

// TestAPI: criteria 2 and 4. A person confirms or corrects, and the counts follow.
func TestAPI(t *testing.T) {
	w := newWorld(t)
	api := API{Pool: w.pool}
	ctx := auth.WithCaller(t.Context(), auth.Caller{ID: owner, Roles: []auth.Role{auth.Operator}})
	failed := w.run(runOf{mode: "live", status: "failed", reason: "the gates refused the change: x"})
	w.agent(failed, "finished", model, answered)
	outage := w.run(runOf{mode: "live", status: "failed", reason: "x"})
	step := w.agent(outage, "failed", model, Call{Status: "failed", Error: "status 503: x"})
	good := w.run(runOf{mode: "live", status: "succeeded"})
	w.agent(good, "finished", model, answered)
	stopped := w.run(runOf{mode: "live", status: "stopped", reason: "x"})
	madeUp := w.run(runOf{mode: "fake", status: "failed", reason: "x"})
	require.NoError(t, (&Keeper{Pool: w.pool}).Classify(ctx))

	list := func(repository string, madeUp bool) []*tadav1.FailureToCheck {
		answer, err := api.ListFailuresToCheck(ctx, connect.NewRequest(&tadav1.ListFailuresToCheckRequest{Repository: repository, MadeUp: madeUp}))
		require.NoError(t, err)
		return answer.Msg.Failures
	}
	var ids []string
	for _, f := range list("acme/a", false) {
		if f.Class == "" {
			ids = append(ids, f.RunId)
		}
	}
	assert.Equal(t, []string{failed.String()}, ids)
	assert.Empty(t, list("acme/other", false))

	classify := func(run uuid.UUID, class string) error {
		_, err := api.ClassifyRun(ctx, connect.NewRequest(&tadav1.ClassifyRunRequest{RunId: run.String(), Class: class, Reason: " because "}))
		return err
	}
	require.ErrorContains(t, classify(failed, "blame_nobody"), "there is no class")
	require.ErrorContains(t, classify(stopped, "model_error"), "did not fail: its result is stopped")
	require.ErrorContains(t, classify(uuid.New(), "model_error"), "there is no run")
	require.NoError(t, classify(failed, "model_error"))
	require.NoError(t, classify(failed, "gate_too_strict"), "a person can correct it")
	require.NoError(t, classify(outage, "provider_outage"))
	require.NoError(t, classify(good, "gate_too_lenient"), "a gate let a bad change through")
	assert.Equal(t, "gate_too_strict tada person", w.classOf(failed))
	assert.Equal(t, step.String(), w.text("SELECT step_id FROM run_classes WHERE run_id = $1", outage))
	assert.Equal(t, "4", w.text("SELECT count(*) FROM events WHERE type = 'run.classified' AND person_id = $1", owner))
	assert.Empty(t, list("acme/a", false))

	counts := func(madeUp bool) (rows []string, checked []*tadav1.CheckedCount) {
		answer, err := api.GetFailures(ctx, connect.NewRequest(&tadav1.GetFailuresRequest{MadeUp: madeUp}))
		require.NoError(t, err)
		assert.EqualValues(t, defaultDays, answer.Msg.Days)
		assert.Len(t, answer.Msg.Classes, 12)
		for _, r := range answer.Msg.Results {
			data, err := json.Marshal([]any{r.Result, r.Class, r.Cause, r.Source, r.Model, r.Pipeline, r.Version, r.Runs})
			require.NoError(t, err)
			rows = append(rows, string(data))
		}
		return rows, answer.Msg.Checked
	}
	rows, checked := counts(false)
	assert.ElementsMatch(t, []string{
		`["change","gate_too_lenient","tada","person","mistral-5-flash","bugfix",3,1]`,
		`["failed","gate_too_strict","tada","person","mistral-5-flash","bugfix",3,1]`,
		`["failed","provider_outage","provider","person","mistral-5-flash","bugfix",3,1]`,
		`["stopped","","","","","",0,1]`,
	}, rows)
	require.Len(t, checked, 1, "only the outage had a class before")
	assert.Equal(t, "rule 1 1", strings.Join([]string{checked[0].Source, string('0' + rune(checked[0].Checked)), string('0' + rune(checked[0].Agreed))}, " "))
	rows, _ = counts(true)
	assert.Contains(t, rows, `["failed","tada_error","tada","rule","","",0,1]`, madeUp)
	_, err := api.GetFailures(ctx, connect.NewRequest(&tadav1.GetFailuresRequest{Days: -1}))
	require.Error(t, err)
}

// TestDeletedRun: the classes go with their run.
func TestDeletedRun(t *testing.T) {
	w := newWorld(t)
	run := w.run(runOf{mode: "live", status: "failed", reason: "the agent did not finish (over_limit): x"})
	w.agent(run, "over_limit", model, answered)
	unknown := w.run(runOf{mode: "live", status: "failed", reason: "the gates refused the change: x"})
	w.agent(unknown, "finished", model, answered)
	require.NoError(t, (&Keeper{Pool: w.pool}).Classify(t.Context()))
	admin, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer admin.Close()
	_, err = admin.Exec(t.Context(), "UPDATE runs SET ended_at = now() - interval '1 year'; UPDATE run_manifests SET created_at = now() - interval '1 year'")
	require.NoError(t, err)
	for _, id := range []uuid.UUID{run, unknown} {
		assert.Equal(t, "true", w.text("SELECT delete_expired_run($1)", id))
	}
	assert.Equal(t, "0 0", w.text("SELECT (SELECT count(*) FROM run_classifications) || ' ' || (SELECT count(*) FROM failure_checks)"))
}
