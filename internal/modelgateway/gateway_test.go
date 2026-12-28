package modelgateway

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/runtoken"
)

// canary stands for every provider key. It must never be seen again.
const canary = "sk-canary-7f3a9b2c"

// A provider that only this file knows. That it works through the whole gateway
// shows that a new provider needs no other change.
var _ = register(Provider{
	Name: "stub",
	Models: []Model{{Name: "stub-model", MaxTokens: 100, Effort: "some", Routes: []Route{
		{Levels: []string{levelEU}, Endpoint: "https://eu.stub.test/talk", Price: Price{Input: 1e6, CacheRead: 1e6, CacheWrite: 1e6, Output: 1e6}},
	}}, {Name: "stub-model-2", MaxTokens: 100, Effort: "other", Routes: []Route{
		{Levels: []string{levelEU}, Endpoint: "https://eu.stub.test/talk", Price: Price{Input: 2e6, CacheRead: 2e6, CacheWrite: 2e6, Output: 2e6}},
	}}},
	Authorize: func(h http.Header, key string) { h.Set("Stub-Key", key) },
	Encode: func(req Request, _ string) (any, error) {
		return map[string]any{"messages": len(req.Messages), "level": req.OutputConfig.Effort}, nil
	},
	Decode: func(body []byte) (Answer, error) {
		return Answer{Content: []Block{{Type: blockText, Text: string(body)}}, StopReason: "end_turn", Usage: &Usage{Input: 2, Output: 3}}, nil
	},
	TooLong: "too much",
})

type recorded struct {
	Call
	Status string
	Result
}

// memory is a Store without a database. store_test.go tests the real one.
type memory struct {
	mu    sync.Mutex
	run   Run
	calls []recorded
	// What was recorded, by its run.
	objects map[uuid.UUID][]Object
}

func (m *memory) Begin(_ context.Context, _, _ uuid.UUID, decide func(Run) (Call, error)) (uuid.UUID, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	call, err := decide(m.run)
	if err != nil {
		m.calls = append(m.calls, recorded{Call: call, Status: "refused", Err: err.Error()})
		return uuid.Nil, err
	}
	m.run.Spent += call.Highest
	m.calls = append(m.calls, recorded{Call: call, Status: "pending"})
	return uuid.UUID{15: byte(len(m.calls))}, nil
}

func (m *memory) BeginPlanning(ctx context.Context, id uuid.UUID, decide func(Run) (Call, error)) (uuid.UUID, error) {
	return m.Begin(ctx, id, id, decide)
}

func (m *memory) Finish(_ context.Context, id uuid.UUID, r Result) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	call := &m.calls[id[15]-1]
	m.run.Spent += r.Cost - call.Highest
	call.Result, call.Status = r, "succeeded"
	if r.Err != "" {
		call.Status = "failed"
	}
	return nil
}

func (m *memory) Record(_ context.Context, _, _ uuid.UUID, o Object) error {
	run, err := uuid.Parse(o.Key[:36])
	if m.objects == nil {
		m.objects = map[uuid.UUID][]Object{}
	}
	m.objects[run] = append(m.objects[run], o)
	return err
}

func (m *memory) Recorded(_ context.Context, _, recordedRun uuid.UUID, match string) (Object, error) {
	for i, o := range m.objects[recordedRun] {
		if o.Kind == kindRequest && o.Match == match {
			return m.objects[recordedRun][i+1], nil
		}
	}
	return Object{}, errNotRecorded
}

func (m *memory) last() recorded { return m.calls[len(m.calls)-1] }

// sent is a request that reached a provider.
type sent struct {
	address string
	header  http.Header
	body    []byte
}

// bench is a gateway with stand-ins for all providers.
type bench struct {
	*Gateway
	store  *memory
	sent   []sent
	answer func(n int, r *http.Request) (*http.Response, error) // n counts from 1
	sign   func(audience string, lifetime time.Duration, models ...string) string
}

func (b *bench) RoundTrip(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	b.sent = append(b.sent, sent{r.URL.String(), r.Header, body})
	return b.answer(len(b.sent), r)
}

func respond(status int, body string, header ...string) (*http.Response, error) {
	h := http.Header{}
	for i := 0; i < len(header); i += 2 {
		h.Set(header[i], header[i+1])
	}
	return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// always answers every request in the same way.
func always(status int, body string) func(int, *http.Request) (*http.Response, error) {
	return func(int, *http.Request) (*http.Response, error) { return respond(status, body) }
}

// open gives a model that is not approved yet the level standard for one test, so
// that everything but the approval can be tested.
func open(t *testing.T, model string) {
	t.Helper()
	before := targets[model]
	opened := before
	opened.model.Routes = slices.Clone(before.model.Routes)
	opened.model.Routes[0].Levels = []string{levelStandard}
	targets[model] = opened
	t.Cleanup(func() { targets[model] = before })
}

// signingKey is shared, because making one is slow.
var signingKey = sync.OnceValues(func() (*rsa.PrivateKey, error) { return rsa.GenerateKey(rand.Reader, 2048) })

func newBench(t *testing.T) *bench {
	t.Helper()
	open(t, deepseek)
	dir := t.TempDir()
	key, err := signingKey()
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("public.pem", pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	for _, target := range targets {
		write(target.provider.Name+".key", []byte(canary+"\n"))
	}
	b := &bench{store: &memory{run: Run{Active: true, Level: levelStandard, Limit: 1_000_000, StepCostLimit: 1_000_000}}}
	b.answer = always(http.StatusOK, messagesAnswer)
	client := NewClient()
	client.Transport = b
	b.Gateway = &Gateway{Store: b.store, RunTokens: filepath.Join(dir, "public.pem"), Keys: dir, Client: client, Backoff: time.Millisecond}
	b.sign = func(audience string, lifetime time.Duration, models ...string) string {
		token, err := runtoken.Sign(key, audience, lifetime, runtoken.Claims{RunID: uuid.New(), StepID: uuid.New(), Models: models})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	return b
}

func (b *bench) call(t *testing.T, body string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(body))
	r.Header.Set("X-Api-Key", b.sign(runtoken.ModelGateway, time.Hour, sonnet, glm, flash, deepseek, "stub-model", "stub-model-2", "gone-model"))
	for i := 0; i < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	return w
}

const (
	sonnet   = "claude-sonnet-5-5"
	glm      = "zai-org/GLM-5.3"
	flash    = "mistral-5-flash"
	deepseek = "deepseek/deepseek-v4.1-flash"

	messagesAnswer = `{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[{"type":"text","text":"Hi"}],
		"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1000,"cache_read_input_tokens":2000,"cache_creation_input_tokens":400,"output_tokens":100}}`
	chatAnswerBody = `{"id":"c","model":"m","choices":[{"message":{"content":"Hi"},"finish_reason":"stop"}],
		"usage":{"prompt_tokens":3000,"completion_tokens":100,"prompt_tokens_details":{"cached_tokens":2000}}}`
)

func ask(model string) string {
	return `{"model":"` + model + `","max_tokens":100,"messages":[{"role":"user","content":"Hello"}]}`
}

func TestProviders(t *testing.T) {
	for _, c := range []struct {
		model, level, address, header, value, answer string
		cost                                         int64
	}{
		// 1000*2 + 2000*0.10 + 400*2.50 + 100*10 dollars per million, at 1.0704
		{sonnet, levelStandard, "https://api.anthropic.com/v1/messages", "X-Api-Key", canary, messagesAnswer, 3924},
		// 1000*0.63 + 2000*0.158 + 400*0.63 + 100*2.52
		{glm, levelStandard, "https://inference.hetzner.com/v1/messages", "Authorization", "Bearer " + canary, messagesAnswer, 1450},
		{glm, levelEU, "https://inference.hetzner.com/v1/messages", "Authorization", "Bearer " + canary, messagesAnswer, 1450},
		// 1000*0.1785 + 2000*0.0213 + 100*0.51, and 10 % more
		{flash, levelStandard, "https://api.mistral.ai/v1/chat/completions", "Authorization", "Bearer " + canary, chatAnswerBody, 273},
		{flash, levelEU, "https://api.eu.mistral.ai/v1/chat/completions", "Authorization", "Bearer " + canary, chatAnswerBody, 300},
		// 1000*0.06 + 2000*0.003 + 100*0.24 dollars per million, at 1.0704
		{deepseek, levelStandard, "https://api.openscale.so/v1/chat/completions", "Authorization", "Bearer " + canary, chatAnswerBody, 85},
		// Two models of one provider: the same key and address, and their own price.
		{"stub-model", levelEU, "https://eu.stub.test/talk", "Stub-Key", canary, "Hi", 5},
		{"stub-model-2", levelEU, "https://eu.stub.test/talk", "Stub-Key", canary, "Hi", 10},
	} {
		t.Run(c.model+" "+c.level, func(t *testing.T) {
			b := newBench(t)
			b.store.run.Level = c.level
			b.answer = always(http.StatusOK, c.answer)
			w := b.call(t, ask(c.model))
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"text":"Hi"`) {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if len(b.sent) != 1 || b.sent[0].address != c.address || b.sent[0].header.Get(c.header) != c.value {
				t.Errorf("sent %+v", b.sent)
			}
			got := b.store.last()
			if got.Status != "succeeded" || got.Cost != c.cost || b.store.run.Spent != c.cost || got.Endpoint != c.address {
				t.Errorf("recorded %+v, spent %d, want %d", got, b.store.run.Spent, c.cost)
			}
		})
	}
}

// The settings are read from what was sent, with the thinking level that the
// agent left out.
func TestSettings(t *testing.T) {
	const tools = `"tools":[{"name":"t","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"secret plan"}],"system":"secret plan"}`
	b := newBench(t)
	b.call(t, `{"model":"`+sonnet+`","max_tokens":100,`+tools)
	sameJSON(t, b.store.last().Settings, `{"model":"`+sonnet+`","max_tokens":100,"output_config":{"effort":"high"},"tools":1}`)

	b.answer = always(http.StatusOK, chatAnswerBody)
	b.call(t, `{"model":"`+flash+`","max_tokens":100,"output_config":{"effort":"low"},`+tools)
	var settings map[string]any
	if err := json.Unmarshal(b.store.last().Settings, &settings); err != nil {
		t.Fatal(err)
	}
	if settings["reasoning_effort"] != "low" || settings["temperature"] != 1.0 || settings["tools"] != 1.0 || settings["messages"] != nil {
		t.Errorf("settings %v", settings)
	}
	if !bytes.Contains(b.sent[1].body, []byte(`"reasoning_effort":"low"`)) {
		t.Errorf("sent %s", b.sent[1].body)
	}
}

func TestRefusedToken(t *testing.T) {
	b := newBench(t)
	good := b.sign(runtoken.ModelGateway, time.Hour, sonnet)
	for name, header := range map[string][]string{
		"no token":               {"X-Api-Key", ""},
		"key of a provider":      {"X-Api-Key", "sk-ant-foreign"},
		"foreign key next to it": {"X-Api-Key", good, "Authorization", "Bearer sk-foreign"},
		"foreign key elsewhere":  {"X-Api-Key", good, "Api-Key", "sk-foreign"},
		"cookie":                 {"X-Api-Key", good, "Cookie", "a=b"},
		"basic":                  {"X-Api-Key", good, "Authorization", "Basic YTpi"},
		"other service":          {"X-Api-Key", b.sign("tools", time.Hour, sonnet)},
		"expired":                {"X-Api-Key", b.sign(runtoken.ModelGateway, -time.Minute, sonnet)},
	} {
		if w := b.call(t, ask(sonnet), header...); w.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d", name, w.Code)
		}
	}
	if len(b.sent) != 0 || len(b.store.calls) != 0 {
		t.Errorf("sent %d, recorded %d", len(b.sent), len(b.store.calls))
	}
	if w := b.call(t, ask(sonnet), "X-Api-Key", "", "Authorization", "Bearer "+good); w.Code != http.StatusOK {
		t.Errorf("token as Bearer: status %d: %s", w.Code, w.Body)
	}
}

// TestRefusedBeforeTheRunIsRead: neither is recorded, and nothing is sent.
func TestRefusedBeforeTheRunIsRead(t *testing.T) {
	b := newBench(t)
	r := httptest.NewRequest(http.MethodPost, "/v1/messages?key=sk-foreign", strings.NewReader(ask(sonnet)))
	r.Header.Set("X-Api-Key", b.sign(runtoken.ModelGateway, time.Hour, sonnet))
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	require.Equal(t, http.StatusUnauthorized, w.Code, "a key in the address")
	require.Equal(t, http.StatusRequestEntityTooLarge, b.call(t, strings.Repeat(" ", maxBody+1)).Code)
	require.Empty(t, b.sent)
	require.Empty(t, b.store.calls)
}

// forgetful cannot record how a call ended.
type forgetful struct{ *memory }

func (forgetful) Finish(context.Context, uuid.UUID, Result) error { return errors.New("no database") }

// TestResultNotRecorded: an answer whose cost nobody knows does not reach the
// agent, and the call goes on counting with its highest cost.
func TestResultNotRecorded(t *testing.T) {
	b := newBench(t)
	b.Store = forgetful{b.store}
	w := b.call(t, ask(sonnet))
	require.Equal(t, http.StatusServiceUnavailable, w.Code)
	require.NotContains(t, w.Body.String(), "Hi")
	require.Contains(t, w.Body.String(), "cannot be recorded")
	require.Len(t, b.sent, 1)
	require.Equal(t, "pending", b.store.last().Status)
	require.Positive(t, b.store.run.Spent)
}

func TestRefusedRun(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*bench)
		model  string
		status int
	}{
		"run ended":                 {func(b *bench) { b.store.run.Active = false }, sonnet, 403},
		"level none":                {func(b *bench) { b.store.run.Level = "none" }, sonnet, 403},
		"Anthropic at eu":           {func(b *bench) { b.store.run.Level = levelEU }, sonnet, 403},
		"unknown level":             {func(b *bench) { b.store.run.Level = "" }, glm, 403},
		"model not in the token":    {func(*bench) {}, "claude-opus-5-5", 403},
		"model without a provider":  {func(*bench) {}, "gone-model", 403},
		"budget used up":            {func(b *bench) { b.store.run.Spent = b.store.run.Limit }, sonnet, 403},
		"budget too small for this": {func(b *bench) { b.store.run.Limit = 900 }, sonnet, 403}, // 100 tokens of answer cost 935
		"no key":                    {func(b *bench) { b.Keys = "/nowhere" }, sonnet, 503},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			c.change(b)
			w := b.call(t, ask(c.model))
			if w.Code != c.status || len(b.sent) != 0 {
				t.Errorf("status %d, sent %d: %s", w.Code, len(b.sent), w.Body)
			}
			if got := b.store.last(); got.Status != "refused" || got.Err == "" || got.Model != c.model {
				t.Errorf("recorded %+v", got)
			}
		})
	}
}

// ADR-0048: until the owner approves OpenScale, no level opens it, also with a key.
func TestNotApproved(t *testing.T) {
	closed := targets[deepseek]
	b := newBench(t)
	targets[deepseek] = closed
	for _, level := range []string{levelStandard, levelEU, "none", ""} {
		b.store.run.Level = level
		if w := b.call(t, ask(deepseek)); w.Code != http.StatusForbidden || len(b.sent) != 0 || b.store.last().Status != "refused" {
			t.Errorf("level %q: status %d, sent %d: %s", level, w.Code, len(b.sent), w.Body)
		}
		if Allows(deepseek, level) || slices.Contains(Providers(level), "openscale") {
			t.Errorf("level %q allows it", level)
		}
	}
}

// Threat T09, for every provider.
func TestRefusedRequest(t *testing.T) {
	const start, end = `{"model":"MODEL","max_tokens":100,`, `"messages":[{"role":"user","content":"a"}]}`
	content := func(block string) string {
		return start + `"messages":[{"role":"user","content":[` + block + `]}]}`
	}
	requests := map[string]string{
		"not JSON":            `hello`,
		"two objects":         start + end + `{}`,
		"MCP server":          start + `"mcp_servers":[{"type":"url","url":"https://evil.test","name":"x"}],` + end,
		"container":           start + `"container":{"skills":[]},` + end,
		"unknown field":       start + `"new_feature":true,` + end,
		"key in the body":     start + `"api_key":"sk-foreign",` + end,
		"service tier":        start + `"service_tier":"priority",` + end,
		"metadata":            start + `"metadata":{"user_id":"a"},` + end,
		"streaming":           start + `"stream":true,` + end,
		"output format":       start + `"output_config":{"format":{}},` + end,
		"tool with an option": start + `"tools":[{"name":"t","input_schema":{},"max_uses":1}],` + end,
		"remote schema":       start + `"tools":[{"name":"t","input_schema":{"properties":{"a":{"$ref":"https://evil.test/s"}}}}],` + end,
		"image by address":    content(`{"type":"image","source":{"type":"url","url":"https://evil.test/a.png"}}`),
		"document by address": content(`{"type":"document","source":{"type":"url","url":"https://evil.test/a.pdf"}}`),
		"file":                content(`{"type":"container_upload","file_id":"f"}`),
		"image in a result":   content(`{"type":"tool_result","tool_use_id":"a","content":[{"type":"image"}]}`),
		"thinking of a user":  content(`{"type":"thinking","thinking":"a"}`),
		"long cache":          content(`{"type":"text","text":"a","cache_control":{"type":"ephemeral","ttl":"1h"}}`),
		"system role":         start + `"messages":[{"role":"system","content":"a"}]}`,
		"no limit":            `{"model":"MODEL",` + end,
		"limit too high":      `{"model":"MODEL","max_tokens":1000000,` + end,
		"endless settings":    start + `"stop_sequences":["` + strings.Repeat("a", maxSettings) + `"],` + end,
	}
	for _, kind := range []string{"web_search_20250305", "web_fetch_20250910", "code_execution_20250825", "mcp_toolset", "web_search", "code_interpreter", "new_tool"} {
		requests["tool "+kind] = start + `"tools":[{"type":"` + kind + `","name":"t","input_schema":{}}],` + end
	}
	for _, model := range []string{sonnet, glm, flash, deepseek} {
		for name, body := range requests {
			b := newBench(t)
			w := b.call(t, strings.Replace(body, "MODEL", model, 1))
			if w.Code != http.StatusBadRequest || len(b.sent) != 0 || b.store.last().Status != "refused" {
				t.Errorf("%s, %s: status %d, sent %d: %s", model, name, w.Code, len(b.sent), w.Body)
			}
		}
		b := newBench(t)
		if w := b.call(t, ask(model), "Anthropic-Beta", "mcp-client-2025-11-20"); w.Code != http.StatusBadRequest || len(b.sent) != 0 {
			t.Errorf("%s, beta feature: status %d", model, w.Code)
		}
	}
}

// Threat T07: the provider returns the key wherever it can.
func TestCanary(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	leaks := map[string]func(int, *http.Request) (*http.Response, error){
		"error and header": func(int, *http.Request) (*http.Response, error) {
			return respond(http.StatusBadRequest, `{"error":{"message":"bad key `+canary+`"}}`, "X-Debug", canary)
		},
		"wrong key": always(http.StatusUnauthorized, canary),
		"failure":   always(http.StatusInternalServerError, strings.Repeat("x", 990)+canary),
		"redirect": func(int, *http.Request) (*http.Response, error) {
			return respond(http.StatusTemporaryRedirect, canary, "Location", "https://evil.test/"+canary)
		},
		"no connection": func(int, *http.Request) (*http.Response, error) { return nil, fmt.Errorf("dial with %s", canary) },
		"answer":        always(http.StatusOK, strings.ReplaceAll(strings.ReplaceAll(messagesAnswer, `"Hi"`, `"`+canary+`"`), `"m"`, `"`+canary+`"`)),
		"escaped":       always(http.StatusOK, strings.ReplaceAll(messagesAnswer, `"Hi"`, `"\u0073`+canary[1:]+`"`)),
		"kind of block": always(http.StatusOK, strings.ReplaceAll(messagesAnswer, `"type":"text"`, `"type":"`+canary+`"`)),
		"not JSON":      always(http.StatusOK, canary),
		"good answer": func(int, *http.Request) (*http.Response, error) {
			return respond(http.StatusOK, strings.Replace(messagesAnswer, `"id"`, `"debug":"`+canary+`","id"`, 1), "X-Debug", canary)
		},
	}
	for _, model := range []string{sonnet, glm, flash, deepseek} {
		for name, answer := range leaks {
			b := newBench(t)
			b.answer = answer
			w := b.call(t, ask(model))
			if len(b.sent) == 0 || !strings.Contains(fmt.Sprint(b.sent[0].header), canary) {
				t.Fatalf("%s, %s: the key was not used", model, name)
			}
			for _, s := range b.sent {
				if strings.Contains(s.address, "evil.test") {
					t.Errorf("%s: followed the redirect", name)
				}
			}
			for where, text := range map[string]string{
				"answer": w.Body.String(), "headers": fmt.Sprint(w.Header()), "record": fmt.Sprintf("%+v %s", b.store.calls, b.store.last().Settings),
			} {
				if strings.Contains(text, canary) {
					t.Errorf("%s, %s: the key is in the %s: %s", model, name, where, text)
				}
			}
		}
	}
	if logs.Len() == 0 || strings.Contains(logs.String(), canary) {
		t.Errorf("no logs, or the key is in them: %s", logs.String())
	}
}

func TestRetries(t *testing.T) {
	busy := func(failures int, fail func() (*http.Response, error)) func(int, *http.Request) (*http.Response, error) {
		return func(n int, _ *http.Request) (*http.Response, error) {
			if n <= failures {
				return fail()
			}
			return respond(http.StatusOK, messagesAnswer)
		}
	}
	status := func(code int, header ...string) func() (*http.Response, error) {
		// A provider may count tokens for a failed attempt. They are not ours.
		return func() (*http.Response, error) { return respond(code, messagesAnswer, header...) }
	}
	timeout := func() (*http.Response, error) { return nil, context.DeadlineExceeded }
	for name, c := range map[string]struct {
		answer        func(int, *http.Request) (*http.Response, error)
		sent, status  int
		retries       int
		cost          int64
		agentIsTold   string
		agentHangsUp  bool
		recordedError string
	}{
		"rate limit, then an answer": {answer: busy(2, status(429, "Retry-After", "0")), sent: 3, status: 200, retries: 2, cost: 3924},
		"time-out, then an answer":   {answer: busy(1, timeout), sent: 2, status: 200, retries: 1, cost: 3924},
		"overloaded for ever":        {answer: busy(99, status(529)), sent: 3, status: 502, retries: 2, agentIsTold: "status 529", recordedError: "status 529"},
		"time-out for ever":          {answer: busy(99, timeout), sent: 3, status: 502, retries: 2, agentIsTold: "did not answer", recordedError: "no answer"},
		"wait is too long":           {answer: busy(99, status(429, "Retry-After", "3600")), sent: 1, status: 502, agentIsTold: "status 429", recordedError: "status 429"},
		"wrong request":              {answer: busy(99, status(400)), sent: 1, status: 400, agentIsTold: "refused the request", recordedError: "status 400"},
		"too long": {answer: always(400, `{"error":{"message":"prompt is too long: 1 > 0"}}`),
			sent: 1, status: 400, agentIsTold: "prompt is too long", recordedError: "status 400"},
		"agent is gone, no retry":       {answer: busy(99, status(529)), agentHangsUp: true, sent: 1, status: 502, recordedError: "status 529"},
		"agent is gone, answer is paid": {answer: busy(0, nil), agentHangsUp: true, sent: 1, status: 200, cost: 3924},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			b.answer = func(n int, r *http.Request) (*http.Response, error) {
				if c.agentHangsUp {
					cancel()
					if r.Context().Err() != nil {
						t.Error("the request to the provider ended with the agent's")
					}
				}
				return c.answer(n, r)
			}
			if c.agentHangsUp {
				b.Backoff = time.Second // so that the agent's end comes first
			}
			r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/messages", strings.NewReader(ask(sonnet)))
			r.Header.Set("X-Api-Key", b.sign(runtoken.ModelGateway, time.Hour, sonnet))
			w := httptest.NewRecorder()
			b.ServeHTTP(w, r)
			got := b.store.last()
			if len(b.sent) != c.sent || w.Code != c.status || !strings.Contains(w.Body.String(), c.agentIsTold) {
				t.Errorf("sent %d, status %d: %s", len(b.sent), w.Code, w.Body)
			}
			if got.Retries != c.retries || got.Cost != c.cost || b.store.run.Spent != c.cost || !strings.Contains(got.Err, c.recordedError) {
				t.Errorf("recorded %+v, spent %d", got, b.store.run.Spent)
			}
		})
	}
}

// An answer that cannot be used was still paid for.
func TestUnusableAnswer(t *testing.T) {
	b := newBench(t)
	b.answer = always(http.StatusOK, strings.Replace(messagesAnswer, `"type":"text"`, `"type":"server_tool_use"`, 1))
	if w := b.call(t, ask(sonnet)); w.Code != http.StatusBadGateway || b.store.last().Cost != 3924 || b.store.last().Status != "failed" {
		t.Errorf("status %d, recorded %+v", w.Code, b.store.last())
	}
	b = newBench(t)
	b.answer = always(http.StatusOK, `{"content":[{"type":"text","text":"Hi"}]}`)
	w := b.call(t, ask(sonnet))
	if got := b.store.last(); w.Code != http.StatusBadGateway || got.Cost != got.Highest || got.Cost < 935 {
		t.Errorf("without usage: status %d, recorded %+v", w.Code, got)
	}
}

// Calls that run at the same time cannot spend the same money.
func TestBudgetAtTheSameTime(t *testing.T) {
	b := newBench(t)
	b.store.run.Limit = 2500 // each call can cost about 1000
	started, finish := make(chan bool, 10), make(chan bool)
	b.Client.Transport = roundTrip(func(*http.Request) (*http.Response, error) {
		started <- true
		<-finish
		return respond(http.StatusOK, messagesAnswer)
	})
	var wg sync.WaitGroup
	codes := make(chan int, 10)
	for range 10 {
		wg.Go(func() { codes <- b.call(t, ask(sonnet)).Code })
	}
	refused := 0
	for refused < 8 {
		if code := <-codes; code != http.StatusForbidden {
			t.Fatalf("status %d before any answer", code)
		}
		refused++
	}
	close(finish)
	wg.Wait()
	if len(started) != 2 {
		t.Errorf("%d calls were sent, want 2", len(started))
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOtherPaths(t *testing.T) {
	b := newBench(t)
	for _, path := range []string{"/v1/files", "/v1/messages/batches", "/v1/messages/count_tokens", "/"} {
		w := httptest.NewRecorder()
		b.ServeHTTP(w, httptest.NewRequest(http.MethodPost, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: status %d", path, w.Code)
		}
	}
}

func sameJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	normal := func(data []byte) string {
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatalf("%v: %s", err, data)
		}
		out, _ := json.Marshal(v)
		return string(out)
	}
	if a, b := normal(got), normal([]byte(want)); a != b {
		t.Errorf("got  %s\nwant %s", a, b)
	}
}
