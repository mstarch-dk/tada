package main

import (
	"encoding/json"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// shownCommands are the commands in the code blocks of the instructions, without
// tada. They have only double quotation marks.
func shownCommands() (found [][]string) {
	for i, block := range strings.Split(instructions, "```") {
		if i%2 == 0 {
			continue
		}
		for line := range strings.SplitSeq(block, "\n") {
			if !strings.HasPrefix(line, "tada ") {
				continue
			}
			var args []string
			for j, part := range strings.Split(line, `"`) {
				if j%2 == 1 {
					args = append(args, part)
				} else {
					args = append(args, strings.Fields(part)...)
				}
			}
			found = append(found, args[1:])
		}
	}
	return found
}

// TestInstructions: every command for items is named, so an assistant learns
// about it. TestInstructionsWork runs them.
func TestInstructions(t *testing.T) {
	require.Contains(t, instructions, "tada (Think, Architect, Develop, Assure)")
	for _, name := range []string{"list", "search", "flow", "view", "create", "edit", "take", "ask", "answer", "comment", "archive"} {
		require.Contains(t, instructions, "tada item "+name)
	}
	for _, part := range []string{"## Find work", "## Create work", "## Do work", "## Finish work"} {
		require.Contains(t, instructions, part)
	}
}

func TestRepositoryOf(t *testing.T) {
	for address, want := range map[string]string{
		"git@github.com:acme/radar.git\n": "acme/radar", "https://github.com/acme/radar": "acme/radar", "https://github.com/acme/radar/": "acme/radar",
		"ssh://git@forgejo:2222/acme/radar.git": "acme/radar", "": "", "/home/me/radar": "me/radar", "../radar": "", "radar": "",
	} {
		require.Equal(t, want, repositoryOf(address), address)
	}
}

// TestJSON: what a person would not see is escaped, so the terminal does not act
// on it and the reader still gets the text unchanged.
func TestJSON(t *testing.T) {
	var out strings.Builder
	before := stdout
	stdout = terminal{&out}
	defer func() { stdout = before }()
	title := "a\u202eb\x1b[2J\u009b \U000E0041 Grüße 🎉 \"\\"
	require.NoError(t, printJSON("item-list", &tadav1.ListItemsResponse{Items: []*tadav1.BacklogItem{{Title: title}}}))
	require.NotContains(t, out.String(), "<U+", "it does not depend on the filter of the terminal")
	require.Contains(t, out.String(), `\u202e`)
	require.Contains(t, out.String(), "Grüße 🎉")
	var answer struct {
		SchemaVersion int
		Kind          string
		Items         []struct {
			Title   string
			Blocked *bool
			Labels  []string
			TakenAt any
		}
	}
	require.NoError(t, json.Unmarshal([]byte(out.String()), &answer))
	require.Equal(t, 1, answer.SchemaVersion)
	require.Equal(t, "item-list", answer.Kind)
	require.Equal(t, title, answer.Items[0].Title)
	require.NotNil(t, answer.Items[0].Blocked)
	require.NotNil(t, answer.Items[0].Labels)

	out.Reset()
	require.NoError(t, printJSON("empty", &tadav1.EditMilestoneResponse{}))
	require.True(t, json.Valid([]byte(out.String())), out.String())
}

func TestHelpOfABacklogCommand(t *testing.T) {
	var out strings.Builder
	before := stderr
	stderr = terminal{&out}
	defer func() { stderr = before }()
	for _, help := range []string{"-h", "--help"} {
		out.Reset()
		require.NoError(t, run(t.Context(), []string{"item", "edit", help}))
		require.Contains(t, out.String(), "-append-notes")
	}
	stderr = io.Discard
	require.Error(t, run(t.Context(), []string{"item", "view"}))
	require.Error(t, run(t.Context(), []string{"item", "view", "MR-1", "MR-2"}))
}
