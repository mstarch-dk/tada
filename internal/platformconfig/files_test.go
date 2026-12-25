package platformconfig

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/definitions"
	"tada/internal/agentrun"
)

// TestShipped: the definitions in this repository can be a version, and the
// hash is the one that a person gets with sha256sum.
func TestShipped(t *testing.T) {
	files, err := Read(definitions.Files)
	require.NoError(t, err)
	set, err := files.Load()
	require.NoError(t, err)

	const script = `find agents gates guides pipelines prompts -type f | LC_ALL=C sort | xargs sha256sum | sha256sum`
	command := exec.CommandContext(t.Context(), "sh", "-c", script)
	command.Dir = "../../definitions"
	want, err := command.Output()
	require.NoError(t, err)
	require.Equal(t, strings.Fields(string(want))[0], files.SHA256())

	used, err := files.Used(set, "bugfix")
	require.NoError(t, err)
	require.Contains(t, used, agentrun.Definition{Kind: "pipeline", Name: "bugfix", SHA256: hash(files["pipelines/bugfix.yaml"])})
	require.Contains(t, used, agentrun.Definition{Kind: "agent", Name: "implementer", SHA256: hash(files["agents/implementer.yaml"])})
	require.Contains(t, used, agentrun.Definition{Kind: "prompt", Name: "implementer", SHA256: hash(files["prompts/implementer.yaml"])})
	require.Contains(t, used, agentrun.Definition{Kind: "gate", Name: "tests", SHA256: hash(files["gates/tests.yaml"])})
	work, err := files.Used(set, "work")
	require.NoError(t, err)
	for _, guide := range set.Agents["worker"].Guides {
		require.Contains(t, work, agentrun.Definition{Kind: "guide", Name: guide, SHA256: hash(files["guides/"+guide+".yaml"])})
	}
	_, err = files.Used(set, "other")
	require.Error(t, err)
}
