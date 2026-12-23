package main

import (
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGuideHasEveryCommand fails when docs/guide/commands.md leaves out a
// command. Add a row with what it does and the role that it needs.
func TestGuideHasEveryCommand(t *testing.T) {
	const page = "docs/guide/commands.md"
	guide, err := os.ReadFile("../../" + page)
	require.NoError(t, err)
	for _, c := range commands {
		// The name ends there: tada item is not tada item list.
		row := regexp.MustCompile("(?m)^\\| `tada " + regexp.QuoteMeta(c.name) + "(`| [<\\[-])")
		if !row.Match(guide) {
			t.Errorf("%s has no row for tada %s", page, c.name)
		}
	}
}
