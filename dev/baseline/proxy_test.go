package main

import (
	"bytes"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCost(t *testing.T) {
	// The trial of TASK-1.16, for which OpenHands reported $0.0553.
	u := usage{InputTokens: 14, CacheReadTokens: 61466, CacheWriteTokens: 14720, OutputTokens: 1235}
	for name, want := range map[string]float64{"sonnet-5.5": 0.0553, "glm-5.3": 0.0221} {
		if got := models[name].Price.cost(u); math.Abs(got-want) > 0.0001 {
			t.Errorf("%s: cost %.4f, want %.4f", name, got, want)
		}
	}
	u = usage{CacheWriteTokens: 3e6}
	u.CacheCreation.OneHour = 1e6
	if got := models["sonnet-5.5"].Price.cost(u); got != 9 {
		t.Errorf("cache written for an hour: cost %v, want 9", got)
	}
}

func TestCheckRequest(t *testing.T) {
	ok := `{"model":"m","max_tokens":5,"stream":false,"messages":[{"role":"user","content":[{"type":"text","text":"a<b"}]}],"tools":[{"name":"terminal","input_schema":{}}]}`
	if out, err := checkRequest([]byte(ok), "m", ""); err != nil || !strings.Contains(string(out), "a<b") {
		t.Errorf("normal request: %s, %v", out, err)
	}
	for _, body := range []string{`{"model":"m"}`, `{"model":"m","output_config":{"effort":"max"}}`} {
		if out, err := checkRequest([]byte(body), "m", "high"); err != nil || !strings.Contains(string(out), `"output_config":{"effort":"high"}`) {
			t.Errorf("effort: %s, %v", out, err)
		}
	}
	for name, body := range map[string]string{
		"other model":     `{"model":"expensive"}`,
		"model twice":     `{"model":"m","model":"expensive"}`,
		"streaming":       `{"model":"m","stream":true}`,
		"web search":      `{"model":"m","tools":[{"type":"web_search_20250305","name":"web_search"}]}`,
		"MCP server":      `{"model":"m","mcp_servers":[{"url":"https://example.com"}]}`,
		"fast mode":       `{"model":"m","speed":"fast"}`,
		"image by URL":    `{"model":"m","messages":[{"content":[{"type":"image","source":{"type":"url","url":"https://example.com"}}]}]}`,
		"URL in a result": `{"model":"m","messages":[{"content":[{"type":"tool_result","content":[{"type":"image","source":{"type":"url"}}]}]}]}`,
		"not an object":   `[]`,
	} {
		if _, err := checkRequest([]byte(body), "m", ""); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestProxy(t *testing.T) {
	answer := `{"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`
	requests := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.Header.Get("Authorization") != "Bearer KEY" || r.Header.Get("x-api-key") != "" {
			t.Errorf("wrong credentials upstream: %v", r.Header)
		}
		_, _ = io.WriteString(w, answer)
	}))
	defer upstream.Close()
	m := models["fake"]
	m.Upstream = upstream.URL
	var calls bytes.Buffer
	p := &proxy{model: m, key: "KEY", token: "TOKEN", limit: 3, client: upstream.Client(), log: &calls}
	send := func(token, path string) int {
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"model":"fake-model"}`))
		r.Header.Set("x-api-key", token)
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w.Code
	}
	for _, step := range []struct {
		name, token, path string
		status            int
	}{
		{"wrong token", "x", "/v1/messages", 401},
		{"no token", "", "/v1/messages", 401},
		{"other path", "TOKEN", "/v1/files", 404},
		{"first", "TOKEN", "/v1/messages", 200},
		{"second, which passes the limit", "TOKEN", "/v1/messages", 200},
		{"over the limit", "TOKEN", "/v1/messages", 403},
	} {
		if got := send(step.token, step.path); got != step.status {
			t.Errorf("%s: status %d, want %d", step.name, got, step.status)
		}
	}
	if requests != 2 {
		t.Errorf("%d requests reached the provider, want 2", requests)
	}
	if strings.Contains(calls.String(), "KEY") || strings.Count(calls.String(), "\n") != 3 {
		t.Errorf("unexpected record:\n%s", calls.String())
	}

	p.spent, answer = 0, `{}`
	send("TOKEN", "/v1/messages")
	if got := send("TOKEN", "/v1/messages"); got != 403 {
		t.Errorf("after an answer without usage: status %d, want 403", got)
	}
}
