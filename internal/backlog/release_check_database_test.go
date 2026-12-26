//go:build postgres

package backlog

import (
	"context"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/pg"
)

func (w world) previewed(number string) *tadav1.ReleasePreview {
	w.Helper()
	p := w.preview(w.operator, number)
	require.Len(w, p.Items, 1)
	return p.Items[0]
}

// TestReleaseNamesWhatIsMissing: criterion 1 of TASK-21.14.
func TestReleaseNamesWhatIsMissing(t *testing.T) {
	w := newWorld(t)
	feature := w.item("Discounts", Change{Type: ptr("feature"), Body: ptr("")}) // MR-1
	i := w.previewed("MR-1")
	require.Equal(t, "small_feature", i.Type)
	require.Regexp(t, "no description.*no acceptance criteria", i.Refused, "everything at once")
	require.Contains(t, w.preview(w.operator, "MR-1").TypesWithCriteria, "small_feature")
	require.ErrorContains(t, w.release(feature), "no description")
	require.NoError(t, w.edit(w.operator, feature, Change{Body: ptr("Ten percent off")}))
	require.ErrorContains(t, w.release(feature), "no acceptance criteria")
	require.NoError(t, w.edit(w.operator, feature, Change{Criteria: Checklist{Add: []string{"The total is lower"}}}))
	require.Empty(t, w.previewed("MR-1").Refused)
	require.NoError(t, w.release(feature))

	// Whoever may release accepts a text by writing it, but not one without this.
	require.NoError(t, w.edit(w.operator, feature, Change{Criteria: Checklist{Remove: []int32{1}}}))
	require.False(t, w.get(feature).Released)

	w.item("Something", Change{}) // MR-2
	i = w.previewed("MR-2")
	require.Empty(t, i.Type, "a person has to say what it is")
	require.Empty(t, i.Refused)
	require.ErrorContains(t, w.Release(t.Context(), w.operator, uuid.MustParse(i.Details.Item.Id), i.Details.Item.Version, "", ""), "tada cannot do the type")
}

// TestRefusedWorkIsNotReleased: criterion 2 of TASK-21.14, and the decisions of
// the owner about who may say that a rule is wrong, and for how long it counts.
func TestRefusedWorkIsNotReleased(t *testing.T) {
	w := newWorld(t)
	id := w.item("Discounts", Change{Type: ptr("bug"), Body: ptr("Add a migration, and change the login.")}) // MR-1
	i := w.previewed("MR-1")
	require.Contains(t, i.Refused, "work that tada does not do")
	require.Equal(t, []string{"R1", "R5"}, each(i.RefusedWork, func(r *tadav1.RefusedWork) string { return r.Rule }))
	require.Equal(t, "Add a migration", i.RefusedWork[0].Found)
	require.Contains(t, i.RefusedWork[0].Message, "tada did not take this task. It needs a database migration")
	require.ErrorContains(t, w.release(id), "work that tada does not do")
	start := func() error { return NotRefused(t.Context(), db.New(w.Pool), pg.UUID(id)) }
	require.ErrorIs(t, start(), ErrRefused, "nor does it start by hand")

	wrong := func(a Actor, reason string, rules ...string) error {
		_, err := w.releases(a).OverruleRules(t.Context(), connect.NewRequest(&tadav1.OverruleRulesRequest{
			Repository: w.name(), Number: "MR-1", Version: w.get(id).Version, Rules: rules, Reason: reason,
		}))
		return err
	}
	require.ErrorContains(t, wrong(w.robot, "r", "R1"), "only a person")
	require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(wrong(w.viewer, "r", "R1")))
	require.ErrorContains(t, wrong(w.operator, " ", "R1"), "the reason is empty")
	require.ErrorContains(t, wrong(w.operator, "r"), "which rule")
	require.ErrorContains(t, wrong(w.operator, "r", "R2"), "does not hold back")
	require.Error(t, w.RuleIsWrong(t.Context(), w.operator, id, w.get(id).Version-1, []string{"R1"}, "r"), "another version than the one that was read")

	require.NoError(t, wrong(w.operator, "It is a migration of birds", "R1"))
	require.ErrorContains(t, w.release(id), "R5", "one rule at a time")
	require.NotContains(t, w.previewed("MR-1").Refused, "R1")
	require.NoError(t, wrong(w.operator, "Only a word", "R5"))
	i = w.previewed("MR-1")
	require.Empty(t, i.Refused)
	require.Equal(t, "Only a word", i.OverruledReason)
	require.True(t, i.RefusedWork[0].Overruled && i.RefusedWork[1].Overruled, "the person still sees what was found")
	require.NoError(t, start())
	require.NoError(t, w.release(id))
	require.Equal(t, 2, w.count("events WHERE type = 'work_item.rule_wrong' AND person_id = $1", w.operator.caller.ID))
	require.Equal(t, 2, w.count("backlog_history h JOIN actors a ON a.id = h.actor_id WHERE h.item_id = $1 AND h.field = 'rule_wrong' AND a.person_id = $2", id, w.operator.caller.ID))

	// It counts for this text only.
	require.NoError(t, w.edit(w.operator, id, Change{Priority: ptr("high")}))
	require.True(t, w.get(id).Released, "no other text")
	require.NoError(t, w.edit(w.operator, id, Change{Body: ptr("Add a migration, and change the login. Really.")}))
	require.False(t, w.get(id).Released, "the rules hold for what the releaser writes, too")
	require.Contains(t, w.previewed("MR-1").Refused, "R1")
	require.ErrorIs(t, start(), ErrRefused)
}

// TestReleaseNeedsMarkAndRules: in a public repository with the permission, an
// item needs the mark, and the rules hold for it too. Neither opens the other.
func TestReleaseNeedsMarkAndRules(t *testing.T) {
	w := newWorld(t)
	host := w.run(w.item("host", Change{}))                                    // MR-1
	id := w.item("Discounts secretword", Change{Body: ptr("Add a migration")}) // MR-2
	w.item("Discounts secretword again", Change{})                             // MR-3
	w.allow(false, false)
	mark := func(public bool) {
		t.Helper()
		require.NoError(t, w.edit(w.approver(), id, Change{Public: &public}))
	}
	overrule := func() {
		t.Helper()
		require.NoError(t, w.RuleIsWrong(t.Context(), w.operator, id, w.get(id).Version, []string{"R1"}, "birds of secretword"))
	}

	require.Regexp(t, "(?s)R1.*marked as public", w.previewed("MR-2").Refused, "everything at once")
	mark(true)
	require.NotContains(t, w.previewed("MR-2").Refused, "marked as public")
	require.ErrorContains(t, w.release(id), "R1", "the mark opens no rule")
	mark(false)
	overrule()
	require.NotContains(t, w.previewed("MR-2").Refused, "R1")
	require.ErrorContains(t, w.release(id), "marked as public", "a wrong rule gives no mark")
	mark(true)
	require.Empty(t, w.previewed("MR-2").Refused)
	require.NoError(t, w.release(id))

	// A person sees the duplicate without a mark, and why a rule was wrong. An agent
	// sees neither.
	require.Equal(t, []string{"MR-3"}, each(w.previewed("MR-2").Details.Similar, func(s *tadav1.SimilarItem) string { return s.Number }))
	require.Equal(t, []string{"MR-2"}, w.found(host, "secretword"))
	seen, err := w.ReadAsAgent(t.Context(), Run(host), w.repository, "MR-2")
	require.NoError(t, err)
	begin, err := ForStart(t.Context(), db.New(w.Pool), pg.UUID(id))
	require.NoError(t, err)
	for _, text := range []string{fmt.Sprintf("%+v", seen), begin} {
		require.NotContains(t, text, "MR-3")
		require.NotContains(t, text, "birds")
	}
}

// TestReleaseShowsDuplicates: criterion 4 of TASK-21.14.
func TestReleaseShowsDuplicates(t *testing.T) {
	w := newWorld(t)
	w.item("The export is too slow", Change{}) // MR-1
	w.item("Export much too slow", Change{})   // MR-2
	w.item("Colours of the chart", Change{})   // MR-3
	p := w.preview(w.operator, "MR-1", "MR-3")
	require.Equal(t, []string{"MR-2"}, each(p.Items[0].Details.Similar, func(s *tadav1.SimilarItem) string { return s.Number }))
	require.Empty(t, p.Items[1].Details.Similar)
}

// TestCostOfRelease: criterion 3 of TASK-21.14.
func TestCostOfRelease(t *testing.T) {
	w := newWorld(t)
	model := "m-" + uuid.NewString() // of this test alone, because the estimate also looks at other repositories
	w.Model = func(context.Context, *db.Queries, pgtype.UUID) string { return model }
	item := w.item("Something", Change{}) // MR-1
	elsewhere, err := w.Create(t.Context(), w.operator, w.other, Change{Title: ptr("There"), Body: ptr("b")})
	require.NoError(t, err)
	ran := func(of uuid.UUID, micro int64, status, workType, settings string) {
		id := uuid.New()
		w.exec(`INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by, status, ended_at, work_type, settings)
			VALUES ($1, $2, 't', 'b', repeat('a', 40), 1, $3, $4, now(), nullif($5, ''), $6::jsonb || jsonb_build_object('model', $7::text))`,
			id, of, w.operator.caller.ID, status, workType, settings, model)
		w.exec("INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')", id)
		w.exec(`INSERT INTO model_calls (step_id, provider, endpoint, model, status, cost_microeuro, started_at, ended_at)
			VALUES ($1, 'p', 'e', $2, 'succeeded', $3, now() - interval '3 days', now() - interval '3 days')`, id, model, micro)
	}
	cost := func() *tadav1.ReleaseCost { return w.preview(w.operator, "MR-1").Cost }

	c := cost()
	require.Equal(t, model, c.Model)
	require.Len(t, c.Estimates, 1, "only bug fixes begin by themselves here")
	require.Zero(t, c.Estimates[0].Runs, "without data it says so")
	require.Positive(t, c.RunLimitMicroeuro)
	require.GreaterOrEqual(t, c.DayLimitMicroeuro, c.DayLeftMicroeuro)
	require.False(t, c.Free)

	const live, bug = `{"gateway_mode": "live", "executor": "openhands"}`, "bug_fix"
	ran(item, 100, "succeeded", bug, live)
	ran(item, 300, "failed", bug, live)
	// These say nothing about the cost.
	ran(item, 9000, "stopped", bug, live)
	ran(item, 0, "failed", bug, live)
	ran(item, 9000, "succeeded", "", live)
	ran(item, 9000, "succeeded", "refactoring", live)
	ran(item, 9000, "succeeded", bug, `{"gateway_mode": "replay"}`)
	ran(item, 9000, "succeeded", bug, `{"executor": "fake:x"}`)
	require.Zero(t, cost().Estimates[0].Runs, "two are too few")
	ran(elsewhere, 200, "succeeded", bug, live)
	e := cost().Estimates[0]
	require.True(t, e.Elsewhere)
	require.Equal(t, []int64{3, 200, 300}, []int64{int64(e.Runs), e.MedianMicroeuro, e.HighestMicroeuro})
	ran(item, 500, "succeeded", bug, live)
	e = cost().Estimates[0]
	require.False(t, e.Elsewhere, "its own runs come first")
	require.Equal(t, []int64{3, 300, 500}, []int64{int64(e.Runs), e.MedianMicroeuro, e.HighestMicroeuro})
	for range mostRuns {
		ran(item, 700, "succeeded", bug, live)
	}
	e = cost().Estimates[0]
	require.Equal(t, []int64{mostRuns, 700, 700}, []int64{int64(e.Runs), e.MedianMicroeuro, e.HighestMicroeuro}, "only the last ones")

	// The other pipeline also pays a reviewer, so its runs count alone.
	w.exec(`UPDATE repositories SET start_settings = '{"gateway_mode": "live", "pipeline": "work"}' WHERE id = $1`, w.repository)
	require.Len(t, cost().Estimates, 4)
	require.Zero(t, cost().Estimates[0].Runs)
	for range fewestRuns {
		ran(item, 1200, "succeeded", bug, `{"gateway_mode": "live", "executor": "openhands", "pipeline": "work"}`)
	}
	require.EqualValues(t, 1200, cost().Estimates[0].MedianMicroeuro)

	model = "another"
	require.Zero(t, cost().Estimates[0].Runs)
	w.exec(`UPDATE repositories SET start_settings = '{"gateway_mode": "fake"}' WHERE id = $1`, w.repository)
	require.True(t, cost().Free)
}
