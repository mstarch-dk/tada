//go:build postgres

// Tests of the gateway with a real Postgres. Run them with `make gateway-test`,
// which starts a throwaway one.
package modelgateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/runtoken"
)

// connect gives the administrator, who prepares what no service may do.
func connect(t *testing.T) *pgxpool.Pool { t.Helper(); return connectAs(t, "ADMIN_DATABASE_URL") }

// gateway connects with the role that model-gateway has.
func gateway(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return connectAs(t, "MODEL_GATEWAY_DATABASE_URL")
}

func connectAs(t *testing.T, address string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), os.Getenv(address))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// newRun makes an active run with two steps, the first of which has ended.
func newRun(t *testing.T, pool *pgxpool.Pool, level string, limit int64) (run, ended, step uuid.UUID) {
	t.Helper()
	run, ended, step = uuid.New(), uuid.New(), uuid.New()
	name := "acme/" + run.String()
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $2, 'owner')`, run, name)
	batch.Queue(`INSERT INTO repositories (id, staging_name, product_name, data_level, data_level_set_by, data_level_set_at, data_level_reason)
		VALUES ($1, $2, $2, $3, 'owner', now(), 'test')`, run, name, level)
	batch.Queue(`INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 't', 'b', $1)`, run)
	batch.Queue(`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
		VALUES ($1, $1, 'running', 't', 'b', repeat('a', 40), $2, $1)`, run, limit)
	batch.Queue(`INSERT INTO steps (id, run_id, name, status, ended_at) VALUES ($2, $1, 'plan', 'succeeded', now())`, run, ended)
	batch.Queue(`INSERT INTO steps (id, run_id, name) VALUES ($2, $1, 'implement')`, run, step)
	if err := pool.SendBatch(t.Context(), batch).Close(); err != nil {
		t.Fatal(err)
	}
	return run, ended, step
}

func TestPostgresFlow(t *testing.T) {
	pool := connect(t)
	run, ended, step := newRun(t, pool, levelStandard, 20_000)
	otherRun, _, _ := newRun(t, pool, levelStandard, 20_000)
	b := newBench(t)
	own := gateway(t)
	b.Store = Postgres{own}
	key, err := signingKey()
	if err != nil {
		t.Fatal(err)
	}
	ask := func(run, step uuid.UUID, body string) int {
		token, err := runtoken.Sign(key, runtoken.ModelGateway, time.Hour, runtoken.Claims{RunID: run, StepID: step, Models: []string{sonnet}})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
		r.Header.Set("X-Api-Key", token)
		w := httptest.NewRecorder()
		b.ServeHTTP(w, r)
		return w.Code
	}
	b.answer = func(n int, _ *http.Request) (*http.Response, error) {
		if n == 1 {
			return respond(http.StatusServiceUnavailable, "busy "+canary)
		}
		return respond(http.StatusOK, messagesAnswer)
	}
	body := `{"model":"` + sonnet + `","max_tokens":100,"messages":[{"role":"user","content":"Hello"}]}`
	if code := ask(run, step, body); code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	var status, provider, effort, stop string
	var cost, input, output, cached, written int64
	var retries int
	if err := pool.QueryRow(t.Context(), `SELECT status, provider, settings #>> '{output_config,effort}', cost_microeuro, input_tokens, output_tokens,
		cache_read_tokens, cache_write_tokens, retries, stop_reason FROM model_calls WHERE step_id = $1`, step).
		Scan(&status, &provider, &effort, &cost, &input, &output, &cached, &written, &retries, &stop); err != nil {
		t.Fatal(err)
	}
	if status != "succeeded" || provider != "anthropic" || effort != "high" || cost != 3924 || input != 1000 || output != 100 || cached != 2000 || written != 400 || retries != 1 || stop != "end_turn" {
		t.Error("recorded", status, provider, effort, cost, input, output, cached, written, retries, stop)
	}

	sent := len(b.sent)
	refused := func(name string, code int) {
		t.Helper()
		if code != http.StatusForbidden || len(b.sent) != sent {
			t.Errorf("%s: status %d, sent %d", name, code, len(b.sent)-sent)
		}
	}
	refused("step that has ended", ask(run, ended, body))
	refused("step of another run", ask(otherRun, step, body))
	refused("unknown run", ask(uuid.New(), uuid.New(), body))
	// Zero characters, which Postgres does not store.
	if code := ask(run, step, strings.Replace(body, "user", `\u0000`, 1)); code != http.StatusBadRequest {
		t.Errorf("zero character: status %d", code)
	}

	// A change takes effect with the next call.
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, run); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE repositories SET data_level = 'eu' WHERE id = $1`)
	refused("stricter level", ask(run, step, body))
	exec(`UPDATE repositories SET data_level = 'none' WHERE id = $1`)
	refused("no level", ask(run, step, body))
	exec(`UPDATE repositories SET data_level = 'standard' WHERE id = $1`)
	exec(`UPDATE runs SET cost_limit_microeuro = 3924 WHERE id = $1`)
	refused("budget", ask(run, step, body))
	// The budget of the step counts next to the limits of the run, but only if it is lower.
	exec(`UPDATE runs SET cost_limit_microeuro = 20000 WHERE id = $1`)
	exec(`UPDATE steps SET cost_limit_microeuro = 3924 WHERE run_id = $1`)
	refused("budget of the step", ask(run, step, body))
	exec(`UPDATE steps SET cost_limit_microeuro = 1000000, call_limit = 1 WHERE run_id = $1`)
	refused("steps of the step", ask(run, step, body))
	exec(`UPDATE steps SET call_limit = 1000 WHERE run_id = $1`)
	exec(`UPDATE runs SET cost_limit_microeuro = 3924 WHERE id = $1`)
	refused("budget, with more for the step", ask(run, step, body))
	exec(`UPDATE runs SET cost_limit_microeuro = 20000, step_limit = 1 WHERE id = $1`)
	refused("steps", ask(run, step, body))
	exec(`UPDATE runs SET step_limit = 100, status = 'stopped', ended_at = now() WHERE id = $1`)
	refused("run that has ended", ask(run, step, body))

	var calls, free, budget, ofStep, steps int
	if err := pool.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE c.status = 'refused' AND c.cost_microeuro = 0 AND c.error <> ''),
			count(*) FILTER (WHERE c.stop_reason = 'over_budget'), count(*) FILTER (WHERE c.stop_reason = 'over_step_budget'), count(*) FILTER (WHERE c.stop_reason = 'over_steps')
		FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = $1`, run).Scan(&calls, &free, &budget, &ofStep, &steps); err != nil {
		t.Fatal(err)
	}
	if calls != 11 || free != 10 || budget != 2 || ofStep != 1 || steps != 2 { // an unknown step cannot have a call
		t.Errorf("%d calls, %d of them refused, %d for the budget, %d for that of the step, %d for the steps", calls, free, budget, ofStep, steps)
	}

	own.Close()
	if code := ask(run, step, body); code != http.StatusServiceUnavailable || len(b.sent) != sent {
		t.Errorf("without a database: status %d, sent %d", code, len(b.sent)-sent)
	}
}

// Calls that failed or were refused have the version too.
func TestPostgresVersion(t *testing.T) {
	pool := connect(t)
	run, _, step := newRun(t, pool, levelStandard, 20_000)
	store := Postgres{gateway(t)}
	call := Call{Provider: "openscale", Endpoint: "e", Model: deepseek, Version: "deepseek-ai/V-1"}
	id, err := store.Begin(t.Context(), run, step, func(Run) (Call, error) { return call, nil })
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(t.Context(), id, Result{Err: "status 502: busy"}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Begin(t.Context(), run, step, func(Run) (Call, error) { return call, refuse(403, "no") }); err == nil {
		t.Fatal("not refused")
	}
	var calls int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM model_calls WHERE step_id = $1 AND model_version = 'deepseek-ai/V-1' AND status IN ('failed', 'refused')`, step).Scan(&calls); err != nil || calls != 2 {
		t.Errorf("%d calls with the version: %v", calls, err)
	}
}

// A question about a failed run is a run of its own, in a repository of its own.
// The level that counts is that of the repository whose code it shows, as it is
// now and not as it was when the question was made.
func TestPostgresLevelOfAQuestion(t *testing.T) {
	pool := connect(t)
	failed, _, _ := newRun(t, pool, levelStandard, 20_000)
	question, _, step := newRun(t, pool, levelStandard, 20_000)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	level := func() (level string) {
		t.Helper()
		if _, err := (Postgres{gateway(t)}).Begin(t.Context(), question, step, func(r Run) (Call, error) {
			level = r.Level
			return Call{}, nil
		}); err != nil {
			t.Fatal(err)
		}
		return level
	}
	exec(`INSERT INTO failure_checks (run_id, rules_sha256, question_run_id) VALUES ($1, repeat('a', 64), $2)`, failed, question)
	if got := level(); got != levelStandard {
		t.Errorf("before: %s", got)
	}
	exec(`UPDATE repositories SET data_level = 'none' WHERE id = $1`, failed)
	if got := level(); got != "none" {
		t.Errorf("after the change: %s, want none", got)
	}
}

// Twenty calls at once, with money for three.
func TestPostgresBudgetAtTheSameTime(t *testing.T) {
	pool := connect(t)
	run, _, step := newRun(t, pool, levelStandard, 350)
	store := Postgres{gateway(t)}
	var wg sync.WaitGroup
	allowed := make(chan uuid.UUID, 20)
	for range 20 {
		wg.Go(func() {
			id, err := store.Begin(context.Background(), run, step, func(r Run) (Call, error) {
				if r.Spent+100 > r.Limit {
					return Call{}, refuse(http.StatusForbidden, "budget")
				}
				return Call{Highest: 100}, nil
			})
			if err == nil {
				allowed <- id
			} else if !errors.As(err, &refusal{}) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(allowed) != 3 {
		t.Fatalf("%d calls were allowed, want 3", len(allowed))
	}
	// A call ends once.
	id := <-allowed
	if err := store.Finish(t.Context(), id, Result{Cost: 1}); err != nil {
		t.Error(err)
	}
	if err := store.Finish(t.Context(), id, Result{Cost: 1}); err == nil {
		t.Error("a call ended twice")
	}
}

// A repeated request is recorded, costs nothing, and does not hide how the call
// ended whose answer it got.
func TestPostgresRepeatedRequest(t *testing.T) {
	pool := connect(t)
	run, _, step := newRun(t, pool, levelStandard, 20_000)
	store := Postgres{gateway(t)}
	id, err := store.Begin(t.Context(), run, step, func(Run) (Call, error) { return Call{Highest: 100}, nil })
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Begin(t.Context(), run, step, func(r Run) (Call, error) {
		if r.Spent != 100 {
			t.Errorf("spent %d", r.Spent)
		}
		return Call{}, refusal{status: http.StatusConflict, stop: StopRepeated, message: "repeats"}
	})
	if r := (refusal{}); !errors.As(err, &r) || r.stop != StopRepeated {
		t.Fatal(err)
	}
	if err := store.Finish(t.Context(), id, Result{Cost: 10, Stop: StopCutOff}); err != nil {
		t.Fatal(err)
	}
	last, err := db.New(pool).GetLastModelCall(t.Context(), pg.UUID(step))
	if err != nil || last.Status != "succeeded" || last.StopReason.String != StopCutOff {
		t.Errorf("the last call is %+v, %v", last, err)
	}
	if _, err := store.Begin(t.Context(), run, step, func(r Run) (Call, error) {
		if r.Spent != 10 || r.Calls != 1 {
			t.Errorf("spent %d in %d calls", r.Spent, r.Calls)
		}
		return Call{}, nil
	}); err != nil {
		t.Fatal(err)
	}
}

// A recording is found by its hash, only in the named run, and only by a run of
// the same repository.
func TestPostgresRecording(t *testing.T) {
	pool := connect(t)
	recordedRun, _, step := newRun(t, pool, levelStandard, 20_000)
	sameRepository, _, _ := newRun(t, pool, levelStandard, 20_000)
	// An item keeps its repository, so the run gets another item.
	if _, err := pool.Exec(t.Context(), `WITH item AS (INSERT INTO work_items (repository_id, type, title, body, created_by)
		VALUES ($1, 'bug_fix', 't', 'b', $1) RETURNING id) UPDATE runs SET work_item_id = item.id FROM item WHERE runs.id = $2`, recordedRun, sameRepository); err != nil {
		t.Fatal(err)
	}
	otherRepository, _, _ := newRun(t, pool, levelStandard, 20_000)
	store := Postgres{gateway(t)}
	match := hash([]byte("question"))
	record := func(name, failure string) {
		t.Helper()
		id, err := store.Begin(t.Context(), recordedRun, step, func(Run) (Call, error) { return Call{}, nil })
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range []Object{
			{Kind: kindRequest, Key: recordedRun.String() + name + "q", SHA256: hash([]byte("q" + name)), Match: match},
			{Kind: kindAnswer, Key: recordedRun.String() + name, SHA256: hash([]byte(name))},
		} {
			if err := store.Record(t.Context(), step, id, o); err != nil {
				t.Fatal(err)
			}
		}
		if err := store.Finish(t.Context(), id, Result{Err: failure}); err != nil {
			t.Fatal(err)
		}
	}
	record("first", "")
	record("last", "")
	record("failed", "no answer")

	got, err := store.Recorded(t.Context(), sameRepository, recordedRun, match)
	if err != nil || got.Key != recordedRun.String()+"last" || got.SHA256 != hash([]byte("last")) {
		t.Errorf("got %+v, %v", got, err)
	}
	for name, c := range map[string]struct {
		run, recorded uuid.UUID
		match         string
	}{
		"another request":    {sameRepository, recordedRun, hash([]byte("x"))},
		"another recording":  {sameRepository, sameRepository, match},
		"another repository": {otherRepository, recordedRun, match},
	} {
		if got, err := store.Recorded(t.Context(), c.run, c.recorded, c.match); !errors.Is(err, errNotRecorded) {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}
