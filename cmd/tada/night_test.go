package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// TestNight: the lines of a night, for a person who has a minute.
func TestNight(t *testing.T) {
	var out strings.Builder
	printNight(&out, nil, false)
	require.Empty(t, out.String())
	run := func(item string, result tadav1.EndedRun_Result, pull int32, reason string) *tadav1.EndedRun {
		return &tadav1.EndedRun{RunId: "id-" + item, Repository: "acme/a", Item: item, Title: "Totals are wrong", Result: result, PullRequest: pull, Reason: reason, CostMicroeuro: 250_000}
	}
	test := run("A-5", tadav1.EndedRun_RESULT_WAITS, 0, "")
	test.MadeUp, test.CostMicroeuro = true, 0
	printNight(&out, []*tadav1.EndedRun{
		run("A-1", tadav1.EndedRun_RESULT_LEFT, 9, "three tries\nPAUSED \x1b[2J"+strings.Repeat("x", 300)),
		run("A-2", tadav1.EndedRun_RESULT_DRAFT, 8, "the tests failed"),
		run("A-3", tadav1.EndedRun_RESULT_READY, 7, ""),
		run("A-4", tadav1.EndedRun_RESULT_READY, 6, ""),
		test,
	}, true)
	require.Equal(t, `the last 24 hours:
  ready     acme/a A-3 "Totals are wrong", 0.25 EUR, pull request 7
  ready     acme/a A-4 "Totals are wrong", 0.25 EUR, pull request 6
  draft     acme/a A-2 "Totals are wrong", 0.25 EUR, pull request 8: the tests failed
  undecided acme/a A-5 "Totals are wrong", 0.00 EUR, tada show id-A-5 (a test without a model)
  left      acme/a A-1 "Totals are wrong", 0.25 EUR, tada show id-A-1: three tries<U+000A>PAUSED <U+001B>[2J`+strings.Repeat("x", 162)+`…
  together  2 ready, 1 draft, 1 undecided, 1 left, and older ones that are not shown; these runs cost 1.00 EUR
`, out.String())
}
