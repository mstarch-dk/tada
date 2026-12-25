package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRunFlags: what a person writes behind a command reaches the run, also the
// flags that are not a setting.
func TestRunFlags(t *testing.T) {
	for _, name := range []string{"run", "start"} {
		f := newRunFlags(name, false)
		require.NoError(t, f.parse([]string{
			"--pipeline", "work", "--type", "refactoring", "--wait", "plan", "--script", "one", "--script", "reviewer=two",
			"--executor", "reviewer=fake:three", "--model", "reviewer=four", "item",
		}, 1, ""))
		require.Equal(t, []string{"work", "refactoring", "plan"}, []string{f.settings.Pipeline, f.work, f.waits})
		require.Equal(t, "one", f.settings.FakeScript)
		require.Equal(t, map[string]string{"reviewer": "two"}, f.settings.FakeScripts)
		require.Equal(t, "openhands", f.settings.Executor)
		require.Equal(t, map[string]string{"reviewer": "fake:three"}, f.settings.Executors)
		require.Equal(t, map[string]string{"reviewer": "four"}, f.settings.Models)
	}
}
