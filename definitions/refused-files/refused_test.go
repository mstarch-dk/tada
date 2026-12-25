package refusedfiles

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	for _, content := range []string{"R6: {paths: [x]}", "R7: {paths: [x]}", "R1: {}", "R1: {paths: ['']}", "R1: {lines: ['(']}", "R1: {files: [x]}"} {
		_, err := parse([]byte(content))
		require.Error(t, err, content)
	}
	pilot, err := For("market-radar")
	require.NoError(t, err)
	common, err := For("other")
	require.NoError(t, err)
	require.Greater(t, len(pilot["R1"].Expressions), len(common["R1"].Expressions))
	_, err = For("")
	require.NoError(t, err, "a repository without a name on GitHub")
}

func TestMessage(t *testing.T) {
	for id := range messages {
		require.NotContains(t, Message(id, "a.sql"), "{paths}")
		request := Message(id, "")
		require.NotContains(t, request, "Affected files", "nobody knows them yet")
		require.Regexp(t, `^tada did not take this task\. .*What you can do: .* Nothing was changed in your repository\.$`, request)
	}
	require.Contains(t, Message("R1", "a.sql"), "existing data. Affected files: a.sql. What")
}
