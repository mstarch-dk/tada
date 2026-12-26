package definition

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestReadsElsewhere: what tada delivers today reads only what has a mark, and a
// tool without one, or an unknown one, is named.
func TestReadsElsewhere(t *testing.T) {
	set := &Set{Agents: map[string]Agent{"a": {Tools: []string{"backlog/read", "backlog/ask"}}, "b": {Tools: []string{"mail/read", "backlog/note"}}}}
	pipeline := func(agents ...string) (p Pipeline) {
		for _, name := range agents {
			p.Steps = append(p.Steps, Step{Kind: LoopUntil, Steps: []Step{{Kind: AgentStep, Agent: name}}})
		}
		return p
	}
	require.Empty(t, set.ReadsElsewhere(pipeline("a")))
	require.Equal(t, []string{"mail/read"}, set.ReadsElsewhere(pipeline("a", "b", "b")))
}
