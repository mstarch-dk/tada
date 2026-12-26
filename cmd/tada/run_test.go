package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRunFlags: what a person writes behind a command reaches the run, also the
// flags that are not a setting.
func TestRunFlags(t *testing.T) {
	for _, name := range []string{"run", "start"} {
		for given, want := range map[string]string{"": "work", "work": "work", "bug": "bugfix", "bugfix": "bugfix"} {
			f, args := newRunFlags(name, false), []string{"item"}
			if given != "" {
				args = []string{"--pipeline", given, "item"}
			}
			require.NoError(t, f.parse(args, 1, ""))
			require.Equal(t, want, f.settings.Pipeline)
		}
		f := newRunFlags(name, false)
		require.NoError(t, f.parse([]string{
			"--pipeline", "work", "--type", "refactoring", "--work-mode", "plan", "--script", "one", "--script", "reviewer=two",
			"--executor", "reviewer=fake:three", "--model", "reviewer=four", "item",
		}, 1, ""))
		require.Equal(t, []string{"work", "refactoring", "plan"}, []string{f.settings.Pipeline, f.work, f.mode})
		require.Equal(t, "one", f.settings.FakeScript)
		require.Equal(t, map[string]string{"reviewer": "two"}, f.settings.FakeScripts)
		require.Equal(t, "openhands", f.settings.Executor)
		require.Equal(t, map[string]string{"reviewer": "fake:three"}, f.settings.Executors)
		require.Equal(t, map[string]string{"reviewer": "four"}, f.settings.Models)
	}
}
