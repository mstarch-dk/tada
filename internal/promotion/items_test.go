package promotion

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestItemLines(t *testing.T) {
	require.Equal(t, []itemLine{{"MR-12", true}}, itemLines("Fix the total\r\n\r\nCompletes: MR-12\r\n"))
	require.Equal(t, []itemLine{{"MR-12", false}, {"TADA-29.5", true}}, itemLines("Item: MR-12\nCompletes: TADA-29.5  \nItem: MR-12"))
	require.Equal(t, []itemLine{{"MR-12", true}}, itemLines("Item: MR-12\nCompletes: MR-12"), "completing names it too")
	for _, text := range []string{
		"This Completes: MR-12", " Completes: MR-12", "completes: MR-12", "Completes MR-12", "Completes: mr-12", "Completes: MR-12, I think",
		"Completes: MR-12 MR-13", "> Completes: MR-12", "Completes: #12", "Completes: MR-", "Completes: MR-1234567890", "Completes:\nMR-12",
		"Completes: " + strings.Repeat("A", 60) + "-1", strings.Repeat("x", maxText) + "\nCompletes: MR-12",
	} {
		require.Empty(t, itemLines(text), "%.80q", text)
	}
	var many strings.Builder
	for i := range 3 * maxTargets {
		many.WriteString("Completes: MR-" + strings.Repeat("1", i%9+1) + "." + strings.Repeat("2", i/9+1) + "\n")
	}
	require.Len(t, itemLines(many.String()), maxTargets)
}

func TestPullAddress(t *testing.T) {
	require.Equal(t, "https://github.com/acme/one/pull/7", GitHub{API: "https://api.github.com", Git: "https://github.com"}.PullAddress("acme/one", 7))
	require.Equal(t, "http://forgejo/acme/one/pulls/7", GitHub{API: "http://forgejo/api/v1", Git: "http://forgejo"}.PullAddress("acme/one", 7))
}
