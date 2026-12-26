package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// TestInRow: a person sees what to merge next, and why a change is left out. A
// reason can have text of a test in it, which must stay on its line.
func TestInRow(t *testing.T) {
	place := &tadav1.RowPlace{Repository: "acme/shop", Position: 2, Item: "SH-7", RunId: "r", State: "ready", PullRequest: 12}
	assert.Contains(t, inRow(place), "acme/shop  2. SH-7")
	assert.Contains(t, inRow(place), "ready: up to date with main")
	place.State, place.Reason = "refused", "the gates refuse it together with SH-5: tests\nPAUSED everything"
	assert.Contains(t, inRow(place), "LEFT OUT, refused: the gates refuse it together with SH-5")
	assert.NotContains(t, inRow(place), "\n")
}
