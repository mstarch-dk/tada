package backlog

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRuled: the strictest rule that matches counts, also below the default, and
// the default only if none does.
func TestRuled(t *testing.T) {
	rules := []ReviewRule{
		{Type: "test_addition", Policy: ReviewNever},
		{Label: "legacy", Policy: ReviewAlways},
		{Label: "experiment", Policy: ReviewNever},
		{Type: "refactoring", Policy: ReviewHighRisk},
	}
	for name, c := range map[string]struct {
		work   string
		labels []string
		want   Review
	}{
		"no rule":                     {"bug_fix", []string{"other"}, Review{ReviewHighRisk, "repository"}},
		"a type, less than default":   {"test_addition", nil, Review{ReviewNever, "type test_addition"}},
		"a label":                     {"bug_fix", []string{"legacy"}, Review{ReviewAlways, "label legacy"}},
		"the strictest of two":        {"refactoring", []string{"experiment"}, Review{ReviewHighRisk, "type refactoring"}},
		"the strictest, first or not": {"test_addition", []string{"experiment", "legacy"}, Review{ReviewAlways, "label legacy"}},
	} {
		require.Equal(t, c.want, ruled(ReviewHighRisk, rules, c.work, c.labels), name)
	}
}

func TestCheckRules(t *testing.T) {
	stored, err := checkRules(nil)
	require.NoError(t, err)
	require.Equal(t, "[]", string(stored))
	stored, err = checkRules([]ReviewRule{{Label: " legacy ", Policy: ReviewAlways}, {Type: "bug_fix", Policy: ReviewNever}})
	require.NoError(t, err)
	rules, err := storedRules(stored)
	require.NoError(t, err)
	require.Equal(t, []ReviewRule{{Label: "legacy", Policy: ReviewAlways}, {Type: "bug_fix", Policy: ReviewNever}}, rules)
	for name, bad := range map[string][]ReviewRule{
		"neither":         {{Policy: ReviewAlways}},
		"both":            {{Type: "bug_fix", Label: "a", Policy: ReviewAlways}},
		"unknown type":    {{Type: "poem", Policy: ReviewAlways}},
		"unknown policy":  {{Label: "a", Policy: "sometimes"}},
		"only for people": {{Label: "a", Policy: ReviewByHand}},
		"twice":           {{Label: "a", Policy: ReviewAlways}, {Label: "a ", Policy: ReviewNever}},
		"too many":        make([]ReviewRule, mostRules+1),
	} {
		_, err := checkRules(bad)
		require.ErrorIs(t, err, ErrInvalid, name)
	}
}
