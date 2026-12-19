package main

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// call is one line in calls.jsonl. Cost is taken from here and never from the
// agent, which could change its own records.
type call struct {
	Time       time.Time `json:"time"`
	Seconds    float64   `json:"seconds"`
	Status     int       `json:"status"`
	MaxTokens  int64     `json:"max_tokens,omitempty"`
	Effort     string    `json:"effort,omitempty"`
	StopReason string    `json:"stop_reason,omitempty"`
	Usage      usage     `json:"usage"`
	Cost       float64   `json:"cost"`
	Refused    string    `json:"refused,omitempty"`
	Error      string    `json:"error,omitempty"`
}

const refusedLimit = "cost limit reached"

// proxy is the only way out of a sandbox. It holds the provider key, passes on
// requests for one model, and stops at the cost limit.
type proxy struct {
	model  model
	key    string
	token  string // what the sandbox must send
	limit  float64
	effort string // how much the model thinks, empty for what the agent asks
	client *http.Client
	// Mistral finds cached text better with a key. One per run.
	cacheKey string

	mu    sync.Mutex // one request at a time, so the limit is checked against the real sum
	spent float64
	log   io.Writer
}

// Fields that a request may have. Others could make the provider fetch
// addresses (mcp_servers, container) or cost more than the price table says
// (speed, service_tier).
var allowedFields = map[string]bool{
	"model": true, "messages": true, "system": true, "max_tokens": true,
	"metadata": true, "stop_sequences": true, "stream": true,
	"temperature": true, "top_k": true, "top_p": true, "thinking": true,
	"output_config": true, "tools": true, "tool_choice": true,
	"cache_control": true,
}

// checkRequest returns the request to send. It is encoded again, so that the
// provider cannot read the JSON differently from this check.
func checkRequest(body []byte, modelID, effort string) ([]byte, error) {
	var req map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&req); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	for field := range req {
		if !allowedFields[field] {
			return nil, fmt.Errorf("field %q is not allowed", field)
		}
	}
	if req["model"] != modelID {
		return nil, fmt.Errorf("model %v is not allowed", req["model"])
	}
	if stream, ok := req["stream"]; ok && stream != false {
		return nil, errors.New("streaming is not supported")
	}
	if tools, ok := req["tools"]; ok {
		list, ok := tools.([]any)
		if !ok {
			return nil, errors.New("tools is not a list")
		}
		for _, t := range list {
			tool, _ := t.(map[string]any)
			// Tools with another type run at the provider, such as web search.
			if typ, ok := tool["type"]; tool == nil || ok && typ != "custom" {
				return nil, errors.New("only custom tools are allowed")
			}
		}
	}
	for _, field := range []string{"messages", "system"} {
		if err := checkContent(req[field]); err != nil {
			return nil, err
		}
	}
	// OpenHands drops the effort for models that it does not know.
	if effort != "" {
		config, _ := req["output_config"].(map[string]any)
		if config == nil {
			config = map[string]any{}
		}
		config["effort"] = effort
		req["output_config"] = config
	}
	return encode(req)
}

func encode(v any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// checkContent refuses images and documents that the provider would fetch.
func checkContent(v any) error {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			if err := checkContent(e); err != nil {
				return err
			}
		}
	case map[string]any:
		if source, ok := v["source"].(map[string]any); ok {
			if t := source["type"]; t != "base64" && t != "text" {
				return fmt.Errorf("content from a source of type %v is not allowed", t)
			}
		}
		return checkContent(v["content"])
	}
	return nil
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/health" {
		return
	}
	token := r.Header.Get("x-api-key")
	if token == "" {
		token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	if subtle.ConstantTimeCompare([]byte(token), []byte(p.token)) != 1 {
		writeError(w, http.StatusUnauthorized, "wrong run token")
		return
	}
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
		writeError(w, http.StatusNotFound, "only POST /v1/messages is available")
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	c := call{Time: time.Now().UTC()}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	if err == nil {
		body, err = checkRequest(body, p.model.ID, p.effort)
	}
	var asked struct {
		MaxTokens    int64 `json:"max_tokens"`
		OutputConfig struct {
			Effort string `json:"effort"`
		} `json:"output_config"`
	}
	if err == nil && json.Unmarshal(body, &asked) == nil {
		c.MaxTokens, c.Effort = asked.MaxTokens, asked.OutputConfig.Effort
	}
	if err == nil && p.model.Format == formatMistral {
		body, err = toMistral(body, p.cacheKey)
	}
	switch {
	case err != nil:
		c.Status, c.Refused = http.StatusBadRequest, err.Error()
	case p.spent >= p.limit:
		// Not 429, because clients try that again.
		c.Status, c.Refused = http.StatusForbidden, refusedLimit
	}
	if c.Refused != "" {
		p.record(c)
		writeError(w, c.Status, c.Refused)
		return
	}

	status, answer, err := p.send(r, body)
	c.Seconds = time.Since(c.Time).Seconds()
	c.Status = status
	if err != nil {
		c.Status, c.Error = http.StatusBadGateway, err.Error()
		p.record(c)
		writeError(w, c.Status, "the provider did not answer")
		return
	}
	var unusable error
	if status == http.StatusOK && p.model.Format == formatMistral {
		var translated messagesAnswer
		translated, unusable = fromMistral(answer)
		if answer, err = encode(translated); err != nil {
			unusable = err
		}
	}
	if status == http.StatusOK {
		var msg struct {
			StopReason string `json:"stop_reason"`
			Usage      *usage `json:"usage"`
		}
		if err := json.Unmarshal(answer, &msg); err != nil || msg.Usage == nil {
			// The cost is unknown, so the limit can no longer be kept.
			p.spent = p.limit
			c.Error = "answer without usage; the run is stopped"
		} else {
			c.StopReason, c.Usage = msg.StopReason, *msg.Usage
			c.Cost = p.model.Price.cost(*msg.Usage)
			p.spent += c.Cost
		}
	} else {
		c.Error = string(answer[:min(len(answer), 2000)])
	}
	if unusable != nil {
		// Paid for, but the agent must ask again.
		c.Status, c.Error = http.StatusBadGateway, strings.TrimPrefix(c.Error+"; "+unusable.Error(), "; ")
		p.record(c)
		writeError(w, c.Status, "the answer of the provider cannot be used")
		return
	}
	p.record(c)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(answer)
}

func (p *proxy) send(r *http.Request, body []byte) (int, []byte, error) {
	path := "/v1/messages"
	if p.model.Format == formatMistral {
		path = "/v1/chat/completions"
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, p.model.Upstream+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.model.Format != formatMistral {
		req.Header.Set("anthropic-version", "2023-06-01")
		if beta := r.Header.Get("anthropic-beta"); beta != "" {
			req.Header.Set("anthropic-beta", beta)
		}
	}
	if p.model.Provider == "anthropic" {
		req.Header.Set("x-api-key", p.key)
	} else {
		req.Header.Set("Authorization", "Bearer "+p.key)
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	return resp.StatusCode, answer, err
}

func (p *proxy) record(c call) {
	line, _ := json.Marshal(c)
	if _, err := p.log.Write(append(line, '\n')); err != nil {
		log.Fatalf("cannot record a call: %v", err) // never spend without a record
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type":  "error",
		"error": map[string]string{"type": "invalid_request_error", "message": "baseline proxy: " + message},
	})
}

func proxyCommand(args []string) error {
	flags := flag.NewFlagSet("proxy", flag.ExitOnError)
	name := flags.String("model", "", "model to allow")
	limit := flags.Float64("limit", 0, "cost limit in the currency of the model")
	effort := flags.String("effort", "", "how much the model thinks")
	lifetime := flags.Duration("lifetime", time.Hour, "exit after this time, also if the runner is gone")
	keyFile := flags.String("key", "/key", "file with the provider key")
	logFile := flags.String("log", "/run-data/calls.jsonl", "file to record calls in")
	_ = flags.Parse(args)

	m, err := lookupModel(*name)
	if err != nil {
		return err
	}
	key, err := os.ReadFile(*keyFile)
	if err != nil {
		return err
	}
	token := os.Getenv("RUN_TOKEN")
	if token == "" || *limit <= 0 {
		return errors.New("RUN_TOKEN and -limit are required")
	}
	file, err := os.OpenFile(*logFile, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	time.AfterFunc(*lifetime, func() { log.Fatal("lifetime is over") })
	return http.ListenAndServe(":8080", &proxy{
		model: m, key: strings.TrimSpace(string(key)), token: token, limit: *limit, effort: *effort, log: file, cacheKey: randomHex(),
		client: &http.Client{
			Timeout: 10 * time.Minute,
			// A redirect would send the key to another address.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	})
}
