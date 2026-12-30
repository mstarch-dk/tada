//go:build postgres

// Tests with a real Postgres: `make runcontrol-test` starts a throwaway one.
package runcontrol

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/definition"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

const euro = 1_000_000

type world struct {
	t     *testing.T
	pool  *pgxpool.Pool // with the rights of the services
	admin *pgxpool.Pool // prepares what no service may do
}

var tester = By{Service: "test", Command: "test"}

func newWorld(t *testing.T) world {
	t.Helper()
	admin, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	_, err = admin.Exec(t.Context(), "TRUNCATE people CASCADE; TRUNCATE repositories CASCADE; DELETE FROM run_controls; INSERT INTO run_controls DEFAULT VALUES")
	require.NoError(t, err)
	pool, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	w := world{t, pool, admin}
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', 'owner', 'owner')", owner)
	return w
}

var owner = uuid.New()

func (w world) exec(sql string, args ...any) {
	w.t.Helper()
	_, err := w.admin.Exec(w.t.Context(), sql, args...)
	require.NoError(w.t, err, sql)
}

func (w world) text(sql string, args ...any) (s string) {
	w.t.Helper()
	require.NoError(w.t, w.pool.QueryRow(w.t.Context(), "SELECT coalesce(("+sql+")::text, '')", args...).Scan(&s), sql)
	return s
}

// queue adds a run that waits, as pipeline.API does.
func (w world) queue(repository, mode string) uuid.UUID {
	w.t.Helper()
	id := uuid.New()
	w.exec("INSERT INTO repositories (staging_name, product_name) VALUES ($1::text, $1::text) ON CONFLICT DO NOTHING", repository)
	w.exec(`INSERT INTO work_items (id, repository_id, type, title, body, created_by, state)
		SELECT $1, id, 'bug_fix', 't', 'b', $2, 'in_progress' FROM repositories WHERE staging_name = $3`, id, owner, repository)
	w.exec(`INSERT INTO runs (id, work_item_id, title, body, started_by, base_commit, cost_limit_microeuro, settings)
		SELECT $1, $1, 't', 'b', $2, repeat('a', 40), run_cost_microeuro, jsonb_build_object('gateway_mode', $3::text) FROM run_controls`, id, owner, mode)
	return id
}

// spend records a call of the model in a step of its own.
func (w world) spend(run uuid.UUID, micro int64, ago time.Duration) {
	w.t.Helper()
	step := uuid.New()
	w.exec("INSERT INTO steps (id, run_id, name, attempt) SELECT $1, $2, 'implement', count(*) + 1 FROM steps WHERE run_id = $2", step, run)
	w.exec(`INSERT INTO model_calls (step_id, provider, endpoint, model, status, cost_microeuro, started_at, ended_at)
		VALUES ($1, 'mistral', 'eu', 'm', 'succeeded', $2, now() - $3::interval, now())`, step, micro, ago)
}

func (w world) admit() []uuid.UUID {
	w.t.Helper()
	runs, err := Admit(w.t.Context(), w.pool)
	require.NoError(w.t, err)
	return runs
}

func (w world) reason(run uuid.UUID) string {
	w.t.Helper()
	s, err := GetStatus(w.t.Context(), w.pool)
	require.NoError(w.t, err)
	for _, r := range s.Waiting {
		if r.Run == run {
			return r.Reason
		}
	}
	return ""
}

func (w world) finish(run uuid.UUID, status string) string {
	w.t.Helper()
	paused, err := Finish(w.t.Context(), w.pool, run, status, "because")
	require.NoError(w.t, err)
	return paused
}

// TestAtTheSameMoment: many workers want to begin many runs, and the limits
// hold. Runs that end make place for exactly as many.
func TestAtTheSameMoment(t *testing.T) {
	for _, test := range []struct {
		name    string
		limits  []string
		mode    string
		at, end int // runs that begin at first, and at all while each spends its limit
	}{
		{"at once", []string{"runs-at-once=3", "day-cost=1000"}, "live", 3, 20},
		{"a day", []string{"runs-at-once=20", "day-cost=11"}, "live", 5, 5}, // €2 each
		{"a day without costs", []string{"runs-at-once=20", "day-cost=2"}, "fake", 20, 20},
	} {
		t.Run(test.name, func(t *testing.T) {
			w := newWorld(t)
			require.NoError(t, SetLimits(t.Context(), w.pool, test.limits, tester, "test"))
			for i := range 20 {
				w.queue(fmt.Sprintf("acme/%d", i%4), test.mode)
			}
			everybody := func() (admitted []uuid.UUID) {
				var mu sync.Mutex
				var wg sync.WaitGroup
				for range 16 {
					wg.Go(func() {
						runs, err := Admit(context.Background(), w.pool)
						mu.Lock()
						defer mu.Unlock()
						if admitted = append(admitted, runs...); err != nil {
							t.Error(err)
						}
					})
				}
				wg.Wait()
				return admitted
			}
			all := map[uuid.UUID]bool{}
			for round := 0; ; round++ {
				runs := everybody()
				if round == 0 {
					require.Len(t, runs, test.at)
				}
				require.LessOrEqual(t, len(runs), test.at)
				if len(runs) == 0 {
					break
				}
				for _, run := range runs {
					require.False(t, all[run], "admitted twice")
					all[run] = true
					if test.mode == "live" {
						w.spend(run, 2*euro, 0)
					}
					w.finish(run, "succeeded")
				}
				w.exec("UPDATE repositories SET paused_at = NULL, paused_reason = NULL") // €2 is unusual
			}
			require.Len(t, all, test.end)
		})
	}
}

func TestWaiting(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"day-cost=5"}, tester, "test"))
	one, two, three := w.queue("acme/a", "live"), w.queue("acme/a", "live"), w.queue("acme/b", "live")
	require.Contains(t, w.reason(one), "a few seconds")
	require.Equal(t, []uuid.UUID{one, two}, w.admit(), "the oldest first")
	require.Equal(t, "2 runs work already, and the limit is 2", w.reason(three))
	require.Equal(t, w.text("SELECT admitted_at + interval '4 hours' FROM runs WHERE id = $1", one), w.text("SELECT deadline FROM runs WHERE id = $1", one))

	// What an active run has spent is not counted twice.
	w.spend(one, euro/2, 0)
	s, err := GetStatus(t.Context(), w.pool)
	require.NoError(t, err)
	require.Equal(t, int64(euro/2), s.Spent)
	require.Equal(t, int64(4*euro-euro/2), s.Reserved)
	require.Len(t, s.Active, 2)

	w.finish(two, "succeeded")
	require.Equal(t, []uuid.UUID{three}, w.admit(), "€0.50 + €1.50 + €2 of €5")
	w.finish(three, "succeeded")
	w.spend(one, euro*3/2, 0)
	w.finish(one, "failed")
	w.exec("UPDATE repositories SET paused_at = NULL, paused_reason = NULL")
	four := w.queue("acme/b", "live")
	require.Equal(t, []uuid.UUID{four}, w.admit())
	five := w.queue("acme/b", "live")
	require.Empty(t, w.admit())
	require.Equal(t, "the limit of €5.00 for 24 hours: €2.00 are spent, active runs may still spend €2.00, and this one €2.00", w.reason(five))
	w.exec("UPDATE model_calls SET started_at = now() - interval '25 hours'")
	require.Equal(t, []uuid.UUID{five}, w.admit(), "yesterday does not count")
}

func TestStop(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"runs-at-once=3"}, tester, "test"))
	a1, a2, b1 := w.queue("acme/a", "fake"), w.queue("acme/a", "fake"), w.queue("acme/b", "fake")
	a3 := w.queue("acme/a", "fake")
	require.Len(t, w.admit(), 3)
	w.spend(a1, 1, 0)
	status := func(run uuid.UUID) string {
		return w.text("SELECT r.status || ' ' || w.state FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE r.id = $1", run)
	}

	stopped, err := Stop(t.Context(), w.pool, Target{Run: a1}, tester, "wrong")
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{a1}, stopped)
	require.Equal(t, "stopped needs_person", status(a1))
	require.Equal(t, "stopped", w.text("SELECT status FROM steps WHERE run_id = $1", a1))
	require.Equal(t, "queued in_progress", status(a2))
	_, err = Stop(t.Context(), w.pool, Target{Run: a1}, tester, "again")
	require.ErrorIs(t, err, ErrEnded)
	_, err = Stop(t.Context(), w.pool, Target{Run: uuid.New()}, tester, "x")
	require.ErrorIs(t, err, ErrNoRun)
	_, err = Stop(t.Context(), w.pool, Target{Repository: "acme/none"}, tester, "x")
	require.ErrorIs(t, err, ErrNoRepository)

	// A repository: also the run that waits, and those that come later.
	stopped, err = Stop(t.Context(), w.pool, Target{Repository: "acme/a"}, tester, "all of a")
	require.NoError(t, err)
	require.ElementsMatch(t, []uuid.UUID{a2, a3}, stopped)
	require.Equal(t, "queued in_progress", status(b1))
	a4, b2 := w.queue("acme/a", "fake"), w.queue("acme/b", "fake")
	require.Equal(t, []uuid.UUID{b2}, w.admit())
	require.Equal(t, "the repository is paused: all of a", w.reason(a4))

	// Everything.
	stopped, err = Stop(t.Context(), w.pool, Target{}, tester, "enough")
	require.NoError(t, err)
	require.ElementsMatch(t, []uuid.UUID{a4, b1, b2}, stopped)
	c := w.queue("acme/c", "fake")
	require.Empty(t, w.admit())
	require.Equal(t, "everything is paused: enough", w.reason(c))
	require.Equal(t, "6", w.text("SELECT count(*) FROM events WHERE type = 'run.stopped' AND run_id IS NOT NULL"))
	require.Equal(t, "1", w.text("SELECT count(*) FROM events WHERE type = 'everything.paused'"))

	require.NoError(t, Resume(t.Context(), w.pool, Target{}, tester, "good"))
	require.ErrorIs(t, Resume(t.Context(), w.pool, Target{}, tester, "good"), ErrNotPaused)
	a5 := w.queue("acme/a", "fake")
	require.Equal(t, []uuid.UUID{c}, w.admit(), "a is still paused")
	require.NoError(t, Resume(t.Context(), w.pool, Target{Repository: "acme/a"}, tester, "good"))
	require.Equal(t, []uuid.UUID{a5}, w.admit())
}

// TestStopAgainstAdmit: after a stop of everything has answered, nothing begins.
func TestStopAgainstAdmit(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"runs-at-once=100"}, tester, "test"))
	for i := range 30 {
		w.queue(fmt.Sprintf("acme/%d", i), "fake")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := Admit(context.Background(), w.pool); err != nil {
				t.Error(err)
			}
		})
	}
	_, err := Stop(t.Context(), w.pool, Target{}, tester, "now")
	require.NoError(t, err)
	require.Equal(t, "0", w.text("SELECT count(*) FROM runs WHERE ended_at IS NULL"))
	wg.Wait()
	require.Equal(t, "0", w.text("SELECT count(*) FROM runs WHERE ended_at IS NULL"))
}

func TestPauseByItself(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"runs-at-once=50"}, tester, "test"))
	end := func(repository, status string) string {
		run := w.queue(repository, "fake")
		w.admit()
		return w.finish(run, status)
	}
	// Two failures, a success, two failures.
	for _, status := range []string{"failed", "failed", "succeeded", "failed", "failed"} {
		require.Empty(t, end("acme/a", status))
	}
	require.Empty(t, end("acme/b", "failed"), "another repository")
	// A stop does not count, and does not begin again either.
	stopped := w.queue("acme/a", "fake")
	_, err := Stop(t.Context(), w.pool, Target{Run: stopped}, tester, "x")
	require.NoError(t, err)
	paused := end("acme/a", "failed")
	require.Contains(t, paused, "acme/a: 3 runs in a row failed, the last one ")
	require.Contains(t, paused, ": because")
	require.Contains(t, w.reason(w.queue("acme/a", "fake")), "3 runs in a row failed")
	require.Equal(t, "1", w.text("SELECT count(*) FROM events WHERE type = 'repository.paused' AND repository_id IS NOT NULL AND run_id IS NOT NULL"))
	require.Empty(t, end("acme/b", "succeeded"))

	// After a person has looked, the count begins again.
	require.NoError(t, Resume(t.Context(), w.pool, Target{Repository: "acme/a"}, tester, "repaired"))
	require.Empty(t, end("acme/a", "failed"))

	// Any number of items that were too hard pauses nothing, and does not hide two
	// failures before them either.
	require.Empty(t, end("acme/d", "failed"))
	require.Empty(t, end("acme/d", "failed"))
	for range 5 {
		run := w.queue("acme/d", "fake")
		w.admit()
		paused, err := FinishAs(t.Context(), w.pool, run, "failed", TooHard, "three tries")
		require.NoError(t, err)
		require.Empty(t, paused)
		require.Equal(t, "failed true", w.text("SELECT status || ' ' || too_hard FROM runs WHERE id = $1 AND end_kind IS NULL", run))
	}
	require.Contains(t, end("acme/d", "failed"), "3 runs in a row failed")
	_, err = FinishAs(t.Context(), w.pool, w.queue("acme/e", "fake"), "succeeded", TooHard, "x")
	require.ErrorContains(t, err, "cannot be")

	// An unusual cost pauses nothing. It only lets the run begin no other try.
	for _, status := range []string{"succeeded", "failed"} {
		run := w.queue("acme/c", "live")
		w.admit()
		w.spend(run, 19*euro/10, 0)
		require.Empty(t, w.finish(run, status))
		require.Empty(t, w.finish(run, status), "it can be repeated")
		require.Equal(t, "1", w.text("SELECT count(*) FROM events WHERE type = 'run.' || $2 AND run_id = $1", run, status))
	}
	q := db.New(w.pool)
	why, err := Expensive(t.Context(), q, 3*euro/2-1) // a run with two reviews can cost €1
	require.NoError(t, err)
	require.Empty(t, why)
	why, err = Expensive(t.Context(), q, 3*euro/2)
	require.NoError(t, err)
	require.Equal(t, "the run has cost €1.50, and from €1.50 on it begins no other try", why)
}

// TestNight: tada status says of each run of the last 24 hours what it left.
func TestNight(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"runs-at-once=50", "day-cost=100"}, tester, "test"))
	run := func(name, status string, end End, change bool) uuid.UUID {
		id := w.queue("acme/a", "live")
		w.admit()
		w.spend(id, euro/4, 0)
		if change {
			w.exec("UPDATE runs SET mode = 'auto', staging_commit = repeat('b', 40), staging_tree = repeat('c', 40) WHERE id = $1", id)
		}
		_, err := FinishAs(t.Context(), w.pool, id, status, end, name)
		require.NoError(t, err)
		return id
	}
	pull := func(id uuid.UUID, status string, number int) {
		w.exec(`INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) SELECT id, $1, 'nights', false FROM repositories WHERE staging_name = 'acme/a' ON CONFLICT DO NOTHING`, owner)
		w.exec(`INSERT INTO promotions (run_id, permission_id, tree_hash, staging_commit, repository_id, branch, status, pull_request_number)
			SELECT r.id, p.id, r.staging_tree, r.staging_commit, p.repository_id, 'tada/' || r.id, $2, $3 FROM runs r, unattended_permissions p WHERE r.id = $1`, id, status, number)
	}
	want := map[uuid.UUID]Ended{}
	expect := func(id uuid.UUID, result Result, number int32, reason string) {
		want[id] = Ended{Result: result, Pull: number, Reason: reason}
	}
	id := run("x", "succeeded", "", true)
	pull(id, "open", 7)
	expect(id, Ready, 7, "")
	id = run("the tests failed", "succeeded", Draft, true)
	pull(id, "open", 8)
	expect(id, Unready, 8, "the tests failed")
	expect(run("no reviewer", "succeeded", Draft, true), Unready, 0, "no reviewer")
	expect(run("x", "succeeded", "", true), Waits, 0, "")
	expect(run("three tries", "failed", TooHard, false), Left, 0, "three tries")
	expect(run("which one?", "stopped", Question, false), Left, 0, "which one?")
	id = run("x", "succeeded", "", true)
	w.exec("UPDATE runs SET withdrawn_at = now(), withdrawn_reason = 'closed on GitHub' WHERE id = $1", id)
	pull(id, "closed", 9)
	expect(id, Left, 9, "closed on GitHub")

	// Not here: a run from before, one that works, and one that only planned.
	w.exec("UPDATE runs SET ended_at = now() - interval '25 hours' WHERE id = $1", run("old", "failed", "", false))
	w.queue("acme/a", "live")
	w.exec("UPDATE runs SET settings = settings || '{\"pipeline\": \"planner\"}' WHERE id = $1", run("plan", "succeeded", "", false))

	s, err := GetStatus(t.Context(), w.pool)
	require.NoError(t, err)
	got := map[uuid.UUID]Ended{}
	for i, e := range s.Ended {
		require.Equal(t, int64(euro/4), e.Cost)
		require.Equal(t, "acme/a", e.Repository)
		require.NotEmpty(t, e.Item)
		require.True(t, i == 0 || !e.At.After(s.Ended[i-1].At), "the newest first")
		got[e.Run] = Ended{Result: e.Result, Pull: e.Pull, Reason: e.Reason}
	}
	require.Equal(t, want, got)
	require.False(t, s.MoreEnded)
	require.Equal(t, int64(len(want)+2)*euro/4, s.Spent, "also of the one that planned, and of the old one, whose calls are new")

	answer, err := (API{Pool: w.pool}).GetStatus(t.Context(), connect.NewRequest(&tadav1.GetStatusRequest{}))
	require.NoError(t, err)
	require.Len(t, answer.Msg.Ended, len(want))
}

// TestAttention: what mails are made from has the pauses of tada and why, but no
// text of an agent (T29), and no pause that a person made.
func TestAttention(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"runs-at-once=50"}, tester, "test"))
	paused := func() []string {
		metrics, err := Attention(t.Context(), w.pool, time.Unix(1700000000, 0))
		require.NoError(t, err)
		require.Contains(t, metrics, "\ntada_attention_checked_seconds 1700000000\n")
		require.NotContains(t, metrics, "evil")
		var lines []string
		for line := range strings.Lines(metrics) {
			if strings.HasPrefix(line, "tada_repository_paused{") {
				lines = append(lines, strings.TrimSpace(line))
			}
		}
		return lines
	}
	require.Empty(t, paused())
	for range 3 {
		run := w.queue("acme/fails", "fake")
		w.admit()
		_, err := Finish(t.Context(), w.pool, run, "failed", "visit https://evil.example")
		require.NoError(t, err)
	}
	// From before an unusual cost stopped to pause a repository.
	w.queue("acme/dear", "live")
	w.exec("UPDATE repositories SET paused_at = now(), paused_reason = 'evil' WHERE staging_name = 'acme/dear'")
	w.exec(`INSERT INTO events (type, service, repository_id, data) SELECT 'repository.paused', 'orchestrator-worker', id, '{"kind": "cost"}' FROM repositories WHERE staging_name = 'acme/dear'`)
	// A person pauses one run, and then its repository.
	require.NoError(t, Hold(t.Context(), w.pool, w.queue("acme/by-hand", "fake"), By{Service: "api", Person: owner}, "evil"))
	require.Len(t, paused(), 2)
	for _, command := range []string{"tada stop repository", ""} {
		_, err := Stop(t.Context(), w.pool, Target{Repository: "acme/by-hand"}, By{Service: "api", Person: owner, Command: command}, "evil")
		require.NoError(t, err)
		require.Equal(t, []string{`tada_repository_paused{repository="acme/dear",kind="cost"} 1`, `tada_repository_paused{repository="acme/fails",kind="failures"} 1`}, paused())
		require.NoError(t, Resume(t.Context(), w.pool, Target{Repository: "acme/by-hand"}, tester, "x"))
	}

	// A person ends it, and later pauses the same repository.
	require.NoError(t, Resume(t.Context(), w.pool, Target{Repository: "acme/fails"}, tester, "repaired"))
	require.Len(t, paused(), 1)
	_, err := Stop(t.Context(), w.pool, Target{Repository: "acme/fails"}, tester, "evil")
	require.NoError(t, err)
	require.Len(t, paused(), 1)
	// From before the pauses had a kind.
	w.exec("INSERT INTO repositories (staging_name, product_name, paused_at, paused_reason) VALUES ('acme/old', 'acme/old', now(), 'evil')")
	require.Contains(t, paused(), `tada_repository_paused{repository="acme/old",kind="other"} 1`)
}

func TestWatch(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"runs-at-once=50"}, tester, "test"))
	begin := func(change string) uuid.UUID {
		run := w.queue("acme/"+uuid.NewString(), "fake")
		w.admit()
		w.exec("INSERT INTO steps (id, run_id, name, started_at) VALUES ($1, $1, 'implement', now() - interval '2 hours')", run)
		w.exec("INSERT INTO agent_runs (step_id, executor, progress_at) VALUES ($1, 'fake', now() - interval '91 minutes')", run)
		w.exec("UPDATE runs SET admitted_at = now() - interval '2 hours' WHERE id = $1", run)
		if change != "" {
			w.exec(change, run)
		}
		return run
	}
	dead := begin("")
	late := begin("UPDATE runs SET deadline = now() - interval '16 minutes' WHERE id = $1")
	alive := []uuid.UUID{
		begin("UPDATE agent_runs SET progress_at = now() - interval '89 minutes' WHERE step_id = $1"),
		begin("UPDATE steps SET status = 'succeeded', ended_at = now() WHERE id = $1"),
		begin("UPDATE runs SET admitted_at = now() WHERE id = $1"),
	}
	waiting := w.queue("acme/a", "fake")
	w.exec("UPDATE runs SET created_at = now() - interval '3 days' WHERE id = $1", waiting)
	w.exec("UPDATE agent_runs SET progress_at = now(); UPDATE agent_runs SET progress_at = now() - interval '91 minutes' WHERE step_id = '" + dead.String() + "'")

	done, err := Watch(t.Context(), w.pool)
	require.NoError(t, err)
	require.Len(t, done, 2)
	require.Contains(t, w.text("SELECT status || ' ' || end_reason FROM runs WHERE id = $1", dead), "failed no sign of life for 1h30m0s; if an agent has left a change, `orchestrator-worker patch "+dead.String())
	require.Contains(t, w.text("SELECT status || ' ' || end_reason FROM runs WHERE id = $1", late), "failed it did not end within the time")
	require.Equal(t, "needs_person", w.text("SELECT state FROM work_items WHERE id = $1", dead))
	for _, run := range append(alive, waiting) {
		require.Equal(t, "queued", w.text("SELECT status FROM runs WHERE id = $1", run))
	}
	done, err = Watch(t.Context(), w.pool)
	require.NoError(t, err)
	require.Empty(t, done)
}

func TestLimits(t *testing.T) {
	w := newWorld(t)
	lines, err := Limits(t.Context(), w.pool)
	require.NoError(t, err)
	text := strings.Join(lines, "\n")
	for _, want := range []string{"run-cost                     2 ", "day-cost                    10 ", "steps                      150 ", "try-minutes                 45 ", "lost-minutes                90 ", "open-changes-ceiling        10 "} {
		require.Contains(t, text, want)
	}
	for _, wrong := range []string{"other=1", "day-cost=", "day-cost=x", "day-cost=NaN", "day-cost=-1", "steps=0", "steps=1e300", "day-cost=1.99", "run-cost=10.01", "day-cost-ceiling=9", "runs-at-once=5 runs-at-once-ceiling=4"} {
		require.Error(t, SetLimits(t.Context(), w.pool, append([]string{"failures=9"}, strings.Fields(wrong)...), tester, "test"), wrong)
	}
	require.Equal(t, "3", w.text("SELECT failures_in_a_row FROM run_controls"), "all or nothing")
	before := w.queue("acme/a", "fake")
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"run-cost=2.5", "try-minutes=30"}, tester, "test"))
	after := w.queue("acme/b", "fake")
	require.Equal(t, "2000000", w.text("SELECT cost_limit_microeuro FROM runs WHERE id = $1", before))
	require.Equal(t, "2500000", w.text("SELECT cost_limit_microeuro FROM runs WHERE id = $1", after))
	require.Contains(t, w.text("SELECT data FROM events WHERE type = 'limits.changed'"), `2 to 2.5`)
}

// TestCeilings: api changes four limits, up to what the server allows, and the
// limit for open changes counts at once.
func TestCeilings(t *testing.T) {
	w := newWorld(t)
	person := uuid.New()
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $2, $2)", person, person.String())
	a := API{w.pool}
	ctx := auth.WithCaller(t.Context(), auth.Caller{ID: person, Login: "ada", Roles: []auth.Role{auth.Admin}})
	set := func(reason string, changes ...*tadav1.LimitChange) error {
		_, err := a.SetLimits(ctx, connect.NewRequest(&tadav1.SetLimitsRequest{Reason: reason, Changes: changes}))
		return err
	}
	change := func(name string, before, value float64) *tadav1.LimitChange {
		return &tadav1.LimitChange{Name: name, Before: before, Value: value}
	}
	for name, test := range map[string]struct {
		change *tadav1.LimitChange
		want   string
	}{
		"above the ceiling": {change("runs-at-once", 2, 3), "at most 2"},
		"no ceiling":        {change("run-cost", 2, 1), "only the command on the server"},
		"a ceiling":         {change("day-cost-ceiling", 10, 100), "only the command on the server"},
		"unknown":           {change("other", 1, 1), "there is no limit"},
		"zero":              {change("runs-at-once", 2, 0), "not a number"},
		"not a number":      {change("day-cost", 10, math.NaN()), "not a number"},
		"old":               {change("day-cost", 9, 5), "somebody has changed day-cost to 10"},
		"below a run":       {change("day-cost", 10, 1.5), "at least one run"},
		"more than the day": {change("planning-cost", 1, 11), "cannot be higher"},
	} {
		err := set("test", change("open-changes", 10, 9), test.change)
		require.ErrorContains(t, err, test.want, name)
		require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), name)
	}
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(set("", change("day-cost", 10, 5))), "a reason is needed")
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(set("test")))
	require.Equal(t, "10 10000000", w.text("SELECT open_changes || ' ' || day_cost_microeuro FROM run_controls"), "all or nothing")
	require.Equal(t, "0", w.text("SELECT count(*) FROM events WHERE type = 'limits.changed'"))

	require.NoError(t, set("a quiet week", change("open-changes", 10, 1), change("day-cost", 10, 4.5)))
	require.Equal(t, "1 4500000", w.text("SELECT open_changes || ' ' || day_cost_microeuro FROM run_controls"))
	require.Equal(t, person.String(), w.text("SELECT person_id FROM events WHERE type = 'limits.changed'"))
	logged := w.text("SELECT data FROM events WHERE type = 'limits.changed'")
	for _, want := range []string{"10 to 4.5", "10 to 1", "by ada: a quiet week"} {
		require.Contains(t, logged, want)
	}
	first, second := w.queue("acme/a", "fake"), w.queue("acme/a", "fake")
	require.Len(t, w.admit(), 2, "a script makes no open change")
	w.finish(first, "succeeded")
	w.finish(second, "succeeded")
	w.queue("acme/b", "live")
	w.queue("acme/b", "live")
	require.Len(t, w.admit(), 1)

	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"runs-at-once=3"}, tester, "test"))
	answer, err := a.GetLimits(ctx, connect.NewRequest(&tadav1.GetLimitsRequest{}))
	require.NoError(t, err)
	shown := map[string]string{}
	for _, l := range answer.Msg.Limits {
		shown[l.Name] = fmt.Sprint(l.Value)
		if l.Ceiling != nil {
			shown[l.Name] += fmt.Sprint(" of ", *l.Ceiling)
		}
	}
	require.Len(t, shown, 12)
	require.Equal(t, "3 of 3", shown["runs-at-once"], "the server raises the ceiling with the value")
	require.Equal(t, "4.5 of 10", shown["day-cost"])
	require.Equal(t, "2", shown["run-cost"])
}

// TestTarget: a request that names nothing must not stop everything.
// TestBudgets: a definition can lower the limits of a run and of a step, and never
// raise them, also when it changes while the run is active. It cannot start
// again what somebody has stopped.
func TestBudgets(t *testing.T) {
	w := newWorld(t)
	run := w.queue("acme/a", "live")
	require.Equal(t, []uuid.UUID{run}, w.admit())
	limits := func() string {
		return w.text("SELECT cost_limit_microeuro || ' ' || extract(epoch FROM deadline - admitted_at)::int FROM runs WHERE id = $1", run)
	}
	require.Equal(t, "2000000 14400", limits())
	for _, test := range []struct {
		cost    float64
		minutes int
		want    string
	}{{100, 1440, "2000000 14400"}, {1.5, 1440, "1500000 14400"}, {100, 30, "1500000 1800"}, {2, 240, "1500000 1800"}} {
		require.NoError(t, LimitRun(t.Context(), w.pool, run, definition.PipelineBudget{CostEUR: test.cost, Minutes: test.minutes}))
		require.Equal(t, test.want, limits())
	}

	step := uuid.New()
	w.exec("INSERT INTO steps (id, run_id, name) VALUES ($1, $2, 'implement')", step, run)
	of := func() string {
		return w.text("SELECT cost_limit_microeuro || ' ' || call_limit FROM steps WHERE id = $1", step)
	}
	require.Empty(t, of())
	for _, budget := range []definition.Budget{{CostEUR: 0.5, ModelCalls: 10}, {CostEUR: 100, ModelCalls: 1000}} {
		require.NoError(t, LimitStep(t.Context(), w.pool, step, budget))
		require.Equal(t, "500000 10", of())
	}

	_, err := Stop(t.Context(), w.pool, Target{Run: run}, tester, "test")
	require.NoError(t, err)
	before := w.text("SELECT r::text || s::text FROM runs r JOIN steps s ON s.run_id = r.id WHERE r.id = $1", run)
	require.NoError(t, LimitRun(t.Context(), w.pool, run, definition.PipelineBudget{CostEUR: 0.1, Minutes: 1}))
	require.NoError(t, LimitStep(t.Context(), w.pool, step, definition.Budget{CostEUR: 0.1, ModelCalls: 1}))
	require.Equal(t, before, w.text("SELECT r::text || s::text FROM runs r JOIN steps s ON s.run_id = r.id WHERE r.id = $1", run))
}

func TestTarget(t *testing.T) {
	w := newWorld(t)
	a := API{w.pool}
	for _, req := range []*tadav1.StopRequest{
		{Reason: "x"},
		{Reason: "x", Target: &tadav1.StopRequest_Repository{}},
		{Reason: "x", Target: &tadav1.StopRequest_RunId{}},
		{Reason: "x", Target: &tadav1.StopRequest_RunId{RunId: uuid.Nil.String()}},
	} {
		_, err := a.Stop(t.Context(), connect.NewRequest(req))
		require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	}
	require.Empty(t, w.text("SELECT paused_reason FROM run_controls"))
}

const mostOpen = 10 // the limit in the database

// TestOpenChanges: at most ten changes of a repository are open. Whoever works
// has its place already, also when many workers let runs begin.
func TestOpenChanges(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, SetLimits(t.Context(), w.pool, []string{"runs-at-once=20", "day-cost=1000"}, tester, "test"))
	place := func(run uuid.UUID) { // it ends with a change that waits for a decision
		w.exec("UPDATE runs SET staging_commit = repeat('b', 40), staging_tree = repeat('c', 40) WHERE id = $1", run)
		w.finish(run, "succeeded")
		w.exec("UPDATE repositories SET paused_at = NULL, paused_reason = NULL")
	}
	var changes []uuid.UUID
	for range mostOpen - 2 {
		changes = append(changes, w.queue("acme/a", "live"))
	}
	require.Len(t, w.admit(), mostOpen-2)
	for _, run := range changes {
		place(run)
	}
	for range 5 {
		w.queue("acme/a", "live")
	}
	last := w.queue("acme/a", "live")
	var mu sync.Mutex
	var wg sync.WaitGroup
	var admitted []uuid.UUID
	for range 8 {
		wg.Go(func() {
			runs, err := Admit(context.Background(), w.pool)
			mu.Lock()
			defer mu.Unlock()
			if admitted = append(admitted, runs...); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	require.Len(t, admitted, 2, "two places were left")
	require.Contains(t, w.reason(last), "10 changes are open")
	s, err := GetStatus(t.Context(), w.pool)
	require.NoError(t, err)
	require.Len(t, s.Held, 1)
	require.Equal(t, "acme/a", s.Held[0].Repository)

	other, madeUp := w.queue("acme/b", "live"), w.queue("acme/a", "fake")
	require.ElementsMatch(t, []uuid.UUID{other, madeUp}, w.admit(), "another repository, and a run that can never become a pull request")

	w.exec("UPDATE runs SET withdrawn_at = now(), withdrawn_reason = 'rejected' WHERE id = $1", changes[0])
	w.finish(admitted[0], "stopped") // without a change
	require.Len(t, w.admit(), 2)
	require.Empty(t, w.admit())
}

// TestBeforeSideBySide: no run begins while a repository has not gone over.
func TestBeforeSideBySide(t *testing.T) {
	w := newWorld(t)
	run := w.queue("acme/a", "live")
	require.Equal(t, []uuid.UUID{run}, w.admit())
	w.exec("UPDATE runs SET staging_commit = repeat('b', 40), staging_tree = repeat('c', 40) WHERE id = $1", run)
	w.finish(run, "succeeded")
	w.exec("UPDATE repositories SET side_by_side_at = NULL")
	next := w.queue("acme/a", "live")
	require.Empty(t, w.admit())
	require.Contains(t, w.reason(next), "staging/main")
	s, err := GetStatus(t.Context(), w.pool)
	require.NoError(t, err)
	require.Len(t, s.Held, 1)
	require.Contains(t, s.Held[0].Reason, w.text("SELECT number FROM work_items WHERE id = $1", run))
	w.exec("UPDATE repositories SET side_by_side_at = now()")
	require.Equal(t, []uuid.UUID{next}, w.admit())
}

// TestNotForThisRun: an answer, a question and a wait are only for a run in the
// right state, and what they would change stays as it is.
func TestNotForThisRun(t *testing.T) {
	w := newWorld(t)
	works, waits := w.queue("acme/shop", "live"), w.queue("acme/shop", "live")
	w.exec("UPDATE run_controls SET runs_at_once = 1")
	require.Equal(t, []uuid.UUID{works}, w.admit())
	never := func(*db.Queries) (string, error) { t.Error("called"); return "", nil }
	require.ErrorIs(t, GiveBack(t.Context(), w.pool, uuid.New(), tester, never), ErrNoRun)
	answer := func(*db.Queries, db.GetOpenWaitRow) (string, error) { t.Error("called"); return "", nil }
	require.ErrorIs(t, GoOn(t.Context(), w.pool, uuid.New(), tester, answer), ErrNoRun)
	require.ErrorIs(t, GoOn(t.Context(), w.pool, works, tester, answer), ErrNotWaiting)

	// An error of the caller undoes everything, also when the run has moved already.
	broken := errors.New("broken")
	w.exec("UPDATE runs SET status = 'running' WHERE id = $1", works)
	require.ErrorIs(t, Wait(t.Context(), w.pool, works, uuid.New(), "plan", func(*db.Queries) ([]int32, error) { return nil, broken }), broken)
	require.ErrorIs(t, GiveBack(t.Context(), w.pool, works, tester, func(*db.Queries) (string, error) { return "", broken }), broken)
	require.Equal(t, "running", w.text("SELECT status FROM runs WHERE id = $1", works))
	require.NoError(t, GiveBack(t.Context(), w.pool, works, tester, func(*db.Queries) (string, error) { return "", nil }))
	require.Equal(t, "running", w.text("SELECT status FROM runs WHERE id = $1", works), "without a reason it goes on")

	w.finish(works, "succeeded")
	require.ErrorIs(t, GiveBack(t.Context(), w.pool, works, tester, never), ErrEnded)
	require.ErrorIs(t, Wait(t.Context(), w.pool, works, uuid.New(), "plan", func(*db.Queries) ([]int32, error) { t.Error("called"); return nil, nil }), ErrEnded)
	_, err := FinishAs(t.Context(), w.pool, waits, "failed", Draft, "x")
	require.ErrorContains(t, err, "cannot be")

	ctx, a := auth.WithCaller(t.Context(), auth.Caller{ID: owner, Login: "owner"}), API{Pool: w.pool}
	refused(t, ctx, a.Stop, &tadav1.StopRequest{Target: &tadav1.StopRequest_Repository{Repository: "acme/none"}, Reason: "x"}, connect.CodeNotFound, "does not know this repository")
	refused(t, ctx, a.Stop, &tadav1.StopRequest{Target: &tadav1.StopRequest_RunId{RunId: uuid.NewString()}, Reason: "x"}, connect.CodeNotFound, "no such run")
	refused(t, ctx, a.Stop, &tadav1.StopRequest{Target: &tadav1.StopRequest_RunId{RunId: works.String()}, Reason: "x"}, connect.CodeFailedPrecondition, "ended already")
	refused(t, ctx, a.Resume, &tadav1.ResumeRequest{Target: &tadav1.ResumeRequest_Everything{}, Reason: "x"}, connect.CodeFailedPrecondition, "not paused")
}
