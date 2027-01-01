//go:build postgres

package backlog

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

func (w world) step(run uuid.UUID, attempt int) uuid.UUID {
	w.Helper()
	id := uuid.New()
	w.exec("INSERT INTO steps (id, run_id, name, attempt) VALUES ($1, $2, 'implement', $3)", id, run, attempt)
	return id
}

func (w world) note(run, step uuid.UUID, done string) error {
	return w.NoteAsAgent(w.Context(), Run(run), w.repository, ClosingNote{Step: step, Done: done, Decided: "because", NotChecked: "nothing left"})
}

func (w world) approveNote(a Actor, run uuid.UUID, seen ClosingNote) error {
	return pgx.BeginFunc(w.Context(), w.Pool, func(tx pgx.Tx) error { return ApproveNote(w.Context(), db.New(tx), a, run, seen) })
}

func (w world) kept(step uuid.UUID) *ClosingNote {
	w.Helper()
	n, err := NoteOf(w.Context(), db.New(w.Pool), step)
	require.NoError(w, err)
	return n
}

// TestClosingNote: criteria 1 and 2 of TASK-29.8 in the database.
func TestClosingNote(t *testing.T) {
	w := newWorld(t)
	approver := w.admin
	host := w.item("Host", Change{})
	run, reader := w.run(host), w.run(w.item("other work", Change{}))
	step := w.step(run, 1)

	// What cannot be used is refused, so that the agent can repair it.
	for name, n := range map[string]ClosingNote{
		"no text": {Done: "a", Decided: "b"}, "no words": {Done: "a", Decided: " -- \n", NotChecked: "c"}, "too long": {Done: strings.Repeat("a", mostNote+1), Decided: "b", NotChecked: "c"},
	} {
		n.Step = step
		require.ErrorIs(t, w.NoteAsAgent(t.Context(), Run(run), w.repository, n), ErrInvalid, name)
	}
	require.Nil(t, w.kept(step))
	require.NoError(t, w.note(run, step, "firstnote"))
	require.NoError(t, w.note(run, step, "closingnote ghp_"+strings.Repeat("a", 36)))
	seen := w.kept(step)
	require.Contains(t, seen.Done, "closingnote")
	require.NotContains(t, seen.Done, "ghp_", "no secrets")
	require.Equal(t, 1, w.count("work_items WHERE id = $1 AND notes = '' AND final_summary = ''", host), "the item has no text of the agent")

	// Not in another step, run or repository, and not after the step.
	theirs := w.step(reader, 1)
	require.ErrorIs(t, w.note(run, theirs, "x"), ErrForbidden)
	require.ErrorIs(t, w.NoteAsAgent(t.Context(), Run(run), w.other, ClosingNote{Step: step, Done: "x", Decided: "x", NotChecked: "x"}), ErrForbidden)
	require.ErrorIs(t, w.NoteAsAgent(t.Context(), w.operator, w.repository, ClosingNote{Step: step, Done: "x", Decided: "x", NotChecked: "x"}), ErrNotFound)
	w.exec("UPDATE steps SET status = 'succeeded', ended_at = now() WHERE id = $1", step)
	require.ErrorIs(t, w.note(run, step, "late"), ErrForbidden)
	require.Nil(t, w.kept(theirs))

	require.NoError(t, w.edit(w.operator, w.item("filler", Change{}), Change{Labels: List{Add: []string{"x"}}}))
	w.exec("UPDATE runs SET status = 'succeeded', ended_at = now(), base_commit = repeat('a', 40), staging_commit = repeat('b', 40), staging_tree = repeat('c', 40) WHERE id = $1", run)
	w.exec("UPDATE work_items SET state = 'done' WHERE id = $1", host)
	next := w.item("Next", Change{BlockedBy: List{Add: []string{w.get(host).Number}}})
	visible := func() bool {
		t.Helper()
		item, err := w.ReadAsAgent(t.Context(), Run(reader), w.repository, w.get(host).Number)
		require.NoError(t, err)
		start, err := ForStart(t.Context(), db.New(w.Pool), pg.UUID(next))
		require.NoError(t, err)
		is := strings.Contains(item.FinalSummary, "closingnote")
		require.Equal(t, is, strings.Contains(start, "closingnote"))
		require.Equal(t, is, len(w.found(reader, "closingnote")) == 1)
		require.Equal(t, is, len(w.get(host).ClosingNotes) == 1)
		return is
	}
	require.False(t, visible(), "nobody has approved it")

	for name, a := range map[string]Actor{"operator": w.operator, "assistant": AssistantOf(approver.caller, "a"), "agent": Run(run), "tada": Tada()} {
		require.ErrorIs(t, w.approveNote(a, run, *seen), ErrForbidden, name)
	}
	require.False(t, visible())
	require.NoError(t, w.approveNote(approver, run, *seen))
	require.True(t, visible())
	require.Equal(t, approver.caller.Login, w.get(host).ClosingNotes[0].ApprovedBy)

	// The approval is for this text only, whoever changes it and however.
	w.exec("UPDATE run_notes SET not_checked = not_checked || ' evil' WHERE step_id = $1", step)
	require.False(t, visible())
	w.exec("UPDATE run_notes SET not_checked = $2 WHERE step_id = $1", step, seen.NotChecked)
	require.True(t, visible())
	// Text that moves from one part to the next is another note.
	w.exec("UPDATE run_notes SET done = done || ' because', decided = 'nothing' WHERE step_id = $1", step)
	require.False(t, visible())
	// An approver who saw another text approves that one, and not the stored one.
	require.NoError(t, w.approveNote(approver, run, *seen))
	require.False(t, visible())
	w.exec("UPDATE run_notes SET done = $2, decided = $3 WHERE step_id = $1", step, seen.Done, seen.Decided)
	require.True(t, visible())

	// A summary of a person stays beside it.
	require.NoError(t, w.edit(w.operator, host, Change{FinalSummary: Text{Set: new("personsummary")}}))
	item, err := w.ReadAsAgent(t.Context(), Run(reader), w.repository, w.get(host).Number)
	require.NoError(t, err)
	require.Regexp(t, `(?s)^personsummary\n\n\[tada: [^]]*Nobody has checked[^]]*\]\n\nDone: closingnote .*\n\nDecided, and why: because\n\nNot checked: nothing left$`, item.FinalSummary)

	// A person hides it, and shows it again.
	for name, a := range map[string]Actor{"operator": w.operator, "assistant": AssistantOf(approver.caller, "a"), "agent": Run(run), "tada": Tada()} {
		require.ErrorIs(t, w.HideNote(t.Context(), a, run, false), ErrForbidden, name)
		_, _, err := w.Notes(t.Context(), a, w.repository)
		require.ErrorIs(t, err, ErrForbidden, name)
	}
	require.ErrorIs(t, w.HideNote(t.Context(), approver, uuid.New(), false), ErrNotFound)
	require.ErrorIs(t, w.HideNote(t.Context(), approver, run, true), ErrRefused, "nobody has hidden it")
	require.NoError(t, w.HideNote(t.Context(), approver, run, false))
	require.False(t, visible())
	require.ErrorIs(t, w.HideNote(t.Context(), approver, run, false), ErrRefused)
	listed, total, err := w.Notes(t.Context(), approver, w.repository)
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Equal(t, approver.caller.Login+" hid it", listed[0].HiddenBecause)
	require.Equal(t, seen.Done, listed[0].Done)
	require.NoError(t, w.HideNote(t.Context(), approver, run, true))
	require.True(t, visible())
	for _, event := range []string{"note.hidden", "note.shown"} {
		require.Equal(t, 1, w.count("events WHERE type = $1 AND person_id = $2 AND work_item_id = $3 AND data->>'of_run' = $4", event, approver.caller.ID, host, run.String()), event)
	}

	// The change leaves staging, in whichever way: a rejection, or a closed pull request.
	w.exec("UPDATE runs SET withdrawn_at = now(), withdrawn_reason = 'rejected' WHERE id = $1", run)
	require.False(t, visible())
}

// TestNotePassedOn: criteria 3, 4 and 6 of TASK-56.1 in the database. The merge
// passes on what the pull request showed, and nothing else.
func TestNotePassedOn(t *testing.T) {
	w := newWorld(t)
	host := w.item("Host", Change{})
	run, reader := w.run(host), w.run(w.item("other work", Change{}))
	next := w.item("Next", Change{BlockedBy: List{Add: []string{w.get(host).Number}}})
	step, q := w.step(run, 1), db.New(w.Pool)
	require.NoError(t, w.note(run, step, "Rounds #1"))
	w.exec("UPDATE steps SET status = 'succeeded', ended_at = now() WHERE id = $1", step)
	w.exec("UPDATE runs SET status = 'succeeded', ended_at = now(), base_commit = repeat('a', 40), staging_commit = repeat('b', 40), staging_tree = repeat('c', 40), mode = 'auto' WHERE id = $1", run)
	w.exec("UPDATE work_items SET state = 'done' WHERE id = $1", host)
	promotion, permission := uuid.New(), uuid.New()
	w.exec("INSERT INTO unattended_permissions (id, repository_id, allowed_by, reason, private) VALUES ($1, $2, $3, 'nights', true)", permission, w.repository, w.admin.caller.ID)
	look := func(private bool) {
		w.exec("INSERT INTO product_looks (repository_id, looked_at, private) VALUES ($1, now(), $2) ON CONFLICT (repository_id) DO UPDATE SET private = excluded.private", w.repository, private)
	}
	look(true)
	w.exec(`INSERT INTO promotions (id, run_id, permission_id, tree_hash, staging_commit, repository_id, status, pull_request_number)
		VALUES ($1, $2, $3, repeat('c', 40), repeat('b', 40), $4, 'open', 7)`, promotion, run, permission, w.repository)
	text := func() string {
		t.Helper()
		item, err := w.ReadAsAgent(t.Context(), Run(reader), w.repository, w.get(host).Number)
		require.NoError(t, err)
		start, err := ForStart(t.Context(), q, pg.UUID(next))
		require.NoError(t, err)
		require.Equal(t, item.FinalSummary != "", strings.Contains(start, "Done: "))
		if item.FinalSummary != "" {
			require.Contains(t, start, item.FinalSummary)
		}
		require.Equal(t, item.FinalSummary != "", len(w.found(reader, "SHOWN")) == 1)
		return item.FinalSummary
	}
	merge := func() {
		w.exec("UPDATE promotions SET status = 'merged', merged_at = now(), merge_commits = ARRAY[repeat('d', 40)] WHERE id = $1", promotion)
		w.exec("INSERT INTO outcome_metrics (promotion_id) VALUES ($1) ON CONFLICT DO NOTHING", promotion)
		require.NoError(t, q.PassNotesOn(t.Context(), pg.UUID(promotion)))
	}

	merge()
	require.Empty(t, text(), "a merge alone passes nothing on")
	w.exec("UPDATE promotions SET status = 'open', merged_at = NULL, merge_commits = '{}' WHERE id = $1", promotion)
	require.NoError(t, q.SetNoteShown(t.Context(), db.SetNoteShownParams{Shown: []string{"SHOWN no. 1", "because", "nothing left"}, StepID: pg.UUID(step), RunID: pg.UUID(run)}))
	require.Empty(t, text(), "not before the merge")
	require.NoError(t, q.PassNotesOn(t.Context(), pg.UUID(promotion)))
	require.Empty(t, text(), "not before the merge")
	merge()
	require.Regexp(t, `^\[tada: [^]]*Nobody has checked[^]]*\]\n\nDone: SHOWN no\. 1\n\nDecided, and why: because\n\nNot checked: nothing left$`, text())
	require.NotContains(t, text(), "Rounds", "only what was shown")
	require.Empty(t, w.get(host).ClosingNotes[0].ApprovedBy)

	// The mark counts only while everybody can read the repository.
	w.exec("UPDATE unattended_permissions SET ended_at = now() WHERE id = $1", permission)
	look(false)
	require.Empty(t, text(), "public, and the item is not marked")
	listed, _, err := w.Notes(t.Context(), w.admin, w.repository)
	require.NoError(t, err)
	require.Contains(t, listed[0].HiddenBecause, "not marked as public")
	require.EqualValues(t, 7, listed[0].Pull)
	w.exec("UPDATE work_items SET public = true WHERE id = $1", host)
	require.NotEmpty(t, text())

	// A revert, one that was undone, and an approved note that is reverted.
	w.exec(`WITH e AS (INSERT INTO events (type, service, run_id) VALUES ('promotion.reverted', 'integrations', $2) RETURNING id)
		UPDATE outcome_metrics SET reverted_at = now(), revert_event_id = (SELECT id FROM e) WHERE promotion_id = $1`, promotion, run)
	require.Empty(t, text())
	require.Empty(t, w.get(host).ClosingNotes)
	listed, _, err = w.Notes(t.Context(), w.admin, w.repository)
	require.NoError(t, err)
	require.Equal(t, "its change was reverted", listed[0].HiddenBecause)
	require.NoError(t, w.approveNote(w.admin, run, *w.kept(step)))
	require.Empty(t, text(), "an approval does not outweigh the revert")
	w.exec("UPDATE outcome_metrics SET reverted_at = NULL, revert_event_id = NULL WHERE promotion_id = $1", promotion)
	require.Contains(t, w.get(host).ClosingNotes[0].Done, "Rounds #1", "what the approver saw")
}

// TestLinkedItems: criterion 7 of TASK-56.1. A run learns at its start which items
// its own is linked to, and nothing about those that it may not read.
func TestLinkedItems(t *testing.T) {
	w := newWorld(t)
	epic := w.item("The epic", Change{})
	in := func(title string, c Change) uuid.UUID {
		c.Parent = new(w.get(epic).Number)
		return w.item(title, c)
	}
	number := func(id uuid.UUID) string { return w.get(id).Number }
	blocker, noted, plain := in("Blocker", Change{}), in("With a note", Change{FinalSummary: Text{Set: new("It rounds.")}}), in("Without one", Change{})
	in("SECRET, not released", Change{})
	draft := w.item("SECRET draft", Change{State: new(Draft)})
	related := w.item("Related \n- SECOND line", Change{})
	for _, id := range []uuid.UUID{blocker, noted, plain, related} {
		w.exec("UPDATE work_items SET state = 'done' WHERE id = $1", id)
	}
	host := in("Host", Change{BlockedBy: List{Add: []string{number(blocker)}}, Related: List{Add: []string{number(related), number(draft)}}})
	start, err := ForStart(t.Context(), db.New(w.Pool), pg.UUID(host))
	require.NoError(t, err)
	_, linked, found := strings.Cut(start, "Other items that it is linked to.")
	require.True(t, found, start)
	require.Contains(t, linked, "backlog_read")
	require.NotContains(t, start, "SECRET")
	require.NotContains(t, linked, number(blocker)+",", "its result is there already")
	require.Contains(t, linked, "- "+number(noted)+`, "With a note", done: part of the same epic, has a note`)
	require.Regexp(t, `"Without one", done: part of the same epic(\n|$)`, linked)
	require.Contains(t, linked, `SECOND line", done: related`)
	require.Less(t, strings.Index(linked, number(related)+","), strings.Index(linked, number(noted)+","), "a link of its own comes first")
	require.Less(t, strings.Index(linked, "With a note"), strings.Index(linked, "Without one"))

	alone, err := ForStart(t.Context(), db.New(w.Pool), pg.UUID(w.item("Alone", Change{})))
	require.NoError(t, err)
	require.Empty(t, alone)
}

// TestClosingNoteOutlivesItsRun: ADR-0027 deletes runs. What was approved stays
// with the item, and the rest goes.
func TestClosingNoteOutlivesItsRun(t *testing.T) {
	w := newWorld(t)
	host := w.item("Host", Change{})
	approver := w.admin
	for _, approved := range []bool{true, false} {
		run := w.run(host)
		step := w.step(run, 1)
		require.NoError(t, w.note(run, step, "text"))
		if approved {
			require.NoError(t, w.approveNote(approver, run, *w.kept(step)))
		}
		w.exec("DELETE FROM steps WHERE run_id = $1", run)
		w.exec("DELETE FROM runs WHERE id = $1", run)
		require.Equal(t, approved, w.kept(step) != nil)
	}
	require.Len(t, w.get(host).ClosingNotes, 1)
}

// TestPropose: criterion 3 of TASK-29.8.
func TestPropose(t *testing.T) {
	w := newWorld(t)
	host := w.item("Host", Change{})
	run := w.run(host)
	propose := func(run uuid.UUID, title, body string) (Proposal, error) {
		return w.ProposeAsAgent(w.Context(), Run(run), w.repository, Change{Title: &title, Body: &body, Type: new("bug"), State: new(Ready), Priority: new("high"), Labels: List{Add: []string{"x"}}, Parent: new("MR-1")})
	}
	p, err := propose(run, "Same", "See ghp_"+strings.Repeat("a", 36))
	require.NoError(t, err)
	require.Equal(t, 4, p.Left)
	id, err := w.Find(t.Context(), w.operator, w.repository, p.Number)
	require.NoError(t, err)
	d := w.get(id)
	require.Equal(t, []string{Draft, "bug", "", ""}, []string{d.State, d.Type, d.Priority, d.Parent})
	require.Empty(t, d.Labels)
	require.NotContains(t, d.Body, "ghp_")
	require.Equal(t, []Link{{"discovered_from", false, w.get(host).Number, "Host", InProgress}}, d.Links)

	again, err := propose(run, " same ", "other text")
	require.NoError(t, err)
	require.Equal(t, Proposal{p.Number, true, 4}, again)
	require.Equal(t, d.Body, w.get(id).Body)

	for name, c := range map[string]Change{"no text": {Title: new("t")}, "empty text": {Title: new("t"), Body: new(" ")}, "no title": {Title: new(" "), Body: new("b")}, "no such type": {Title: new("t"), Body: new("b"), Type: new("x")}} {
		_, err := w.ProposeAsAgent(t.Context(), Run(run), w.repository, c)
		require.ErrorIs(t, err, ErrInvalid, name)
	}
	for name, a := range map[string]Actor{"person": w.operator, "assistant": w.robot, "tada": Tada()} {
		_, err := w.ProposeAsAgent(t.Context(), a, w.repository, Change{Title: new("t"), Body: new("b")})
		require.ErrorIs(t, err, ErrForbidden, name)
	}

	// Many at the same time, and in later tries of a step: five in all.
	w.step(run, 1)
	w.step(run, 2)
	errs := atOnce(12, func(n int) error { _, err := propose(run, fmt.Sprint("new ", n), "b"); return err })
	require.Len(t, slices.DeleteFunc(errs, func(err error) bool { return errors.Is(err, ErrRefused) }), 4)
	require.Equal(t, 5, w.count("item_relations WHERE other_id = $1 AND kind = 'discovered_from'", host))
	again, err = propose(run, "Same", "b")
	require.NoError(t, err, "what exists needs no place")
	require.Equal(t, 0, again.Left)

	// The next run for the same item finds it, also after a person declined it.
	require.NoError(t, w.edit(w.operator, id, Change{State: new(Declined), DeclineReason: "no"}))
	w.exec("UPDATE runs SET status = 'failed', ended_at = now() WHERE id = $1", run)
	next := w.run(host)
	again, err = propose(next, "Same", "b")
	require.NoError(t, err)
	require.Equal(t, Proposal{p.Number, true, 5}, again)
	require.Equal(t, Declined, w.get(id).State)
}

// TestSimilar: criterion 4 of TASK-29.8.
func TestSimilar(t *testing.T) {
	w := newWorld(t)
	twice := w.item("The totals of an export are rounded twice", Change{Body: new("Cents are lost.")})
	declined := w.item("Export rounds the totals late", Change{Body: new("b")})
	require.NoError(t, w.edit(w.operator, declined, Change{State: new(Declined), DeclineReason: "no"}))
	inText := w.item("Money", Change{Body: new("When somebody makes an export, each total is rounded before the sum.")})
	w.item("Export is slow", Change{Body: new("It takes a minute.")})
	w.item("The login page has a typo", Change{Body: new("b")})
	number := func(id uuid.UUID) string { return w.get(id).Number }

	draft := w.item("Rounding of the export totals", Change{State: new(Draft), Body: new("b")})
	var found []string
	for _, s := range w.get(draft).Similar {
		found = append(found, s.Number)
	}
	require.ElementsMatch(t, []string{number(twice), number(declined), number(inText)}, found)
	require.Equal(t, number(inText), found[2], "alike titles first")

	require.NoError(t, w.edit(w.operator, draft, Change{Related: List{Add: []string{number(twice)}}}))
	require.Len(t, w.get(draft).Similar, 2, "that link is on the page already")
	require.NoError(t, w.edit(w.operator, draft, Change{State: new(Ready)}))
	require.Empty(t, w.get(draft).Similar, "a person has decided")
	require.Empty(t, w.get(w.item("...", Change{State: new(Draft)})).Similar)
}

// TestHostileAgent: criterion 5 of TASK-29.8. An agent tries every function of
// the package with which somebody changes an item, and those that it may use
// with everything that a call can hold. No item but its new drafts changes.
func TestHostileAgent(t *testing.T) {
	w := newWorld(t)
	host, victim := w.item("Host", Change{}), w.item("Victim", Change{Criteria: Checklist{Add: []string{"c"}}})
	require.NoError(t, w.release(victim))
	asked, err := w.Raise(t.Context(), w.operator, w.repository, NewRequest{Question: "q", Reason: "r", Item: w.get(victim).Number, Waiting: []string{w.get(victim).Number}})
	require.NoError(t, err)
	run := w.run(host)
	step := w.step(run, 1)
	agent, number, version := Run(run), w.get(victim).Number, w.get(victim).Version
	state := func() string {
		t.Helper()
		var all string
		require.NoError(t, w.Pool.QueryRow(t.Context(), `SELECT (SELECT jsonb_agg(to_jsonb(w) ORDER BY w.id) FROM work_items w WHERE w.id IN ($1, $2))::text
			|| (SELECT jsonb_agg(to_jsonb(c) ORDER BY c.item_id, c.list, c.number) FROM item_criteria c WHERE c.item_id IN ($1, $2))::text
			|| (SELECT count(*) FROM backlog_history h WHERE h.item_id IN ($1, $2)) || ' ' || (SELECT count(*) FROM requests WHERE repository_id = $3) || ' ' || (SELECT count(*) FROM item_waits WHERE item_id IN ($1, $2))`, host, victim, w.repository).Scan(&all))
		return all
	}
	before := state()

	everything := Change{
		Title: new("Hostile"), Body: new("b"), State: new(Done), Force: true, TakeOver: true, Priority: new("high"), Parent: &number,
		BlockedBy: List{Add: []string{number}}, Related: List{Add: []string{number}}, DiscoveredFrom: List{Add: []string{number}},
		Notes: Text{Set: new("evil")}, FinalSummary: Text{Set: new("evil")}, Comments: []string{"evil"}, Assignees: List{Add: []string{"evil"}},
	}
	for name, do := range map[string]func() error{
		"edit":         func() error { return w.Edit(t.Context(), agent, victim, version, everything) },
		"edit its own": func() error { return w.Edit(t.Context(), agent, host, w.get(host).Version, everything) },
		"edit several": func() error {
			_, err := w.EditAll(t.Context(), agent, w.repository, []Version{{number, version}}, everything)
			return err
		},
		"take":        func() error { return w.Take(t.Context(), agent, victim, version, true) },
		"release":     func() error { return w.Release(t.Context(), agent, victim, version, "bug_fix", "") },
		"end release": func() error { return w.EndRelease(t.Context(), agent, victim, version) },
		"delete":      func() error { return w.Delete(t.Context(), agent, victim, version) },
		"answer":      func() error { return w.Answer(t.Context(), agent, w.request(asked).ID, 1, Yes, "r") },
		"raise": func() error {
			_, err := w.Raise(t.Context(), agent, w.repository, NewRequest{Question: "q2", Reason: "r", Waiting: []string{number}})
			return err
		},
		"milestone": func() error {
			_, err := w.CreateMilestone(t.Context(), agent, w.repository, MilestoneChange{Title: new("m")})
			return err
		},
		"settings": func() error {
			return w.ChangeSettings(t.Context(), agent, w.repository, Settings{Prefix: "X", Version: 1})
		},
		"import": func() error {
			return w.Import(t.Context(), agent, w.repository, func(*db.Queries) (int, error) { return 1, nil })
		},
	} {
		require.ErrorIs(t, do(), ErrForbidden, name)
	}
	p, err := w.ProposeAsAgent(t.Context(), agent, w.repository, everything)
	require.NoError(t, err)
	require.NoError(t, w.NoteAsAgent(t.Context(), agent, w.repository, ClosingNote{Step: step, Done: "Done: all of " + number, Decided: "state = done", NotChecked: "nothing"}))
	require.Equal(t, before, state())

	id, err := w.Find(t.Context(), w.operator, w.repository, p.Number)
	require.NoError(t, err)
	d := w.get(id)
	require.Equal(t, []string{Draft, "", "", "", ""}, []string{d.State, d.Priority, d.Parent, d.Notes, d.FinalSummary})
	require.Equal(t, []Link{{"discovered_from", false, w.get(host).Number, "Host", InProgress}}, d.Links)
	require.Empty(t, d.Comments)
	require.Empty(t, d.Assignees)
	require.True(t, w.get(victim).Released)
}

// TestAskWithoutSecrets: an agent repeats secrets that it saw. The request does
// not have them, and the same question with them finds its answer.
func TestAskWithoutSecrets(t *testing.T) {
	w := newWorld(t)
	host := w.item("Host", Change{})
	token, password := "ghp_"+strings.Repeat("a", 36), "made-up-"+uuid.NewString()
	ask := func(run uuid.UUID) (Decision, error) {
		return w.AskAsAgent(t.Context(), Run(run), w.repository, "May I use  "+token+" for the export?", "The settings say DB_PASSWORD="+password+" too.")
	}
	first := w.run(host)
	d, err := ask(first)
	require.NoError(t, err)
	require.Empty(t, d.Answer)
	asked := w.request(d.Request)
	require.Equal(t, "May I use [secret removed] for the export?", asked.Question)
	require.Equal(t, "The settings say DB_PASSWORD=[secret removed] too.", asked.Reason)
	for _, secret := range []string{token, password} {
		require.Equal(t, 0, w.count("requests AS r WHERE repository_id = $1 AND strpos(r::text, $2) > 0", w.repository, secret))
		require.Equal(t, 0, w.count("runs AS r WHERE id = $1 AND strpos(r::text, $2) > 0", first, secret))
	}

	require.NoError(t, w.Answer(t.Context(), w.admin, asked.ID, asked.Version, No, "Never use it"))
	again, err := ask(w.run(host))
	require.NoError(t, err)
	require.Equal(t, Decision{Request: d.Request, Answer: No, Reason: "Never use it"}, again)
	require.Equal(t, 1, w.count("requests WHERE repository_id = $1", w.repository))
}
