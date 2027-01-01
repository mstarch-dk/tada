package main

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

func TestPrintCapabilities(t *testing.T) {
	show := func(c *tadav1.GetCapabilitiesResponse) string {
		var b strings.Builder
		printCapabilities(&b, "acme/two", c)
		return b.String()
	}
	text := show(&tadav1.GetCapabilitiesResponse{
		Commit: strings.Repeat("a", 40), CountedAt: timestamppb.Now(), Files: 9,
		Languages: []*tadav1.LanguageCapabilities{
			{Name: "Quill", Files: 5, Endings: []string{".ql", ".qx"}, Capabilities: []*tadav1.Capability{
				{Title: "Changes of tests", Level: "by_file", Means: "It sees the file.", Work: "A person looks."},
				{Title: "New packages", Level: "full", Means: "It reads them."},
			}},
			{Name: "Ink", Files: 1},
		},
		Others: []*tadav1.FileEnding{{Ending: ".z\x1b", Files: 3}}, OthersMean: "Nobody knows these.",
		RequiredChecks: &tadav1.RequiredChecks{Compared: true, NotCovered: []*tadav1.RequiredCheck{{Name: "coverage", Missing: []string{"The minimum"}}}},
	})
	for _, want := range []string{
		"9 files of main at aaaaaaaaaaaa,", "\nQuill, files: 5 (.ql .qx)\n", "by file    It sees the file.\n", "For the work: A person looks.\n",
		"\nInk, files: 1 (only to name packages)\n", "Other files: .z<U+001B> 3\n  Nobody knows these.", "coverage. tada does not check: The minimum",
	} {
		require.Contains(t, text, want)
	}
	require.Equal(t, 1, strings.Count(text, "For the work"))

	// What is missing never looks as if all were well.
	text = show(&tadav1.GetCapabilitiesResponse{})
	require.Contains(t, text, "Nobody has counted the files yet")
	require.Contains(t, text, "no environment for this repository")
}
