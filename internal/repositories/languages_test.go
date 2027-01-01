package repositories

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/language"
	"tada/internal/language/languages"
	"tada/internal/language/present"
)

// The levels come from the providers of this version, and not from what was stored.
func TestCapabilities(t *testing.T) {
	last := languages.All[len(languages.All)-1] // only recognised
	answer := capabilities(present.Files{
		All:       9,
		Languages: []present.Language{{Name: languages.All[0].Name, Files: 5}, {Name: last.Name, Files: 2}, {Name: "Gone", Files: 1}},
		Others:    []present.Ending{{Ending: ".zig", Files: 1}},
	})
	require.Len(t, answer.Languages, 2, "a provider that this version does not have")
	require.Equal(t, language.Unknown, answer.OthersMean)
	for i, p := range []*language.Provider{languages.All[0], last} {
		require.Len(t, answer.Languages[i].Capabilities, len(p.Capabilities()))
		for j, c := range p.Capabilities() {
			got := answer.Languages[i].Capabilities[j]
			require.Equal(t, []string{string(c.Ability), c.Title, string(c.Level), c.Means, c.Work}, []string{got.Ability, got.Title, got.Level, got.Means, got.Work})
		}
	}
	require.Empty(t, answer.Languages[0].Capabilities[1].Work)
	require.Contains(t, strings.ToLower(answer.Languages[1].Capabilities[1].Work), "waits for a person")
	require.Empty(t, capabilities(present.Files{}).OthersMean)
}
