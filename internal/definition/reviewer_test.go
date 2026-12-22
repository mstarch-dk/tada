package definition

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/require"

	"tada/definitions"
)

// withReviewer are the shipped definitions, with the shipped reviewer in the
// pipeline and a model for the implementer.
func withReviewer(t *testing.T, implementer, reviewer string) error {
	t.Helper()
	files := fstest.MapFS{}
	require.NoError(t, fs.WalkDir(definitions.Files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(definitions.Files, name)
		files[name] = &fstest.MapFile{Data: content}
		return err
	}))
	change := func(name, old, with string) {
		before := string(files[name].Data)
		require.Equal(t, 1, strings.Count(before, old), "%s: %s", name, old)
		files[name] = &fstest.MapFile{Data: []byte(strings.Replace(before, old, with, 1))}
	}
	if implementer != "" {
		change("agents/implementer.yaml", "{chosen_at_start: true}", "{primary: "+implementer+"}")
	}
	if reviewer != "" {
		change("agents/reviewer.yaml", "{primary: claude-sonnet-5-5}", "{primary: "+reviewer+"}")
	}
	change("pipelines/bugfix.yaml", "  - id: approve\n", "  - {id: review, kind: agent, agent: reviewer}\n  - id: approve\n")
	_, err := Load(files, Known)
	return err
}

// TestShippedReviewer: the reviewer that is shipped is refused in a pipeline
// whose implementer uses a model of its family, or could.
func TestShippedReviewer(t *testing.T) {
	require.NoError(t, withReviewer(t, "mistral-5-flash", ""))
	require.NoError(t, withReviewer(t, "zai-org/GLM-5.3", ""))
	require.ErrorContains(t, withReviewer(t, "claude-sonnet-5-5", ""), "claude-sonnet-5-5 and claude-sonnet-5-5 are both of the family claude")
	require.ErrorContains(t, withReviewer(t, "mistral-5-flash", "mistral-5-flash"), "both of the family mistral")
	require.ErrorContains(t, withReviewer(t, "", ""), "neither model can be chosen at the start")
}
