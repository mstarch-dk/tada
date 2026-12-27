//go:build postgres

package backlog

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// settle ends a run like the worker does.
func (w world) settle(run uuid.UUID, plan artifact.Plan) {
	end := map[string]runcontrol.End{artifact.EndQuestion: runcontrol.Question, artifact.EndSplit: runcontrol.Split, artifact.EndNothingToDo: runcontrol.NotNeeded}[plan.End]
	w.Helper()
	paused, err := runcontrol.FinishWith(w.Context(), w.Pool, run, end, func(q *db.Queries) (string, error) {
		return Settle(w.Context(), q, run, plan)
	})
	require.NoError(w, err)
	require.Empty(w, paused)
}

func (w world) ended(run uuid.UUID) (status, with, reason string) {
	w.Helper()
	require.NoError(w, w.Pool.QueryRow(w.Context(), "SELECT status, coalesce(end_kind, ''), end_reason FROM runs WHERE id = $1", run).Scan(&status, &with, &reason))
	return status, with, reason
}

func asks(texts ...string) artifact.Plan {
	p := artifact.Plan{End: artifact.EndQuestion}
	for _, text := range texts {
		p.Questions = append(p.Questions, artifact.Question{ID: "q", Text: text, Reason: "r"})
	}
	return p
}

// TestSettle: the item of a run goes where the end of the run says, with the run
// as the author, and ending a run again changes nothing.
func TestSettle(t *testing.T) {
	w := newWorld(t)
	id := w.item("own", Change{})
	run := w.run(id)
	w.settle(run, asks("Which size?", "Which color?"))
	w.settle(run, asks("Another one?"))
	status, with, reason := w.ended(run)
	require.Equal(t, []string{"stopped", "question"}, []string{status, with})
	require.Contains(t, reason, "Which size?")
	item := w.get(id)
	require.Equal(t, NeedsInfo, item.State)
	require.Len(t, item.Questions, 2)
	require.Equal(t, "Which size?\n\nWhat depends on it: r", item.Questions[0].Text)
	require.Equal(t, 3, w.count("backlog_history h JOIN actors a ON a.id = h.actor_id WHERE h.item_id = $1 AND a.run_id = $2 AND h.field IN ('state', 'question.1', 'question.2')", id, run))

	// The person adds what is missing, and the next run asks the same again.
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Ready)}))
	run = w.run(id)
	w.settle(run, asks("Which color?", "Which font?"))
	require.Len(t, w.get(id).Questions, 3)

	require.NoError(t, w.edit(w.operator, id, Change{State: new(Ready)}))
	run = w.run(id)
	w.settle(run, artifact.Plan{End: artifact.EndNothingToDo, Reason: "It works already."})
	item = w.get(id)
	require.Equal(t, []string{Declined, "the agent found nothing to do: It works already."}, []string{item.State, item.DeclineReason})
	// The person who started the run finds it on the page, until somebody opens it.
	closed := func(person uuid.UUID) (runs []uuid.UUID) {
		rows, err := db.New(w.Pool).ListClosedItems(t.Context(), db.ListClosedItemsParams{PersonID: pg.UUID(person), Count: 9})
		require.NoError(t, err)
		for _, r := range rows {
			runs = append(runs, r.ID.Bytes)
		}
		return runs
	}
	var starter uuid.UUID
	require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT started_by FROM runs WHERE id = $1", run).Scan(&starter))
	require.Equal(t, []uuid.UUID{run}, closed(starter))
	require.Empty(t, closed(uuid.New()))
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Ready)}), "a person can open it again")
	require.Empty(t, closed(starter))

	run = w.run(id)
	w.settle(run, artifact.Plan{End: artifact.EndSplit, Reason: "Too large.", Drafts: []string{"MR-8", "MR-9"}})
	_, _, reason = w.ended(run)
	require.Equal(t, "the agent proposes to split the item into MR-8, MR-9: Too large.", reason)
	require.Equal(t, NeedsPerson, w.get(id).State)
}

// TestSettleOfTakenItem: an item that a person has taken does not move.
func TestSettleOfTakenItem(t *testing.T) {
	w := newWorld(t)
	taken := w.item("taken", Change{})
	run := w.run(taken)
	w.exec("UPDATE work_items SET taken_by = actor_id('person', $2, NULL, NULL) WHERE id = $1", taken, w.operator.caller.ID)
	w.settle(run, asks("Which size?"))
	require.Equal(t, InProgress, w.get(taken).State)
	require.Empty(t, w.get(taken).Questions)
}

// TestCheckSplit: an agent can only name drafts that agents proposed for the item
// of its run.
func TestCheckSplit(t *testing.T) {
	w := newWorld(t)
	own, other := w.item("own", Change{}), w.item("other", Change{})
	run, stranger := w.run(own), w.run(other)
	propose := func(run uuid.UUID, title string) string {
		p, err := w.ProposeAsAgent(t.Context(), Run(run), w.repository, Change{Title: &title, Body: new("b"), Type: new("bug")})
		require.NoError(t, err)
		return p.Number
	}
	mine, theirs, declined := propose(run, "one"), propose(stranger, "two"), propose(run, "three")
	require.NoError(t, w.edit(w.operator, w.find(declined), Change{State: new(Declined), DeclineReason: "no"}))
	person := w.get(w.item("by a person", Change{State: new(Draft), DiscoveredFrom: List{Add: []string{w.get(own).Number}}})).Number
	check := func(drafts ...string) string {
		problem, err := CheckSplit(t.Context(), db.New(w.Pool), run, drafts)
		require.NoError(t, err)
		return problem
	}
	require.Empty(t, check(mine))
	for _, number := range []string{theirs, declined, person, w.get(own).Number, "MR-999", "'; DROP TABLE runs"} {
		require.Contains(t, check(mine, number), "is no draft that an agent proposed", number)
	}
}
