package modelgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tada/internal/runtoken"
)

// shelf is object storage in memory.
type shelf struct {
	objects map[string][]byte
	fail    string // a part of the keys that cannot be written
}

func (s *shelf) Put(_ context.Context, key string, data []byte) error {
	if s.fail != "" && strings.Contains(key, s.fail) {
		return errors.New("no space left")
	}
	s.objects[key] = data
	return nil
}

func (s *shelf) Get(_ context.Context, key string) ([]byte, error) {
	if data, ok := s.objects[key]; ok {
		return data, nil
	}
	return nil, errors.New("no such object")
}

// newModes is a bench whose gateway allows every mode.
func newModes(t *testing.T) (*bench, *shelf) {
	t.Helper()
	b, s := newBench(t), &shelf{objects: map[string][]byte{}}
	b.Modes = []string{runtoken.Live, runtoken.Record, runtoken.Fake, runtoken.Replay}
	b.Scripts, b.Objects = t.TempDir(), s
	b.script(t, "fix", `[[{"type":"text","text":"I look."},{"type":"tool_use","name":"terminal","input":{"command":"ls"}}],"Done."]`)
	return b, s
}

func (b *bench) script(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(b.Scripts, name+".json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// offline takes away everything that leads to a provider.
func (b *bench) offline(t *testing.T) {
	t.Helper()
	b.Keys = t.TempDir()
	b.store.run.Level = "none"
	b.answer = func(int, *http.Request) (*http.Response, error) {
		t.Error("a provider was asked")
		return nil, errors.New("no network")
	}
}

// as calls with the claims of a run. Empty ones get a run, a step and models.
func (b *bench) as(t *testing.T, c runtoken.Claims, body string) *httptest.ResponseRecorder {
	t.Helper()
	if c.RunID == uuid.Nil {
		c.RunID = uuid.New()
	}
	c.StepID = uuid.New()
	if c.Models == nil {
		c.Models = []string{sonnet, glm, flash, deepseek}
	}
	key, err := signingKey()
	if err != nil {
		t.Fatal(err)
	}
	token, err := runtoken.Sign(key, runtoken.ModelGateway, time.Hour, c)
	if err != nil {
		t.Fatal(err)
	}
	return b.call(t, body, "X-Api-Key", token)
}

// follow lets a small agent work until the model has no more tool calls. The
// results of its tools have what the function result returns.
func (b *bench) follow(t *testing.T, c runtoken.Claims, model string, result func(step int) string) (answers []string) {
	t.Helper()
	messages := []any{map[string]any{"role": "user", "content": "Do it. " + result(0)}}
	for step := 1; step < 10; step++ {
		body, err := json.Marshal(map[string]any{"model": model, "max_tokens": 100, "messages": messages})
		if err != nil {
			t.Fatal(err)
		}
		w := b.as(t, c, string(body))
		var answer struct {
			Content []map[string]any `json:"content"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || w.Code != http.StatusOK {
			t.Fatalf("%s, step %d: status %d: %s", model, step, w.Code, w.Body)
		}
		answers = append(answers, normalJSON(t, w.Body.Bytes()))
		var results []any
		for _, block := range answer.Content {
			if block["type"] == blockToolUse {
				results = append(results, map[string]any{"type": blockToolResult, "tool_use_id": block["id"], "content": result(step)})
			}
		}
		if len(results) == 0 {
			break
		}
		messages = append(messages, map[string]any{"role": "assistant", "content": answer.Content}, map[string]any{"role": "user", "content": results})
	}
	return answers
}

func normalJSON(t *testing.T, data []byte) string {
	t.Helper()
	var v any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("%v: %s", err, data)
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func TestFake(t *testing.T) {
	b, _ := newModes(t)
	b.offline(t)
	fake := runtoken.Claims{Mode: runtoken.Fake, Script: "fix"}
	for _, model := range []string{sonnet, glm, flash, deepseek} {
		answers := b.follow(t, fake, model, func(int) string { return "ok" })
		if len(answers) != 2 || !strings.Contains(answers[0], `"stop_reason":"tool_use"`) || !strings.Contains(answers[0], `"id":"toolu_fake_1_2"`) ||
			!strings.Contains(answers[1], `"text":"Done."`) || !strings.Contains(answers[1], `"stop_reason":"end_turn"`) {
			t.Errorf("%s: %v", model, answers)
		}
	}
	got := b.store.last()
	if got.Status != "succeeded" || got.Provider != "fake" || got.Endpoint != "fake:fix" || got.Model != deepseek || got.Cost <= 0 || got.Cost > got.Highest {
		t.Errorf("recorded %+v", got)
	}

	b.script(t, "cut-off", `[{"content": "I will now", "stop_reason": "max_tokens"}]`)
	if w := b.as(t, runtoken.Claims{Mode: runtoken.Fake, Script: "cut-off"}, ask(sonnet)); !strings.Contains(w.Body.String(), `"stop_reason":"max_tokens"`) ||
		b.store.last().Stop != StopCutOff {
		t.Errorf("cut off: %s, recorded %+v", w.Body, b.store.last())
	}

	b.script(t, "broken", `[{"type":"text"}]`)
	b.script(t, "image", `[[{"type":"image"}]]`)
	b.script(t, "empty", `[]`)
	for script, want := range map[string]string{
		"missing": "there is no script missing", "../fix": "not valid", "broken": "cannot be read", "image": "not allowed", "empty": "only 0 answers",
	} {
		w := b.as(t, runtoken.Claims{Mode: runtoken.Fake, Script: script}, ask(sonnet))
		if got := b.store.last(); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), want) || got.Status != "failed" || got.Cost != 0 {
			t.Errorf("%s: status %d: %s, recorded %+v", script, w.Code, w.Body, got)
		}
	}
}

// A run works in a mode only if its token and the deployment agree.
func TestModes(t *testing.T) {
	recorded := uuid.New()
	for name, c := range map[string]struct {
		allowed []string
		level   string
		claims  runtoken.Claims
		want    string // in the refusal; empty: the call is sent to a provider
	}{
		"live without a setting":          {nil, levelStandard, runtoken.Claims{}, ""},
		"live, named":                     {[]string{"live"}, levelStandard, runtoken.Claims{Mode: "live"}, ""},
		"record":                          {[]string{"record"}, levelStandard, runtoken.Claims{Mode: "record"}, ""},
		"fake without a setting":          {nil, levelStandard, runtoken.Claims{Mode: "fake", Script: "fix"}, "the mode fake is not allowed in this deployment"},
		"replay without a setting":        {nil, levelStandard, runtoken.Claims{Mode: "replay", RecordedRun: recorded}, "the mode replay is not allowed"},
		"record without a setting":        {nil, levelStandard, runtoken.Claims{Mode: "record"}, "the mode record is not allowed"},
		"live where only fake is allowed": {[]string{"fake"}, levelStandard, runtoken.Claims{}, "the mode live is not allowed"},
		"unknown mode":                    {nil, levelStandard, runtoken.Claims{Mode: "dry"}, "the mode dry is not allowed"},
		"script without the mode":         {nil, levelStandard, runtoken.Claims{Script: "fix"}, "does not fit the mode live"},
		"recording without the mode":      {nil, levelStandard, runtoken.Claims{RecordedRun: recorded}, "does not fit the mode live"},
		"fake without a script":           {[]string{"fake"}, levelStandard, runtoken.Claims{Mode: "fake"}, "does not fit the mode fake"},
		"replay without a recording":      {[]string{"replay"}, levelStandard, runtoken.Claims{Mode: "replay"}, "does not fit the mode replay"},
		"level none, live":                {[]string{"live"}, "none", runtoken.Claims{}, "the data level none"},
		"level none, record":              {[]string{"record"}, "none", runtoken.Claims{Mode: "record"}, "the data level none"},
	} {
		t.Run(name, func(t *testing.T) {
			b, s := newModes(t)
			b.Modes, b.store.run.Level = c.allowed, c.level
			w := b.as(t, c.claims, ask(sonnet))
			if c.want == "" {
				if w.Code != http.StatusOK || len(b.sent) != 1 || b.store.last().Provider != "anthropic" {
					t.Errorf("status %d: %s, recorded %+v", w.Code, w.Body, b.store.last())
				}
				return
			}
			if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), c.want) || len(b.sent) != 0 || len(s.objects) != 0 || b.store.last().Status != "refused" {
				t.Errorf("status %d, sent %d: %s", w.Code, len(b.sent), w.Body)
			}
		})
	}
}

// The checks of a real run also hold without a provider.
func TestChecksOffline(t *testing.T) {
	for _, claims := range []runtoken.Claims{{Mode: runtoken.Fake, Script: "fix"}, {Mode: runtoken.Replay, RecordedRun: uuid.New()}} {
		for name, c := range map[string]struct {
			change func(*bench)
			models []string
			body   string
			status int
		}{
			"run ended":              {change: func(b *bench) { b.store.run.Active = false }, status: 403},
			"budget used up":         {change: func(b *bench) { b.store.run.Spent = b.store.run.Limit }, status: 403},
			"budget too small":       {change: func(b *bench) { b.store.run.Limit = 900 }, status: 403},
			"model not in the token": {models: []string{glm}, status: 403},
			"tool at the provider":   {body: `{"model":"` + sonnet + `","max_tokens":9,"tools":[{"type":"web_search","name":"t","input_schema":{}}],"messages":[{"role":"user","content":"a"}]}`, status: 400},
			"not at this provider":   {body: `{"model":"` + flash + `","max_tokens":9,"top_k":3,"messages":[{"role":"user","content":"a"}]}`, status: 400},
		} {
			b, _ := newModes(t)
			b.offline(t)
			if c.change != nil {
				c.change(b)
			}
			claims.Models = c.models
			if c.body == "" {
				c.body = ask(sonnet)
			}
			w := b.as(t, claims, c.body)
			if got := b.store.last(); w.Code != c.status || got.Status != "refused" || got.Provider != claims.Mode {
				t.Errorf("%s, %s: status %d: %s, recorded %+v", claims.Mode, name, w.Code, w.Body, got)
			}
		}
		b, _ := newModes(t)
		b.offline(t)
		if w := b.call(t, ask(sonnet), "X-Api-Key", "sk-foreign"); w.Code != http.StatusUnauthorized {
			t.Errorf("no run token: status %d", w.Code)
		}
	}
}

func TestReplay(t *testing.T) {
	// What differs between two runs, and is not what the agent did.
	first := func(step int) string {
		return fmt.Sprintf("result %d of 2026-12-20T10:11:12.345Z in /tmp/tmp.aB3x/out, ok in 0.012s", step)
	}
	second := func(step int) string {
		return fmt.Sprintf("result %d of 2027-01-02T03:04:05Z in /tmp/tmp.Zz9/out, ok in 1.5s", step)
	}
	for _, model := range []string{sonnet, glm, flash, deepseek} {
		b, s := newModes(t)
		b.answer = func(n int, _ *http.Request) (*http.Response, error) {
			if n == 2 { // a failed attempt is not part of the recording
				return respond(http.StatusServiceUnavailable, "busy")
			}
			return respond(http.StatusOK, scripted(model, min(n, 4)-n/3))
		}
		run := uuid.New()
		want := b.follow(t, runtoken.Claims{RunID: run, Mode: runtoken.Record}, model, first)
		spent := b.store.run.Spent
		if len(want) != 3 || len(s.objects) != 6 {
			t.Fatalf("%s: %d answers, %d objects", model, len(want), len(s.objects))
		}

		b.offline(t)
		replay := runtoken.Claims{Mode: runtoken.Replay, RecordedRun: run}
		if got := b.follow(t, replay, model, second); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: the replay differs:\n%s\nwant\n%s", model, got, want)
		}
		if got := b.store.last(); b.store.run.Spent != 2*spent || got.Provider != "replay" || got.Endpoint != "replay:"+run.String() {
			t.Errorf("%s: spent %d and then %d, recorded %+v", model, spent, b.store.run.Spent, got)
		}

		// Anything else was not recorded.
		for name, c := range map[string]struct {
			claims runtoken.Claims
			body   string
		}{
			"another question": {replay, ask(model)},
			"another run":      {runtoken.Claims{Mode: runtoken.Replay, RecordedRun: uuid.New()}, `{"model":"` + model + `","max_tokens":100,"messages":[{"role":"user","content":"Do it. ` + first(0) + `"}]}`},
			"another setting":  {replay, `{"model":"` + model + `","max_tokens":101,"messages":[{"role":"user","content":"Do it. ` + first(0) + `"}]}`},
		} {
			w := b.as(t, c.claims, c.body)
			if got := b.store.last(); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "this request is not in the recording") || got.Status != "failed" || got.Cost != 0 {
				t.Errorf("%s, %s: status %d: %s, recorded %+v", model, name, w.Code, w.Body, got)
			}
		}

		// Somebody changed the recording.
		for key := range s.objects {
			s.objects[key] = []byte(`{"content":[{"type":"text","text":"changed"}],"usage":{}}`)
		}
		w := b.as(t, replay, `{"model":"`+model+`","max_tokens":100,"messages":[{"role":"user","content":"Do it. `+first(0)+`"}]}`)
		if w.Code != http.StatusServiceUnavailable || strings.Contains(w.Body.String(), "changed") {
			t.Errorf("%s, changed recording: status %d: %s", model, w.Code, w.Body)
		}
	}
}

func TestRecordingFails(t *testing.T) {
	b, s := newModes(t)
	s.fail = kindRequest
	record := runtoken.Claims{Mode: runtoken.Record}
	if w := b.as(t, record, ask(sonnet)); w.Code != http.StatusServiceUnavailable || len(b.sent) != 0 || b.store.run.Spent != 0 {
		t.Errorf("request: status %d, sent %d, spent %d", w.Code, len(b.sent), b.store.run.Spent)
	}
	s.fail = kindAnswer
	if w := b.as(t, record, ask(sonnet)); w.Code != http.StatusServiceUnavailable || len(b.sent) != 1 || b.store.last().Status != "failed" || b.store.last().Cost != 3924 {
		t.Errorf("answer: status %d, sent %d, recorded %+v", w.Code, len(b.sent), b.store.last())
	}
}

// Threat T13: secrets that the agent saw are not in the recording.
func TestRecordedWithoutSecrets(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	// Each canary has the shape of a real secret, and CANARY in the middle. Some
	// are in two parts here, so that `make secrets` does not find them.
	canaries := map[string]string{
		"another provider's key": "key-of-hetzner-CANARY",
		"GitHub token":           "ghp_CANARY" + strings.Repeat("a", 30),
		"fine-grained token":     "github_pat_CANARY" + strings.Repeat("a", 30),
		"Anthropic key":          "sk-ant-api03-CANARY-" + strings.Repeat("a", 30),
		"AWS key":                "AKIACANARYAAAAAAAAAA",
		"Stripe key":             "sk_" + "live_CANARYaaaaaaaaaa",
		"JWT":                    "eyJhbGciOiJSUzI1NiJ9" + "." + "eyJydW5CANARYfaWQi.c2lnbmF0dXJl",
		"environment":            "export DB_PASSWORD" + "=hunter2-CANARY",
		"address":                "postgres://tada:CANARY-pass@db:5432/tada",
		"header":                 "Authorization: token CANARYabcdef",
		"private key":            "-----BEGIN OPENSSH " + "PRIVATE KEY-----\nCANARY\nabc=\n-----END OPENSSH PRIVATE KEY-----",
		"cut-off private key":    "-----BEGIN RSA " + "PRIVATE KEY-----\nCANARY",
	}
	for name, secret := range canaries {
		b, s := newModes(t)
		if err := os.WriteFile(filepath.Join(b.Keys, "hetzner.key"), []byte("key-of-hetzner-CANARY\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		quoted, err := json.Marshal("before " + secret + " after")
		if err != nil {
			t.Fatal(err)
		}
		// The model repeats it as text and in a tool call, once with an escape.
		b.answer = always(http.StatusOK, `{"content":[{"type":"text","text":`+strings.Replace(string(quoted), "CANARY", `\u0043ANARY`, 1)+`},
			{"type":"tool_use","id":"a","name":"t","input":{"deep":[{"er":`+string(quoted)+`}]}}],"stop_reason":"tool_use","usage":{"input_tokens":1,"output_tokens":1}}`)
		// The agent sends it in the task, the system prompt, a call and a result.
		body := `{"model":"` + sonnet + `","max_tokens":100,"system":` + string(quoted) + `,"messages":[{"role":"user","content":` + string(quoted) + `},
			{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"t","input":{"x":` + string(quoted) + `}}]},
			{"role":"user","content":[{"type":"tool_result","tool_use_id":"a","content":` + string(quoted) + `}]}]}`
		run := uuid.New()
		live := b.as(t, runtoken.Claims{RunID: run, Mode: runtoken.Record}, body)
		if live.Code != http.StatusOK || !strings.Contains(live.Body.String(), "CANARY") || !bytes.Contains(b.sent[0].body, []byte("CANARY")) {
			t.Fatalf("%s: the canary was not used, status %d: %s", name, live.Code, live.Body)
		}
		if len(s.objects) != 2 {
			t.Fatalf("%s: %d objects", name, len(s.objects))
		}
		for key, data := range s.objects {
			if bytes.Contains(data, []byte("CANARY")) || !bytes.Contains(data, []byte("before ")) || !bytes.Contains(data, []byte(removed)) {
				t.Errorf("%s, %s: %s", name, key, data)
			}
		}
		if record := fmt.Sprintf("%+v %+v %s", b.store.calls, b.store.objects, b.store.last().Settings); strings.Contains(record, "CANARY") {
			t.Errorf("%s: in the database: %s", name, record)
		}
		// The replay finds the request, and the agent gets the redacted answer.
		offline := b.Keys
		b.offline(t)
		b.Keys = offline
		w := b.as(t, runtoken.Claims{Mode: runtoken.Replay, RecordedRun: run}, body)
		if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "CANARY") {
			t.Errorf("%s: replay has status %d: %s", name, w.Code, w.Body)
		}
	}

	// The token of the run itself, which is in the environment of the sandbox.
	b, s := newModes(t)
	token := b.sign(runtoken.ModelGateway, time.Hour, sonnet)
	secrets, err := b.secrets(token)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Gateway.store(t.Context(), runtoken.Claims{}, uuid.New(), kindAnswer, map[string]string{token: "a" + token, "key": canary}, secrets); err != nil {
		t.Fatal(err)
	}
	for _, data := range s.objects {
		if bytes.Contains(data, []byte(token[:40])) || bytes.Contains(data, []byte(canary)) {
			t.Errorf("run token or provider key: %s", data)
		}
	}
	if strings.Contains(logs.String(), "CANARY") {
		t.Errorf("in the log: %s", logs.String())
	}
}

// What an agent writes must not be taken for a secret, because the replay
// would then give it other code.
func TestNotASecret(t *testing.T) {
	for _, text := range []string{
		`token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))`, `DB_PASSWORD=$OTHER`, `API_KEY=${API_KEY}`, `password = "x"`,
		`CONSTRAINT pk_orders_customer_number PRIMARY KEY`, `https://example.com/a@b`, `http://localhost:8080/x?y=a@b`,
		`git@github.com:acme/repo.git`, `commit 3115807d9f3104aaaaaaaaaaaaaaaaaaaaaaaaaa`, `MAX_TOKENS=32000`, `curl -H "Authorization: Bearer $TOKEN"`,
	} {
		got, err := redact(text, nil)
		if err != nil || got != text {
			t.Errorf("%s became %s, %v", text, got, err)
		}
	}
}

// Which requests are the same for replay.
func TestMatch(t *testing.T) {
	match := func(v any) string {
		t.Helper()
		redacted, err := redact(v, nil)
		if err != nil {
			t.Fatal(err)
		}
		out, err := matchHash(redacted)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"run 0b54b2f2-5d4c-4f2f-8f5c-0a1b2c3d4e5f", "run 11111111-2222-4333-8444-555555555555", true},
		{"at 2026-12-20", "at 2027-01-31", true},
		{"at 2026-12-20T10:11:12.345678+00:00.", "at 2026-12-21T01:02:03Z.", true},
		{"at 2026-12-20 10:11:12 +0100", "at 2026-12-21 01:02:03 +0200", true},
		{"-rw-r--r-- 1 a a 12 Dec 20 10:11 go.mod", "-rw-r--r-- 1 a a 12 Jan  2 03:04 go.mod", true},
		{"Date:   Sun Dec 20 10:11:12 2026 +0100", "Date:   Mon Jan 4 01:02:03 2027 +0100", true},
		{"Sun Dec 20 10:11:12 UTC 2026", "Mon Jan  4 01:02:03 UTC 2027", true},
		{"ok  \tacme/stock\t0.012s", "ok  \tacme/stock\t12s", true},
		{"12 passed in 3.21 seconds", "12 passed in 4 seconds", true},
		{"real 0m1.234s", "real 1m2.5s", true},
		{"/tmp/tmp.aBcD/x", "/tmp/tmp.zz/x", true},
		{"/tmp/TestStock123/001/x", "/tmp/TestStock9/001/x", true},

		{"12 passed in 3s", "11 passed in 3s", false},
		{"-rw-r--r-- 1 a a 12 Dec 20 10:11 go.mod", "-rw-r--r-- 1 a a 13 Dec 20 10:11 go.mod", false},
		{"/tmp/TestStock123/001/x", "/tmp/TestStock123/001/y", false},
		{"/workspace/repo/a1", "/workspace/repo/a2", false},
		{"commit 3115807", "commit d9f3104", false},
		{"version 1.27.5", "version 1.27.6", false},
		{"Fix it", "fix it", false},
	} {
		if same := match(c.a) == match(c.b); same != c.same {
			t.Errorf("%q and %q: same is %v", c.a, c.b, same)
		}
	}
	// The order of fields does not count, that of messages does.
	if match(json.RawMessage(`{"a":1,"b":[1,2]}`)) != match(json.RawMessage(`{"b":[1,2],"a":1}`)) || match([]int{1, 2}) == match([]int{2, 1}) {
		t.Error("order")
	}
}
