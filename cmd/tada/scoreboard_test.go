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
	require.NotContains(t, out.String(), "Calls to providers")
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

func TestPrintProviders(t *testing.T) {
	var out bytes.Buffer
	use := &tadav1.Use{Calls: 40, Outages: 2, OtherFailures: 1, Retries: 5, MedianSeconds: 12.4, Cached: 0.75, CostMicroeuro: 1_500_000}
	printScoreboard(&out, &tadav1.GetScoreboardResponse{Days: 30, Scores: []*tadav1.ModelScore{
		{Role: "implementer", Model: "m", Provider: "openscale", Version: "V-2\x1b[2J", Type: "bug_fix"},
		{Role: "implementer", Model: "m", Provider: "openscale", VersionUnknown: true, Type: "bug_fix"},
	}, Providers: []*tadav1.ProviderUse{{Provider: "openscale", Total: use, Models: []*tadav1.ModelUse{
		{Model: "m", Version: "V-2", Use: use}, {Model: "n", Use: &tadav1.Use{Calls: 1}},
	}}}})
	for _, text := range []string{
		"  m from openscale, version V-2", "  m from openscale, version not known\n", "Calls to providers in the last 30 days",
		"  openscale\n    40 calls for €1.50; 75 % of the input came from the cache; an answer took 12 s (median)\n    2 failed because of the provider, 1 for another reason; 5 tried again\n",
		"    m, version V-2\n      40 calls", "    n\n      1 calls for €0.00",
	} {
		require.Contains(t, out.String(), text)
	}
	require.NotContains(t, out.String(), "\x1b")
}

func TestPrintKnownModels(t *testing.T) {
	var out bytes.Buffer
	printModels(&out, &tadav1.ListModelsResponse{KnownModels: []*tadav1.KnownModel{
		{Name: "a", Provider: "p", Family: "f"}, {Name: "b", Provider: "p", Family: "g", DataLevels: []string{"standard"}}, {Name: "c", Provider: "q", Family: "g", DataLevels: []string{"eu", "standard"}},
	}})
	require.Regexp(t, `a +from p, family f, not approved yet, so no repository can use it\n +b +from p, family g, at the data level standard\n +c +from q, family g, at the data levels eu and standard\n`, out.String())
}
