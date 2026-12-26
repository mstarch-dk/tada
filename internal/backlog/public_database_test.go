//go:build postgres

package backlog

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// allow writes the permission for unattended work, and what integrations saw of
// the product: private then, and private now.
func (w world) allow(then, now bool) {
	w.Helper()
	w.exec("INSERT INTO product_looks (repository_id, looked_at, private) VALUES ($1, now(), $2) ON CONFLICT (repository_id) DO UPDATE SET private = excluded.private", w.repository, now)
	w.exec("INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) VALUES ($1, $2, 'r', $3) ON CONFLICT (repository_id) WHERE ended_at IS NULL DO UPDATE SET private = excluded.private",
		w.repository, w.admin.caller.ID, then)
}

func (w world) approver() Actor {
	w.Helper()
	c := auth.Caller{ID: uuid.New(), Login: "approver-" + uuid.NewString(), Roles: []auth.Role{auth.Approver}}
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $1::uuid::text, $2)", c.ID, c.Login)
	return Person(c)
}

// TestOnlyPublicItems: criterion 4 of TASK-30.2, for each way in which an agent
// gets a text of an item.
func TestOnlyPublicItems(t *testing.T) {
	w := newWorld(t)
	approver := w.approver()
	mark := func(id uuid.UUID, public bool) {
		t.Helper()
		require.NoError(t, w.edit(approver, id, Change{Public: &public}))
	}
	epic := w.item("Epic", Change{Body: ptr("textofepic")})
	before := w.item("Before", Change{FinalSummary: Text{Set: ptr("textofbefore")}})
	require.NoError(t, w.edit(w.operator, before, Change{State: ptr(Done), Force: true}))
	id := w.item("Released", Change{Parent: ptr(w.get(epic).Number), BlockedBy: List{Add: []string{w.get(before).Number}}})
	require.NoError(t, w.release(id))
	run := w.run(w.item("own", Change{}))

	start := func() string {
		text, err := ForStart(t.Context(), db.New(w.Pool), pg.UUID(id))
		require.NoError(t, err)
		return text
	}
	check := func(all bool, why string) {
		t.Helper()
		if all {
			require.Len(t, w.found(run, ""), 2, why)
			require.Contains(t, start(), "textofepic", why)
			require.Contains(t, start(), "textofbefore", why)
		} else {
			w.hidden(run, id, why)
			w.hidden(run, before, why)
			require.NotContains(t, start(), "textof", why)
		}
		require.Equal(t, all, w.get(id).Startable, why)
	}
	check(true, "without a permission, nothing changes")
	w.allow(true, true)
	check(true, "a private repository")
	w.allow(true, false)
	check(false, "it became public after the permission")
	w.allow(false, true)
	check(false, "it was public when it was allowed, so its owner has to allow it again")
	w.allow(false, false)
	check(false, "a public repository")
	w.exec("DELETE FROM product_looks WHERE repository_id = $1", w.repository)
	check(false, "nobody knows who may read it")

	mark(id, true)
	require.Equal(t, []string{w.get(id).Number}, w.found(run, ""))
	require.True(t, w.get(id).Startable)
	require.NotContains(t, start(), "textof", "the parent and the blocker have no mark")
	item, err := w.ReadAsAgent(t.Context(), Run(run), w.repository, w.get(id).Number)
	require.NoError(t, err)
	require.Empty(t, item.Links, "not even their titles")
	mark(epic, true)
	mark(before, true)
	check(true, "all are marked")
	mark(id, false)
	mark(epic, false)
	mark(before, false)
	check(false, "the mark was taken back")

	// Nobody releases what could not begin, and the page says why.
	other := w.item("other", Change{})
	require.ErrorContains(t, w.release(other), "marked as public")
	p := w.preview(w.operator, w.get(other).Number)
	require.Contains(t, p.Items[0].Refused, "marked as public")
	require.ErrorIs(t, MayRead(t.Context(), db.New(w.Pool), pg.UUID(other)), ErrRefused)
	mark(other, true)
	require.NoError(t, w.release(other))

	w.exec("DELETE FROM unattended_permissions WHERE repository_id = $1", w.repository)
	require.Contains(t, w.found(run, ""), w.get(id).Number, "without the permission, a person approves each change")
}

// TestPublicMark: only a person who may approve gives it, for what they read.
func TestPublicMark(t *testing.T) {
	w := newWorld(t)
	approver := w.approver()
	id := w.item("one", Change{Criteria: Checklist{Add: []string{"c"}}, Questions: []string{"q?"}})
	yes := Change{Public: ptr(true)}
	for _, a := range []Actor{w.viewer, w.operator, w.robot, AssistantOf(approver.caller, "claude"), Tada()} {
		require.ErrorIs(t, w.edit(a, id, yes), ErrForbidden, a.what())
	}
	host := w.run(w.item("host", Change{}))
	require.Error(t, w.edit(Run(host), id, yes))
	proposed, err := w.Create(t.Context(), Run(host), w.repository, Change{Title: ptr("proposed"), Body: ptr("b"), Public: ptr(true)})
	require.NoError(t, err)
	require.False(t, w.get(proposed).Public, "an agent cannot propose a public item")
	require.False(t, w.get(id).Public)
	old := w.get(id).Version
	require.NoError(t, w.edit(w.robot, id, Change{Priority: ptr("low")}))
	require.ErrorIs(t, w.Edit(t.Context(), approver, id, old, yes), ErrChanged, "only for the version that was read")

	for name, test := range map[string]struct {
		change Change
		ends   bool
	}{
		"title":     {Change{Title: ptr("two")}, true},
		"text":      {Change{Body: ptr("a customer")}, true},
		"criterion": {Change{Criteria: Checklist{Add: []string{"d"}}}, true},
		"notes":     {Change{Notes: Text{Append: []string{"n"}}}, true},
		"summary":   {Change{FinalSummary: Text{Append: []string{"s"}}}, true},
		"label":     {Change{Labels: List{Add: []string{"customer-x"}}}, true},
		"question":  {Change{Questions: []string{"really?"}}, true},
		"answer":    {Change{Answers: map[int32]string{1: "a"}}, true},
		"priority":  {Change{Priority: ptr("high")}, false},
		"comment":   {Change{Comments: []string{"no agent reads it"}}, false},
	} {
		one := w.item("one", Change{Criteria: Checklist{Add: []string{"c"}}, Questions: []string{"q?"}})
		require.NoError(t, w.edit(approver, one, yes), name)
		require.NoError(t, w.edit(approver, one, test.change), name)
		require.True(t, w.get(one).Public, "%s by who may mark it", name)

		for _, a := range []Actor{w.robot, w.operator} {
			one := w.item("one", Change{Criteria: Checklist{Add: []string{"c"}}, Questions: []string{"q?"}})
			require.NoError(t, w.edit(approver, one, yes), name)
			require.NoError(t, w.edit(a, one, test.change), name)
			require.Equal(t, !test.ends, w.get(one).Public, "%s by %s", name, a.what())
		}
	}
	require.NoError(t, w.edit(approver, id, yes))
	require.NoError(t, w.edit(w.robot, id, Change{Public: ptr(false)}), "less is always allowed")
	require.False(t, w.get(id).Public)

	entries, err := w.History(t.Context(), w.viewer, id)
	require.NoError(t, err)
	marks := 0
	for _, e := range entries {
		if strings.EqualFold(e.Field, "public") {
			marks++
		}
	}
	require.Equal(t, 2, marks, "the history says who")
}
