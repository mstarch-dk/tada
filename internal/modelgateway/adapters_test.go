package modelgateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// conversation has everything that an agent sends, with the thinking that some
// models leave empty.
const conversation = `"max_tokens":9,"stop_sequences":["END"],"output_config":{"effort":"high"},
	"system":[{"type":"text","text":"Be <brief>.","cache_control":{"type":"ephemeral"}}],
	"tools":[{"name":"terminal","description":"Run","input_schema":{"type":"object","properties":{"a":{"$ref":"#/x"}},"maximum":12345678901234567890},"cache_control":{"type":"ephemeral"}}],
	"tool_choice":{"type":"auto"},
	"messages":[
		{"role":"user","content":[{"type":"text","text":"Fix it"}]},
		{"role":"assistant","content":[
			{"type":"thinking","thinking":"THOUGHT","signature":"s"},
			{"type":"text","text":"I look."},
			{"type":"tool_use","id":"a","name":"terminal","input":{"command":"ls \"x\""}},
			{"type":"tool_use","id":"b","name":"editor","input":{}}]},
		{"role":"user","content":[
			{"type":"text","text":"Go on."},
			{"type":"tool_result","tool_use_id":"a","content":[{"type":"text","text":"one"},{"type":"text","text":"two"}]},
			{"type":"tool_result","tool_use_id":"b","content":[{"type":"text","text":"bad"}],"is_error":true}]}
	]}`

func encodeFor(t *testing.T, model, body string) ([]byte, error) {
	t.Helper()
	req, err := parseRequest([]byte(`{"model":"` + model + `",` + body))
	if err != nil {
		t.Fatal(err)
	}
	out, err := targets[model].provider.Encode(req, "run")
	if err != nil {
		return nil, err
	}
	return encode(out)
}

// What has no translation arrives unchanged.
func TestEncodeMessages(t *testing.T) {
	body := strings.Replace(conversation, "THOUGHT", "", 1) // must stay as an empty field
	got, err := encodeFor(t, sonnet, body)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, `{"model":"`+sonnet+`",`+body)
	if !strings.Contains(string(got), "12345678901234567890") || !strings.Contains(string(got), "Be <brief>.") {
		t.Errorf("changed on the way: %s", got)
	}
}

func TestToMistral(t *testing.T) {
	got, err := encodeFor(t, flash, conversation)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, `{
		"model":"mistral-5-flash","max_tokens":9,"stop":["END"],"temperature":1,"top_p":1,"reasoning_effort":"high","prompt_cache_key":"run",
		"tools":[{"type":"function","function":{"name":"terminal","description":"Run","parameters":{"type":"object","properties":{"a":{"$ref":"#/x"}},"maximum":12345678901234567890}}}],
		"tool_choice":"auto",
		"messages":[
			{"role":"system","content":"Be <brief>."},
			{"role":"user","content":"Fix it"},
			{"role":"assistant","content":[
				{"type":"thinking","thinking":[{"type":"text","text":"THOUGHT"}]},
				{"type":"text","text":"I look."}],
			 "tool_calls":[
				{"id":"a","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"ls \\\"x\\\"\"}"}},
				{"id":"b","type":"function","function":{"name":"editor","arguments":"{}"}}]},
			{"role":"tool","tool_call_id":"a","name":"terminal","content":"one\ntwo"},
			{"role":"tool","tool_call_id":"b","name":"editor","content":"Error: bad"},
			{"role":"user","content":"Go on."}
		]}`)

	const end = `"max_tokens":9,"messages":[{"role":"user","content":"a"}]}`
	for name, body := range map[string]string{
		"thinking":            `"thinking":{"type":"adaptive"},` + end,
		"top_k":               `"top_k":3,` + end,
		"unknown tool choice": `"tool_choice":{"type":"new"},` + end,
		"redacted thinking":   `"max_tokens":9,"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":"a"}]}]}`,
	} {
		if out, err := encodeFor(t, flash, body); err == nil {
			t.Errorf("%s: accepted as %s", name, out)
		}
	}
}

func TestFromMistral(t *testing.T) {
	const tokens = `"usage":{"prompt_tokens":100,"completion_tokens":7,"prompt_tokens_details":{"cached_tokens":64}}`
	const used = `"usage":{"input_tokens":36,"cache_read_input_tokens":64,"cache_creation_input_tokens":0,"output_tokens":7}`
	for name, c := range map[string]struct{ message, reason, content, stop string }{
		"thinking and two calls": {
			`{"content":[{"type":"thinking","thinking":[{"type":"text","text":"a"},{"type":"text","text":"b"}]},{"type":"text","text":"Both."}],
			  "tool_calls":[{"id":"x","function":{"name":"terminal","arguments":"{\"command\":\"ls\"}"}},{"id":"y","function":{"name":"editor","arguments":{"path":"p"}}}]}`,
			"tool_calls",
			`[{"type":"thinking","thinking":"ab","signature":"mistral"},{"type":"text","text":"Both."},
			  {"type":"tool_use","id":"x","name":"terminal","input":{"command":"ls"}},{"type":"tool_use","id":"y","name":"editor","input":{"path":"p"}}]`,
			"tool_use",
		},
		"plain text": {`{"content":"Done.","tool_calls":null}`, "stop", `[{"type":"text","text":"Done."}]`, "end_turn"},
		"nothing":    {`{"content":null}`, "stop", `[]`, "end_turn"},
		"cut off":    {`{"content":"I will"}`, "length", `[{"type":"text","text":"I will"}]`, "max_tokens"},
	} {
		t.Run(name, func(t *testing.T) {
			answer, err := fromMistral([]byte(`{"id":"i","model":"m","choices":[{"message":` + c.message + `,"finish_reason":"` + c.reason + `"}],` + tokens + `}`))
			if err != nil {
				t.Fatal(err)
			}
			got, err := encode(answer)
			if err != nil {
				t.Fatal(err)
			}
			sameJSON(t, got, `{"id":"i","type":"message","role":"assistant","model":"m","stop_sequence":null,"content":`+c.content+`,"stop_reason":"`+c.stop+`",`+used+`}`)
		})
	}
	// Unusable, but the tokens must still be counted.
	for name, choice := range map[string]string{
		"unknown content":  `{"message":{"content":[{"type":"image_url"}]},"finish_reason":"stop"}`,
		"unknown end":      `{"message":{"content":"a"},"finish_reason":"error"}`,
		"broken arguments": `{"message":{"tool_calls":[{"id":"x","function":{"name":"t","arguments":"{"}}]},"finish_reason":"tool_calls"}`,
	} {
		answer, err := fromMistral([]byte(`{"choices":[` + choice + `],` + tokens + `}`))
		if err == nil {
			err = answer.checkCalls()
		}
		if err == nil || answer.Usage == nil || answer.Usage.Output != 7 {
			t.Errorf("%s: %+v, %v", name, answer, err)
		}
	}
}

func TestToOpenScale(t *testing.T) {
	got, err := encodeFor(t, deepseek, conversation)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, `{
		"model":"deepseek/deepseek-v4.1-flash","max_completion_tokens":9,"stop":["END"],"reasoning_effort":"high",
		"tools":[{"type":"function","function":{"name":"terminal","description":"Run","parameters":{"type":"object","properties":{"a":{"$ref":"#/x"}},"maximum":12345678901234567890}}}],
		"tool_choice":"auto",
		"messages":[
			{"role":"system","content":"Be <brief>."},
			{"role":"user","content":"Fix it"},
			{"role":"assistant","content":"I look.","reasoning_content":"THOUGHT",
			 "tool_calls":[
				{"id":"a","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"ls \\\"x\\\"\"}"}},
				{"id":"b","type":"function","function":{"name":"editor","arguments":"{}"}}]},
			{"role":"tool","tool_call_id":"a","content":"one\ntwo"},
			{"role":"tool","tool_call_id":"b","content":"Error: bad"},
			{"role":"user","content":"Go on."}
		]}`)

	const end = `"max_tokens":9,"messages":[{"role":"user","content":"a"}]}`
	got, err = encodeFor(t, deepseek, `"tool_choice":{"type":"any"},"temperature":0,"top_p":0.5,`+end)
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, `{"model":"deepseek/deepseek-v4.1-flash","max_completion_tokens":9,"tool_choice":"required","temperature":0,"top_p":0.5,
		"messages":[{"role":"user","content":"a"}]}`)

	for name, body := range map[string]string{
		"thinking":            `"thinking":{"type":"adaptive"},` + end,
		"top_k":               `"top_k":3,` + end,
		"unknown tool choice": `"tool_choice":{"type":"new"},` + end,
		"one call at a time":  `"tool_choice":{"type":"auto","disable_parallel_tool_use":true},` + end,
		"redacted thinking":   `"max_tokens":9,"messages":[{"role":"assistant","content":[{"type":"redacted_thinking","data":"a"}]}]}`,
	} {
		if out, err := encodeFor(t, deepseek, body); err == nil {
			t.Errorf("%s: accepted as %s", name, out)
		}
	}
}

func TestFromOpenScale(t *testing.T) {
	const tokens = `"usage":{"prompt_tokens":100,"completion_tokens":7,"total_tokens":107,"prompt_tokens_details":{"cached_tokens":64},"completion_tokens_details":{"reasoning_tokens":5}}`
	const used = `"usage":{"input_tokens":36,"cache_read_input_tokens":64,"cache_creation_input_tokens":0,"output_tokens":7}`
	for name, c := range map[string]struct{ message, reason, content, stop string }{
		"thinking and two calls": {
			`{"role":"assistant","content":"Both.","reasoning_content":"ab",
			  "tool_calls":[{"id":"x","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"ls\"}"}},{"id":"y","type":"function","function":{"name":"editor","arguments":"{}"}}]}`,
			"tool_calls",
			`[{"type":"thinking","thinking":"ab","signature":"openscale"},{"type":"text","text":"Both."},
			  {"type":"tool_use","id":"x","name":"terminal","input":{"command":"ls"}},{"type":"tool_use","id":"y","name":"editor","input":{}}]`,
			"tool_use",
		},
		"plain text":                   {`{"content":"Done.","reasoning_content":null}`, "stop", `[{"type":"text","text":"Done."}]`, "end_turn"},
		"nothing":                      {`{"content":null}`, "stop", `[]`, "end_turn"},
		"cut off while it is thinking": {`{"content":"","reasoning_content":"I"}`, "length", `[{"type":"thinking","thinking":"I","signature":"openscale"}]`, "max_tokens"},
	} {
		t.Run(name, func(t *testing.T) {
			answer, err := fromOpenScale([]byte(`{"id":"i","model":"m","service_tier":"default","choices":[{"index":0,"message":` + c.message + `,"finish_reason":"` + c.reason + `"}],` + tokens + `}`))
			if err != nil {
				t.Fatal(err)
			}
			got, err := encode(answer)
			if err != nil {
				t.Fatal(err)
			}
			sameJSON(t, got, `{"id":"i","type":"message","role":"assistant","model":"m","stop_sequence":null,"content":`+c.content+`,"stop_reason":"`+c.stop+`",`+used+`}`)
		})
	}
	// Unusable, but the tokens must still be counted.
	for name, choice := range map[string]string{
		"filtered":         `{"message":{"content":"a"},"finish_reason":"content_filter"}`,
		"broken arguments": `{"message":{"tool_calls":[{"id":"x","function":{"name":"t","arguments":"{"}}]},"finish_reason":"tool_calls"}`,
	} {
		answer, err := fromOpenScale([]byte(`{"choices":[` + choice + `],` + tokens + `}`))
		if err == nil {
			err = answer.checkCalls()
		}
		if err == nil || answer.Usage == nil || answer.Usage.Output != 7 {
			t.Errorf("%s: %+v, %v", name, answer, err)
		}
	}
}

// TestSameRun lets one small agent do the same work with each provider. Only
// the name of the model differs. The stand-ins check, in the format of their
// provider, that the earlier thinking and the results of the tools come back.
func TestSameRun(t *testing.T) {
	var runs []string
	for _, model := range []string{sonnet, glm, flash, deepseek} {
		b := newBench(t)
		b.answer = func(n int, _ *http.Request) (*http.Response, error) {
			body := string(b.sent[n-1].body)
			if n > 1 && (!strings.Contains(body, fmt.Sprintf("thought %d", n-1)) || !strings.Contains(body, fmt.Sprintf("result of step %d", n-1))) {
				return respond(http.StatusBadRequest, "something is missing")
			}
			return respond(http.StatusOK, scripted(model, n))
		}
		messages := []any{map[string]any{"role": "user", "content": "Do it"}}
		var log []string
		for step := 1; step < 10; step++ {
			body, err := json.Marshal(map[string]any{"model": model, "max_tokens": 100, "messages": messages,
				"tools": []any{map[string]any{"name": "terminal", "input_schema": map[string]any{"type": "object"}}}})
			if err != nil {
				t.Fatal(err)
			}
			w := b.call(t, string(body))
			var answer struct {
				Content    []map[string]any `json:"content"`
				StopReason string           `json:"stop_reason"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || w.Code != http.StatusOK {
				t.Fatalf("%s, step %d: status %d: %s", model, step, w.Code, w.Body)
			}
			var results []any
			for _, block := range answer.Content {
				if block["type"] == "tool_use" {
					log = append(log, fmt.Sprint(block["name"], block["input"]))
					results = append(results, map[string]any{"type": "tool_result", "tool_use_id": block["id"], "content": fmt.Sprintf("result of step %d", step)})
				}
			}
			log = append(log, answer.StopReason)
			if len(results) == 0 {
				break
			}
			messages = append(messages, map[string]any{"role": "assistant", "content": answer.Content}, map[string]any{"role": "user", "content": results})
		}
		runs = append(runs, strings.Join(log, "; "))
	}
	if want := "terminalmap[command:step 1]; tool_use; terminalmap[command:step 2]; tool_use; end_turn"; runs[0] != want || runs[1] != want || runs[2] != want || runs[3] != want {
		t.Errorf("the runs differ: %q", runs)
	}
}

// scripted is the answer of step n: two calls of a tool, then the end.
func scripted(model string, n int) string {
	last := n == 3
	if model == flash {
		if last {
			return `{"choices":[{"message":{"content":"Done."},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`
		}
		return fmt.Sprintf(`{"choices":[{"message":{"content":[{"type":"thinking","thinking":[{"type":"text","text":"thought %d"}]}],
			"tool_calls":[{"id":"call%d","function":{"name":"terminal","arguments":"{\"command\":\"step %d\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`, n, n, n)
	}
	if model == deepseek {
		if last {
			return `{"choices":[{"message":{"content":"Done."},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`
		}
		return fmt.Sprintf(`{"choices":[{"message":{"content":"","reasoning_content":"thought %d",
			"tool_calls":[{"id":"call%d","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"step %d\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`, n, n, n)
	}
	if last {
		return `{"content":[{"type":"text","text":"Done."}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`
	}
	return fmt.Sprintf(`{"content":[{"type":"thinking","thinking":"thought %d","signature":"s"},{"type":"tool_use","id":"call%d","name":"terminal","input":{"command":"step %d"}}],
		"stop_reason":"tool_use","usage":{"input_tokens":1,"output_tokens":1}}`, n, n, n)
}
