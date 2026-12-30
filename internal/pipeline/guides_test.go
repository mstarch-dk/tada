package pipeline

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/definition"
	"tada/internal/sandbox"
)

// files is a sandbox that keeps what a command writes, by the last arguments.
type files struct {
	sandbox.Provider
	written map[string]string
	code    int
}

func (f files) Exec(_ context.Context, _ string, c sandbox.Command) (int, error) {
	content, err := io.ReadAll(c.Stdin)
	f.written[c.Args[3]+"/"+c.Args[4]+".md"] = string(content)
	return f.code, err
}

// TestGuides: each guide that the task names is in the sandbox, for every type of
// work of the pipeline. The agent for bug fixes has none, and its task stays.
func TestGuides(t *testing.T) {
	set := shipped(t)
	guides := set.GuidesOf(set.Agents["worker"])
	require.Equal(t, set.Pipelines["work"].TaskTypes, set.Agents["worker"].Guides)
	text := guidesText(guides)
	box := files{written: map[string]string{}}
	require.NoError(t, putGuides(t.Context(), box, "id", guides))
	require.Len(t, box.written, 4)
	for _, g := range guides {
		name := "/workspace/guides/" + g.Name + ".md"
		require.Contains(t, text, "- "+name+": if "+g.ReadWhen+"\n")
		require.Equal(t, g.Text, box.written[name])
	}
	require.Empty(t, guidesText(set.GuidesOf(set.Agents["implementer"])))
	require.NoError(t, putGuides(t.Context(), nil, "id", nil))
	box.code = 1
	require.ErrorContains(t, putGuides(t.Context(), box, "id", []definition.Guide{{Name: "a"}}), "the guide a: exit code 1")
}
