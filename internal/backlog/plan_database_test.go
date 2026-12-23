//go:build postgres

package backlog

import (
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
)

// planner adds a run of the planner on an item, as bugfix.API does, after the end
// of the one before it.
func (w world) planner(item uuid.UUID) uuid.UUID {
	w.Helper()
	w.exec("UPDATE runs SET status = 'succeeded', ended_at = now() WHERE work_item_id = $1 AND ended_at IS NULL", item)
	id := w.run(item)
	w.exec(`UPDATE runs SET settings = '{"pipeline": "planner"}', body = (SELECT body FROM work_items WHERE id = $2) WHERE id = $1`, id, item)
	return id
}

func (w world) mayPlan(item uuid.UUID) error {
	return pgx.BeginFunc(w.Context(), w.Pool, func(tx pgx.Tx) error { return MayPlan(w.Context(), db.New(tx), pgUUID(item)) })
}

// TestPlanIsStored: criteria 1 to 4 of TASK-29.10 in the database.
func TestPlanIsStored(t *testing.T) {
	w := newWorld(t)
	origin := w.item("Discounts", Change{Body: ptr("one\n\ntwo\n\nthree\n\nfour")})
	number := w.get(origin).Number
	require.NoError(t, w.mayPlan(origin))
	run := w.planner(origin)
	items := func() int { return w.count("work_items WHERE repository_id = $1", w.repository) }

	// Nothing at all is stored of a plan with a mistake, also if only the
	// database can find it: the second title is not text for Postgres.
	bad := goodPlan()
	bad.NotCovered = nil
	_, err := w.PlanAsAgent(t.Context(), Run(run), w.repository, bad)
	require.ErrorIs(t, err, ErrInvalid)
	bad = goodPlan()
	bad.Items[2].Title = "x\x00"
	_, err = w.PlanAsAgent(t.Context(), Run(run), w.repository, bad)
	require.Error(t, err)
	require.Equal(t, 1, items())
	_, found, err := PlanOf(t.Context(), db.New(w.Pool), run)
	require.NoError(t, err)
	require.False(t, found)

	// A person edits the item. The plan is for the text that the run has.
	require.NoError(t, w.edit(w.operator, origin, Change{Body: ptr("only one")}))
	plan := goodPlan()
	plan.Items[1].Description = "With ghp_" + strings.Repeat("a", 36)
	stored, err := w.PlanAsAgent(t.Context(), Run(run), w.repository, plan)
	require.NoError(t, err)
	require.Equal(t, 3, stored.Items)
	require.Equal(t, 5, items())

	get := func(number string) Details {
		t.Helper()
		var id uuid.UUID
		require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT id FROM work_items WHERE repository_id = $1 AND number = $2", w.repository, number).Scan(&id))
		return w.get(id)
	}
	links := func(d Details, kind string) (numbers []string) {
		for _, l := range d.Links {
			if l.Kind == kind && !l.From {
				numbers = append(numbers, l.Number)
			}
		}
		return numbers
	}
	epic := get(stored.Epic)
	require.Equal(t, []string{number}, links(epic, "discovered_from"))
	require.Equal(t, []string{planLabel}, epic.Labels)
	require.Contains(t, epic.Body, "Not covered: 1 of 4 parts")
	require.Contains(t, epic.Body, "- Part 4, \"four\": It is not clear which tax.")
	var children []Details
	for _, l := range epic.Links {
		if l.Kind == "parent" && l.From {
			children = append(children, get(l.Number))
		}
	}
	require.Len(t, children, 3)
	for _, d := range append(children, epic) {
		require.Equal(t, Draft, d.State, d.Title)
		require.False(t, d.Released, d.Title)
		w.hidden(run, d.ID, "a draft of an agent")
	}
	byTitle := map[string]Details{}
	for _, d := range children {
		byTitle[d.Title] = d
	}
	table, count, show := byTitle["A table for discounts"], byTitle["Count with a discount"], byTitle["Show the discount"]
	require.True(t, table.ForPerson)
	require.Contains(t, table.Body, "ADR-0006, R1")
	require.False(t, count.ForPerson)
	require.Equal(t, "feature", count.Type)
	require.Contains(t, count.Body, "Planned from parts 2, 3 of "+number)
	require.NotContains(t, count.Body, "ghp_")
	require.Equal(t, []string{table.Number}, links(count, "blocked_by"), "what uses a table waits for the person who makes it")
	require.ElementsMatch(t, []string{table.Number, count.Number}, links(show, "blocked_by"))
	require.Len(t, count.AcceptanceCriteria, 1)

	// The same run again changes nothing, and another run is refused.
	again, err := w.PlanAsAgent(t.Context(), Run(run), w.repository, plan)
	require.NoError(t, err)
	require.Equal(t, Planned{Epic: stored.Epic, Items: 3, Known: true}, again)
	require.ErrorContains(t, w.mayPlan(origin), stored.Epic)
	w.exec("UPDATE work_items SET body = E'one\n\ntwo\n\nthree\n\nfour' WHERE id = $1", origin)
	_, err = w.PlanAsAgent(t.Context(), Run(w.planner(origin)), w.repository, goodPlan())
	require.ErrorIs(t, err, ErrRefused)
	require.Equal(t, 5, items())

	// A person declines it: first the epic, and the drafts still count.
	require.NoError(t, w.edit(w.operator, epic.ID, Change{State: ptr(Declined), DeclineReason: "again"}))
	require.ErrorIs(t, w.mayPlan(origin), ErrRefused)
	for _, d := range children {
		require.NoError(t, w.edit(w.operator, d.ID, Change{State: ptr(Declined), DeclineReason: "again"}))
	}
	require.NoError(t, w.mayPlan(origin))
	_, err = w.PlanAsAgent(t.Context(), Run(w.planner(origin)), w.repository, goodPlan())
	require.NoError(t, err)
}

// TestPlanOnlyByAPlanner: no other agent and no person gets past the limit of
// five proposals with this.
func TestPlanOnlyByAPlanner(t *testing.T) {
	w := newWorld(t)
	origin := w.item("Discounts", Change{Body: ptr("one\n\ntwo\n\nthree\n\nfour")})
	run := w.run(origin)
	for name, try := range map[string]struct {
		actor Actor
		in    uuid.UUID
	}{
		"a bug fix": {Run(run), w.repository}, "a person": {w.admin, w.repository}, "an assistant": {w.robot, w.repository},
		"another repository": {Run(w.planner(w.item("other", Change{Body: ptr("one\n\ntwo\n\nthree\n\nfour")}))), w.other},
	} {
		_, err := w.PlanAsAgent(t.Context(), try.actor, try.in, goodPlan())
		require.ErrorIs(t, err, ErrForbidden, name)
	}
	ended := w.planner(w.item("ended", Change{Body: ptr("one\n\ntwo\n\nthree\n\nfour")}))
	w.exec("UPDATE runs SET status = 'stopped', ended_at = now() WHERE id = $1", ended)
	_, err := w.PlanAsAgent(t.Context(), Run(ended), w.repository, goodPlan())
	require.Error(t, err)
	require.Zero(t, w.count("work_items WHERE repository_id = $1 AND state = 'draft'", w.repository))
}

// TestPlanTwiceAtOnce: an agent that calls the tool several times at the same
// time still leaves one plan.
func TestPlanTwiceAtOnce(t *testing.T) {
	w := newWorld(t)
	run := w.planner(w.item("Discounts", Change{Body: ptr("one\n\ntwo\n\nthree\n\nfour")}))
	var all sync.WaitGroup
	for range 6 {
		all.Go(func() { _, _ = w.PlanAsAgent(t.Context(), Run(run), w.repository, goodPlan()) })
	}
	all.Wait()
	require.Equal(t, 5, w.count("work_items WHERE repository_id = $1", w.repository))
}

// TestMayPlan: what is refused before a run costs anything.
func TestMayPlan(t *testing.T) {
	w := newWorld(t)
	require.ErrorIs(t, w.mayPlan(w.item("empty", Change{Body: ptr("---")})), ErrInvalid)
	require.ErrorIs(t, w.mayPlan(w.item("long", Change{Body: ptr(strings.Repeat("a\n\n", mostParts+1))})), ErrInvalid)
	require.NoError(t, w.mayPlan(w.item("just right", Change{Body: ptr(strings.Repeat("a\n\n", mostParts))})))
	released := w.item("released", Change{})
	require.NoError(t, w.release(released))
	require.ErrorIs(t, w.mayPlan(released), ErrRefused)
	require.ErrorIs(t, w.mayPlan(uuid.New()), ErrNotFound)
}
