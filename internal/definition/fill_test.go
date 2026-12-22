package definition

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFill(t *testing.T) {
	prompt := Prompt{Name: "p", Sections: []Section{{Text: "a {{work-item}} b"}, {When: Diff, Text: " c {{diff}}"}}}
	texts := map[Artifact]string{WorkItem: "{{diff}}"}
	text := func(name Artifact) (string, bool) { found, ok := texts[name]; return found, ok }

	filled, err := prompt.Fill(text)
	require.NoError(t, err)
	require.Equal(t, "a {{diff}} b", filled, "a text cannot have a place for another one")
	texts[Diff] = ""
	filled, err = prompt.Fill(text)
	require.NoError(t, err)
	require.Equal(t, "a {{diff}} b c ", filled, "an empty artifact exists")
	delete(texts, WorkItem)
	_, err = prompt.Fill(text)
	require.ErrorContains(t, err, "the prompt p needs work-item")
}
