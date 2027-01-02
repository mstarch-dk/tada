package producthost

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// all says the same about each ability.
func all(state State) (c Conditions) {
	for _, a := range abilities {
		c.Findings = append(c.Findings, Finding{Ability: a.Ability, State: state})
	}
	return c
}

// TestJudge: criterion 5 of TASK-68.4. A made-up provider without an ability leads to
// a refusal or to a visible "not checked", and never to green.
func TestJudge(t *testing.T) {
	require.Equal(t, Verdict{}, all(Met).Judge())

	nothing := Conditions{}.Judge()
	require.Len(t, nothing.Refused, 3)
	require.Len(t, nothing.Approval, 4)
	require.Len(t, nothing.Shown, 3)
	require.Equal(t, nothing, all(Unseen).Judge())
	require.Equal(t, nothing, all("a state that nobody knows").Judge())

	for i, a := range abilities {
		without := all(Met)
		without.Findings = append(without.Findings[:i:i], without.Findings[i+1:]...)
		missing := all(Met)
		missing.Findings[i].State = Missing
		for name, c := range map[string]Conditions{"not reported": without, "missing": missing} {
			v := c.Judge()
			require.Equal(t, 1, len(v.Refused)+len(v.Approval)+len(v.Shown), "%s: %s", a.Ability, name)
			require.Equal(t, a.need == refuses, len(v.Refused) == 1, "%s: %s", a.Ability, name)
			require.Equal(t, a.need == approval, len(v.Approval) == 1, "%s: %s", a.Ability, name)
			if text := strings.Join(append(append(v.Refused, v.Approval...), v.Shown...), ""); name == "not reported" {
				require.Regexp(t, "^(not checked|tada cannot see)", text)
			}
		}
	}

	// One bad answer is enough, whatever the others say, and its own words count.
	c := all(Met)
	c.Findings = append(c.Findings, Finding{NoMerge, Missing, "it is an administrator"}, Finding{NoPush, Missing, "it is an administrator"})
	require.Equal(t, Verdict{Refused: []string{"it is an administrator"}}, c.Judge())

	// Only for development: no minimum, and always an approval.
	c = all(Missing)
	c.NoProduct = "a toy"
	require.Empty(t, c.Judge().Refused)
	require.Equal(t, "a toy", c.Judge().Approval[0])
}
