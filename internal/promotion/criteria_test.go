package promotion

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/backlog"
	"tada/internal/gates/rule"
)

func TestToConfirm(t *testing.T) {
	criteria := &Criteria{Criteria: []Criterion{{Criterion: rule.Criterion{Number: 1, Shown: true}}, {Criterion: rule.Criterion{Number: 2}}, {Criterion: rule.Criterion{Number: 3}}}}
	for mode, want := range map[string]int{"manual": 2, "auto": 0, "plan": 0, "": 2, "another": 2} {
		require.Equal(t, want, toConfirm(mode, criteria), mode)
		require.Zero(t, toConfirm(mode, nil), "no gate looked at them, so nobody knows a number")
		require.Zero(t, toConfirm(mode, &Criteria{}))
	}
	require.Equal(t, backlog.Manual, Change{}.mode(), "a person approves every change today")
}

// TestCriteriaStored: the evidence keeps what the gate found.
func TestCriteriaStored(t *testing.T) {
	before := Evidence{Criteria: &Criteria{Criteria: []Criterion{{
		Criterion: rule.Criterion{Number: 1, Text: "Totals are right", Why: "w", Tests: []rule.NamedTest{{File: "a_test.go", Name: "TestA", Result: rule.TestPassed}}},
		Review:    &Judgement{Explanation: "It checks nothing"},
	}}, Unknown: []int{7}}}
	data, err := json.Marshal(before)
	require.NoError(t, err)
	var after Evidence
	require.NoError(t, json.Unmarshal(data, &after))
	require.Equal(t, before, after)
}
