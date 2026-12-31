package backlog

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestForesee(t *testing.T) {
	for text, want := range map[string]string{
		"Change .github/workflows/ci.yml.":                     ".github/workflows/ci.yml",
		"See ./web/vitest.config.ts, it is slow":               "web/vitest.config.ts",
		"(/AGENTS.md)":                                         "AGENTS.md",
		"pulls Quay.io/thing":                                  "quay.io",
		"The sum in internal/totals/sum.go is wrong":           "",
		"https://github.com/acme/x/blob/main/.github/a.yml":    "",
		"the codeowners said so, and the agents too":           "",
		"docs/design/.github/x is only a text about something": "",
	} {
		found := foresee("acme/market-radar", "MR-1", "t", text, nil)
		if want == "" {
			require.Empty(t, found, text)
			continue
		}
		require.Len(t, found, 1, text)
		require.Contains(t, found[0].Question, " "+want, text)
		require.True(t, found[0].NotWidening)
	}
	require.Empty(t, foresee("a/b", "MR-1", "t", "A package from nuget.org or https://api.nuget.org/v3/index.json", nil), "the package mirror has them")
	require.Contains(t, foresee("a/b", "MR-1", "t", "ghcr.io", nil)[0].Reason, "Go, npm, Python and NuGet")
	require.Len(t, foresee("a/b", "MR-1", ".envrc", "a/.envrc .envrc", []Criterion{{Text: ".envrc"}}), 2, "each once")
	require.Len(t, foresee("a/b", "MR-1", "t", strings.Join([]string{"1/.envrc", "2/.envrc", "3/.envrc", "4/.envrc", "5/.envrc", "6/.envrc"}, " "), nil), mostForeseen)
	require.Len(t, foresee("mstarch-dk/tada", "TASK-1", "t", "internal/gates/gates.go", nil), 1, "tada protects more of itself")
}
