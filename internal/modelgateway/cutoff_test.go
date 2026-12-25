package modelgateway

import "testing"

// cutOff is how each provider answers when the limit on tokens is reached while
// the model writes the second of two calls of tools.
var cutOff = map[string]string{
	"anthropic": cutMessage,
	"hetzner":   cutMessage,
	"mistral": `{"id":"i","model":"m","choices":[{"finish_reason":"length","message":{"content":"Two.","tool_calls":[
		{"id":"a","function":{"name":"terminal","arguments":"{\"command\":\"ls\"}"}},
		{"id":"b","function":{"name":"file_editor","arguments":"{\"command\":\"create\",\"file_te"}}]}}],"usage":{"prompt_tokens":1,"completion_tokens":7}}`,
}

const cutMessage = `{"id":"i","model":"m","stop_reason":"max_tokens","usage":{"input_tokens":1,"output_tokens":7},"content":[
	{"type":"text","text":"Two."},{"type":"tool_use","id":"a","name":"terminal","input":{"command":"ls"}},
	{"type":"tool_use","id":"b","name":"file_editor","input":{"command":"create"}}]}`

func TestCutOffCall(t *testing.T) {
	for name, target := range targets {
		if name == "stub-model" {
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
			cut := `,{"type":"tool_use","id":"b","name":"file_editor","input":{"command":"create"}}` // today, half a call
			if target.provider.Name == "mistral" {
				cut = "" // today, dropped without a word
			}
			sameJSON(t, answer, `{"id":"i","type":"message","role":"assistant","model":"m","stop_reason":"max_tokens","stop_sequence":null,
				"content":[{"type":"text","text":"Two."},{"type":"tool_use","id":"a","name":"terminal","input":{"command":"ls"}}`+cut+`],
				"usage":{"input_tokens":1,"cache_read_input_tokens":0,"cache_creation_input_tokens":0,"output_tokens":7}}`)
		})
	}
}
