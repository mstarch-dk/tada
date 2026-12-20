package openhands

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/executor"
)

// The whole executor is tested with the real server: make agentrun-test.

func TestSupports(t *testing.T) {
	e := New(nil)
	assert.True(t, e.Supports("claude-sonnet-5-5"))
	assert.False(t, e.Supports("claude-sonnet-4"))
	assert.False(t, e.Supports(""))
}

func TestTranslate(t *testing.T) {
	at := time.Date(2026, 12, 20, 10, 0, 0, 500_000_000, time.UTC)
	for name, test := range map[string]struct {
		event string
		want  executor.Event
	}{
		"person": {`{"kind":"MessageEvent","source":"user","llm_message":{"content":[{"text":"a"},{"text":"b"}]}}`, executor.Event{Type: executor.Message, Text: "a\nb"}},
		"agent":  {`{"kind":"MessageEvent","source":"agent","llm_message":{"content":[{"text":"a"}]}}`, executor.Event{Type: executor.Answer, Text: "a"}},
		"finish": {`{"kind":"ActionEvent","tool_name":"finish","tool_call_id":"1","action":{"kind":"FinishAction","message":"done"}}`, executor.Event{Type: executor.Answer, Text: "done"}},
		"call": {
			`{"kind":"ActionEvent","tool_name":"terminal","tool_call_id":"1","action":{"kind":"TerminalAction"},"tool_call":{"arguments":"{}"}}`,
			executor.Event{Type: executor.ToolCall, Tool: "terminal", Call: "1", Text: "{}"},
		},
		"result": {
			`{"kind":"ObservationEvent","tool_name":"terminal","tool_call_id":"1","observation":{"content":[{"text":"no"}],"exit_code":2}}`,
			executor.Event{Type: executor.ToolResult, Tool: "terminal", Call: "1", Text: "no", Failed: true},
		},
		"problem": {`{"kind":"ConversationErrorEvent","code":"X","detail":"y"}`, executor.Event{Type: executor.Problem, Text: "X: y"}},
	} {
		for _, stamp := range []string{"2026-12-20T10:00:00.500000", "2026-12-20T10:00:00.5Z", "2026-12-20T10:00:00.5+00:00"} {
			var i event
			require.NoError(t, json.Unmarshal([]byte(test.event), &i))
			i.Timestamp = stamp
			test.want.Time = at
			got, ok := i.translate()
			assert.True(t, ok, name)
			assert.Equal(t, test.want, got, name)
		}
	}
	_, ok := event{Kind: "ConversationStateUpdateEvent"}.translate()
	assert.False(t, ok)
}
