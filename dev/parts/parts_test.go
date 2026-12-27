package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestEveryTestIsInOnePart(t *testing.T) {
	tests := []string{"TestA", "TestB", "TestC", "TestD", "TestNew", "TestE"}
	parts := divide(tests, map[string]float64{"TestA": 60, "TestB": 30, "TestC": 20, "TestD": 10, "TestE": 1, "TestGone": 99}, 2)
	require.Equal(t, [][]string{{"TestA", "TestD", "TestE"}, {"TestB", "TestC", "TestNew"}}, parts)
	for n := 1; n < 9; n++ {
		all := slices.Concat(divide(tests, nil, n)...)
		require.ElementsMatch(t, tests, all, n)
	}
	require.Len(t, divide(tests, nil, 9), len(tests), "no part without a test")
}

func TestLastDurationCounts(t *testing.T) {
	found := map[string]float64{}
	read(strings.NewReader(`{"check":"x","tests":[{"name":"TestA","seconds":5},{"name":"TestA/one","seconds":4}]}
not JSON
{"check":"y","tests":[{"name":"TestA","seconds":70}]}
{"check":"x","tests":[{"name":"TestA","seconds":9},{"name":"TestB","seconds":1,"failed":true}]}
`), "x", found)
	require.Equal(t, map[string]float64{"TestA": 9}, found)
}

func TestList(t *testing.T) {
	names, err := list(t.Context(), "none", "^TestList$", ".")
	require.NoError(t, err)
	require.Contains(t, names, "TestLastDurationCounts")
	require.NotContains(t, names, "TestList")
	_, err = list(t.Context(), "none", "Test", ".")
	require.ErrorContains(t, err, "no tests")
}

// script stands for go test -v: it says for each test of the pattern that it passed.
const script = `for t in $(echo "$TEST_RUN" | tr -d '^()$' | tr '|' ' '); do echo "--- PASS: $t (1.00s)"; done; `

func TestStart(t *testing.T) {
	parts := [][]string{{"TestA", "TestB"}, {"TestC"}}
	try := func(script string) (string, error) {
		var out bytes.Buffer
		err := start(t.Context(), &out, parts, []string{"sh", "-c", script})
		return out.String(), err
	}

	out, err := try(script + `echo "Waited $(echo "$TEST_RUN" | wc -c) s for a place for a test suite" >&2`)
	require.NoError(t, err, out)
	for _, line := range []string{"part 1 of 2: PASS TestB 1.00s", "--- PASS: TestC (1.00s)", "part 2 of 2: waited 10 s for a place"} {
		require.Contains(t, out, line+"\n")
	}
	require.Equal(t, 1, strings.Count(out, "\nWaited "))
	require.Contains(t, out, "\nWaited 10 s for a place for a test suite\n")

	_, err = try(script + `case $TEST_RUN in *TestC*) exit 3;; esac`)
	require.EqualError(t, err, "part 2 of 2: exit status 3")

	// go test says ok when the pattern fits no test.
	_, err = try(`echo "--- PASS: TestA (0.10s)"; echo "    --- PASS: TestB (0.10s)"`)
	require.EqualError(t, err, "part 1 of 2: did not end: TestB\npart 2 of 2: did not end: TestC")
}
