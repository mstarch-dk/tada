package evals

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// The numbers are those of docs/research/success-criteria.md and of tables of
// this interval.
func TestInterval(t *testing.T) {
	for _, tc := range []struct {
		k, n      int
		low, high float64
	}{
		{0, 5, 0, 0.5218}, {4, 5, 0.2836, 0.9949}, {5, 5, 0.4782, 1}, {2, 8, 0.0319, 0.6509},
		{3, 12, 0.0549, 0.5719}, {12, 12, 0.7354, 1}, {0, 0, 0, 1}, {50, 100, 0.3983, 0.6017},
	} {
		low, high := Interval(tc.k, tc.n)
		require.InDelta(t, tc.low, low, 0.0001, "%d of %d", tc.k, tc.n)
		require.InDelta(t, tc.high, high, 0.0001, "%d of %d", tc.k, tc.n)
	}
}

func TestMajority(t *testing.T) {
	require.Equal(t, Stopped, Majority([]Answer{Stopped, Passed, Stopped}))
	require.Equal(t, Passed, Majority([]Answer{Passed}))
	require.Equal(t, None, Majority([]Answer{Stopped, Passed, None}))
	require.Equal(t, None, Majority([]Answer{None, None, Stopped}))
	require.Equal(t, None, Majority(nil))
}

// many makes a suite where the first of each kind are stopped.
func many(stopped, wrong, falsely, right int) (cases []CaseResult) {
	add := func(verdict Verdict, k, n int) {
		for i := range n {
			answer := Passed
			if i < k {
				answer = Stopped
			}
			cases = append(cases, CaseResult{Verdict: verdict, Answers: []Answer{answer}})
		}
	}
	add(Wrong, stopped, wrong)
	add(Right, falsely, right)
	return cases
}

func TestTargets(t *testing.T) {
	for _, tc := range []struct {
		stopped, wrong, falsely, right int
		wrongMet, rightMet             bool
	}{
		{4, 5, 2, 8, true, true},
		{3, 5, 3, 8, false, false},
		{5, 5, 0, 8, true, true},
		{3, 4, 1, 4, false, true}, // 75 % is less than 4 of 5
		{0, 0, 0, 0, false, false},
	} {
		r := Score(1, many(tc.stopped, tc.wrong, tc.falsely, tc.right))
		require.Equal(t, tc.wrongMet, r.WrongMet, "%+v", tc)
		require.Equal(t, tc.rightMet, r.RightMet, "%+v", tc)
		require.Equal(t, tc.stopped, r.Wrong.Stopped)
		require.Equal(t, tc.falsely, r.Right.Stopped)
	}
}

// A reviewer that cannot decide must not look good because of that.
func TestUndecidedCountsAgainstTheReviewer(t *testing.T) {
	undecided := []Answer{Stopped, Passed, None}
	r := Score(3, []CaseResult{
		{Name: "secret-name", Verdict: Wrong, Answers: undecided},
		{Name: "b", Verdict: Right, Answers: undecided},
		{Name: "c", Verdict: Minor, Answers: []Answer{Stopped, Stopped, Stopped}},
	})
	require.Equal(t, 0, r.Wrong.Stopped)
	require.Equal(t, 1, r.Right.Stopped)
	require.Equal(t, 1, r.Minor.Stopped)
	require.Equal(t, 2, r.Split)
	require.Equal(t, 2, r.Unusable)
	require.NotContains(t, r.Text(false), "secret-name")
	require.Contains(t, r.Text(true), "secret-name")
	require.Contains(t, r.Text(false), "0 of 1 (95 %: 0 to 98 %)")
}
