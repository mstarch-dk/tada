package overview

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestResultOf(t *testing.T) {
	report := []byte(`{"schema": 9, "results": ["odd", {"gate": "tests", "outcome": "passed"}, {"gate": "coverage", "outcome": "flaky", "new_field": {"a": [1]}}]}`)
	got, err := resultOf(report, "coverage")
	require.NoError(t, err)
	require.Equal(t, map[string]any{"gate": "coverage", "outcome": "flaky", "new_field": map[string]any{"a": []any{1.0}}}, got)
	_, err = resultOf(report, "build")
	require.ErrorContains(t, err, "no result of the gate build")
	got, err = resultOf([]byte(`{"gate": "build", "x": 1}`), "build")
	require.NoError(t, err)
	require.Equal(t, map[string]any{"gate": "build", "x": 1.0}, got)
	for _, bad := range []string{"", "[]", "no json"} {
		_, err = resultOf([]byte(bad), "build")
		require.Error(t, err, bad)
	}
}

func TestCut(t *testing.T) {
	short := map[string]any{"a": "x", "b": []any{1.0, true, nil}}
	c := cutter{left: maxAnswer}
	require.Equal(t, short, c.cut(short))
	require.False(t, c.did)

	// The end of an output is what a person needs.
	got := (&cutter{left: maxAnswer}).cut(strings.Repeat("a", maxText) + "the end").(string)
	require.True(t, strings.HasPrefix(got, "… a"))
	require.True(t, strings.HasSuffix(got, "the end"))

	many, names := []any{}, map[string]any{}
	for i := range maxList + 5 {
		many = append(many, float64(i))
		names[fmt.Sprintf("%04d", i)] = "passed"
	}
	c = cutter{left: maxAnswer}
	list := c.cut(many).([]any)
	require.Len(t, list, maxList+1)
	require.Equal(t, "… and 5 more", list[maxList])
	require.True(t, c.did)
	require.Equal(t, "and 5 more", (&cutter{left: maxAnswer}).cut(names).(map[string]any)["…"])

	// Whatever the form, the whole has a limit.
	var deep any = strings.Repeat("é", maxText)
	for range 3 {
		deep = []any{deep, deep, deep, deep, deep, deep, deep, deep}
	}
	c = cutter{left: maxAnswer}
	data, err := json.Marshal(c.cut(deep))
	require.NoError(t, err)
	require.True(t, c.did)
	require.Less(t, len(data), 3*maxAnswer)
}
