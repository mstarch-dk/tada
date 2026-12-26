package main

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

func TestPrintScoreboard(t *testing.T) {
	var out bytes.Buffer
	printScoreboard(&out, &tadav1.GetScoreboardResponse{Days: 180, LeastItems: 10, Scores: []*tadav1.ModelScore{
		{
			Role: "implementer", Model: "model-a", Type: "bug_fix", Unchanged: 8, Edited: 1, Reverted: 1, NotFinished: 2, Open: 1, Unclear: 1, Apart: 3, CostMicroeuro: 11_000_000, CostApartMicroeuro: 500_000,
			Accepted:           &tadav1.Figure{Value: 0.75, HasInterval: true, Low: 0.43, High: 0.91},
			CostPerAccepted:    &tadav1.Figure{Value: 1_230_000, HasInterval: true, Low: 900_000, NoHigh: true},
			SecondsPerAccepted: &tadav1.Figure{Value: 600, HasInterval: true, Low: 540, High: 720},
		},
		{Role: "planner", Model: "model-b", Type: "plan", EditUnknown: 1, CostPerAccepted: &tadav1.Figure{Value: 100_000}, SecondsPerAccepted: &tadav1.Figure{Value: 60}, Accepted: &tadav1.Figure{Value: 1, Low: 0.2, High: 1}},
	}, Rankings: []*tadav1.Ranking{{Type: "bug_fix", ByAccepted: []string{"model-a", "model-c"}, AcceptedClose: true, ByCost: []string{"model-c", "model-a"}}, {Type: "refactoring"}}})
	for _, text := range []string{
		"easy work flatters one of them", "implementer, bug fix:\n  model-a\n       8 merged unchanged\n       1 merged after a person changed the code\n       1 merged and reverted later\n       2 not finished\n",
		"accepted: 75 % (43 to 91 %) of 12\n", "cost for each accepted item: €1.23 (€0.90 or more)\n", "time for each accepted item: 10 min (9 min to 12 min)\n", "cost of all its work: €11.00\n",
		"not in the share: 1 still open; 1 failed, and nobody has said why (tada failures check); 3 not because of the model\n", "not in its cost: €0.50",
		"1 plans that a person approved\n", "€0.10 (too few items for an interval)\n",
		"most accepted: 1. model-a, 2. model-c (the first two are so close that it can be chance)\n", "least cost for each accepted item: 1. model-c, 2. model-a\n",
		"No ranking for refactoring: it needs two models with at least 10 items with a result each.", "This only informs you",
	} {
		require.Contains(t, out.String(), text)
	}
}
