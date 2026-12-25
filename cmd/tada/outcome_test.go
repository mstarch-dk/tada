package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

func TestOpenGatesInOutcomes(t *testing.T) {
	var b strings.Builder
	printOutcomes(&b, &tadav1.GetOutcomesResponse{OpenGates: []*tadav1.OpenGate{{Gate: "lint", Open: 5, Approved: 3, Rejected: 1}}})
	assert.Contains(t, b.String(), "lint             5, of these 3 approved and 1 rejected")
	b.Reset()
	printOutcomes(&b, &tadav1.GetOutcomesResponse{})
	assert.NotContains(t, b.String(), "although a gate had failed")
}
