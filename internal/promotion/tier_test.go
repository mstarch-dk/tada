package promotion

import (
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/definition"
	"tada/internal/gates"
)

func TestTier(t *testing.T) {
	tier := &Tier{Tree: aTree, Tier: gates.Tier{
		Tier: definition.HighTier, AnotherReview: true, Why: "Changed files: 1.",
		Rules: []gates.TierRule{{Name: "packages", When: "change.packages > 0"}, {Name: "names", When: "paths: auth* @mona `x` #1"}},
	}}
	data, err := tier.Store()
	require.NoError(t, err)
	read, err := readTier(data)
	require.NoError(t, err)
	require.Equal(t, tier, read)

	shown := tierMessage(read)
	require.Equal(t, []any{"high", "Changed files: 1.", true}, []any{shown.Tier, shown.Why, shown.AnotherReview})
	require.Len(t, shown.Rules, 2)
	require.Equal(t, []string{"packages", "change.packages > 0"}, []string{shown.Rules[0].Name, shown.Rules[0].When})

	_, body := pullRequest(Change{tier: read})
	require.Contains(t, body, "**Risk tier: high.** Set by the rule `packages` (`change.packages ")
	require.Contains(t, body, "Changed files: 1. tada measured this in the change. A tier takes no check away.")
	require.NotContains(t, body, "@mona")
	require.NotContains(t, body, "#1")
	read.Tier.Tier, read.Rules = definition.DocsTestOnlyTier, nil
	require.Contains(t, pullTier(read), "**Risk tier: only documentation or tests.** Changed files")
}

// TestNoTier: a run from before there were tiers has none, and shows none.
func TestNoTier(t *testing.T) {
	data, err := (*Tier)(nil).Store()
	require.NoError(t, err)
	require.Nil(t, data)
	tier, err := readTier(nil)
	require.NoError(t, err)
	require.Nil(t, tier)
	require.Nil(t, tierMessage(nil))
	_, body := pullRequest(Change{})
	require.NotContains(t, body, "Risk tier")
	for _, bad := range []string{"{", "{}", "null", `{"schema": 2, "tier": "low"}`, `{"schema": 1, "tier": "none"}`} {
		_, err := readTier([]byte(bad))
		require.Error(t, err, bad)
	}
}
