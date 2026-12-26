package scoreboard

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/promotion"
)

type row = db.ListWorkOfModelsRow

func TestEndOf(t *testing.T) {
	for name, test := range map[string]struct {
		row  row
		want end
	}{
		"merged as it was":                   {row{Result: "change", Promotion: "merged", EditKnown: true}, unchanged},
		"merged after an edit":               {row{Result: "change", Promotion: "merged", EditKnown: true, CodeEdited: true}, edited},
		"merged, nobody compared it":         {row{Result: "change", Promotion: "merged"}, editUnknown},
		"reverted":                           {row{Result: "change", Promotion: "merged", EditKnown: true, Reverted: true}, reverted},
		"a class does not undo a merge":      {row{Result: "change", Promotion: "merged", EditKnown: true, Cause: "tada", Settled: true}, unchanged},
		"works":                              {row{}, open},
		"waits for a decision":               {row{Result: "change"}, open},
		"pull request is open":               {row{Result: "change", Promotion: "open"}, open},
		"rejected in tada":                   {row{Result: "change", WithdrawnReason: promotion.Rejected + "wrong"}, closed},
		"closed on GitHub":                   {row{Result: "change", Promotion: "closed", WithdrawnReason: promotion.ClosedOnGitHub}, closed},
		"closed, and the item was wrong":     {row{Result: "change", WithdrawnReason: promotion.ClosedOnGitHub, Cause: "item", Settled: true}, apart},
		"closed, and only a model says why":  {row{Result: "change", WithdrawnReason: promotion.ClosedOnGitHub, Cause: "item"}, closed},
		"main moved":                         {row{Result: "change", WithdrawnReason: "the change does not fit on the product any more"}, apart},
		"a mistake":                          {row{Result: "failed", Cause: "model", Settled: true, BlamedRole: implementer}, notFinished},
		"tada failed":                        {row{Result: "failed", Cause: "tada", Settled: true}, apart},
		"the provider failed":                {row{Result: "failed", Cause: "provider", Settled: true}, apart},
		"the environment failed":             {row{Result: "failed", Cause: "environment", Settled: true}, apart},
		"nobody has said why":                {row{Result: "failed"}, unclear},
		"only proposed that it was tada":     {row{Result: "failed", Cause: "tada"}, unclear},
		"the reviewer was wrong":             {row{Result: "failed", Cause: "model", Settled: true, BlamedRole: reviewer}, apart},
		"the reviewer was wrong, for itself": {row{Role: reviewer, Result: "failed", Cause: "model", Settled: true, BlamedRole: reviewer}, notFinished},
		"the implementer, for the reviewer":  {row{Role: reviewer, Result: "failed", Cause: "model", Settled: true, BlamedRole: implementer}, apart},
		"stopped by a person":                {row{Result: "stopped"}, apart},
		"a question":                         {row{Result: "question"}, other},
		"nothing to do":                      {row{Result: "not_needed"}, other},
		"a draft":                            {row{Result: "draft"}, open},
		"a plan":                             {row{Role: planner, Result: "plan"}, open},
		"an approved plan":                   {row{Role: planner, Result: "plan", PlanApproved: true}, editUnknown},
		"a plan that nobody wanted":          {row{Role: planner, Result: "plan", PlanDeclined: true}, closed},
		"a failed plan of an approved item":  {row{Role: planner, Result: "failed", Cause: "model", Settled: true, BlamedRole: planner, PlanApproved: true}, notFinished},
	} {
		if test.row.Role == "" {
			test.row.Role = implementer
		}
		assert.Equal(t, test.want, endOf(test.row), name)
	}
}

func number(n int) pgtype.UUID {
	return pgtype.UUID{Bytes: [16]byte{byte(n >> 8), byte(n)}, Valid: true}
}

func find(t *testing.T, scores []*tadav1.ModelScore, role, model, kind string) *tadav1.ModelScore {
	t.Helper()
	for _, s := range scores {
		if s.Role == role && s.Model == model && s.Type == kind {
			return s
		}
	}
	require.Fail(t, "no score", "%s %s %s", role, model, kind)
	return nil
}

// TestTwoModelsOnOneItem: criterion 3. The second model gets the item, and the
// first keeps its failure and its cost.
func TestTwoModelsOnOneItem(t *testing.T) {
	base := row{WorkItemID: number(1), Role: implementer, WorkType: "bug_fix", CostMicroeuro: 100, Seconds: 60}
	merged, outage, failed := base, base, base
	merged.Model, merged.Result, merged.Promotion, merged.EditKnown = "b", "change", "merged", true
	outage.Model, outage.Result, outage.Cause, outage.Settled = "a", "failed", "provider", true
	failed.Model, failed.Result, failed.Cause, failed.Settled, failed.BlamedRole = "a", "failed", "model", true, implementer
	looked := merged
	looked.Role, looked.Model, looked.CostMicroeuro = reviewer, "c", 7
	scores, _ := score([]row{merged, looked, outage, failed})
	require.Len(t, scores, 3)

	a := find(t, scores, implementer, "a", "bug_fix")
	assert.Equal(t, int32(1), a.NotFinished, "the outage afterwards does not hide it")
	assert.Equal(t, []int64{100, 100}, []int64{a.CostMicroeuro, a.CostApartMicroeuro})
	assert.Nil(t, a.CostPerAccepted, "nothing was accepted")
	b := find(t, scores, implementer, "b", "bug_fix")
	assert.Equal(t, int32(1), b.Unchanged)
	assert.InDelta(t, 100, b.CostPerAccepted.Value, 0)
	assert.False(t, b.CostPerAccepted.HasInterval)
	assert.InDelta(t, 7, find(t, scores, reviewer, "c", "bug_fix").CostPerAccepted.Value, 0)
}

// TestTwoVersionsOfOneModel: a version that failed keeps its result when the next
// one finishes the item, and each is ranked for itself.
func TestTwoVersionsOfOneModel(t *testing.T) {
	const name = "deepseek/deepseek-v4.1-flash"
	version := func(rows []row, v string) []row {
		for i := range rows {
			rows[i].Provider, rows[i].Version = "openscale", v
		}
		return rows
	}
	// The same twelve items, the newest runs first.
	rows := append(version(items(0, 12, 11, name, 100), "V-2"), version(items(0, 12, 2, name, 100), "V-1")...)
	rows = append(rows, version(items(50, 1, 0, name, 100), "")...)
	// It never got to a call, so only tada knows the provider.
	none := items(60, 1, 0, "claude-sonnet-5-5", 0)
	scores, rankings := score(append(rows, none...))
	require.Len(t, scores, 4)
	got := map[string]*tadav1.ModelScore{}
	for _, s := range scores {
		got[label(s)] = s
	}
	require.Contains(t, got, name+" (V-1)")
	assert.Equal(t, []int32{2, 10}, []int32{got[name+" (V-1)"].Unchanged, got[name+" (V-1)"].NotFinished})
	assert.Equal(t, []int32{11, 1}, []int32{got[name+" (V-2)"].Unchanged, got[name+" (V-2)"].NotFinished})
	assert.True(t, got[name+" (version not known)"].VersionUnknown)
	assert.Equal(t, "anthropic", got["claude-sonnet-5-5"].Provider)
	assert.False(t, got["claude-sonnet-5-5"].VersionUnknown, "its provider names none")
	assert.Equal(t, []string{name + " (V-2)", name + " (V-1)"}, rankings[0].ByAccepted)
}

// TestFurtherTries: criterion 2. The failures of a model on an item that it
// finished later, and on others, are in the cost of what was accepted.
func TestFurtherTries(t *testing.T) {
	base := row{Role: implementer, Model: "a", WorkType: "bug_fix", CostMicroeuro: 100, Seconds: 60}
	merged, failed, elsewhere, waits := base, base, base, base
	merged.WorkItemID, merged.Result, merged.Promotion = number(1), "change", "merged"
	failed.WorkItemID, failed.Result, failed.Cause, failed.Settled, failed.BlamedRole = number(1), "failed", "model", true, implementer
	elsewhere.WorkItemID, elsewhere.Result, elsewhere.WithdrawnReason = number(2), "change", promotion.ClosedOnGitHub
	waits.WorkItemID, waits.Result = number(3), "change"
	scores, _ := score([]row{merged, failed, elsewhere, waits})
	require.Len(t, scores, 1)
	s := scores[0]
	assert.Equal(t, []int32{1, 1, 0, 1}, []int32{s.EditUnknown, s.Closed, s.NotFinished, s.Open}, "each item is in one place")
	assert.InDelta(t, 300, s.CostPerAccepted.Value, 0)
	assert.InDelta(t, 180, s.SecondsPerAccepted.Value, 0)
}

// TestPlanOfTwoModels: the approval belongs to the last model that changed the plan.
func TestPlanOfTwoModels(t *testing.T) {
	base := row{WorkItemID: number(1), Role: planner, WorkType: "plan", Result: "plan", PlanApproved: true}
	last, first := base, base
	last.Model, first.Model = "b", "a"
	scores, rankings := score([]row{last, first})
	assert.Equal(t, int32(1), find(t, scores, planner, "b", "plan").EditUnknown)
	assert.Equal(t, int32(1), find(t, scores, planner, "a", "plan").OtherEnd)
	assert.Empty(t, rankings, "only implementers are ranked")
}

func TestShare(t *testing.T) {
	f := share(8, 10, 0)
	assert.InDelta(t, 0.8, f.Value, 0.001)
	assert.InDelta(t, 0.49, f.Low, 0.005) // as in tables of the interval of Wilson
	assert.InDelta(t, 0.943, f.High, 0.005)
	assert.Nil(t, share(0, 0, 3))
	sure, unsure := share(10, 10, 0), share(10, 10, 10)
	assert.InDelta(t, sure.Value, unsure.Value, 0)
	assert.Less(t, unsure.Low, 0.5, "each failure without a cause can have been the model")
	assert.InDelta(t, 1, unsure.High, 0.001)
}

// items makes rows of one model, some of them merged.
func items(from, count, accepted int, model string, cost int64) (rows []row) {
	for i := range count {
		r := row{WorkItemID: number(from + i), Role: implementer, Model: model, WorkType: "bug_fix", Result: "failed", Cause: "model", Settled: true, BlamedRole: implementer, CostMicroeuro: cost + int64(i), Seconds: 60}
		if i < accepted {
			r.Result, r.Cause, r.Promotion, r.EditKnown = "change", "", "merged", true
		}
		rows = append(rows, r)
	}
	return rows
}

// TestRanking: criterion 5. Too few items give no ranking, and the best model
// can differ from the cheapest.
func TestRanking(t *testing.T) {
	few := append(items(0, 10, 9, "a", 1000), items(100, 9, 9, "b", 100)...)
	scores, rankings := score(few)
	require.Len(t, rankings, 1)
	assert.Empty(t, rankings[0].ByAccepted, "b has 9 items")
	assert.False(t, find(t, scores, implementer, "b", "bug_fix").CostPerAccepted.HasInterval)

	many := append(items(0, 40, 38, "good", 1000), items(100, 40, 20, "cheap", 100)...)
	many = append(many, items(200, 9, 9, "new", 1)...)
	many = append(many, items(300, 12, 0, "bad", 1)...)
	scores, rankings = score(many)
	assert.Equal(t, []string{"good", "cheap", "bad"}, rankings[0].ByAccepted)
	assert.Equal(t, []string{"cheap", "good"}, rankings[0].ByCost, "without an accepted item there is no cost for one")
	assert.False(t, rankings[0].AcceptedClose)
	assert.False(t, rankings[0].CostClose)
	cost := find(t, scores, implementer, "cheap", "bug_fix").CostPerAccepted
	assert.Less(t, cost.Low, cost.Value)
	assert.Greater(t, cost.High, cost.Value)

	again, _ := score(many)
	assert.Equal(t, cost.High, find(t, again, implementer, "cheap", "bug_fix").CostPerAccepted.High, "the same data gives the same figures")

	_, rankings = score(append(items(0, 20, 18, "a", 100), items(100, 20, 17, "b", 100)...))
	assert.Equal(t, []string{"a", "b"}, rankings[0].ByAccepted)
	assert.True(t, rankings[0].AcceptedClose)
	assert.True(t, rankings[0].CostClose)

	rare := score1(t, items(0, 12, 1, "a", 100))
	assert.True(t, rare.CostPerAccepted.NoHigh, "nothing may have been accepted")
}

func score1(t *testing.T, rows []row) *tadav1.ModelScore {
	t.Helper()
	scores, _ := score(rows)
	require.Len(t, scores, 1)
	return scores[0]
}
