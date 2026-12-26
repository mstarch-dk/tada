package modelgateway

import (
	"encoding/json"
	"strings"
	"testing"
)

// cutOff is how each provider answers when the limit on tokens is reached while
// the model writes the second of two calls of tools.
var cutOff = map[string]string{
	"anthropic": cutMessage,
	"hetzner":   cutMessage,
	"mistral": `{"id":"i","model":"m","choices":[{"finish_reason":"length","message":{"content":"Two.","tool_calls":[
		{"id":"a","function":{"name":"terminal","arguments":"{\"command\":\"ls\"}"}},
		{"id":"b","function":{"name":"file_editor","arguments":"{\"command\":\"create\",\"file_te"}}]}}],"usage":{"prompt_tokens":1,"completion_tokens":7}}`,
	"openscale": `{"id":"i","model":"m","choices":[{"finish_reason":"length","message":{"content":"Two.","tool_calls":[
		{"id":"a","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"ls\"}"}},
		{"id":"b","type":"function","function":{"name":"file_editor","arguments":"{\"command\":\"create\",\"file_te"}}]}}],"usage":{"prompt_tokens":1,"completion_tokens":7}}`,
}

const cutMessage = `{"id":"i","model":"m","stop_reason":"max_tokens","usage":{"input_tokens":1,"output_tokens":7},"content":[
	{"type":"text","text":"Two."},{"type":"tool_use","id":"a","name":"terminal","input":{"command":"ls"}},
	{"type":"tool_use","id":"b","name":"file_editor","input":{"command":"create"}}]}`

func TestCutOffCall(t *testing.T) {
	for name, target := range targets {
		if target.provider.Name == "stub" {
			continue // only in these tests
		}
		t.Run(name, func(t *testing.T) {
			body, known := cutOff[target.provider.Name]
			if !known {
				t.Fatalf("add to cutOff how %s answers", target.provider.Name)
			}
			g, p := &Gateway{}, prepared{provider: target.provider, route: target.model.Routes[0], key: "key"}
			answer, result, failure := g.receive(p, Result{}, []byte(body))
			if failure != nil || result.Stop != StopCutOff {
				t.Fatalf("%v, %+v", failure, result)
			}
			sameJSON(t, answer, `{"id":"i","type":"message","role":"assistant","model":"m","stop_reason":"max_tokens","stop_sequence":null,
				"content":[{"type":"text","text":"Two."},{"type":"tool_use","id":"a","name":"terminal","input":{"command":"ls"}},
					{"type":"tool_use","id":"b","name":"file_editor","input":`+string(cutOffInput)+`}],
				"usage":{"input_tokens":1,"cache_read_input_tokens":0,"cache_creation_input_tokens":0,"output_tokens":7}}`)
		})
	}
}

func TestCheckCalls(t *testing.T) {
	call := func(id, name, input string) Block {
		return Block{Type: blockToolUse, ID: id, Name: name, Input: json.RawMessage(input)}
	}
	cut := string(cutOffInput)
	for name, c := range map[string]struct {
		stop    string
		content []Block
		want    string // the inputs
	}{
		"complete":                 {"tool_use", []Block{call("a", "t", `{}`)}, `{}`},
		"broken, and not cut":      {"tool_use", []Block{call("a", "t", `{"x`)}, "error"},
		"text after the call":      {StopCutOff, []Block{call("a", "t", `{}`), {Type: blockText, Text: "And"}}, `{}`},
		"broken before the end":    {StopCutOff, []Block{call("a", "t", `{"x`), {Type: blockText, Text: "And"}}, cut},
		"nothing of the input yet": {StopCutOff, []Block{call("a", "t", ``)}, cut},
		"not even a name":          {StopCutOff, []Block{call("", "", ``)}, cut},
		"only text":                {StopCutOff, []Block{{Type: blockText, Text: "And"}}, ""},
		"nothing":                  {StopCutOff, nil, ""},
	} {
		answer := Answer{ID: "i", StopReason: c.stop, Content: c.content}
		got := ""
		if err := answer.checkCalls(); err != nil {
			got = "error"
		}
		for _, b := range answer.Content {
			if got != "error" && b.Type == blockToolUse {
				got += string(b.Input)
				if b.ID == "" || b.Name == "" {
					t.Errorf("%s: an agent cannot answer %+v", name, b)
				}
			}
		}
		if got != c.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	answer, err := decodeMessages([]byte(strings.Replace(cutMessage, "max_tokens", "model_context_window_exceeded", 1)))
	if err != nil || answer.StopReason != StopCutOff {
		t.Errorf("%+v, %v", answer, err)
	}
}
