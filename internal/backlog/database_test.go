//go:build postgres

// Tests with a real Postgres: `make backlog-test` starts a throwaway one.
package backlog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
)

type world struct {
	*testing.T
	Backlog
	fixtures                       *pgxpool.Pool // the administrator, who prepares what no service may do
	repository, other              uuid.UUID
	viewer, operator, admin, robot Actor
}

func newWorld(t *testing.T) world {
	t.Helper()
	t.Parallel()
	fixtures, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(fixtures.Close)
	pool, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	// People and repositories of its own, so that no test needs an empty database.
	w := world{T: t, Pool: pool, fixtures: fixtures, Service: "test", repository: uuid.New(), other: uuid.New()}
	for _, id := range []uuid.UUID{w.repository, w.other} {
		w.exec("INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, 'acme/market-radar-' || $1::uuid::text, $1::uuid::text || '/market-radar')", id)
	}
	caller := func(role auth.Role) auth.Caller {
		c := auth.Caller{ID: uuid.New(), Login: string(role) + "-" + uuid.NewString(), Roles: []auth.Role{role}}
		w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $1::uuid::text, $2)", c.ID, c.Login)
		return c
	}
	w.viewer, w.operator, w.admin = Person(caller(auth.Viewer)), Person(caller(auth.Operator)), Person(caller(auth.Admin))
	w.robot = AssistantOf(w.operator.caller, "claude")
	return w
}

func (w world) exec(sql string, args ...any) {
	w.Helper()
	_, err := w.fixtures.Exec(w.Context(), sql, args...)
	require.NoError(w, err, sql)
}

func (w world) count(sql string, args ...any) (n int) {
	w.Helper()
	require.NoError(w, w.Pool.QueryRow(w.Context(), "SELECT count(*) FROM "+sql, args...).Scan(&n), sql)
	return n
}

// item adds one with a text, ready.
func (w world) item(title string, c Change) uuid.UUID {
	w.Helper()
	c.Title = &title
	if c.Body == nil {
		c.Body = new("What to do.")
	}
	id, err := w.Create(w.Context(), w.operator, w.repository, c)
	require.NoError(w, err)
	return id
}

func (w world) get(id uuid.UUID) Details {
	w.Helper()
	d, err := w.Get(w.Context(), w.viewer, id)
	require.NoError(w, err)
	return d
}

// edit reads the item and changes it at once.
func (w world) edit(a Actor, id uuid.UUID, c Change) error {
	return w.Edit(w.Context(), a, id, w.get(id).Version, c)
}

func (w world) release(id uuid.UUID) error {
	return w.Release(w.Context(), w.operator, id, w.get(id).Version, "bug_fix", "")
}

// run adds one that works on an item, as pipeline.API does.
func (w world) run(item uuid.UUID) uuid.UUID {
	w.Helper()
	id := uuid.New()
	w.exec(`INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by) VALUES ($1, $2, 't', 'b', repeat('a', 40), 1, $3)`, id, item, w.operator.caller.ID)
	require.NoError(w, db.New(w.Pool).StartWorkItem(w.Context(), pg.UUID(item)))
	return id
}

func (w world) request(number int32) Request {
	w.Helper()
	all, err := w.Requests(w.Context(), w.viewer, w.repository, false)
	require.NoError(w, err)
	i := slices.IndexFunc(all, func(r Request) bool { return r.Number == number })
	require.GreaterOrEqual(w, i, 0)
	return all[i]
}

func TestEveryField(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, w.ChangeSettings(t.Context(), w.admin, w.repository, Settings{Prefix: "MR", DoneDefaults: []string{"Documented"}, Version: 1}))
	key, err := w.CreateMilestone(t.Context(), w.operator, w.repository, MilestoneChange{Title: new("Phase 1"), Due: new("2027-01-31")})
	require.NoError(t, err)
	require.Equal(t, "m-0", key)
	epic, before := w.item("Epic", Change{}), w.item("Before", Change{})
	id := w.item(" Totals are wrong ", Change{
		Type: new("bug"), Priority: new("high"), Rank: new(1000.5), Due: new("2026-12-31"), Milestone: new("Phase 1"), Labels: List{Add: []string{"ui", "ui", "money"}},
		Parent: new("mr-1"), BlockedBy: List{Add: []string{"MR-2"}}, Related: List{Add: []string{"MR-1"}},
		Assignees:  List{Add: []string{w.operator.caller.Login, "@claude"}},
		References: List{Add: []string{"docs/a.md"}}, Documentation: List{Add: []string{"docs/b.md"}}, Decisions: List{Add: []string{"ADR-0038"}}, ChangedFiles: List{Add: []string{"a.go"}},
		Plan: Text{Set: new("1. Look")}, Notes: Text{Append: []string{"one", "two"}}, FinalSummary: Text{Set: new("Done.")},
		Criteria: Checklist{Add: []string{"It adds up", "It is fast"}}, Comments: []string{"Seen twice"}, Questions: []string{"Which page?"},
	})
	require.NoError(t, w.edit(w.robot, id, Change{Answers: map[int32]string{1: "The first"}, Criteria: Checklist{Check: []int32{2}}}))

	d := w.get(id)
	require.Equal(t, "MR-3", d.Number)
	require.Equal(t, "Totals are wrong", d.Title)
	require.Equal(t, []any{"bug", "high", 1000.5, "2026-12-31", "m-0", "MR-1"}, []any{d.Type, d.Priority, *d.Rank, d.Due, d.Milestone, d.Parent})
	require.Equal(t, []string{"ui", "money"}, d.Labels)
	require.ElementsMatch(t, []string{w.operator.caller.Login, "@claude"}, d.Assignees)
	require.Equal(t, []string{"docs/a.md", "docs/b.md", "ADR-0038", "a.go"}, slices.Concat(d.References, d.Documentation, d.Decisions, d.ChangedFiles))
	require.Equal(t, []string{"1. Look", "one\n\ntwo", "Done."}, []string{d.Plan, d.Notes, d.FinalSummary})
	require.Equal(t, []Criterion{{1, "It adds up", false}, {2, "It is fast", true}}, d.AcceptanceCriteria)
	require.Equal(t, []Criterion{{1, "Documented", false}}, d.DoneList)
	require.Equal(t, []Link{{"blocked_by", false, "MR-2", "Before", Ready}, {"parent", false, "MR-1", "Epic", Ready}, {"related", false, "MR-1", "Epic", Ready}}, d.Links)
	require.Equal(t, "claude, the assistant of "+w.operator.caller.Login, d.Questions[0].AnsweredBy)
	require.Equal(t, w.operator.caller.Login, d.Comments[0].Author)
	require.Equal(t, []Link{{"parent", true, "MR-3", d.Title, Ready}, {"related", false, "MR-3", d.Title, Ready}}, w.get(epic).Links)
	require.Equal(t, []Link{{"blocked_by", true, "MR-3", d.Title, Ready}}, w.get(before).Links)

	// Cleared again, and criteria keep their numbers.
	require.NoError(t, w.edit(w.operator, id, Change{
		Type: new(""), Priority: new(""), NoRank: true, Due: new(""), Milestone: new(""), Parent: new(""), Labels: List{Replace: true}, Assignees: List{Remove: []string{"@claude"}},
		BlockedBy: List{Replace: true}, Criteria: Checklist{Remove: []int32{1}, Add: []string{"It is tested"}},
	}))
	d = w.get(id)
	require.Equal(t, []string{"", "", "", "", ""}, []string{d.Type, d.Priority, d.Due, d.Milestone, d.Parent})
	require.Nil(t, d.Rank)
	require.Empty(t, d.Labels)
	require.Equal(t, []string{w.operator.caller.Login}, d.Assignees)
	require.Equal(t, []Criterion{{2, "It is fast", true}, {3, "It is tested", false}}, d.AcceptanceCriteria)
	require.Len(t, d.Links, 1)

	// What the checks of a change depend on: not the list of what done means, and
	// no type before a person has released the item.
	work, criteria, err := WorkOf(t.Context(), db.New(w.Pool), id)
	require.NoError(t, err)
	require.Equal(t, []any{"", []Criterion{{2, "It is fast", true}, {3, "It is tested", false}}}, []any{work, criteria})
	require.NoError(t, w.release(id))
	work, _, err = WorkOf(t.Context(), db.New(w.Pool), id)
	require.NoError(t, err)
	require.Equal(t, "bug_fix", work)

	// The same text stays met when the list is replaced.
	require.NoError(t, w.edit(w.operator, id, Change{Criteria: Checklist{Replace: true, Set: []string{"New", "It is fast"}}}))
	require.Equal(t, []Criterion{{1, "New", false}, {2, "It is fast", true}}, w.get(id).AcceptanceCriteria)
}

func TestInvalidChanges(t *testing.T) {
	w := newWorld(t)
	id := w.item("One", Change{})
	before := w.get(id)
	for name, c := range map[string]Change{
		"empty title":        {Title: new(" ")},
		"zero byte":          {Body: new("a\x00b")},
		"unknown type":       {Type: new("epic")},
		"unknown state":      {State: new("blocked")},
		"in progress":        {State: new(InProgress)},
		"decline, no reason": {State: new(Declined)},
		"bad date":           {Due: new("31.12.2026")},
		"negative rank":      {Rank: new(-1.0)},
		"no such criterion":  {Criteria: Checklist{Check: []int32{1}}},
		"no such question":   {Answers: map[int32]string{1: "yes"}},
		"no such label":      {Labels: List{Remove: []string{"x"}}},
		"itself":             {Related: List{Add: []string{"MR-1"}}},
	} {
		require.ErrorIs(t, w.edit(w.operator, id, c), ErrInvalid, name)
	}
	for name, c := range map[string]Change{
		"parent": {Parent: new("MR-9")}, "milestone": {Milestone: new("m-9")}, "blocker": {BlockedBy: List{Add: []string{"MR-9"}}}, "request": {WaitsFor: Numbers{Add: []int32{9}}},
	} {
		require.ErrorIs(t, w.edit(w.operator, id, c), ErrNotFound, name)
	}
	require.Equal(t, before, w.get(id))
}

func TestCircles(t *testing.T) {
	w := newWorld(t)
	a, b, c := w.item("a", Change{}), w.item("b", Change{Parent: new("MR-1"), BlockedBy: List{Add: []string{"MR-1"}}}), w.item("c", Change{Parent: new("MR-2"), BlockedBy: List{Add: []string{"MR-2"}}})
	require.ErrorIs(t, w.edit(w.operator, a, Change{Parent: new("MR-3")}), ErrInvalid)
	require.ErrorIs(t, w.edit(w.operator, a, Change{Parent: new("MR-1")}), ErrInvalid)
	require.ErrorIs(t, w.edit(w.operator, a, Change{BlockedBy: List{Add: []string{"MR-3"}}}), ErrInvalid)
	require.ErrorContains(t, w.edit(w.operator, b, Change{BlockedBy: List{Add: []string{"MR-3"}}}), "circle")
	require.NoError(t, w.edit(w.operator, a, Change{Related: List{Add: []string{"MR-3"}}}), "related has no direction")
	require.NoError(t, w.edit(w.operator, c, Change{Related: List{Add: []string{"MR-1"}}}), "the same link from the other side")
	require.Equal(t, 1, w.count("item_relations WHERE kind = 'related' AND repository_id = $1", w.repository))
}

// TestCircleAtOnce: two callers who each add one half see each other.
func TestCircleAtOnce(t *testing.T) {
	w := newWorld(t)
	for i := range 10 {
		one, two := w.get(w.item("one", Change{})), w.get(w.item("two", Change{}))
		errs := atOnce(2, func(n int) error {
			from, to := one, two
			if n == 1 {
				from, to = two, one
			}
			return w.Edit(t.Context(), w.operator, from.ID, from.Version, Change{BlockedBy: List{Add: []string{to.Number}}})
		})
		require.Len(t, slices.DeleteFunc(errs, func(err error) bool { return errors.Is(err, ErrInvalid) }), 1, "round %d: %v", i, errs)
	}
}

func atOnce(count int, do func(n int) error) []error {
	errs := make([]error, count)
	var begin, all sync.WaitGroup
	begin.Add(1)
	for n := range count {
		all.Go(func() { begin.Wait(); errs[n] = do(n) })
	}
	begin.Done()
	all.Wait()
	return errs
}

func TestNumbers(t *testing.T) {
	w := newWorld(t)
	first, second := w.item("one", Change{}), w.item("two", Change{})
	require.NoError(t, w.Delete(t.Context(), w.admin, second, w.get(second).Version))
	require.Equal(t, "MR-3", w.get(w.item("three", Change{})).Number, "the number of a deleted item is not used again")
	for _, number := range []string{"MR-1", "MR-2"} {
		_, err := w.Pool.Exec(t.Context(), "INSERT INTO work_items (repository_id, number, title, body) VALUES ($1, $2, 't', 'b')", w.repository, number)
		require.ErrorContains(t, explain(err), "is or was used", number)
	}
	_, err := w.fixtures.Exec(t.Context(), "UPDATE work_items SET number = 'MR-9' WHERE id = $1", first)
	require.ErrorContains(t, err, "keeps its number")

	// Many at once get different ones, and another repository has its own.
	require.Equal(t, make([]error, 20), atOnce(20, func(int) error {
		_, err := w.Create(t.Context(), w.operator, w.repository, Change{Title: new("t")})
		return err
	}))
	require.Equal(t, 1, w.count("work_items WHERE repository_id = $1 AND number = 'MR-23'", w.repository))
	other, err := w.Create(t.Context(), w.operator, w.other, Change{Title: new("t")})
	require.NoError(t, err)
	require.Equal(t, "MR-1", w.get(other).Number)
}

func TestOtherRepository(t *testing.T) {
	w := newWorld(t)
	here := w.item("here", Change{})
	foreign, err := w.Create(t.Context(), w.operator, w.other, Change{Title: new("there")})
	require.NoError(t, err)
	_, err = w.CreateMilestone(t.Context(), w.operator, w.other, MilestoneChange{Title: new("theirs")})
	require.NoError(t, err)
	// A number means an item of the same repository, so the package cannot
	// express such a link. The database refuses it from anybody else.
	for _, sql := range []string{
		"UPDATE work_items SET parent_id = $2 WHERE id = $1",
		"INSERT INTO item_relations (repository_id, item_id, kind, other_id) SELECT repository_id, $1, 'blocked_by', $2 FROM work_items WHERE id = $1",
		"INSERT INTO item_relations (repository_id, item_id, kind, other_id) SELECT repository_id, $1, 'related', $2 FROM work_items WHERE id = $2",
	} {
		_, err := w.fixtures.Exec(t.Context(), sql, here, foreign)
		require.ErrorContains(t, err, "in_the_repository", sql)
	}
	_, err = w.fixtures.Exec(t.Context(), "UPDATE work_items SET milestone_id = (SELECT id FROM milestones WHERE repository_id = $2) WHERE id = $1", here, w.other)
	require.ErrorContains(t, err, "milestone_in_the_repository")
}

func TestOldVersion(t *testing.T) {
	w := newWorld(t)
	id := w.item("one", Change{})
	read := w.get(id)
	require.NoError(t, w.Edit(t.Context(), w.operator, id, read.Version, Change{Comments: []string{"faster"}}), "a comment counts too")
	for name, err := range map[string]error{
		"edit":        w.Edit(t.Context(), w.operator, id, read.Version, Change{Title: new("lost")}),
		"take":        w.Take(t.Context(), w.operator, id, read.Version, true),
		"release":     w.Release(t.Context(), w.operator, id, read.Version, "bug_fix", ""),
		"end release": w.EndRelease(t.Context(), w.operator, id, read.Version),
		"delete":      w.Delete(t.Context(), w.admin, id, read.Version),
		"settings":    w.ChangeSettings(t.Context(), w.admin, w.repository, Settings{Prefix: "X", Version: 7}),
	} {
		require.ErrorIs(t, err, ErrChanged, name)
	}
	require.Equal(t, "one", w.get(id).Title)
	require.Equal(t, read.Version+1, w.get(id).Version)
}

func TestTakeAtOnce(t *testing.T) {
	w := newWorld(t)
	for range 5 {
		id := w.item("one", Change{})
		version := w.get(id).Version
		errs := atOnce(10, func(n int) error {
			return w.Take(t.Context(), AssistantOf(w.operator.caller, fmt.Sprint(n)), id, version, false)
		})
		won := slices.Index(errs, nil)
		require.GreaterOrEqual(t, won, 0)
		for n, err := range errs {
			if n != won {
				require.ErrorIs(t, err, ErrChanged)
			}
		}
		require.Equal(t, fmt.Sprintf("%d, the assistant of %s", won, w.operator.caller.Login), w.get(id).TakenBy)
	}
}

// TestTakeAgainstRun: a person takes an item while tada starts a run on it, with
// the lock and the check of pipeline.API.
func TestTakeAgainstRun(t *testing.T) {
	w := newWorld(t)
	for range 10 {
		id := w.item("one", Change{})
		version := w.get(id).Version
		errs := atOnce(2, func(n int) error {
			if n == 0 {
				return w.Take(t.Context(), w.operator, id, version, false)
			}
			return pgx.BeginFunc(t.Context(), w.Pool, func(tx pgx.Tx) error {
				q := db.New(tx)
				row, err := q.LockWorkItem(t.Context(), pg.UUID(id))
				if err != nil {
					return err
				}
				if row.State == InProgress {
					return ErrRefused
				}
				return q.StartWorkItem(t.Context(), pg.UUID(id))
			})
		})
		require.True(t, (errs[0] == nil) != (errs[1] == nil), "%v", errs)
		require.Equal(t, errs[1] == nil, w.get(id).TakenBy == tada)
	}
}

func TestTake(t *testing.T) {
	w := newWorld(t)
	id := w.item("one", Change{})
	take := func(a Actor, over bool) error { return w.Take(t.Context(), a, id, w.get(id).Version, over) }
	require.NoError(t, take(w.robot, false))
	require.ErrorContains(t, take(w.robot, false), "is taken by claude, the assistant of", "perhaps another window of the same person")
	require.ErrorIs(t, w.edit(w.admin, id, Change{State: new(Ready)}), ErrRefused, "taking it away needs a yes too")
	require.NoError(t, take(w.admin, true))
	require.NoError(t, w.edit(w.admin, id, Change{State: new(Ready)}))
	require.Empty(t, w.get(id).TakenBy)

	run := w.run(id)
	require.ErrorContains(t, take(w.admin, true), "tada works on")
	require.ErrorContains(t, w.edit(w.admin, id, Change{State: new(Done), TakeOver: true}), "tada works on")

	// A late message of an old run does not take the item away from a person.
	w.exec("UPDATE runs SET status = 'failed', ended_at = now() WHERE id = $1", run)
	require.NoError(t, db.New(w.Pool).ReleaseWorkItem(t.Context(), pg.UUID(run)))
	require.Equal(t, NeedsPerson, w.get(id).State)
	require.NoError(t, take(w.operator, false))
	require.NoError(t, db.New(w.Pool).ReleaseWorkItem(t.Context(), pg.UUID(run)))
	require.NoError(t, db.New(w.Pool).GiveToPerson(t.Context(), pg.UUID(run)))
	require.Equal(t, InProgress, w.get(id).State)

	require.NoError(t, w.edit(w.operator, id, Change{State: new(Done)}))
	require.ErrorIs(t, take(w.operator, false), ErrRefused)
}

func TestDoneAndDeclined(t *testing.T) {
	w := newWorld(t)
	id := w.item("one", Change{Criteria: Checklist{Add: []string{"a"}}})
	require.ErrorIs(t, w.edit(w.operator, id, Change{State: new(Done)}), ErrRefused)
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Done), Criteria: Checklist{Check: []int32{1}}}))
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Declined), DeclineReason: "not needed"}))
	require.Equal(t, "not needed", w.get(id).DeclineReason)
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Draft), Criteria: Checklist{Uncheck: []int32{1}}}))
	require.Empty(t, w.get(id).DeclineReason)
	require.NoError(t, w.edit(Tada(), id, Change{State: new(Done), Force: true}), "a merge completes it")
}

// TestHistory changes every column of an item and every list, and finds each in
// the history with who, before and after.
func TestHistory(t *testing.T) {
	w := newWorld(t)
	_, err := w.CreateMilestone(t.Context(), w.operator, w.repository, MilestoneChange{Title: new("M")})
	require.NoError(t, err)
	w.item("other", Change{})
	number, err := w.Raise(t.Context(), w.operator, w.repository, NewRequest{Question: "May we?", Reason: "r"})
	require.NoError(t, err)
	id := w.item("old", Change{Criteria: Checklist{Add: []string{"c"}}, Questions: []string{"q"}})
	require.NoError(t, w.edit(w.robot, id, Change{
		Title: new("new"), Body: new("new"), Type: new("bug"), Priority: new("low"), Rank: new(1.0), Due: new("2027-01-01"), ForPerson: new(true), Milestone: new("m-0"),
		Labels: List{Add: []string{"l"}}, State: new(Declined), DeclineReason: "why", Parent: new("MR-1"), BlockedBy: List{Add: []string{"MR-1"}}, Related: List{Add: []string{"MR-1"}},
		DiscoveredFrom: List{Add: []string{"MR-1"}}, WaitsFor: Numbers{Add: []int32{number}}, Assignees: List{Add: []string{"@x"}}, References: List{Add: []string{"r"}},
		Documentation: List{Add: []string{"d"}}, Decisions: List{Add: []string{"a"}}, ChangedFiles: List{Add: []string{"f"}}, Plan: Text{Set: new("p")}, Notes: Text{Set: new("n")},
		FinalSummary: Text{Set: new("s")}, Criteria: Checklist{Check: []int32{1}}, DoneList: Checklist{Add: []string{"d"}}, Comments: []string{"c"}, Answers: map[int32]string{1: "a"},
	}))
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Ready), ForPerson: new(false), BlockedBy: List{Remove: []string{"MR-1"}}, WaitsFor: Numbers{Remove: []int32{number}}}))
	w.exec(`UPDATE work_items SET planned = '{"place": 1}' WHERE id = $1`, id) // of an item in a plan
	approver := w.approver()
	require.NoError(t, w.edit(approver, id, Change{Public: new(true)}))
	require.NoError(t, w.review(w.operator, id, ReviewHighRisk, false))
	_, err = w.ChangeAskers(t.Context(), w.operator, w.repository, Choice{Number: w.get(id).Number, Version: w.get(id).Version}, AskersAssistant)
	require.NoError(t, err)
	require.NoError(t, w.release(id))
	w.run(id)

	history, err := w.History(t.Context(), w.viewer, id)
	require.NoError(t, err)
	find := func(by, field, before, after string) {
		t.Helper()
		require.True(t, slices.ContainsFunc(history, func(e Entry) bool {
			return e.By == by && e.Field == field && string(e.Before) == before && string(e.After) == after && time.Since(e.At) < time.Hour
		}), "%s %s: %s -> %s", by, field, before, after)
	}
	robot, human := "claude, the assistant of "+w.operator.caller.Login, w.operator.caller.Login
	for field, change := range map[string][2]string{
		"title": {`"old"`, `"new"`}, "body": {`"What to do."`, `"new"`}, "type": {"", `"bug"`}, "priority": {"", `"low"`}, "rank": {"", "1"}, "due_date": {"", `"2027-01-01"`},
		"for_person": {"false", "true"}, "milestone": {"", `"m-0"`}, "labels": {"[]", `["l"]`}, "state": {`"ready"`, `"declined"`}, "decline_reason": {"", `"why"`}, "parent": {"", `"MR-1"`},
		"blocked_by": {"", `"MR-1"`}, "related": {"", `"MR-1"`}, "discovered_from": {"", `"MR-1"`}, "waits_for": {"", "1"}, "assignee": {"", `{"name": "@x"}`},
		"references": {"[]", `["r"]`}, "documentation": {"[]", `["d"]`}, "decisions": {"[]", `["a"]`}, "changed_files": {"[]", `["f"]`}, "plan": {`""`, `"p"`}, "notes": {`""`, `"n"`},
		"final_summary": {`""`, `"s"`}, "acceptance.1": {`{"met": false, "text": "c"}`, `{"met": true, "text": "c"}`}, "done.1": {"", `{"met": false, "text": "d"}`},
	} {
		find(robot, field, change[0], change[1])
	}
	find(human, "blocked_by", `"MR-1"`, "")
	find(human, "waits_for", "1", "")
	find(human, "release_type", "", `"bug_fix"`)
	find(human, "review_policy", "", `"high_risk"`)
	find(human, "release_review", "", `"never"`)
	find(approver.caller.Login, "public", "false", "true")
	find(tada, "state", `"ready"`, `"in_progress"`)
	find(tada, "taken_by", "", `{"kind": "tada"}`)

	// Every column can be found, also one that somebody adds later.
	seen := map[string]bool{"id": true, "repository_id": true, "number": true, "version": true, "created_at": true, "updated_at": true, "created_by": true, "source_url": true,
		"rule_wrong": true} // TestRefusedWorkIsNotReleased
	for _, e := range history {
		seen[e.Field] = true
	}
	rows, err := w.Pool.Query(t.Context(), "SELECT column_name::text FROM information_schema.columns WHERE table_name = 'work_items'")
	require.NoError(t, err)
	columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	for _, column := range columns {
		require.True(t, seen[strings.TrimSuffix(column, "_id")] || seen[column], "no entry for %s", column)
	}
	require.True(t, slices.ContainsFunc(history, func(e Entry) bool {
		return strings.HasPrefix(e.Field, "comment.") && strings.Contains(string(e.After), `"c"`)
	}))
	require.Equal(t, "created", history[0].Field)

	_, err = w.Pool.Exec(t.Context(), "UPDATE backlog_history SET field = 'x'")
	require.ErrorContains(t, err, "permission denied")
	_, err = w.Pool.Exec(t.Context(), "DELETE FROM backlog_history")
	require.ErrorContains(t, err, "permission denied")
}

func TestReadyAndFlow(t *testing.T) {
	w := newWorld(t)
	w.item("one", Change{Priority: new("low")})
	w.item("two", Change{BlockedBy: List{Add: []string{"MR-1"}}, Priority: new("high")})
	w.item("three", Change{BlockedBy: List{Add: []string{"MR-1", "MR-2"}}})
	w.item("alone", Change{Rank: new(5.0)})
	w.item("draft", Change{State: new(Draft)})
	w.item("after the draft", Change{BlockedBy: List{Add: []string{"MR-5"}}})
	number, err := w.Raise(t.Context(), w.operator, w.repository, NewRequest{Question: "May we?", Reason: "r"})
	require.NoError(t, err)
	w.item("waits for a yes", Change{WaitsFor: Numbers{Add: []int32{number}}})

	numbers := func(items []Item) string {
		var s []string
		for _, i := range items {
			s = append(s, strings.TrimPrefix(i.Number, "MR-"))
		}
		return strings.Join(s, " ")
	}
	list := func(f Filter) string {
		found, err := w.List(t.Context(), w.viewer, w.repository, f)
		require.NoError(t, err)
		return numbers(found)
	}
	show := func() string {
		f, err := w.Flow(t.Context(), w.viewer, w.repository, "")
		require.NoError(t, err)
		var s []string
		for _, step := range f.Steps {
			s = append(s, numbers(step))
		}
		return strings.Join(s, " | ") + " ; " + numbers(f.Stuck)
	}
	require.Equal(t, "4 1", list(Filter{OnlyReady: true}))
	require.Equal(t, "2 3 6 7", list(Filter{OnlyBlocked: true}))
	require.Equal(t, "4 1 | 2 | 3 ; 5 6 7", show())

	one, err := w.Find(t.Context(), w.viewer, w.repository, "mr-1")
	require.NoError(t, err)
	require.NoError(t, w.edit(w.operator, one, Change{State: new(Declined), DeclineReason: "no"}))
	require.Equal(t, "4 ; 2 3 5 6 7", show(), "a declined blocker frees nothing")
	require.NoError(t, w.edit(w.operator, one, Change{State: new(Done)}))
	require.Equal(t, "2 4", list(Filter{OnlyReady: true}))
	require.Equal(t, "2 4 | 3 ; 5 6 7", show())
	require.NoError(t, w.Answer(t.Context(), w.admin, w.request(number).ID, 1, Yes, "fine"))
	require.Equal(t, "2 4 7", list(Filter{OnlyReady: true}))

	require.Equal(t, 0, w.count("information_schema.columns WHERE table_name = 'work_items' AND column_name IN ('ready', 'blocked', 'step', 'startable')"), "nothing of this is stored")
}

func TestFilters(t *testing.T) {
	w := newWorld(t)
	_, err := w.CreateMilestone(t.Context(), w.operator, w.repository, MilestoneChange{Title: new("Phase 1")})
	require.NoError(t, err)
	w.item("Epic", Change{})
	w.item("Child", Change{
		Parent: new("MR-1"), Type: new("bug"), Priority: new("high"), Milestone: new("m-0"), Labels: List{Add: []string{"a", "b"}}, Assignees: List{Add: []string{"@claude"}},
		ForPerson: new(true), Questions: []string{"Why 100%?"}, Comments: []string{"a remark"}, Criteria: Checklist{Add: []string{"It HOLDS"}}, Notes: Text{Set: new("Notiz über Öl")},
	})
	for name, f := range map[string]Filter{
		"parent": {Parent: "MR-1"}, "type": {Types: []string{"bug", "docs"}}, "priority": {Priorities: []string{"high"}}, "milestone": {Milestone: "Phase 1"}, "labels": {Labels: []string{"b", "a"}},
		"assignee": {Assignee: "@claude"}, "for a person": {ForPerson: new(true)}, "question": {OnlyWithQuestions: true}, "search a question": {Search: "100%"}, "search a comment": {Search: "REMARK"},
		"search a criterion": {Search: "it holds"}, "search the notes": {Search: "über"}, "search a label": {Search: "b", Labels: []string{"b"}}, "search the number": {Search: "mr-2"},
	} {
		found, err := w.List(t.Context(), w.viewer, w.repository, f)
		require.NoError(t, err)
		require.Len(t, found, 1, name)
		require.Equal(t, "MR-2", found[0].Number, name)
	}
	found, err := w.List(t.Context(), w.viewer, w.repository, Filter{States: []string{Done}})
	require.NoError(t, err)
	require.Empty(t, found)
}

// TestMine: whose an item is comes from who asks, and a person has also what
// their assistants took.
func TestMine(t *testing.T) {
	w := newWorld(t)
	me, other := w.operator.caller, w.admin
	take := func(a Actor, id uuid.UUID) { require.NoError(t, w.Take(t.Context(), a, id, w.get(id).Version, false)) }
	take(w.operator, w.item("1 taken by me", Change{}))
	take(w.robot, w.item("2 taken by my assistant", Change{}))
	w.item("3 assigned to me", Change{Assignees: List{Add: []string{me.Login, "@claude"}}, Priority: new("low")})
	take(other, w.item("4 taken by another, assigned to me", Change{Assignees: List{Add: []string{me.Login}}}))
	take(AssistantOf(other.caller, me.Login), w.item("5 taken by an assistant that has my login as its name", Change{}))
	w.run(w.item("6 taken by tada", Change{}))
	w.exec("INSERT INTO item_assignees (item_id, name) VALUES ($1, $2)", w.item("7 assigned to me before I logged in", Change{}), strings.ToUpper(me.Login))
	w.item("8 of nobody", Change{Assignees: List{Add: []string{"@claude"}}})

	for name, c := range map[string]struct {
		by   Actor
		f    Filter
		want string
	}{
		"mine":                    {w.operator, Filter{Mine: true}, "1 2 4 7 3"},
		"mine, for my assistant":  {w.robot, Filter{Mine: true}, "1 2 4 7 3"},
		"of the other":            {other, Filter{Mine: true}, "4 5"},
		"of a person without any": {w.viewer, Filter{Mine: true}, ""},
		"mine, and another one":   {w.operator, Filter{Mine: true, States: []string{Ready}, Priorities: []string{"low"}}, "3"},
		"taken by me":             {w.viewer, Filter{TakenBy: strings.ToUpper(me.Login)}, "1 2"},
		"taken by the other":      {w.viewer, Filter{TakenBy: other.caller.Login}, "4 5"},
		"taken by tada":           {w.viewer, Filter{TakenBy: "tada"}, "6"},
		"taken by nobody known":   {w.viewer, Filter{TakenBy: "nobody"}, ""},
		"assigned to me":          {w.viewer, Filter{Assignee: me.Login}, "4 7 3"},
		"no priority is medium":   {w.viewer, Filter{Priorities: []string{"medium"}}, "1 2 4 5 6 7 8"},
	} {
		found, err := w.List(t.Context(), c.by, w.repository, c.f)
		require.NoError(t, err, name)
		numbers := []string{}
		for _, i := range found {
			numbers = append(numbers, i.Title[:1])
		}
		require.Equal(t, c.want, strings.Join(numbers, " "), name)
	}
	_, err := w.List(t.Context(), Tada(), w.repository, Filter{Mine: true})
	require.ErrorIs(t, err, ErrInvalid, "all items would look like an answer")

	// The total is that of the filter, and not of the limit.
	answer, err := w.api(w.operator).ListItems(t.Context(), connect.NewRequest(&tadav1.ListItemsRequest{Repository: w.name(), OnlyMine: true, Limit: 2}))
	require.NoError(t, err)
	require.Len(t, answer.Msg.Items, 2)
	require.EqualValues(t, 5, answer.Msg.Total)
}

func TestRelease(t *testing.T) {
	w := newWorld(t)
	id := w.item("one", Change{Criteria: Checklist{Add: []string{"c"}}})
	require.NoError(t, w.release(id))
	require.True(t, w.get(id).Startable)
	require.Equal(t, 1, w.count("events WHERE type = 'work_item.released' AND work_item_id = $1 AND person_id = $2", id, w.operator.caller.ID))

	// What does not change the text leaves the release.
	require.NoError(t, w.edit(w.robot, id, Change{Priority: new("high"), Comments: []string{"c"}, Criteria: Checklist{Check: []int32{1}}}))
	require.True(t, w.get(id).Released)
	require.NoError(t, w.edit(w.operator, id, Change{Body: new("better")}), "a person who may release accepts what they write")
	require.True(t, w.get(id).Released)

	for name, c := range map[string]Change{
		"title": {Title: new("other")}, "text": {Body: new("other")}, "new criterion": {Criteria: Checklist{Add: []string{"d"}}},
		"definition of done": {DoneList: Checklist{Add: []string{"d"}}}, "removed criterion": {Criteria: Checklist{Remove: []int32{2}}},
	} {
		if !w.get(id).Released {
			require.NoError(t, w.release(id))
		}
		if name == "removed criterion" && len(w.get(id).AcceptanceCriteria) < 2 {
			require.NoError(t, w.edit(w.operator, id, Change{Criteria: Checklist{Add: []string{"d"}}}))
		}
		require.NoError(t, w.edit(w.robot, id, c), name)
		require.False(t, w.get(id).Released, name)
	}

	// Other ends: somebody takes it, takes the release back, or it fails.
	require.NoError(t, w.release(id))
	require.NoError(t, w.Take(t.Context(), w.operator, id, w.get(id).Version, false))
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Ready)}))
	require.False(t, w.get(id).Startable)
	require.NoError(t, w.release(id))
	require.NoError(t, w.EndRelease(t.Context(), w.robot, id, w.get(id).Version))
	require.ErrorIs(t, w.EndRelease(t.Context(), w.robot, id, w.get(id).Version), ErrRefused)
	require.NoError(t, w.release(id))
	run := w.run(id)
	require.True(t, w.get(id).Released)
	require.False(t, w.get(id).Startable)
	w.exec("UPDATE runs SET status = 'failed', ended_at = now() WHERE id = $1", run)
	require.NoError(t, db.New(w.Pool).ReleaseWorkItem(t.Context(), pg.UUID(run)))
	require.False(t, w.get(id).Released)
	require.NoError(t, w.release(id), "a person tries it again")
	require.Equal(t, Ready, w.get(id).State)

	for _, c := range []struct{ workType, mode string }{{"feature", ""}, {"", ""}, {"bug_fix", "never"}} {
		require.Error(t, w.Release(t.Context(), w.operator, id, w.get(id).Version, c.workType, c.mode))
	}
	require.ErrorIs(t, w.release(w.item("no text", Change{Body: new(" ")})), ErrRefused)
	w.item("child", Change{Parent: new("MR-1")})
	require.False(t, w.get(id).Startable, "an epic")
	require.ErrorContains(t, w.release(id), "children")
}

func TestForPerson(t *testing.T) {
	w := newWorld(t)
	id := w.item("Make an account", Change{ForPerson: new(true)})
	require.ErrorContains(t, w.release(id), "for a person")
	_, err := w.fixtures.Exec(t.Context(), "UPDATE work_items SET released_at = now(), released_by = $2, release_type = 'bug_fix', release_mode = 'manual' WHERE id = $1", id, w.operator.caller.ID)
	require.ErrorContains(t, err, "not_released_for_a_person", "nor by a caller that knows no rules")

	other := w.item("other", Change{})
	require.NoError(t, w.release(other))
	require.NoError(t, w.edit(w.robot, other, Change{ForPerson: new(true)}))
	require.False(t, w.get(other).Released)
}

// TestWhoMayDoWhat has the table of ADR-0038.
func TestWhoMayDoWhat(t *testing.T) {
	w := newWorld(t)
	request := func() uuid.UUID {
		n, err := w.Raise(t.Context(), w.operator, w.repository, NewRequest{Question: uuid.NewString(), Reason: "r", NotWidening: true})
		require.NoError(t, err)
		return w.request(n).ID
	}
	host := w.item("host", Change{})
	agent := Run(w.run(host))
	hostNumber := w.get(host).Number
	do := map[string]func(a Actor) error{
		"read": func(a Actor) error { _, err := w.List(t.Context(), a, w.repository, Filter{}); return err },
		"edit": func(a Actor) error { return w.edit(a, w.item("i", Change{}), Change{Priority: new("low")}) },
		"take": func(a Actor) error { return w.Take(t.Context(), a, w.item("i", Change{}), 2, false) },
		"decline": func(a Actor) error {
			return w.edit(a, w.item("i", Change{}), Change{State: new(Declined), DeclineReason: "r"})
		},
		"raise": func(a Actor) error {
			_, err := w.Raise(t.Context(), a, w.repository, NewRequest{Question: uuid.NewString(), Reason: "r", Waiting: []string{hostNumber}})
			return err
		},
		"create": func(a Actor) error {
			_, err := w.Create(t.Context(), a, w.repository, Change{Title: new("t")})
			return err
		},
		"release": func(a Actor) error { return w.Release(t.Context(), a, w.item("i", Change{}), 2, "bug_fix", "") },
		"answer":  func(a Actor) error { return w.Answer(t.Context(), a, request(), 1, Yes, "r") },
		"delete":  func(a Actor) error { return w.Delete(t.Context(), a, w.item("i", Change{}), 2) },
	}
	for name, test := range map[string]struct {
		actor Actor
		may   string
	}{
		"nobody":                    {Person(auth.Caller{ID: w.viewer.caller.ID}), ""},
		"viewer":                    {w.viewer, "read"},
		"operator":                  {w.operator, "read edit take decline raise create release answer"},
		"admin":                     {w.admin, "read edit take decline raise create release answer delete"},
		"assistant of a viewer":     {AssistantOf(w.viewer.caller, "a"), "read"},
		"assistant of an operator":  {w.robot, "read edit take decline raise create"},
		"assistant of an admin":     {AssistantOf(w.admin.caller, "a"), "read edit take decline raise create"},
		"agent (reads: TASK-29.7)":  {agent, "raise create"},
		"tada":                      {Tada(), "read edit decline raise create"},
		"an actor that nobody made": {Actor{}, ""},
	} {
		for action, f := range do {
			err := f(test.actor)
			if slices.Contains(strings.Fields(test.may), action) {
				require.NoError(t, err, "%s: %s", name, action)
			} else {
				require.ErrorIs(t, err, ErrForbidden, "%s: %s", name, action)
			}
		}
	}
}

func TestProposalsOfARun(t *testing.T) {
	w := newWorld(t)
	host := w.item("host", Change{})
	run := w.run(host)
	propose := func(c Change) (uuid.UUID, error) {
		c.Title = new("follow-up " + uuid.NewString())
		return w.Create(t.Context(), Run(run), w.repository, c)
	}
	id, err := propose(Change{State: new(Ready), Priority: new("high"), BlockedBy: List{Add: []string{"MR-1"}}, Criteria: Checklist{Add: []string{"c"}}})
	require.NoError(t, err)
	d := w.get(id)
	require.Equal(t, []string{Draft, ""}, []string{d.State, d.Priority}, "more than a draft is not for an agent")
	require.Equal(t, []Link{{"discovered_from", false, "MR-1", "host", InProgress}}, d.Links)
	history, err := w.History(t.Context(), w.viewer, id)
	require.NoError(t, err)
	require.Equal(t, "the agent of run "+run.String(), history[0].By)

	_, err = w.Create(t.Context(), Run(run), w.other, Change{Title: new("t")})
	require.ErrorIs(t, err, ErrForbidden)
	_, err = w.Raise(t.Context(), Run(run), w.repository, NewRequest{Question: "q", Reason: "r", Waiting: []string{d.Number}})
	require.ErrorIs(t, err, ErrForbidden, "it can hold back only its own item")

	errs := atOnce(8, func(int) error { _, err := propose(Change{}); return err })
	require.Len(t, slices.DeleteFunc(errs, func(err error) bool { return errors.Is(err, ErrRefused) }), 4, "five in all")
	w.exec("UPDATE runs SET status = 'failed', ended_at = now() WHERE id = $1", run)
	_, err = propose(Change{})
	require.ErrorIs(t, err, ErrForbidden, "the run has ended")
}

func TestRequests(t *testing.T) {
	w := newWorld(t)
	one, two, begun := w.item("one", Change{}), w.item("two", Change{}), w.item("begun", Change{})
	raise := func(a Actor, r NewRequest) int32 {
		t.Helper()
		r.Reason = "the tests need it"
		n, err := w.Raise(t.Context(), a, w.repository, r)
		require.NoError(t, err)
		return n
	}
	registry := raise(w.robot, NewRequest{Question: "May we use registry X?", NotWidening: true, Waiting: []string{"MR-1", "MR-2", "MR-3"}})
	model := raise(w.operator, NewRequest{Question: "May this item cost €2?", Item: "MR-1", Waiting: []string{"MR-1"}})
	for _, id := range []uuid.UUID{one, two, begun} {
		require.NoError(t, w.release(id))
		require.False(t, w.get(id).Startable)
	}
	r := w.request(registry)
	require.Equal(t, []string{"MR-1", "MR-2", "MR-3"}, r.Waiting)
	require.True(t, r.Widens, "an assistant cannot say that an operator is enough")
	require.Equal(t, "claude, the assistant of "+w.operator.caller.Login, r.AskedBy)
	require.Len(t, w.get(one).WaitsFor, 2)
	require.Len(t, w.get(one).Requests, 2)

	// Only a person answers, and an admin if it widens a right.
	answer := func(a Actor, n int32, what string) error {
		return w.Answer(t.Context(), a, w.request(n).ID, w.request(n).Version, what, "because")
	}
	for _, a := range []Actor{w.robot, AssistantOf(w.admin.caller, "a"), Tada(), Run(uuid.New()), w.viewer, w.operator} {
		require.ErrorIs(t, answer(a, registry, Yes), ErrForbidden)
	}
	require.ErrorIs(t, w.Answer(t.Context(), w.admin, r.ID, r.Version, Yes, " "), ErrInvalid)
	require.ErrorIs(t, w.Answer(t.Context(), w.admin, r.ID, r.Version+1, Yes, "r"), ErrChanged)
	require.NoError(t, answer(w.admin, registry, Yes))
	require.ErrorIs(t, answer(w.admin, registry, No), ErrRefused, "it must be withdrawn first")
	require.True(t, w.get(two).Startable, "one answer frees several items")
	require.False(t, w.get(one).Startable, "one item waits for several requests")
	require.NoError(t, answer(w.admin, model, No))
	require.True(t, w.get(one).Blocked, "a no frees nothing")

	// Withdrawing holds back what has not begun, and nothing else.
	w.run(begun)
	for _, a := range []Actor{w.robot, Tada()} {
		require.ErrorIs(t, w.Withdraw(t.Context(), a, r.ID, w.request(registry).Version, "r"), ErrForbidden)
	}
	require.NoError(t, w.Withdraw(t.Context(), w.operator, r.ID, w.request(registry).Version, "it was hacked"))
	require.False(t, w.get(two).Startable)
	require.True(t, w.get(two).Blocked)
	require.Equal(t, InProgress, w.get(begun).State)
	open, err := w.Requests(t.Context(), w.viewer, w.repository, true)
	require.NoError(t, err)
	require.Len(t, open, 1)
	require.Equal(t, []string{Withdrawn, "it was hacked", w.operator.caller.Login}, []string{open[0].Answer, open[0].AnswerReason, open[0].AnsweredBy})
	require.ErrorIs(t, w.Withdraw(t.Context(), w.admin, r.ID, w.request(registry).Version, "r"), ErrRefused)
	require.NoError(t, answer(w.admin, registry, Yes))
	require.True(t, w.get(two).Startable)
	history, err := w.RequestHistory(t.Context(), w.viewer, r.ID)
	require.NoError(t, err)
	var answers []string
	for _, e := range history {
		if e.Field == "answer" {
			answers = append(answers, string(e.Before)+">"+string(e.After))
		}
	}
	require.Equal(t, []string{`>"yes"`, `"yes">"withdrawn"`, `"withdrawn">"yes"`}, answers)
	require.Equal(t, 1, w.count("events WHERE type = 'request.withdrawn' AND repository_id = $1", w.repository))

	// Only a person can let an item stop waiting.
	require.ErrorIs(t, w.edit(w.robot, one, Change{WaitsFor: Numbers{Remove: []int32{model}}}), ErrForbidden)
	require.NoError(t, w.edit(w.operator, one, Change{WaitsFor: Numbers{Remove: []int32{model}}}))
	require.True(t, w.get(one).Startable)
}

func TestSameQuestion(t *testing.T) {
	w := newWorld(t)
	one, _ := w.item("one", Change{}), w.item("two", Change{})
	raise := func(a Actor, r NewRequest) (int32, error) {
		r.Question, r.Reason = "May  we use X? ", "r"
		return w.Raise(t.Context(), a, w.repository, r)
	}
	first, err := raise(w.operator, NewRequest{Item: "MR-1", NotWidening: true, Waiting: []string{"MR-1"}})
	require.NoError(t, err)
	_, err = raise(w.operator, NewRequest{Item: "MR-1", Waiting: []string{"MR-2"}})
	require.ErrorIs(t, err, ErrInvalid, "a yes for one item covers no other")
	require.False(t, w.request(first).Widens, "and nothing of that call stays")

	// The yes of an operator does not count for what an admin has to decide.
	require.NoError(t, w.Answer(t.Context(), w.operator, w.request(first).ID, 1, Yes, "r"))
	_, err = raise(w.robot, NewRequest{Item: "MR-1", Waiting: []string{"MR-1"}})
	require.ErrorIs(t, err, ErrRefused)
	require.NoError(t, w.Withdraw(t.Context(), w.operator, w.request(first).ID, 2, "r"))
	again, err := raise(w.robot, NewRequest{Item: "MR-1"})
	require.NoError(t, err)
	require.Equal(t, first, again)
	require.True(t, w.request(first).Widens)

	whole, err := raise(w.operator, NewRequest{Waiting: []string{"MR-2"}})
	require.NoError(t, err)
	require.NotEqual(t, first, whole)
	again, err = raise(w.operator, NewRequest{Item: "MR-2"})
	require.NoError(t, err)
	require.Equal(t, whole, again, "the wider one answers it for an item too")
	require.NoError(t, w.Answer(t.Context(), w.admin, w.request(whole).ID, 1, No, "never"))
	again, err = raise(w.operator, NewRequest{Waiting: []string{"MR-1"}})
	require.NoError(t, err)
	require.Equal(t, whole, again)
	require.True(t, w.get(one).Blocked, "nobody is asked again after a no")
}

func TestDelete(t *testing.T) {
	w := newWorld(t)
	id := w.item("one", Change{Comments: []string{"c"}, Criteria: Checklist{Add: []string{"c"}}})
	_, err := w.Raise(t.Context(), w.operator, w.repository, NewRequest{Question: "q", Reason: "r", Item: "MR-1", Waiting: []string{"MR-1"}})
	require.NoError(t, err)
	child := w.item("child", Change{Parent: new("MR-1")})
	waiting := w.item("waiting", Change{BlockedBy: List{Add: []string{"MR-1"}}})
	remove := func() error { return w.Delete(t.Context(), w.admin, id, w.get(id).Version) }
	require.ErrorContains(t, remove(), "children")
	require.NoError(t, w.edit(w.operator, child, Change{Parent: new("")}))
	require.ErrorContains(t, remove(), "linked", "it would free what waits for it")
	require.NoError(t, w.edit(w.operator, waiting, Change{BlockedBy: List{Replace: true}}))
	require.NoError(t, remove())
	_, err = w.Get(t.Context(), w.viewer, id)
	require.ErrorIs(t, err, ErrNotFound)
	require.Equal(t, 0, w.count("backlog_history WHERE item_id = $1", id))
	require.Equal(t, 1, w.count("events WHERE type = 'work_item.deleted' AND work_item_id = $1", id))

	used := w.item("used", Change{})
	w.run(used)
	require.ErrorContains(t, w.Delete(t.Context(), w.admin, used, w.get(used).Version), "has runs")
	_, err = w.Pool.Exec(t.Context(), "DELETE FROM work_items WHERE id = $1", child)
	require.ErrorContains(t, err, "permission denied", "a service has no other way")
}

// TestImportedItem shows that what the JSON of Backlog.md has finds its place,
// for the import of TASK-29.3: numbers, times, and names that tada does not know.
func TestImportedItem(t *testing.T) {
	w := newWorld(t)
	w.exec("UPDATE backlogs SET item_prefix = 'TASK' WHERE repository_id = $1", w.repository)
	created := time.Date(2026, 12, 21, 20, 21, 0, 0, time.UTC)
	files := make([]string, 82)
	for i := range files {
		files[i] = fmt.Sprintf("deploy/pilot/platform/file-%d.yaml", i)
	}
	// Every repository shares these names. The tests of internal/backlogimport add
	// them at the same time, in another order: one transaction with all of them
	// could wait for theirs while they wait for this one.
	for _, name := range []any{"@claude", "@mstarch", nil} {
		w.exec("SELECT actor_id('imported', NULL, NULL, $1)", name)
	}
	require.NoError(t, pgx.BeginFunc(t.Context(), w.Pool, func(tx pgx.Tx) error {
		for _, one := range []struct {
			sql  string
			args []any
		}{
			{"SELECT act_as('imported', NULL, NULL, '@claude')", nil},
			{"INSERT INTO milestones (repository_id, key, title) VALUES ($1, 'm-1', 'Phase 1: Walking skeleton')", []any{w.repository}},
			{`INSERT INTO work_items (repository_id, number, type, state, title, body, priority, rank, labels, changed_files, notes, milestone_id, created_at, updated_at)
				SELECT $1, 'TASK-12.20', 'feature', 'in_progress', 't', 'b', 'high', 57500, '{phase-1,security}', $2, repeat('n', 18809), id, $3, $3 FROM milestones WHERE repository_id = $1`, []any{w.repository, files, created}},
			{"INSERT INTO item_assignees (item_id, name) SELECT id, '@claude' FROM work_items WHERE repository_id = $1", []any{w.repository}},
			{`INSERT INTO item_questions (item_id, number, text, asked_by, asked_at, answer, answered_by, answered_at)
				SELECT id, 1, 'q', current_actor(), $2, 'a', actor_id('imported', NULL, NULL, '@mstarch'), $2 FROM work_items WHERE repository_id = $1`, []any{w.repository, created}},
			{"INSERT INTO item_comments (item_id, number, text, author, created_at) SELECT id, 1, 'c', actor_id('imported', NULL, NULL, NULL), $2 FROM work_items WHERE repository_id = $1", []any{w.repository, created}},
			{`INSERT INTO backlog_history (repository_id, item_id, field, before, after, actor_id, occurred_at, imported)
				SELECT repository_id, id, 'state', '"ready"', '"in_progress"', current_actor(), $2, true FROM work_items WHERE repository_id = $1`, []any{w.repository, created}},
		} {
			if _, err := tx.Exec(t.Context(), one.sql, one.args...); err != nil {
				return fmt.Errorf("%s: %w", one.sql, err)
			}
		}
		return nil
	}))
	id, err := w.Find(t.Context(), w.viewer, w.repository, "TASK-12.20")
	require.NoError(t, err)
	d := w.get(id)
	require.Equal(t, []any{"feature", "high", 57500.0, "m-1", InProgress, "", created, created}, []any{d.Type, d.Priority, *d.Rank, d.Milestone, d.State, d.TakenBy, d.CreatedAt.UTC(), d.UpdatedAt.UTC()})
	require.Equal(t, []string{"@claude"}, d.Assignees)
	require.Len(t, d.ChangedFiles, 82)
	require.Equal(t, []string{"@claude", "@mstarch", ""}, []string{d.Questions[0].AskedBy, d.Questions[0].AnsweredBy, d.Comments[0].Author})
	require.False(t, d.Released)
	history, err := w.History(t.Context(), w.viewer, id)
	require.NoError(t, err)
	require.True(t, history[0].Imported)
	require.Equal(t, created, history[0].At.UTC())
	require.Equal(t, json.RawMessage(`"in_progress"`), history[0].After)
	require.Equal(t, "TASK-13", w.get(w.item("next", Change{})).Number)

	_, err = w.Pool.Exec(t.Context(), "INSERT INTO backlog_history (repository_id, field, actor_id, occurred_at) SELECT $1, 'x', id, $2 FROM actors LIMIT 1", w.repository, created)
	require.ErrorContains(t, err, "only_imports_are_dated_back")
	_, err = w.Pool.Exec(context.Background(), "INSERT INTO backlog_history (repository_id, field, actor_id, recorded_at) SELECT $1, 'x', id, $2 FROM actors LIMIT 1", w.repository, created)
	require.ErrorContains(t, err, "permission denied")
}

func TestMilestones(t *testing.T) {
	w := newWorld(t)
	_, err := w.CreateMilestone(t.Context(), w.operator, w.repository, MilestoneChange{Title: new("Phase 1")})
	require.NoError(t, err)
	id := w.item("one", Change{Milestone: new("m-0")})
	all, err := w.Milestones(t.Context(), w.viewer, w.repository)
	require.NoError(t, err)
	require.NoError(t, w.EditMilestone(t.Context(), w.robot, all[0].ID, all[0].Version, MilestoneChange{Title: new("Phase one"), Archived: new(true)}))
	require.ErrorIs(t, w.EditMilestone(t.Context(), w.robot, all[0].ID, all[0].Version, MilestoneChange{Body: new("x")}), ErrChanged)
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Done)}))
	all, err = w.Milestones(t.Context(), w.viewer, w.repository)
	require.NoError(t, err)
	require.Equal(t, Milestone{ID: all[0].ID, Key: "m-0", Version: 2, Title: "Phase one", Archived: true, Items: 1, Done: 1}, all[0])
	require.Equal(t, "m-0", w.get(id).Milestone)
	require.Equal(t, 1, w.count("backlog_history WHERE milestone_id = $1 AND field = 'title'", all[0].ID))
}
