//go:build postgres

package backlog

import (
	"context"
	"errors"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// api is what a caller sees who has proven to be this actor.
func (w world) api(a Actor) API {
	return API{Backlog: w.Backlog, who: func(context.Context) (Actor, error) { return a, nil }}
}

func (w world) name() string { return "acme/market-radar-" + w.repository.String() }

// TestTableOfRights has every row of the table "Who may do what" in ADR-0038.
// People and assistants come through the API. An agent has no way into it, so
// its column asks the package, as the tools for agents do.
func TestTableOfRights(t *testing.T) {
	w := newWorld(t)
	ctx, in := t.Context(), w.name()
	host := w.item("host", Change{})
	agent, hostNumber := Run(w.run(host)), w.get(host).Number
	fresh := func() (uuid.UUID, []*tadav1.ItemVersion) {
		id := w.item("An item", Change{})
		d := w.get(id)
		return id, []*tadav1.ItemVersion{{Number: d.Number, Version: d.Version}}
	}
	edit := func(c func() *tadav1.ItemChange) func(Actor) error {
		return func(a Actor) error {
			_, items := fresh()
			_, err := w.api(a).EditItems(ctx, connect.NewRequest(&tadav1.EditItemsRequest{Repository: in, Items: items, Change: c()}))
			return err
		}
	}
	editByAgent := func(c Change) error {
		id, items := fresh()
		return w.Edit(ctx, agent, id, items[0].Version, c)
	}
	question := func(widening bool) *tadav1.BacklogRequest {
		n, err := w.Raise(ctx, w.operator, w.repository, NewRequest{Question: uuid.NewString(), Reason: "r", NotWidening: !widening})
		require.NoError(t, err)
		return RequestMessage(w.request(n))
	}
	answers := func(widening bool) func(Actor) error {
		return func(a Actor) error {
			r := question(widening)
			_, err := w.api(a).AnswerRequest(ctx, connect.NewRequest(&tadav1.AnswerRequestRequest{Repository: in, Number: r.Number, Version: r.Version, Answer: Yes, Reason: "r"}))
			return err
		}
	}

	viewer, operator, admin := "viewer", "operator", "admin"
	assistantOfViewer, assistantOfOperator, assistantOfAdmin := "assistant of a viewer", "assistant of an operator", "assistant of an admin"
	people := map[string]Actor{
		viewer: w.viewer, operator: w.operator, admin: w.admin,
		assistantOfViewer: AssistantOf(w.viewer.caller, "a"), assistantOfOperator: w.robot, assistantOfAdmin: AssistantOf(w.admin.caller, "a"),
	}
	everybody := []string{viewer, operator, admin, assistantOfViewer, assistantOfOperator, assistantOfAdmin}
	writers := []string{operator, admin, assistantOfOperator, assistantOfAdmin}
	for _, row := range []struct {
		name     string
		do       func(Actor) error
		may      []string
		agent    func() error
		agentMay bool
	}{
		{"Read", func(a Actor) error {
			_, err := w.api(a).GetItem(ctx, connect.NewRequest(&tadav1.GetItemRequest{Repository: in, Number: hostNumber}))
			return err
		}, everybody, func() error { _, err := w.Get(ctx, agent, host); return err }, false}, // agents have ReadAsAgent
		{"Search", func(a Actor) error {
			_, err := w.api(a).ListItems(ctx, connect.NewRequest(&tadav1.ListItemsRequest{Repository: in, Search: "host"}))
			return err
		}, everybody, func() error { _, err := w.List(ctx, agent, w.repository, Filter{Search: "host"}); return err }, false},

		{"Create", func(a Actor) error {
			answer, err := w.api(a).CreateItem(ctx, connect.NewRequest(&tadav1.CreateItemRequest{Repository: in, Change: &tadav1.ItemChange{Title: new("New")}}))
			if err == nil {
				require.Equal(t, Ready, answer.Msg.Item.State)
			}
			return err
		}, writers, func() error {
			id, err := w.Create(ctx, agent, w.repository, Change{Title: new("Found"), State: new(Ready)})
			if err == nil {
				require.Equal(t, Draft, w.get(id).State, "an agent makes only a draft")
			}
			return err
		}, true},
		{"Edit", edit(func() *tadav1.ItemChange { return &tadav1.ItemChange{Title: new("Better")} }), writers,
			func() error { return editByAgent(Change{Title: new("Better")}) }, false},
		{"Link", edit(func() *tadav1.ItemChange {
			return &tadav1.ItemChange{BlockedBy: &tadav1.ListChange{Add: []string{hostNumber}}}
		}), writers, func() error { return editByAgent(Change{BlockedBy: List{Add: []string{hostNumber}}}) }, false},
		{"Add notes", edit(func() *tadav1.ItemChange {
			return &tadav1.ItemChange{Notes: &tadav1.TextChange{Append: []string{"Seen"}}}
		}), writers,
			func() error { return editByAgent(Change{Notes: Text{Append: []string{"Seen"}}}) }, false}, // it has NoteAsAgent, which names no item

		{"Take an item", func(a Actor) error {
			_, items := fresh()
			_, err := w.api(a).TakeItem(ctx, connect.NewRequest(&tadav1.TakeItemRequest{Repository: in, Number: items[0].Number, Version: items[0].Version}))
			return err
		}, writers, func() error { id, items := fresh(); return w.Take(ctx, agent, id, items[0].Version, false) }, false},

		{"Change priority", edit(func() *tadav1.ItemChange { return &tadav1.ItemChange{Priority: new("high")} }), writers,
			func() error { return editByAgent(Change{Priority: new("high")}) }, false},
		{"Decline", edit(func() *tadav1.ItemChange { return &tadav1.ItemChange{State: new(Declined), DeclineReason: "r"} }), writers,
			func() error { return editByAgent(Change{State: new(Declined), DeclineReason: "r"}) }, false},

		{"Raise a request", func(a Actor) error {
			_, err := w.api(a).RaiseRequest(ctx, connect.NewRequest(&tadav1.RaiseRequestRequest{Repository: in, Question: uuid.NewString(), Reason: "r", Waiting: []string{hostNumber}}))
			return err
		}, writers, func() error {
			_, err := w.Raise(ctx, agent, w.repository, NewRequest{Question: uuid.NewString(), Reason: "r", Waiting: []string{hostNumber}})
			return err
		}, true},

		// The last row.
		{"Release an item to tada", func(a Actor) error {
			_, items := fresh()
			_, err := w.releases(a).ReleaseItems(ctx, connect.NewRequest(&tadav1.ReleaseItemsRequest{Repository: in, Items: []*tadav1.ItemRelease{{Number: items[0].Number, Version: items[0].Version, Type: "bug_fix"}}}))
			return err
		}, []string{operator, admin}, func() error { id, items := fresh(); return w.Release(ctx, agent, id, items[0].Version, "bug_fix", "") }, false},
		{"Answer a request", answers(false), []string{operator, admin},
			func() error {
				r := w.request(question(false).Number)
				return w.Answer(ctx, agent, r.ID, r.Version, Yes, "r")
			}, false},
		{"Answer a request that widens rights", answers(true), []string{admin},
			func() error {
				r := w.request(question(true).Number)
				return w.Answer(ctx, agent, r.ID, r.Version, Yes, "r")
			}, false},
		{"Start a run", func(a Actor) error { return a.decides(auth.StartRun) }, []string{operator, admin},
			func() error { return agent.decides(auth.StartRun) }, false},
		{"Approve a change", func(a Actor) error {
			a.caller.Fresh = true
			return a.decides(auth.Approve)
		}, []string{admin}, func() error { return agent.decides(auth.Approve) }, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			allowed := map[string]bool{}
			for _, name := range row.may {
				allowed[name] = true
			}
			for name, actor := range people {
				err := row.do(actor)
				if allowed[name] {
					require.NoError(t, err, name)
				} else {
					require.True(t, errors.Is(err, ErrForbidden) || connect.CodeOf(err) == connect.CodePermissionDenied, "%s: %v", name, err)
				}
			}
			if err := row.agent(); row.agentMay {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrForbidden)
			}
		})
	}
}

// TestAPI: what the API adds to the rules: names of repositories, several items
// at once, and codes that a client can act on.
func TestAPI(t *testing.T) {
	w := newWorld(t)
	ctx, a := t.Context(), w.api(w.operator)
	one, two := w.get(w.item("one", Change{})), w.get(w.item("two", Change{}))
	versions := func(more ...*tadav1.ItemVersion) []*tadav1.ItemVersion {
		return append([]*tadav1.ItemVersion{{Number: one.Number, Version: one.Version}}, more...)
	}
	list := func(r *tadav1.ListItemsRequest) (*tadav1.ListItemsResponse, error) {
		answer, err := a.ListItems(ctx, connect.NewRequest(r))
		if err != nil {
			return nil, err
		}
		return answer.Msg, nil
	}
	edit := func(items []*tadav1.ItemVersion, c *tadav1.ItemChange) error {
		_, err := a.EditItems(ctx, connect.NewRequest(&tadav1.EditItemsRequest{Repository: w.name(), Items: items, Change: c}))
		return err
	}

	// Either name of the repository, and GitHub writes names in any case.
	for _, name := range []string{w.name(), w.repository.String() + "/Market-Radar"} {
		found, err := list(&tadav1.ListItemsRequest{Repository: name, Limit: 1})
		require.NoError(t, err)
		require.Len(t, found.Items, 1)
		require.EqualValues(t, 2, found.Total)
	}

	// All or nothing.
	err := edit(versions(&tadav1.ItemVersion{Number: two.Number, Version: two.Version + 1}), &tadav1.ItemChange{Priority: new("high")})
	require.Equal(t, connect.CodeAborted, connect.CodeOf(err))
	require.ErrorContains(t, err, "Nothing was changed")
	require.Empty(t, w.get(one.ID).Priority)
	require.NoError(t, edit(versions(&tadav1.ItemVersion{Number: two.Number, Version: two.Version}), &tadav1.ItemChange{Priority: new("high")}))
	require.Equal(t, []string{"high", "high"}, []string{w.get(one.ID).Priority, w.get(two.ID).Priority})

	// A label goes from those that have it.
	require.NoError(t, w.edit(w.operator, two.ID, Change{Labels: List{Add: []string{"ui"}}}))
	both := func() []*tadav1.ItemVersion {
		one, two = w.get(one.ID), w.get(two.ID)
		return versions(&tadav1.ItemVersion{Number: two.Number, Version: two.Version})
	}
	err = edit(both(), &tadav1.ItemChange{Labels: &tadav1.ListChange{Add: []string{"new"}, Remove: []string{"ui", "typo"}}})
	require.ErrorContains(t, err, `none of these items has the label "typo". Nothing was changed`)
	require.Equal(t, []string{"ui"}, w.get(two.ID).Labels)
	require.NoError(t, edit(both(), &tadav1.ItemChange{Labels: &tadav1.ListChange{Add: []string{"new"}, Remove: []string{"ui"}}}))
	require.Equal(t, [][]string{{"new"}, {"new"}}, [][]string{w.get(one.ID).Labels, w.get(two.ID).Labels})
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(edit(both()[:1], &tadav1.ItemChange{Labels: &tadav1.ListChange{Remove: []string{"ui"}}})), "one item is as strict as before")

	// The one that somebody else changed is named, wherever it stands.
	stale := both()
	require.NoError(t, w.edit(w.operator, two.ID, Change{Comments: []string{"faster"}}))
	require.ErrorContains(t, edit(stale, &tadav1.ItemChange{Priority: new("low")}), two.Number+" was changed since you read it")
	require.Equal(t, "high", w.get(one.ID).Priority)

	one = w.get(one.ID)
	twice := versions(versions()...)
	for want, err := range map[connect.Code]error{
		connect.CodeInvalidArgument:    edit(twice, &tadav1.ItemChange{}),
		connect.CodeNotFound:           edit([]*tadav1.ItemVersion{{Number: "MR-999"}}, &tadav1.ItemChange{}),
		connect.CodeFailedPrecondition: edit(versions(), &tadav1.ItemChange{State: new(Done), AcceptanceCriteria: &tadav1.ChecklistChange{Add: []string{"open"}}}),
	} {
		require.Equal(t, want, connect.CodeOf(err), "%v", err)
	}
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(edit(nil, nil)))
	for _, r := range []*tadav1.ListItemsRequest{{States: []string{"in progress"}}, {Types: []string{"story"}}, {Search: "a\x00"}} {
		r.Repository = w.name()
		_, err := list(r)
		require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err), "%v: %v", r, err)
	}
	for _, r := range []*tadav1.ListItemsRequest{{Repository: "acme/none"}, {Repository: w.name(), Parent: "MR-999"}, {Repository: w.name(), Milestone: "none"}} {
		_, err := list(r)
		require.Equal(t, connect.CodeNotFound, connect.CodeOf(err), "%v: an empty list would look like an answer", r)
	}

	// Without a session there is nobody.
	_, err = API{Backlog: w.Backlog}.ListItems(ctx, connect.NewRequest(&tadav1.ListItemsRequest{Repository: w.name()}))
	require.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
}
