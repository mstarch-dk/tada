//go:build postgres

package backlog

import (
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// planner adds a run of the planner on an item, as pipeline.API does, after the end
// of the one before it.
func (w world) planner(item uuid.UUID) uuid.UUID {
	w.Helper()
	w.exec("UPDATE runs SET status = 'succeeded', ended_at = now() WHERE work_item_id = $1 AND ended_at IS NULL", item)
	id := w.run(item)
	w.exec(`UPDATE runs SET settings = '{"pipeline": "planner"}', body = (SELECT body FROM work_items WHERE id = $2) WHERE id = $1`, id, item)
	return id
}

func (w world) mayPlan(item uuid.UUID) error {
	return pgx.BeginFunc(w.Context(), w.Pool, func(tx pgx.Tx) error { return MayPlan(w.Context(), db.New(tx), pg.UUID(item)) })
}

// TestPlanIsStored: criteria 1 to 4 of TASK-29.10 in the database.
func TestPlanIsStored(t *testing.T) {
	w := newWorld(t)
	origin := w.item("Discounts", Change{Body: new("one\n\ntwo\n\nthree\n\nfour")})
	number := w.get(origin).Number
	require.NoError(t, w.mayPlan(origin))
	run := w.planner(origin)
	items := func() int { return w.count("work_items WHERE repository_id = $1", w.repository) }

	// More than an agent can mean is refused, and nothing of it stays.
	bad := goodPlan()
	bad.Items = slices.Repeat(bad.Items, 34)
	_, err := w.PlanAsAgent(t.Context(), Run(run), w.repository, bad)
	require.ErrorIs(t, err, ErrInvalid)
	require.Equal(t, 1, items())
	where, err := PlanOf(t.Context(), db.New(w.Pool), run)
	require.NoError(t, err)
	require.Empty(t, where)

	// A person edits the item. The plan is for the text that the run has.
	require.NoError(t, w.edit(w.operator, origin, Change{Body: new("only one")}))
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

	// The same again makes nothing new, and another run is refused.
	again, err := w.PlanAsAgent(t.Context(), Run(run), w.repository, plan)
	require.NoError(t, err)
	require.Equal(t, stored, again)
	require.Equal(t, 5, items())
	require.ElementsMatch(t, []string{table.Number, count.Number}, links(w.get(show.ID), "blocked_by"))
	require.ErrorContains(t, w.mayPlan(origin), stored.Epic)
	w.exec("UPDATE work_items SET body = E'one\n\ntwo\n\nthree\n\nfour' WHERE id = $1", origin)
	_, err = w.PlanAsAgent(t.Context(), Run(w.planner(origin)), w.repository, goodPlan())
	require.ErrorIs(t, err, ErrRefused)
	require.Equal(t, 5, items())

	// A person declines it: first the epic, and the drafts still count.
	require.NoError(t, w.edit(w.operator, epic.ID, Change{State: new(Declined), DeclineReason: "again"}))
	require.ErrorIs(t, w.mayPlan(origin), ErrRefused)
	for _, d := range children {
		require.NoError(t, w.edit(w.operator, d.ID, Change{State: new(Declined), DeclineReason: "again"}))
	}
	require.NoError(t, w.mayPlan(origin))
	_, err = w.PlanAsAgent(t.Context(), Run(w.planner(origin)), w.repository, goodPlan())
	require.NoError(t, err)
}

// TestPlanWithFaults: a faulty plan is stored with its faults, the same run can
// correct it, and what is unfinished cannot be released.
func TestPlanWithFaults(t *testing.T) {
	w := newWorld(t)
	const text = "one\n\ntwo\n\nthree\n\nfour"
	run := w.planner(w.item("Discounts", Change{Body: new(text)}))
	store := func(p Plan) Planned {
		t.Helper()
		stored, err := w.PlanAsAgent(t.Context(), Run(run), w.repository, p)
		require.NoError(t, err)
		return stored
	}
	drafts := func(epic string) (all []Details) {
		t.Helper()
		id, err := w.Find(t.Context(), w.viewer, w.repository, epic)
		require.NoError(t, err)
		ids, err := db.New(w.Pool).ListPlannedItems(t.Context(), pg.UUID(id))
		require.NoError(t, err)
		for _, id := range ids {
			all = append(all, w.get(id.Bytes))
		}
		return all
	}

	bad := goodPlan()
	bad.NotCovered = nil
	bad.Items = append(bad.Items, slices.Repeat(bad.Items[1:2], 18)...)
	bad.Items[0].WaitsFor = []int{2} // a circle
	bad.Items[1].Criteria, bad.Items[2].Work, bad.Items[2].Title = nil, "magic", "x\x00"
	first := store(bad)
	require.Equal(t, 21, first.Items)
	require.Len(t, first.Faults, 5, first.Faults)
	all := drafts(first.Epic)
	require.Len(t, all, 21)
	require.True(t, strings.HasPrefix(all[1].Body, "**Faults: 2**"), all[1].Body)
	require.True(t, all[2].ForPerson, "nobody knows what it is")
	where, err := PlanOf(t.Context(), db.New(w.Pool), run)
	require.NoError(t, err)
	require.Contains(t, where, "with 21 drafts and 5 faults")

	// Not released, also when a person has made it ready, moved it out of the epic
	// and removed the text about it.
	loose := all[1].ID
	other := all[3].ID
	require.NoError(t, w.edit(w.operator, all[0].ID, Change{ForPerson: new(false)}))
	touchedPlan := goodPlan()
	_, err = w.PlanAsAgent(t.Context(), Run(run), w.repository, touchedPlan)
	require.ErrorContains(t, err, "somebody works with the plan", "a person was faster than the agent")
	require.NoError(t, w.edit(w.operator, loose, Change{Parent: new(""), Body: new("Clean."), State: new(Ready)}))
	require.ErrorContains(t, w.release(loose), "has no criteria")
	p, err := w.PreviewRelease(t.Context(), w.operator, w.repository, []string{w.get(loose).Number})
	require.NoError(t, err)
	require.Contains(t, p.Items[0].Refused, "has no acceptance criteria")
	require.ErrorIs(t, Unfinished(t.Context(), db.New(w.Pool), pg.UUID(loose)), ErrRefused)
	require.NoError(t, Unfinished(t.Context(), db.New(w.Pool), pg.UUID(other)))
	require.NoError(t, w.edit(w.operator, loose, Change{Criteria: Checklist{Add: []string{"It works"}}}))
	require.NoError(t, w.release(loose))
	require.NoError(t, w.release(w.item("by a person", Change{})), "the rule is only for plans")

	// Another run: first too much, then right, then with one more again.
	run = w.planner(w.item("Taxes", Change{Body: new(text)}))
	bad = goodPlan()
	bad.Items = append(bad.Items, bad.Items[1])
	bad.Items[3].Title = "Too much"
	first = store(bad)
	was := drafts(first.Epic)
	turned := goodPlan() // the wait goes the other way round
	turned.Items[0].WaitsFor, turned.Items[1].WaitsFor, turned.Items[2].WaitsFor = []int{2}, nil, nil
	second := store(turned)
	require.Equal(t, Planned{Epic: first.Epic, Items: 3}, second)
	now := drafts(first.Epic)
	require.Len(t, now, 4)
	require.Equal(t, was[0].Number, now[0].Number)
	require.Equal(t, []string{now[1].Number}, now[0].Blockers)
	require.Empty(t, now[1].Blockers)
	require.Equal(t, []string{Draft, Draft, Draft, Declined}, []string{now[0].State, now[1].State, now[2].State, now[3].State})
	require.Contains(t, now[3].DeclineReason, "left it out")
	store(bad)
	require.Equal(t, Draft, drafts(first.Epic)[3].State)

	// An item of a person in the epic, or one of the plan that they took out of it,
	// is not written over.
	for _, change := range []func(){
		func() { require.NoError(t, w.edit(w.operator, w.item("mine", Change{}), Change{Parent: &first.Epic})) },
		func() { require.NoError(t, w.edit(w.operator, now[2].ID, Change{Parent: new("")})) },
	} {
		run = w.planner(w.item("Again", Change{Body: new(text)}))
		first = store(goodPlan())
		now = drafts(first.Epic)
		change()
		_, err = w.PlanAsAgent(t.Context(), Run(run), w.repository, goodPlan())
		require.ErrorContains(t, err, "somebody works with the plan")
	}
}

// TestPlanOnlyByAPlanner: no other agent and no person gets past the limit of
// five proposals with this.
func TestPlanOnlyByAPlanner(t *testing.T) {
	w := newWorld(t)
	origin := w.item("Discounts", Change{Body: new("one\n\ntwo\n\nthree\n\nfour")})
	run := w.run(origin)
	for name, try := range map[string]struct {
		actor Actor
		in    uuid.UUID
	}{
		"a bug fix": {Run(run), w.repository}, "a person": {w.admin, w.repository}, "an assistant": {w.robot, w.repository},
		"another repository": {Run(w.planner(w.item("other", Change{Body: new("one\n\ntwo\n\nthree\n\nfour")}))), w.other},
	} {
		_, err := w.PlanAsAgent(t.Context(), try.actor, try.in, goodPlan())
		require.ErrorIs(t, err, ErrForbidden, name)
	}
	ended := w.planner(w.item("ended", Change{Body: new("one\n\ntwo\n\nthree\n\nfour")}))
	w.exec("UPDATE runs SET status = 'stopped', ended_at = now() WHERE id = $1", ended)
	_, err := w.PlanAsAgent(t.Context(), Run(ended), w.repository, goodPlan())
	require.Error(t, err)
	require.Zero(t, w.count("work_items WHERE repository_id = $1 AND state = 'draft'", w.repository))
}

// TestPlanTwiceAtOnce: an agent that calls the tool several times at the same
// time still leaves one plan.
func TestPlanTwiceAtOnce(t *testing.T) {
	w := newWorld(t)
	run := w.planner(w.item("Discounts", Change{Body: new("one\n\ntwo\n\nthree\n\nfour")}))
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
	require.ErrorIs(t, w.mayPlan(w.item("empty", Change{Body: new("---")})), ErrInvalid)
	require.ErrorIs(t, w.mayPlan(w.item("long", Change{Body: new(strings.Repeat("a\n\n", mostParts+1))})), ErrInvalid)
	require.NoError(t, w.mayPlan(w.item("just right", Change{Body: new(strings.Repeat("a\n\n", mostParts))})))
	released := w.item("released", Change{})
	require.NoError(t, w.release(released))
	require.ErrorIs(t, w.mayPlan(released), ErrRefused)
	require.ErrorIs(t, w.mayPlan(uuid.New()), ErrNotFound)
}
