package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

func TestRevealed(t *testing.T) {
	assert.Equal(t, "Grüße, 世界 🎉\n\tx", revealed("Grüße, 世界 🎉\n\tx"))
	assert.Equal(t, "a<U+202E>b<U+200B><U+001B>[8m<U+000D><U+3164><U+00A0><U+E000>", revealed("a\u202Eb\u200B\x1b[8m\r\u3164\u00A0\uE000"))
	assert.Equal(t, "a<U+000A>b", name("a\nb"))
}

// TestPrintChange: everything that criterion 4 of TASK-12.12 asks for is there.
func TestPrintChange(t *testing.T) {
	c := &tadav1.GetChangeResponse{
		Repository: "acme/a", Product: "acme/product", Title: "Items missing", Tree: "abc", CostMicroeuro: 1_230_000,
		Explanation: "Before: 2 pages. After: 3 pages.\x1b[2J", Diff: "-old\n+new\u202E\n",
		Files:            []*tadav1.ChangedFile{{Path: "a.go", Kind: "changed", AddedLines: 1, RemovedLines: 1}, {Path: "logo.png", Kind: "added", Binary: true}},
		Gates:            []*tadav1.GateResult{{Gate: "tests", Outcome: "passed", Summary: "12 tests", NotChecked: []string{"slow tests"}}},
		PullRequestTitle: "tada: Items missing", PullRequestBody: "An agent did this",
	}
	show := func() string {
		var b strings.Builder
		printChange(&b, "run-1", c)
		return b.String()
	}
	text := show()
	for _, want := range []string{
		"Before: 2 pages. After: 3 pages.<U+001B>[2J", "Nobody has checked", "+new<U+202E>", "a.go (+1 -1)", "logo.png: the difference does NOT show",
		"passed: 12 tests", "slow tests", "1.2300 EUR", "opens a pull request on acme/product", "tada approve run-1 abc", "tada reject run-1 abc",
	} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "\x1b")

	c.Explanation, c.Problems = "", []string{"The gate tests has not passed for this tree."}
	text = show()
	assert.Contains(t, text, "gave no explanation")
	assert.Contains(t, text, "has not passed")
	assert.NotContains(t, text, "tada approve run-1")
}
