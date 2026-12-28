//go:build postgres

package modelgateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tada/internal/runtoken"
)

// TestPostgresPlanning: work on the backlog itself has no run, but its own
// budget within that of the day, and every other rule of a run.
func TestPostgresPlanning(t *testing.T) {
	pool := connect(t)
	run, _, step := newRun(t, pool, levelStandard, 20_000) // its ids are also those of the repository and the item
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Other tests have spent something too.
	exec(`UPDATE model_calls SET started_at = now() - interval '2 days'`)
	restore := `UPDATE run_controls SET planning_cost_microeuro = 1000000, day_cost_microeuro = 10000000, paused_at = NULL, paused_reason = NULL`
	exec(restore)
	defer exec(restore)
	work := uuid.New()
	exec(`INSERT INTO planning_work (id, repository_id, item_id, kind, cost_limit_microeuro) VALUES ($1, $2, $2, 'criteria', 200000)`, work, run)

	b := newBench(t)
	b.Store = Postgres{gateway(t)}
	b.Modes = []string{runtoken.Live, runtoken.Fake, runtoken.Record}
	key, err := signingKey()
	if err != nil {
		t.Fatal(err)
	}
	send := func(claims runtoken.Claims) *httptest.ResponseRecorder {
		t.Helper()
		claims.Models = []string{sonnet}
		token, err := runtoken.Sign(key, runtoken.ModelGateway, time.Hour, claims)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(ask(sonnet)))
		r.Header.Set("X-Api-Key", token)
		w := httptest.NewRecorder()
		b.ServeHTTP(w, r)
		return w
	}
	plan := runtoken.Claims{PlanningID: work}
	if w := send(plan); w.Code != http.StatusOK {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	var cost int64
	if err := pool.QueryRow(t.Context(), `SELECT c.cost_microeuro FROM model_calls c JOIN planning_work w ON w.id = c.planning_id
		WHERE w.item_id = $1 AND c.step_id IS NULL AND c.status = 'succeeded'`, run).Scan(&cost); err != nil || cost != 3924 {
		t.Fatalf("the item has the cost %d, %v", cost, err)
	}

	sent := len(b.sent)
	refused := func(name, reason string, claims runtoken.Claims) {
		t.Helper()
		if w := send(claims); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), reason) || len(b.sent) != sent {
			t.Errorf("%s: status %d, %s, sent %d", name, w.Code, w.Body, len(b.sent)-sent)
		}
	}
	exec(`UPDATE run_controls SET planning_cost_microeuro = 4000`)
	refused("budget for planning", "the budget for planning", plan)
	// A run has its own money.
	if w := send(runtoken.Claims{RunID: run, StepID: step}); w.Code != http.StatusOK {
		t.Errorf("a run is held back by planning: %d %s", w.Code, w.Body)
	}
	sent = len(b.sent)
	exec(`UPDATE run_controls SET planning_cost_microeuro = 1000000, run_cost_microeuro = 5000, day_cost_microeuro = 8000`)
	refused("budget of the day", "the budget of the day", plan)
	exec(`UPDATE run_controls SET day_cost_microeuro = 10000000, run_cost_microeuro = 2000000`)
	exec(`UPDATE planning_work SET cost_limit_microeuro = 4000 WHERE id = $1`, work)
	refused("budget of the work", "budget", plan)
	exec(`UPDATE planning_work SET cost_limit_microeuro = 200000 WHERE id = $1`, work)
	exec(`UPDATE run_controls SET paused_at = now(), paused_reason = 'test'`)
	refused("pause of everything", "paused", plan)
	exec(`UPDATE run_controls SET paused_at = NULL, paused_reason = NULL`)
	exec(`UPDATE repositories SET paused_at = now(), paused_reason = 'test' WHERE id = $1`, run)
	refused("pause of the repository", "paused", plan)
	exec(`UPDATE repositories SET paused_at = NULL, paused_reason = NULL, data_level = 'none' WHERE id = $1`, run)
	refused("data level", "data level", plan)
	exec(`UPDATE repositories SET data_level = 'standard' WHERE id = $1`, run)
	refused("recording", "cannot use the mode", runtoken.Claims{PlanningID: work, Mode: runtoken.Record})
	refused("unknown work", "not active", runtoken.Claims{PlanningID: uuid.New()})
	exec(`UPDATE planning_work SET ended_at = now() WHERE id = $1`, work)
	refused("work that has ended", "not active", plan)

	var calls, budget int
	if err := pool.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE stop_reason = 'over_planning_budget') FROM model_calls WHERE planning_id = $1`, work).
		Scan(&calls, &budget); err != nil || calls != 9 || budget != 2 {
		t.Errorf("%d calls are recorded, %d of them refused for a budget: %v", calls, budget, err)
	}
}
