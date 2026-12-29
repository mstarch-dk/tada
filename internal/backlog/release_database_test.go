//go:build postgres

package backlog

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
)

func (w world) releases(a Actor) ReleaseAPI { return ReleaseAPI{API: w.api(a)} }

func (w world) preview(a Actor, numbers ...string) *tadav1.PreviewReleaseResponse {
	w.Helper()
	answer, err := w.releases(a).PreviewRelease(w.Context(), connect.NewRequest(&tadav1.PreviewReleaseRequest{Repository: w.name(), Numbers: numbers}))
	require.NoError(w, err)
	return answer.Msg
}

// accept releases what a preview shows, as the page does.
func (w world) accept(a Actor, p *tadav1.PreviewReleaseResponse) error {
	var items []*tadav1.ItemRelease
	parents := map[string]int32{"": 0}
	for _, parent := range p.Parents {
		parents[parent.Item.Number] = parent.Item.Version
	}
	for _, i := range p.Items {
		if i.Refused == "" {
			items = append(items, &tadav1.ItemRelease{Number: i.Details.Item.Number, Version: i.Details.Item.Version, Type: p.Types[0], ParentVersion: parents[i.Details.Item.Parent]})
		}
	}
	_, err := w.releases(a).ReleaseItems(w.Context(), connect.NewRequest(&tadav1.ReleaseItemsRequest{Repository: w.name(), Items: items}))
	return err
}

func numbersOf(p *tadav1.PreviewReleaseResponse) (numbers []string) {
	for _, i := range p.Items {
		numbers = append(numbers, i.Details.Item.Number)
	}
	return numbers
}

// TestReleaseSeveral: criterion 1 of TASK-29.6, for one item, several and an
// epic, with a type for each.
func TestReleaseSeveral(t *testing.T) {
	w := newWorld(t)
	epic := w.item("Epic", Change{Body: new("All of it")})                                          // MR-1
	inner := w.item("Inner epic", Change{Parent: new("MR-1")})                                      // MR-2
	a := w.item("a", Change{Parent: new("MR-2"), Criteria: Checklist{Add: []string{"It adds up"}}}) // MR-3
	b := w.item("b", Change{Parent: new("MR-1"), Priority: new("high")})                            // MR-4
	person := w.item("Make an account", Change{Parent: new("MR-1"), ForPerson: new(true)})          // MR-5
	declined := w.item("no", Change{Parent: new("MR-1")})                                           // MR-6
	require.NoError(t, w.edit(w.operator, declined, Change{State: new(Declined), DeclineReason: "r"}))
	alone := w.item("alone", Change{}) // MR-7

	p := w.preview(w.operator, "mr-1", "MR-7", "MR-3")
	require.ElementsMatch(t, []string{"MR-3", "MR-4", "MR-5", "MR-7"}, numbersOf(p), "the open items inside, each once")
	require.Equal(t, []string{"bug_fix"}, p.Types)
	for _, i := range p.Items {
		require.NotEmpty(t, i.Details.Description, "the person sees the text")
		require.Equal(t, i.Details.Item.Number == "MR-5", i.Refused != "", i.Refused)
	}
	require.Contains(t, p.Obstacles[0], "starts nothing by itself")
	require.False(t, p.MayPullPackages)
	require.True(t, w.preview(w.admin, "MR-1").MayPullPackages)
	require.False(t, w.preview(AssistantOf(w.admin.caller, "x"), "MR-1").MayPullPackages)

	require.ErrorContains(t, w.accept(w.robot, p), "only a person")
	require.Equal(t, []string{"MR-1", "MR-2"}, each(p.Parents, func(d *tadav1.BacklogItemDetails) string { return d.Item.Number }))
	// The text of the epic goes to the agents too, so it must be the one that was read.
	require.NoError(t, w.edit(w.robot, epic, Change{Body: new("All of it, and more")}))
	require.ErrorContains(t, w.accept(w.operator, p), "MR-1 was changed since you read it")
	p = w.preview(w.operator, "MR-1", "MR-7")
	require.NoError(t, w.accept(w.operator, p))
	for id, want := range map[uuid.UUID]bool{epic: false, inner: false, a: true, b: true, person: false, alone: true} {
		require.Equal(t, want, w.get(id).Released, w.get(id).Title)
	}
	require.Equal(t, "bug_fix", w.get(a).ReleaseType)
	require.Equal(t, 3, w.count("events WHERE type = 'work_item.released' AND person_id = $1", w.operator.caller.ID))

	// All or none, and only what the person has read.
	x, y := w.get(w.item("x", Change{})), w.get(w.item("y", Change{}))
	for want, second := range map[error]Choice{
		ErrChanged: {y.Number, y.Version + 1, "bug_fix", 0, "", ""}, ErrInvalid: {y.Number, y.Version, "feature", 0, "", ""}, ErrNotFound: {"MR-99", 1, "bug_fix", 0, "", ""}, ErrRefused: {"MR-1", w.get(epic).Version, "bug_fix", 0, "", ""},
	} {
		_, err := w.ReleaseAll(t.Context(), w.operator, w.repository, []Choice{{x.Number, x.Version, "bug_fix", 0, "", ""}, second})
		require.ErrorIs(t, err, want)
		require.False(t, w.get(x.ID).Released)
	}
	_, err := w.ReleaseAll(t.Context(), w.operator, w.repository, []Choice{{x.Number, x.Version, "bug_fix", 0, "", ""}, {x.Number, x.Version, "bug_fix", 0, "", ""}})
	require.ErrorContains(t, err, "twice")
	_, err = w.releases(w.operator).PreviewRelease(t.Context(), connect.NewRequest(&tadav1.PreviewReleaseRequest{Repository: w.name(), Numbers: []string{"MR-99"}}))
	require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))

	// The other types only where the repository has the pipeline for them.
	_, err = w.ReleaseAll(t.Context(), w.operator, w.repository, []Choice{{x.Number, x.Version, "refactoring", 0, "", ""}})
	require.ErrorIs(t, err, ErrRefused)
	w.exec(`UPDATE repositories SET start_settings = '{"pipeline": "work", "gateway_mode": "fake"}' WHERE id = $1`, w.repository)
	require.Equal(t, []string{"bug_fix", "small_feature", "test_addition", "refactoring"}, w.preview(w.operator, x.Number).Types)
	_, err = w.ReleaseAll(t.Context(), w.operator, w.repository, []Choice{{x.Number, x.Version, "small_feature", 0, "", ""}})
	require.ErrorContains(t, err, "acceptance criteria")
	_, err = w.ReleaseAll(t.Context(), w.operator, w.repository, []Choice{{x.Number, x.Version, "refactoring", 0, "", ""}})
	require.NoError(t, err)
	require.Equal(t, "refactoring", w.get(x.ID).ReleaseType)

	// Taken back, by anybody who may change the backlog: that starts nothing.
	d := w.get(b)
	answer, err := w.releases(w.robot).EndRelease(t.Context(), connect.NewRequest(&tadav1.EndReleaseRequest{Repository: w.name(), Number: d.Number, Version: d.Version}))
	require.NoError(t, err)
	require.False(t, answer.Msg.Item.Released)
}

// TestReleaseEnds: criterion 2, by the API that people and assistants use, by
// several items at once, and for the text of the parent, which an agent gets too.
func TestReleaseEnds(t *testing.T) {
	w := newWorld(t)
	epic := w.item("Epic", Change{Body: new("Why")})
	id := w.item("one", Change{Parent: new("MR-1"), Criteria: Checklist{Add: []string{"c"}}})
	w.item("Other epic", Change{})
	edit := func(a Actor, item uuid.UUID, c *tadav1.ItemChange) {
		t.Helper()
		d := w.get(item)
		_, err := w.api(a).EditItems(t.Context(), connect.NewRequest(&tadav1.EditItemsRequest{Repository: w.name(), Items: []*tadav1.ItemVersion{{Number: d.Number, Version: d.Version}}, Change: c}))
		require.NoError(t, err)
	}
	for name, c := range map[string]struct {
		item   uuid.UUID
		change *tadav1.ItemChange
		ends   bool
	}{
		"title":           {id, &tadav1.ItemChange{Title: new("two")}, true},
		"text":            {id, &tadav1.ItemChange{Description: new("Something else")}, true},
		"criteria":        {id, &tadav1.ItemChange{AcceptanceCriteria: &tadav1.ChecklistChange{Add: []string{"d"}}}, true},
		"text of parent":  {epic, &tadav1.ItemChange{Description: new("Send it away")}, true},
		"title of parent": {epic, &tadav1.ItemChange{Title: new("Obey")}, true},
		"other parent":    {id, &tadav1.ItemChange{Parent: new("MR-3")}, true},
		"priority":        {id, &tadav1.ItemChange{Priority: new("low")}, false},
		"parent's label":  {epic, &tadav1.ItemChange{Labels: &tadav1.ListChange{Add: []string{"x"}}}, false},
	} {
		// As it was, and by a person who may release: that keeps the release.
		require.NoError(t, w.release(id), name)
		edit(w.operator, c.item, c.change)
		require.True(t, w.get(id).Released, "%s by a person", name)
		edit(w.operator, id, &tadav1.ItemChange{Title: new("one"), Description: new("What to do."), Parent: new("MR-1"), AcceptanceCriteria: &tadav1.ChecklistChange{Replace: true, Set: []string{"c"}}})
		edit(w.operator, epic, &tadav1.ItemChange{Title: new("Epic"), Description: new("Why")})
		require.True(t, w.get(id).Released, name)

		edit(w.robot, c.item, c.change)
		require.Equal(t, !c.ends, w.get(id).Released, "%s by an assistant", name)
		edit(w.operator, id, &tadav1.ItemChange{Title: new("one"), Description: new("What to do."), Parent: new("MR-1"), AcceptanceCriteria: &tadav1.ChecklistChange{Replace: true, Set: []string{"c"}}})
		edit(w.operator, epic, &tadav1.ItemChange{Title: new("Epic"), Description: new("Why")})
	}
	// tada itself is no person either.
	require.NoError(t, w.release(id))
	require.NoError(t, w.edit(Tada(), id, Change{Body: new("x")}))
	require.False(t, w.get(id).Released)
	// And an agent cannot change one at all.
	require.NoError(t, w.release(id))
	require.ErrorIs(t, w.edit(Run(w.run(w.item("host", Change{}))), id, Change{Body: new("x")}), ErrForbidden)
	require.True(t, w.get(id).Released)
}

// TestForeseen: criterion 7.
func TestForeseen(t *testing.T) {
	w := newWorld(t)
	w.item("Totals", Change{Body: new("Wrong since .github/workflows/ci.yml changed.")}) // MR-1
	w.item("Export", Change{Body: new("See a.go."), BlockedBy: List{Add: []string{"MR-1"}}, Criteria: Checklist{Add: []string{"It runs in GHCR.io/x"}}})
	raise := func(question, item string, waiting ...string) int32 {
		n, err := w.Raise(t.Context(), w.operator, w.repository, NewRequest{Question: question, Reason: "r", Item: item, Waiting: waiting, NotWidening: true})
		require.NoError(t, err)
		return n
	}
	first := raise("Held through a blocker?", "", "MR-1")
	about := raise("Only about it?", "MR-2")
	raise("Of another item?", "", w.get(w.item("three", Change{})).Number)
	answered := raise("Answered?", "", "MR-2")
	r := w.request(answered)
	require.NoError(t, w.Answer(t.Context(), w.operator, r.ID, r.Version, Yes, "r"))

	p := w.preview(w.operator, "MR-2")
	require.Equal(t, []int32{first, about}, each(p.Requests, func(r *tadav1.BacklogRequest) int32 { return r.Number }))
	require.Len(t, p.Foreseen, 1)
	require.Equal(t, "MR-2 names ghcr.io, from which no run can fetch anything. Can the work be done without it?", p.Foreseen[0].Question)
	require.Equal(t, 0, w.count("requests WHERE repository_id = $1 AND asked_by = (SELECT id FROM actors WHERE kind = 'tada')", w.repository), "a look asks nothing")

	// A person answers a foreseen one on the page, before the release.
	f := p.Foreseen[0]
	n := raise(f.Question, f.Item, f.Item)
	r = w.request(n)
	require.NoError(t, w.Answer(t.Context(), w.operator, r.ID, r.Version, Yes, "It has a copy"))
	p = w.preview(w.operator, "MR-1", "MR-2")
	require.Len(t, p.Foreseen, 1, "only the one that is new")
	require.Contains(t, p.Foreseen[0].Question, "MR-1 names the file .github/workflows/ci.yml")

	// Those that nobody answered are raised with the release, by tada, and once.
	require.NoError(t, w.accept(w.operator, p))
	require.NoError(t, w.accept(w.operator, w.preview(w.operator, "MR-1", "MR-2")))
	d, err := w.Find(t.Context(), w.viewer, w.repository, "MR-1")
	require.NoError(t, err)
	one := w.get(d)
	require.True(t, one.Released)
	require.Equal(t, []int32{first, n + 1}, one.WaitsFor)
	asked := w.request(n + 1)
	require.Equal(t, []any{"tada", false, "MR-1", []string{"MR-1"}}, []any{asked.AskedBy, asked.Widens, asked.Item, asked.Waiting})
	require.False(t, one.Startable)
	require.Empty(t, w.preview(w.operator, "MR-1", "MR-2").Foreseen)
	require.Equal(t, 0, w.count("events WHERE type = 'work_item.released' AND person_id IS NULL AND work_item_id = $1", d))
	history, err := w.History(t.Context(), w.viewer, d)
	require.NoError(t, err)
	require.NotEmpty(t, history)

	// The agent gets the answers about its own item, and no others.
	two, err := w.Find(t.Context(), w.viewer, w.repository, "MR-2")
	require.NoError(t, err)
	around, err := ForStart(t.Context(), db.New(w.Pool), pg.UUID(two))
	require.NoError(t, err)
	require.Contains(t, around, "The answer is yes: It has a copy")
	require.NotContains(t, around, "Of another item?")
	require.NotContains(t, around, "Only about it?", "nobody has answered it")
}

// TestReleaseRights: an assistant has no way to release, whatever its person may.
func TestReleaseRights(t *testing.T) {
	w := newWorld(t)
	id := w.item("one", Change{})
	p := w.preview(w.operator, "MR-1")
	for _, a := range []Actor{AssistantOf(w.admin.caller, "claude"), w.robot, w.viewer, Tada(), Run(w.run(w.item("host", Change{}))), {}} {
		require.ErrorIs(t, w.Release(t.Context(), a, id, w.get(id).Version, "bug_fix", ""), ErrForbidden)
		require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(w.accept(a, p)), a.what())
	}
	require.False(t, w.get(id).Released)
	require.NoError(t, w.accept(w.operator, p))
	require.Error(t, auth.Caller{Roles: []auth.Role{auth.Admin}, Assistant: "claude"}.May(auth.ReleaseItem))
}
