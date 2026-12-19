package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func sameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(got, &a); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("%v: %s", err, want)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestToMistral(t *testing.T) {
	got, err := toMistral([]byte(`{
		"model":"m","max_tokens":9,"stream":false,"output_config":{"effort":"high"},"stop_sequences":["END"],
		"system":[{"type":"text","text":"Be brief.","cache_control":{"type":"ephemeral"}}],
		"tools":[{"name":"terminal","description":"Run","input_schema":{"type":"object"},"cache_control":{"type":"ephemeral"}}],
		"tool_choice":{"type":"auto"},
		"messages":[
			{"role":"user","content":"Fix it"},
			{"role":"assistant","content":[
				{"type":"thinking","thinking":"two calls","signature":"mistral"},
				{"type":"text","text":"I look."},
				{"type":"tool_use","id":"a","name":"terminal","input":{"command":"ls \"x\""}},
				{"type":"tool_use","id":"b","name":"editor","input":{}}]},
			{"role":"user","content":[
				{"type":"text","text":"Go on."},
				{"type":"tool_result","tool_use_id":"a","content":[{"type":"text","text":"one"},{"type":"text","text":"two"}]},
				{"type":"tool_result","tool_use_id":"b","content":"bad","is_error":true}]}
		]}`), "run")
	if err != nil {
		t.Fatal(err)
	}
	sameJSON(t, got, `{
		"model":"m","max_tokens":9,"stop":["END"],"temperature":1,"top_p":1,"reasoning_effort":"high","prompt_cache_key":"run",
		"tools":[{"type":"function","function":{"name":"terminal","description":"Run","parameters":{"type":"object"}}}],
		"tool_choice":"auto",
		"messages":[
			{"role":"system","content":"Be brief."},
			{"role":"user","content":"Fix it"},
			{"role":"assistant","content":[
				{"type":"thinking","thinking":[{"type":"text","text":"two calls"}]},
				{"type":"text","text":"I look."}],
			 "tool_calls":[
				{"id":"a","type":"function","function":{"name":"terminal","arguments":"{\"command\":\"ls \\\"x\\\"\"}"}},
				{"id":"b","type":"function","function":{"name":"editor","arguments":"{}"}}]},
			{"role":"tool","tool_call_id":"a","name":"terminal","content":"one\ntwo"},
			{"role":"tool","tool_call_id":"b","name":"editor","content":"Error: bad"},
			{"role":"user","content":"Go on."}
		]}`)
}

func TestToMistralRefuses(t *testing.T) {
	for name, body := range map[string]string{
		"unknown setting":          `{"model":"m","thinking":{"type":"enabled"}}`,
		"unknown output setting":   `{"model":"m","output_config":{"format":{}}}`,
		"unknown field in a block": `{"messages":[{"role":"user","content":[{"type":"text","text":"a","citations":[]}]}]}`,
		"image":                    `{"messages":[{"role":"user","content":[{"type":"image"}]}]}`,
		"image in a result":        `{"messages":[{"role":"user","content":[{"type":"tool_result","content":[{"type":"image"}]}]}]}`,
		"thinking of the user":     `{"messages":[{"role":"user","content":[{"type":"thinking","thinking":"a"}]}]}`,
		"unknown tool choice":      `{"tool_choice":{"type":"new"}}`,
	} {
		if out, err := toMistral([]byte(body), ""); err == nil {
			t.Errorf("%s: accepted as %s", name, out)
		}
	}
}

func TestFromMistral(t *testing.T) {
	const tokens = `"usage":{"prompt_tokens":100,"completion_tokens":7,"prompt_tokens_details":{"cached_tokens":64}}`
	const used = `"usage":{"input_tokens":36,"cache_read_input_tokens":64,"cache_creation_input_tokens":0,"output_tokens":7,"cache_creation":{"ephemeral_1h_input_tokens":0}}`
	for name, c := range map[string]struct{ message, reason, content, stop string }{
		"thinking and two calls": {
			`{"content":[{"type":"thinking","thinking":[{"type":"text","text":"a"},{"type":"text","text":"b"}]},{"type":"text","text":"Both."}],
			  "tool_calls":[{"id":"x","function":{"name":"terminal","arguments":"{\"command\":\"ls\"}"}},{"id":"y","function":{"name":"editor","arguments":{"path":"p"}}}]}`,
			"tool_calls",
			`[{"type":"thinking","thinking":"ab","signature":"mistral"},{"type":"text","text":"Both."},
			  {"type":"tool_use","id":"x","name":"terminal","input":{"command":"ls"}},{"type":"tool_use","id":"y","name":"editor","input":{"path":"p"}}]`,
			"tool_use",
		},
		"plain text":        {`{"content":"Done.","tool_calls":null}`, "stop", `[{"type":"text","text":"Done."}]`, "end_turn"},
		"nothing":           {`{"content":null}`, "stop", `[]`, "end_turn"},
		"cut off in a call": {`{"content":"","tool_calls":[{"id":"x","function":{"name":"terminal","arguments":"{\"comm"}}]}`, "length", `[]`, "max_tokens"},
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
		if err == nil || answer.Usage == nil || answer.Usage.OutputTokens != 7 {
			t.Errorf("%s: %+v, %v", name, answer, err)
		}
	}
}

func TestProxyMistral(t *testing.T) {
	var sent []byte
	answer := `{"choices":[{"message":{"content":"Hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer KEY" || r.Header.Get("anthropic-beta") != "" {
			t.Errorf("wrong request: %s %v", r.URL.Path, r.Header)
		}
		sent, _ = io.ReadAll(r.Body)
		_, _ = io.WriteString(w, answer)
	}))
	defer upstream.Close()
	m := models["fake-mistral"]
	m.Upstream = upstream.URL
	var calls bytes.Buffer
	p := &proxy{model: m, key: "KEY", token: "TOKEN", limit: 5, effort: "high", cacheKey: "run", client: upstream.Client(), log: &calls}
	send := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
		r.Header.Set("x-api-key", "TOKEN")
		r.Header.Set("anthropic-beta", "something")
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w
	}
	const body = `{"model":"fake-model","max_tokens":5,"messages":[{"role":"user","content":"Hi"}]}`
	w := send(body)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"stop_reason":"end_turn"`) || p.spent != 2 {
		t.Errorf("status %d, spent %v: %s", w.Code, p.spent, w.Body)
	}
	sameJSON(t, sent, `{"model":"fake-model","max_tokens":5,"messages":[{"role":"user","content":"Hi"}],"temperature":1,"top_p":1,"reasoning_effort":"high","prompt_cache_key":"run"}`)
	if !strings.Contains(calls.String(), `"max_tokens":5,"effort":"high","stop_reason":"end_turn"`) {
		t.Errorf("unexpected record: %s", calls.String())
	}

	sent = nil
	if w := send(`{"model":"fake-model","messages":[],"top_k":3}`); w.Code != 400 || sent != nil {
		t.Errorf("a setting that Mistral does not have: status %d, sent %s", w.Code, sent)
	}
	answer = strings.Replace(answer, "stop", "error", 1)
	if w := send(body); w.Code != 502 || p.spent != 4 {
		t.Errorf("unusable answer: status %d, spent %v", w.Code, p.spent)
	}
	answer = `{"choices":[{"message":{"content":"Hi"},"finish_reason":"stop"}]}`
	send(body)
	if w := send(body); w.Code != 403 {
		t.Errorf("after an answer without usage: status %d, want 403", w.Code)
	}
}
