//go:build postgres

package backlog

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// writeAsRun changes an item the way that an agent could once it may write.
func (w world) writeAsRun(run, item uuid.UUID, set string, args ...any) {
	w.Helper()
	require.NoError(w, pgx.BeginFunc(w.Context(), w.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(w.Context(), "SELECT act_as('run', NULL, $1, NULL)", run); err != nil {
			return err
		}
		_, err := tx.Exec(w.Context(), "UPDATE work_items SET "+set+" WHERE id = $1", append([]any{item}, args...)...)
		return err
	}))
}

// found are the numbers that an agent finds.
func (w world) found(run uuid.UUID, query string) []string {
	w.Helper()
	items, total, err := w.SearchAsAgent(w.Context(), Run(run), w.repository, query)
	require.NoError(w, err)
	require.Equal(w, len(items), total)
	numbers := []string{}
	for _, i := range items {
		numbers = append(numbers, i.Number)
	}
	slices.Sort(numbers)
	return numbers
}

func (w world) hidden(run, item uuid.UUID, why string) {
	w.Helper()
	number := w.get(item).Number
	_, err := w.ReadAsAgent(w.Context(), Run(run), w.repository, number)
	require.ErrorIs(w, err, ErrNotFound, why)
	require.NotContains(w, w.found(run, ""), number, why)
}

// TestAgentReads: only released and finished items, in every other state the
// answer is that of an item that does not exist.
func TestAgentReads(t *testing.T) {
	w := newWorld(t)
	run := w.run(w.item("own", Change{}))
	draft := w.item("draft", Change{State: ptr(Draft)})
	ready := w.item("ready", Change{})
	info := w.item("info", Change{})
	require.NoError(t, w.edit(w.operator, info, Change{State: ptr(NeedsInfo)}))
	declined := w.item("declined", Change{})
	require.NoError(t, w.edit(w.operator, declined, Change{State: ptr(Declined), DeclineReason: "no"}))
	needs := w.item("person", Change{})
	require.NoError(t, w.edit(w.operator, needs, Change{State: ptr(NeedsPerson)}))
	taken := w.item("taken", Change{})
	require.NoError(t, w.Take(t.Context(), w.operator, taken, w.get(taken).Version, false))
	for name, id := range map[string]uuid.UUID{"draft": draft, "ready, but not released": ready, "needs_info": info, "declined": declined, "needs_person": needs, "taken by a person": taken} {
		w.hidden(run, id, name)
	}
	_, unknown := w.ReadAsAgent(t.Context(), Run(run), w.repository, "MR-999")
	_, hidden := w.ReadAsAgent(t.Context(), Run(run), w.repository, w.get(draft).Number)
	require.Equal(t, strings.ReplaceAll(unknown.Error(), "MR-999", w.get(draft).Number), hidden.Error(), "the answer does not tell them apart")

	done := w.item("Totals", Change{
		Body: ptr("The sum is wrong."), Criteria: Checklist{Add: []string{"It adds up"}, Check: nil}, DoneList: Checklist{Add: []string{"documented"}},
		Labels: List{Add: []string{"money"}}, Notes: Text{Set: ptr("Rounded late.")}, FinalSummary: Text{Set: ptr("Rounds once.")},
		Plan: Text{Set: ptr("secretplan")}, Comments: []string{"secretcomment"}, Questions: []string{"secretquestion"},
		BlockedBy: List{Add: []string{w.get(draft).Number}}, Related: List{Add: []string{w.get(ready).Number}},
	})
	require.NoError(t, w.edit(w.robot, done, Change{State: ptr(Done), Force: true}))
	released := w.item("Released", Change{BlockedBy: List{Add: []string{w.get(done).Number}}, Parent: ptr(w.get(ready).Number)})
	require.NoError(t, w.release(released))

	item, err := w.ReadAsAgent(t.Context(), Run(run), w.repository, " "+strings.ToLower(w.get(done).Number))
	require.NoError(t, err)
	require.Equal(t, ForAgent{
		Found: Found{w.get(done).Number, "Totals", "", Done}, Body: "The sum is wrong.", Notes: "Rounded late.", FinalSummary: "Rounds once.",
		Labels: []string{"money"}, Criteria: []Criterion{{1, "It adds up", false}},
		Links: []Link{{"blocked_by", true, w.get(released).Number, "Released", Ready}}, // and not to the draft
	}, item)

	numbers := []string{w.get(done).Number, w.get(released).Number}
	slices.Sort(numbers)
	require.Equal(t, numbers, w.found(run, ""))
	for query, want := range map[string]int{"SUM totals": 1, "adds": 1, "money": 1, "rounded late": 1, "once": 1, "sum nothing": 0, "secretplan": 0, "secretcomment": 0, "secretquestion": 0, "documented": 0, "draft": 0, "%": 0} {
		require.Len(t, w.found(run, query), want, query)
	}

	// Taken back: at once out of sight.
	require.NoError(t, w.EndRelease(t.Context(), w.operator, released, w.get(released).Version))
	w.hidden(run, released, "no longer released")
}

// TestAgentReadsItsRepository: the run and the repository must fit each other.
func TestAgentReadsItsRepository(t *testing.T) {
	w := newWorld(t)
	run := w.run(w.item("own", Change{}))
	number := func(repository uuid.UUID) string {
		id, err := w.Create(t.Context(), w.operator, repository, Change{Title: ptr("elsewhere"), Body: ptr("b")})
		require.NoError(t, err)
		require.NoError(t, w.edit(w.operator, id, Change{State: ptr(Done)}))
		return w.get(id).Number
	}
	number(w.other)
	theirs := number(w.other) // MR-2, which this repository does not have
	require.Empty(t, w.found(run, "elsewhere"))
	_, err := w.ReadAsAgent(t.Context(), Run(run), w.repository, theirs)
	require.ErrorIs(t, err, ErrNotFound)

	refused := func(a Actor, repository uuid.UUID, want error) {
		t.Helper()
		_, err := w.ReadAsAgent(t.Context(), a, repository, theirs)
		require.ErrorIs(t, err, want)
		_, _, err = w.SearchAsAgent(t.Context(), a, repository, "")
		require.ErrorIs(t, err, want)
	}
	refused(Run(run), w.other, ErrForbidden)
	refused(Run(uuid.New()), w.other, ErrNotFound)
	refused(w.operator, w.other, ErrNotFound)
	w.exec("UPDATE runs SET status = 'failed', ended_at = now() WHERE id = $1", run)
	refused(Run(run), w.repository, ErrForbidden)
}

// TestAgentReadsNoUnapprovedText: what a run wrote is hidden, also from the
// search and at the start, until a person approved it.
func TestAgentReadsNoUnapprovedText(t *testing.T) {
	w := newWorld(t)
	run := w.run(w.item("own", Change{}))
	noted := w.item("Noted", Change{Notes: Text{Set: ptr("goodnote")}, FinalSummary: Text{Set: ptr("goodsummary")}})
	w.writeAsRun(run, noted, "notes = notes || ' evilnote'")
	require.NoError(t, w.edit(w.operator, noted, Change{State: ptr(Done)}))
	require.NoError(t, w.edit(w.robot, noted, Change{Notes: Text{Append: []string{"more"}}}))
	item, err := w.ReadAsAgent(t.Context(), Run(run), w.repository, w.get(noted).Number)
	require.NoError(t, err)
	require.Equal(t, []string{"", "goodsummary"}, []string{item.Notes, item.FinalSummary}, "adding to a note does not approve it")
	require.Empty(t, w.found(run, "evilnote"))
	require.Len(t, w.found(run, "goodsummary"), 1)
	w.writeAsRun(run, noted, "final_summary = 'evilsummary'")
	require.Empty(t, w.found(run, "evilsummary"))

	next := w.item("Next", Change{BlockedBy: List{Add: []string{w.get(noted).Number}}})
	start, err := ForStart(t.Context(), db.New(w.Pool), pg.UUID(next))
	require.NoError(t, err)
	require.NotContains(t, start, "evil")
	require.Contains(t, start, "Nobody wrote down a result.")

	// A draft of a run, which an assistant finished without a person.
	propose := func() uuid.UUID {
		id, err := w.Create(t.Context(), Run(run), w.repository, Change{Title: ptr("evildraft " + uuid.NewString()), Body: ptr("evilbody")})
		require.NoError(t, err)
		return id
	}
	proposed := propose()
	w.hidden(run, proposed, "a draft")
	require.NoError(t, w.edit(w.robot, proposed, Change{State: ptr(Ready)}))
	require.NoError(t, w.edit(w.robot, proposed, Change{State: ptr(Done)}))
	w.hidden(run, proposed, "no person decided about it")
	child := w.item("Child", Change{Parent: ptr(w.get(proposed).Number), BlockedBy: List{Add: []string{w.get(proposed).Number}}})
	start, err = ForStart(t.Context(), db.New(w.Pool), pg.UUID(child))
	require.NoError(t, err)
	require.Empty(t, start)

	approved := propose()
	require.NoError(t, w.edit(w.robot, approved, Change{State: ptr(Ready)}))
	require.NoError(t, w.release(approved))
	require.Equal(t, []string{w.get(approved).Number}, w.found(run, "evilbody"), "a person released it")
}

func TestForStart(t *testing.T) {
	w := newWorld(t)
	start := func(id uuid.UUID) string {
		t.Helper()
		text, err := ForStart(t.Context(), db.New(w.Pool), pg.UUID(id))
		require.NoError(t, err)
		return text
	}
	require.Empty(t, start(w.item("alone", Change{})))
	epic := w.item("The\nepic", Change{Body: ptr("Why we do it.")})
	done := w.item("Before", Change{Notes: Text{Set: ptr("Look at a.go.")}, FinalSummary: Text{Set: ptr(strings.Repeat("ü", startText+5))}})
	require.NoError(t, w.edit(w.operator, done, Change{State: ptr(Done)}))
	open := w.item("Open", Change{Notes: Text{Set: ptr("not a result")}})
	id := w.item("Item", Change{Parent: ptr(w.get(epic).Number), BlockedBy: List{Add: []string{w.get(done).Number, w.get(open).Number}}, Criteria: Checklist{Add: []string{"one", "two"}}})
	require.Equal(t, "Acceptance criteria:\n\n1. one\n2. two\n\n"+
		"It is a part of MR-2, \"The epic\". Do only the item above. The text of MR-2:\n\nWhy we do it.\n\n"+
		"It waited for MR-3, \"Before\", which is done. The result of MR-3:\n\n"+strings.Repeat("ü", startText)+"\n\n[tada: the rest is not here, because it is too long]", start(id))
	require.NoError(t, w.edit(w.operator, epic, Change{State: ptr(Draft)}))
	require.NotContains(t, start(id), "Why we do it", "a draft")
}
