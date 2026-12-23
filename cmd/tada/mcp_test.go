package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// talk sends messages to the server and returns its answers.
func talk(t *testing.T, s mcpServer, messages ...string) (answers []map[string]any) {
	t.Helper()
	var out strings.Builder
	before := stdout
	stdout = terminal{&out}
	defer func() { stdout = before }()
	require.NoError(t, s.serve(t.Context(), strings.NewReader(strings.Join(messages, "\n")+"\n")))
	for line := range strings.Lines(out.String()) {
		var answer map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &answer), line)
		answers = append(answers, answer)
	}
	return answers
}

func TestMCPProtocol(t *testing.T) {
	answers := talk(t, mcpServer{},
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"x","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`, ``,
		`{"jsonrpc":"2.0","id":"a","method":"ping"}`, `not JSON`, `{"jsonrpc":"2.0","id":2,"method":"resources/list"}`)
	require.Len(t, answers, 4, "a notification gets no answer")
	result := answers[0]["result"].(map[string]any)
	require.Contains(t, result["capabilities"], "tools")
	require.Contains(t, result["instructions"], "tada (Think, Architect, Develop, Assure)")
	require.Equal(t, "a", answers[1]["id"])
	require.EqualValues(t, -32700, answers[2]["error"].(map[string]any)["code"])
	require.EqualValues(t, -32601, answers[3]["error"].(map[string]any)["code"])
}

// TestMCPTools: no tool is for what only a person does, and every field of an
// item can be changed with one of them, except those named here.
func TestMCPTools(t *testing.T) {
	list := talk(t, mcpServer{}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)[0]["result"].(map[string]any)["tools"].([]any)
	var names []string
	for _, tool := range list {
		names = append(names, tool.(map[string]any)["name"].(string))
		schema := tool.(map[string]any)["inputSchema"].(map[string]any)
		for _, needed := range schema["required"].([]any) {
			require.Contains(t, schema["properties"], needed)
		}
	}
	require.Equal(t, []string{
		"search_items", "read_item", "read_history", "read_flow", "create_item", "edit_item", "link_items", "take_item", "add_note", "raise_request",
	}, names, "a new tool needs a look at what a misled assistant could do with it (T32)")

	offered := map[string]bool{
		"stop_waiting_for": true,                    // only a person lets an item stop waiting
		"comments":         true, "questions": true, // add_note
	}
	for _, tool := range mcpTools {
		if slices.Contains([]string{"edit_item", "link_items"}, tool.name) {
			for _, a := range tool.arguments {
				offered[a.name] = true
			}
		}
	}
	of := (&tadav1.ItemChange{}).ProtoReflect().Descriptor().Fields()
	for i := range of.Len() {
		require.True(t, offered[string(of.Get(i).Name())], "%s: offer it in a tool, or name it here", of.Get(i).Name())
	}
}

// TestMCPNeedsAnAssistant: the session of a person is never used, and nothing is
// sent.
func TestMCPNeedsAnAssistant(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("TADA_API", "http://127.0.0.1:1")
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"read_flow"}}`
	text := func() string {
		result := talk(t, mcpServer{}, call)[0]["result"].(map[string]any)
		require.Equal(t, true, result["isError"])
		return result["content"].([]any)[0].(map[string]any)["text"].(string)
	}
	require.Contains(t, text(), "has no token")
	require.NoError(t, saveSession("the-session-of-a-person"))
	require.Contains(t, text(), "must not use it")

	// The two do not get mixed up when they are stored either.
	require.ErrorContains(t, storeAssistant(t.Context(), strings.NewReader("tada_assistant_x\n")), "tada logout")
	require.NoError(t, saveSession(""))
	require.ErrorContains(t, storeAssistant(t.Context(), strings.NewReader("the-session-of-a-person\n")), "not the token of an assistant")
	require.NoError(t, saveSession("tada_assistant_x"))
	for _, args := range [][]string{{"login"}, {"login", "--dev", "admin"}} {
		require.ErrorContains(t, run(t.Context(), args), "an assistant works on this account")
	}
}
