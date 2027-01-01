package review

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// TestToStore: also what a person confirmed is stored without the secret, because
// the words are those of an assistant.
func TestToStore(t *testing.T) {
	secret := "ghp_" + strings.Repeat("a1B2", 9)
	row, count, err := toStore(&tadav1.HandInReviewRequest{
		Tree: "t", Summary: " It has " + secret + "\x00 ", NotChecked: []string{"a " + secret},
		Findings: []*tadav1.HandedInFinding{{Severity: "low", Title: secret, Explanation: "b"}, {Severity: "critical", Title: "c", Explanation: secret, File: secret, Line: 1}},
	})
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	all := row.Summary + string(row.Findings) + strings.Join(row.NotChecked, "")
	assert.NotContains(t, all, secret)
	assert.NotContains(t, all, "\x00")
	assert.Less(t, strings.Index(all, "critical"), strings.Index(all, "low"), "the worst first")

	_, _, err = toStore(&tadav1.HandInReviewRequest{Tree: "t", Summary: "s", Findings: []*tadav1.HandedInFinding{{Severity: "low", Title: "a", Explanation: "b", Line: 3}, {Severity: "bad"}}})
	require.ErrorContains(t, err, "finding 1: a line needs a file")
	require.ErrorContains(t, err, "finding 2: the title is missing")
}
