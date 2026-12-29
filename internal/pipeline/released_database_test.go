//go:build postgres

// Tests with a real Postgres: `make backlog-test RUN=TestReleased`.
package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/backlogimport"
	"tada/internal/definition"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

type released struct {
	*testing.T
	backlog.Backlog
	fixtures        *pgxpool.Pool // the administrator, who prepares what no service may do
	repository      uuid.UUID
	name            string
	operator, admin auth.Caller
}

var made = Settings{Executor: "fake:fix", GatewayMode: "fake", FakeScript: "s"}

var by = runcontrol.By{Service: "test", Command: "test"}

func newReleased(t *testing.T) released {
	t.Helper()
	admin, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	// What a worker looks at is the whole database.
	_, err = admin.Exec(t.Context(), "TRUNCATE people CASCADE; TRUNCATE repositories CASCADE; DELETE FROM run_controls; INSERT INTO run_controls DEFAULT VALUES")
	require.NoError(t, err)
	pool, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	_, err = pool.Exec(t.Context(), "INSERT INTO role_models (role, model) VALUES ('implementer', 'claude-sonnet-5-5'), ('planner', 'claude-sonnet-5-5')")
	require.NoError(t, err)
	w := released{T: t, Pool: pool, fixtures: admin, Service: "test", name: "acme/market-radar"}
	require.NoError(t, pool.QueryRow(t.Context(), "INSERT INTO repositories (staging_name, product_name) VALUES ($1, $1) RETURNING id", w.name).Scan(&w.repository))
	require.NoError(t, autoStart(t.Context(), pool, shipped(t), w.name, &made, by, "test"))
	w.operator, w.admin = w.person(auth.Operator), w.person(auth.Admin)
	return w
}

// autoStart is SetAutoStart for a test that does not ask which releases ended.
func autoStart(ctx context.Context, pool *pgxpool.Pool, set *definition.Set, repository string, settings *Settings, by runcontrol.By, reason string) error {
	_, err := SetAutoStart(ctx, pool, only(set), repository, settings, by, reason)
	return err
}

func (w released) person(role auth.Role) auth.Caller {
	w.Helper()
	c := auth.Caller{ID: uuid.New(), Login: string(role) + "-" + uuid.NewString()[:8], Roles: []auth.Role{role}}
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $1::uuid::text, $2)", c.ID, c.Login)
	w.exec("INSERT INTO role_bindings (person_id, role) VALUES ($1, $2)", c.ID, string(role))
	return c
}

func (w released) exec(sql string, args ...any) {
	w.Helper()
	_, err := w.fixtures.Exec(w.Context(), sql, args...)
	require.NoError(w, err, sql)
}

func (w released) count(from string, args ...any) (n int) {
	w.Helper()
	require.NoError(w, w.Pool.QueryRow(w.Context(), "SELECT count(*) FROM "+from, args...).Scan(&n), from)
	return n
}

func (w released) item(title string, c backlog.Change) uuid.UUID {
	w.Helper()
	c.Title = &title
	if c.Body == nil {
		c.Body = new("What to do.")
	}
	id, err := w.Create(w.Context(), backlog.Person(w.operator), w.repository, c)
	require.NoError(w, err)
	return id
}

func (w released) get(id uuid.UUID) backlog.Details {
	w.Helper()
	d, err := w.Get(w.Context(), backlog.Person(w.operator), id)
	require.NoError(w, err)
	return d
}

// merged ends an item, as the merge of its change does.
func (w released) merged(id uuid.UUID) {
	w.Helper()
	w.exec("UPDATE work_items SET state = 'done' WHERE id = $1", id)
}

func (w released) release(who auth.Caller, ids ...uuid.UUID) {
	w.Helper()
	var all []backlog.Choice
	for _, id := range ids {
		d := w.get(id)
		all = append(all, backlog.Choice{Number: d.Number, Version: d.Version, Type: "bug_fix"})
	}
	_, err := w.ReleaseAll(w.Context(), backlog.Person(who), w.repository, all)
	require.NoError(w, err)
}

// start does what a worker does every 2 seconds, and returns the titles of the
// items that began.
func (w released) start() (titles []string) {
	w.Helper()
	runs, err := startReleased(w.Context(), w.Pool, shipped(w.T))
	require.NoError(w, err)
	for _, run := range runs {
		titles = append(titles, w.run(run).Title)
	}
	return titles
}

func (w released) run(id uuid.UUID) db.GetRunRow {
	w.Helper()
	row, err := db.New(w.Pool).GetRun(w.Context(), pg.UUID(id))
	require.NoError(w, err)
	return row
}

func (w released) runOf(item uuid.UUID) (run uuid.UUID) {
	w.Helper()
	require.NoError(w, w.Pool.QueryRow(w.Context(), "SELECT id FROM runs WHERE work_item_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1", item).Scan(&run))
	return run
}

func (w released) finish(item uuid.UUID, status string) {
	w.Helper()
	w.exec("UPDATE runs SET base_commit = repeat('a', 40) WHERE id = $1", w.runOf(item)) // as Start does
	_, err := runcontrol.Finish(w.Context(), w.Pool, w.runOf(item), status, "because")
	require.NoError(w, err)
}

func (w released) limits(limits ...string) {
	w.Helper()
	require.NoError(w, runcontrol.SetLimits(w.Context(), w.Pool, limits, by, "test"))
}

// TestReleasedStarts: criterion 3 of TASK-29.6.
func TestReleasedStarts(t *testing.T) {
	w := newReleased(t)
	w.limits("runs-at-once=1")
	low := w.item("low", backlog.Change{Priority: new("low")})
	normal := w.item("normal", backlog.Change{})
	after := w.item("after high", backlog.Change{Priority: new("high"), BlockedBy: backlog.List{Add: []string{w.get(normal).Number}}})
	high := w.item("high", backlog.Change{Priority: new("high")})
	w.item("not released", backlog.Change{Priority: new("high")})
	w.release(w.operator, low, normal, after, high)

	require.Equal(t, []string{"high"}, w.start(), "the most important that can begin")
	run := w.run(w.runOf(high))
	require.Equal(t, "queued", run.Status)
	require.True(t, run.Deadline.Valid, "it has its place already")
	require.Equal(t, 1, w.count("runs WHERE id = $1 AND started_by = $2", w.runOf(high), w.operator.ID), "as the person who released it")
	require.Equal(t, 1, w.count("events WHERE type = 'run.started' AND run_id = $1 AND service = 'orchestrator-worker' AND data->>'released' = 'true'", w.runOf(high)))
	require.Equal(t, backlog.InProgress, w.get(high).State)
	require.Equal(t, "tada", w.get(high).TakenBy)
	require.Empty(t, w.start(), "the limit")
	w.finish(high, "succeeded")

	w.pause(runcontrol.Target{Repository: w.name})
	require.Empty(t, w.start(), "the repository is paused")
	require.NoError(t, runcontrol.Resume(t.Context(), w.Pool, runcontrol.Target{Repository: w.name}, by, "r"))
	w.pause(runcontrol.Target{})
	require.Empty(t, w.start(), "everything is paused")
	require.NoError(t, runcontrol.Resume(t.Context(), w.Pool, runcontrol.Target{}, by, "r"))

	require.Equal(t, []string{"normal"}, w.start())
	w.finish(normal, "succeeded")
	require.Equal(t, []string{"low"}, w.start(), "a run that ended is not done yet: its change waits for the merge")
	w.finish(low, "succeeded")
	require.Empty(t, w.start())
	w.merged(normal)
	require.Equal(t, []string{"after high"}, w.start())
	require.Contains(t, w.run(w.runOf(after)).Backlog, "which is done")

	// The limit of money counts as for every run.
	paid := made
	paid.GatewayMode, paid.FakeScript, paid.Executor = "live", "", "openhands"
	w.finish(after, "succeeded")
	w.exec("UPDATE repositories SET data_level = $2, data_level_set_by = $3, data_level_set_at = now(), data_level_reason = 'test' WHERE id = $1", w.repository, "standard", w.admin.ID)
	require.NoError(t, autoStart(t.Context(), w.Pool, shipped(t), w.name, &paid, by, "test"))
	w.limits("runs-at-once=5", "day-cost=3")
	w.release(w.operator, w.item("paid", backlog.Change{}), w.item("paid too", backlog.Change{}))
	require.Equal(t, []string{"paid"}, w.start(), "twice €2 do not fit into €3")
	w.limits("day-cost=1000")
	require.Equal(t, []string{"paid too"}, w.start())

	// Not more than ten changes are open: at the limit no new item begins.
	w.limits("runs-at-once=20")
	var more []uuid.UUID
	const mostOpen = 10 // the limit in the database
	for i := range mostOpen {
		more = append(more, w.item(fmt.Sprint("more ", i), backlog.Change{}))
	}
	w.release(w.operator, more...)
	require.Len(t, w.start(), mostOpen-2)
	require.Empty(t, w.start())
}

// TestReleasedOnce: many workers at the same time, and again after a restart,
// start each item once and never more than the limit.
func TestReleasedOnce(t *testing.T) {
	w := newReleased(t)
	w.limits("runs-at-once=20")
	var items []uuid.UUID
	for i := range 30 {
		items = append(items, w.item(fmt.Sprint(i), backlog.Change{}))
	}
	w.release(w.operator, items...)
	set := shipped(t)
	round := func() (all []uuid.UUID) {
		var mu sync.Mutex
		var wg sync.WaitGroup
		for range 12 {
			wg.Go(func() {
				runs, err := startReleased(context.Background(), w.Pool, set)
				mu.Lock()
				defer mu.Unlock()
				if all = append(all, runs...); err != nil {
					t.Error(err)
				}
			})
		}
		// A person starts some by hand meanwhile.
		for _, item := range items[:5] {
			wg.Go(func() {
				_, _ = API{Pool: w.Pool, Definitions: only(set)}.StartRun(auth.WithCaller(context.Background(), w.operator), connect.NewRequest(&tadav1.StartRunRequest{
					WorkItemId: item.String(), Settings: &tadav1.RunSettings{Executor: made.Executor, GatewayMode: "fake", FakeScript: "s"},
				}))
			})
		}
		wg.Wait()
		return all
	}
	require.LessOrEqual(t, len(round()), 20)
	require.Empty(t, round(), "nothing is free")
	require.Equal(t, 20, w.count("runs WHERE admitted_at IS NOT NULL"))
	w.exec("UPDATE runs SET base_commit = repeat('a', 40), status = 'succeeded', ended_at = now() WHERE admitted_at IS NOT NULL")
	round()
	require.Equal(t, 0, w.count("(SELECT work_item_id FROM runs GROUP BY work_item_id HAVING count(*) > 1) twice"))
	require.Equal(t, 30, w.count("runs"))
}

// TestReleasedFails: criterion 4.
func TestReleasedFails(t *testing.T) {
	w := newReleased(t)
	w.limits("runs-at-once=1")
	bad := w.item("bad", backlog.Change{Priority: new("high")})
	depends := w.item("depends", backlog.Change{Priority: new("high"), BlockedBy: backlog.List{Add: []string{w.get(bad).Number}}})
	other := w.item("other", backlog.Change{})
	w.release(w.operator, bad, depends, other)
	require.Equal(t, []string{"bad"}, w.start())
	w.finish(bad, "failed")
	require.Equal(t, "needs_person", w.get(bad).State)
	require.False(t, w.get(bad).Released, "a person decides anew")
	require.Equal(t, []string{"other"}, w.start())
	w.finish(other, "succeeded")
	require.Empty(t, w.start(), "what depends on it waits, and nothing is tried twice")
	require.True(t, w.get(depends).Released)
}

// TestReleasedRefusedWork: criterion 2 of TASK-21.14, for a start by hand,
// which needs no release. It also keeps the type of work for the estimate.
func TestReleasedRefusedWork(t *testing.T) {
	w := newReleased(t)
	id := w.item("Add a migration", backlog.Change{})
	begin := func(pipeline string) (uuid.UUID, error) {
		run := uuid.New()
		return run, pgx.BeginFunc(t.Context(), w.Pool, func(tx pgx.Tx) error {
			_, _, err := start(t.Context(), db.New(tx), shipped(t), beginning{
				Service: "api", Person: w.operator.ID, Item: id, Run: run,
				Settings: Settings{Executor: "openhands", GatewayMode: "fake", FakeScript: "x", Pipeline: pipeline},
			})
			return err
		})
	}
	_, err := begin("")
	require.ErrorContains(t, err, "work that tada does not do")
	require.Zero(t, w.count("runs WHERE work_item_id = $1", id), "nothing was paid")
	require.NoError(t, w.RuleIsWrong(t.Context(), backlog.Person(w.operator), id, w.get(id).Version, []string{"R1"}, "birds"))
	run, err := begin("")
	require.NoError(t, err)
	require.Equal(t, 1, w.count("runs WHERE id = $1 AND work_type = 'bug_fix'", run))

	id = w.item("Plan the migration, and change the login", backlog.Change{})
	run, err = begin(backlog.Planner)
	require.NoError(t, err, "a plan splits such work, and gives it to a person")
	require.Equal(t, 1, w.count("runs WHERE id = $1 AND work_type IS NULL", run))
}

// TestReleasedIsTheOnlyWay: criterion 5, with an import, an assistant and a run.
func TestReleasedIsTheOnlyWay(t *testing.T) {
	w := newReleased(t)
	robot := backlog.AssistantOf(w.admin, "claude")
	ready := backlog.Ready

	// An import of an item that is ready and that nothing blocks.
	require.NoError(t, pgx.BeginFunc(t.Context(), w.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.ActAs(t.Context(), db.ActAsParams{Kind: "tada"}); err != nil {
			return err
		}
		return backlogimport.Write(t.Context(), q, w.repository, backlogimport.Plan{Items: []backlogimport.Item{{
			Number: "MR-50", Title: "imported", Body: "Released: yes", State: ready, Type: "bug", Priority: "high", Reporter: "@claude", CreatedAt: time.Now().Add(-time.Hour), UpdatedAt: time.Now().Add(-time.Hour),
			Labels: []string{}, References: []string{}, ChangedFiles: []string{},
		}}})
	}))
	require.Equal(t, 1, w.count("work_items WHERE number = 'MR-50' AND state = 'ready'"))
	require.Empty(t, w.start(), "an import")

	// An assistant, also that of an administrator.
	id := w.item("by an assistant", backlog.Change{Priority: new("high")})
	d := w.get(id)
	_, err := w.ReleaseAll(t.Context(), robot, w.repository, []backlog.Choice{{Number: d.Number, Version: d.Version, Type: "bug_fix"}})
	require.ErrorIs(t, err, backlog.ErrForbidden)
	require.ErrorIs(t, w.Release(t.Context(), robot, id, d.Version, "bug_fix", ""), backlog.ErrForbidden)
	require.NoError(t, w.Edit(t.Context(), robot, id, d.Version, backlog.Change{State: &ready, Labels: backlog.List{Add: []string{"released"}}, Comments: []string{"Released."}}))
	require.Empty(t, w.start(), "an assistant")

	// A run: neither its proposal nor its end starts something.
	host := w.item("host", backlog.Change{})
	w.release(w.operator, host)
	require.Equal(t, []string{"host"}, w.start())
	agent := backlog.Run(w.runOf(host))
	proposal, err := w.Create(t.Context(), agent, w.repository, backlog.Change{Title: new("proposal"), Body: new("Do this"), State: &ready, Priority: new("high")})
	require.NoError(t, err)
	_, err = w.ReleaseAll(t.Context(), agent, w.repository, []backlog.Choice{{Number: w.get(proposal).Number, Version: 1, Type: "bug_fix"}})
	require.ErrorIs(t, err, backlog.ErrForbidden)
	w.finish(host, "succeeded")
	w.merged(host)
	require.Empty(t, w.start(), "a run")
	require.Equal(t, 1, w.count("runs"))

	// A text that somebody else changed after the release, and a releaser who may
	// not release any more.
	changed, gone := w.item("changed", backlog.Change{}), w.item("gone", backlog.Change{})
	leaver := w.person(auth.Operator)
	w.release(w.operator, changed)
	w.release(leaver, gone)
	require.NoError(t, w.Edit(t.Context(), robot, changed, w.get(changed).Version, backlog.Change{Body: new("Something else")}))
	w.exec("DELETE FROM role_bindings WHERE person_id = $1", leaver.ID)
	require.Empty(t, w.start())
	require.False(t, w.get(gone).Released)
	require.Equal(t, 1, w.count("events WHERE type = 'work_item.release_ended' AND work_item_id = $1", gone))

	// Without settings for the repository, nothing starts by itself.
	last := w.item("last", backlog.Change{})
	w.release(w.operator, last)
	require.NoError(t, autoStart(t.Context(), w.Pool, shipped(t), w.name, nil, by, "test"))
	require.Empty(t, w.start())
	require.NoError(t, autoStart(t.Context(), w.Pool, shipped(t), w.name, &made, by, "test"))
	require.Equal(t, []string{"last"}, w.start())
}

// TestReleasedWaitsForAnswers: criterion 8.
func TestReleasedWaitsForAnswers(t *testing.T) {
	w := newReleased(t)
	id := w.item("one", backlog.Change{})
	number := w.get(id).Number
	first, err := w.Raise(t.Context(), backlog.Person(w.operator), w.repository, backlog.NewRequest{Question: "May we?", Reason: "r", Waiting: []string{number}})
	require.NoError(t, err)
	w.release(w.operator, id)
	require.Empty(t, w.start())
	byHand := func() error {
		_, err := API{Pool: w.Pool, Definitions: only(shipped(t))}.StartRun(auth.WithCaller(t.Context(), w.admin), connect.NewRequest(&tadav1.StartRunRequest{
			WorkItemId: id.String(), Settings: &tadav1.RunSettings{Executor: made.Executor, GatewayMode: "fake", FakeScript: "s"},
		}))
		return err
	}
	require.ErrorContains(t, byHand(), "waits for a yes to request 1")
	w.answer(first, backlog.No, "not now")
	require.Empty(t, w.start(), "a no")
	require.ErrorContains(t, byHand(), "waits for a yes")
	w.answer(first, backlog.Withdrawn, "I was wrong")
	require.Empty(t, w.start())
	w.answer(first, backlog.Yes, "Use the small one")
	require.Equal(t, []string{"one"}, w.start())
	run := w.runOf(id)
	require.Contains(t, w.run(run).Backlog, "A person was asked: May we?\n\nThe answer is yes: Use the small one")

	// A need that shows during the run.
	agent := backlog.Run(run)
	d, err := w.AskAsAgent(t.Context(), agent, w.repository, "May  we?", "I forgot")
	require.NoError(t, err)
	require.Equal(t, backlog.Decision{Request: first, Answer: "yes", Reason: "Use the small one"}, d)
	require.Equal(t, "queued", w.run(run).Status, "it goes on")

	d, err = w.AskAsAgent(t.Context(), agent, w.repository, "May the export drop empty lines?", "The item says nothing about them.")
	require.NoError(t, err)
	require.Equal(t, backlog.Decision{Request: 2}, d)
	ended := w.run(run)
	require.Equal(t, []string{"stopped", "it needs an answer to request 2"}, []string{ended.Status, ended.EndReason.String})
	_, err = w.AskAsAgent(t.Context(), agent, w.repository, "And another?", "r")
	require.ErrorIs(t, err, backlog.ErrForbidden, "one request, and the run is over")
	require.Equal(t, 2, w.count("requests WHERE repository_id = $1", w.repository))

	// The workflow notices it later, and changes nothing.
	w.finish(id, "failed")
	item := w.get(id)
	require.Equal(t, []any{backlog.Ready, true, "", []int32{2}}, []any{item.State, item.Released, item.TakenBy, item.WaitsFor})
	require.Empty(t, w.start())
	require.Equal(t, 0, w.count("repositories WHERE paused_at IS NOT NULL"))

	request := w.request(2)
	require.True(t, request.Widens, "an agent asked, so an administrator answers")
	require.ErrorIs(t, w.Answer(t.Context(), backlog.Person(w.operator), request.ID, request.Version, backlog.Yes, "r"), backlog.ErrForbidden)
	w.answer(2, backlog.Yes, "Yes, all of them")
	require.Equal(t, []string{"one"}, w.start(), "it begins again by itself")
	require.NotEqual(t, run, w.runOf(id))
	require.Contains(t, w.run(w.runOf(id)).Backlog, "drop empty lines?\n\nThe answer is yes: Yes, all of them")
}

func (w released) request(number int32) backlog.Request {
	w.Helper()
	all, err := w.Requests(w.Context(), backlog.Person(w.admin), w.repository, false)
	require.NoError(w, err)
	return all[slices.IndexFunc(all, func(r backlog.Request) bool { return r.Number == number })]
}

func (w released) answer(number int32, answer, reason string) {
	w.Helper()
	r, admin := w.request(number), backlog.Person(w.admin)
	if answer == backlog.Withdrawn || r.Answer == backlog.No {
		require.NoError(w, w.Withdraw(w.Context(), admin, r.ID, r.Version, reason))
		return
	}
	require.NoError(w, w.Answer(w.Context(), admin, r.ID, r.Version, answer, reason))
}

// TestReleasedPulls: criterion 9. The right is that of the releaser when the run
// begins, and not when they released it.
func TestReleasedPulls(t *testing.T) {
	w := newReleased(t)
	w.limits("runs-at-once=20")
	byOperator, byAdmin, demoted, promoted := w.item("operator", backlog.Change{}), w.item("admin", backlog.Change{}), w.item("demoted", backlog.Change{}), w.item("promoted", backlog.Change{})
	down, up := w.person(auth.Admin), w.person(auth.Operator)
	w.release(w.operator, byOperator)
	w.release(w.admin, byAdmin)
	w.release(down, demoted)
	w.release(up, promoted)
	w.exec("UPDATE role_bindings SET role = 'operator' WHERE person_id = $1", down.ID)
	w.exec("UPDATE role_bindings SET role = 'admin' WHERE person_id = $1", up.ID)
	require.Len(t, w.start(), 4)
	w.exec("UPDATE role_bindings SET role = 'viewer' WHERE person_id = $1", w.admin.ID) // too late
	worker, without := &Activities{Mirror: true}, &Activities{}
	for item, want := range map[uuid.UUID]bool{byOperator: false, byAdmin: true, demoted: false, promoted: true} {
		run := w.run(w.runOf(item))
		require.Equal(t, want, worker.pulls(run), run.Title)
		require.False(t, without.pulls(run), "this worker has no mirror")
	}
}

func TestReleasedSettings(t *testing.T) {
	w := newReleased(t)
	for args, want := range map[string]string{"nonsense": "is not known", "pipeline=planner": "there is no pipeline", "script=reviewer=": "want script=", "model=claude-sonnet-5-5": "tada models set <role>", "mode=live": "data level is none"} {
		settings, err := ParseAutoStart([]string{args})
		if err == nil {
			err = autoStart(t.Context(), w.Pool, shipped(t), w.name, settings, by, "test")
		}
		require.ErrorContains(t, err, want, args)
	}
	off, err := ParseAutoStart([]string{"off"})
	require.NoError(t, err)
	require.Nil(t, off)
	require.ErrorIs(t, autoStart(t.Context(), w.Pool, shipped(t), "acme/none", nil, by, "test"), runcontrol.ErrNoRepository)
	var stored []byte
	require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT start_settings FROM repositories").Scan(&stored))
	want, err := json.Marshal(made)
	require.NoError(t, err)
	require.JSONEq(t, string(want), string(stored), "a refused change leaves the old one")

	// A problem with the settings of one repository does not hold up another.
	w.exec("UPDATE repositories SET start_settings = '{\"model\": 1}'")
	w.exec("INSERT INTO repositories (staging_name, product_name) VALUES ('acme/other', 'acme/other')")
	require.NoError(t, autoStart(t.Context(), w.Pool, shipped(t), "acme/other", &made, by, "test"))
	broken := w.item("broken", backlog.Change{Priority: new("high")})
	w.release(w.operator, broken)
	other := w
	require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT id FROM repositories WHERE staging_name = 'acme/other'").Scan(&other.repository))
	other.release(w.operator, other.item("fine", backlog.Change{}))
	runs, err := startReleased(t.Context(), w.Pool, shipped(t))
	require.ErrorContains(t, err, broken.String())
	require.Len(t, runs, 1)
	require.True(t, w.get(broken).Released)
}

// TestReleasedTypes: criterion 2 of TASK-21.23. Where the owner has chosen the
// pipeline work, items of all four types begin by themselves, each with its type.
func TestReleasedTypes(t *testing.T) {
	w := newReleased(t)
	w.limits("runs-at-once=20")
	set := shipped(t)
	w.exec("INSERT INTO role_models (role, model) VALUES ('reviewer', 'mistral-5-flash')")
	on := func(args ...string) []string {
		t.Helper()
		settings, err := ParseAutoStart(append([]string{"on", "mode=fake", "script=s", "script=reviewer=r", "executor=reviewer=fake:review-passes"}, args...))
		require.NoError(t, err)
		if settings.Pipeline == "" { // it has no reviewer
			settings.Executors, settings.FakeScripts = nil, nil
		}
		ended, err := SetAutoStart(t.Context(), w.Pool, only(set), w.name, settings, by, "test")
		require.NoError(t, err)
		return ended
	}
	release := func(id uuid.UUID, work string) error {
		d := w.get(id)
		_, err := w.ReleaseAll(t.Context(), backlog.Person(w.operator), w.repository, []backlog.Choice{{Number: d.Number, Version: d.Version, Type: work}})
		return err
	}
	types := set.Pipelines[workName].TaskTypes
	require.ElementsMatch(t, types, backlog.ReleaseTypes([]byte(`{"pipeline": "work"}`)), "the backlog and the definition know the same types")
	require.Equal(t, set.Pipelines[pipelineName].TaskTypes, backlog.ReleaseTypes(nil))

	items := map[string]uuid.UUID{}
	for _, work := range types {
		items[work] = w.item(work, backlog.Change{Criteria: backlog.Checklist{Add: []string{"It works"}}})
		if work != "bug_fix" {
			require.ErrorContains(t, release(items[work], work), "auto-start … on pipeline=work", "bugfix does only bug fixes")
		}
	}
	require.Empty(t, on("pipeline=work"))
	for _, work := range types {
		require.NoError(t, release(items[work], work))
	}
	require.ElementsMatch(t, types, w.start())
	for _, work := range types {
		require.Equal(t, 1, w.count(`runs WHERE work_item_id = $1 AND work_type = $2 AND settings->>'pipeline' = 'work'
			AND settings->'models'->>'reviewer' = 'mistral-5-flash' AND settings->'fake_scripts'->>'reviewer' = 'r'`, items[work], work), work)
	}

	// Another choice ends what it cannot do, says so, and keeps the rest.
	bug, tidy := w.item("bug", backlog.Change{}), w.item("tidy", backlog.Change{})
	require.NoError(t, release(bug, "bug_fix"))
	require.NoError(t, release(tidy, "refactoring"))
	require.Contains(t, on("pipeline=bugfix"), w.get(tidy).Number)
	require.False(t, w.get(tidy).Released)
	require.Equal(t, 1, w.count("events WHERE type = 'work_item.release_ended' AND work_item_id = $1 AND data->>'reason' LIKE '%refactoring by itself here any more'", tidy))
	require.Equal(t, []string{"bug"}, w.start())
	require.Equal(t, 1, w.count("runs WHERE work_item_id = $1 AND coalesce(settings->>'pipeline', '') = ''", bug))

	// The models of both roles must fit, and nobody has allowed a real one.
	w.exec("UPDATE role_models SET model = 'claude-sonnet-5-5' WHERE role = 'reviewer'")
	w.exec("UPDATE backlogs SET review_policy = 'always'")
	for want, args := range map[string][]string{"both of the family claude": {"pipeline=work", "mode=fake", "script=s"}, "tada repositories real-model": {"pipeline=work"}} {
		settings, err := ParseAutoStart(args)
		require.NoError(t, err)
		require.ErrorContains(t, autoStart(t.Context(), w.Pool, set, w.name, settings, by, "test"), want)
	}
	require.ErrorContains(t, autoStart(t.Context(), w.Pool, set, w.name, &Settings{Executor: "openhands", GatewayMode: "fake", FakeScript: "s", Pipeline: backlog.Planner}, by, "test"), "makes no plan by itself")
}

func (w released) pause(target runcontrol.Target) {
	w.Helper()
	_, err := runcontrol.Stop(w.Context(), w.Pool, target, by, "test")
	require.NoError(w, err)
}
