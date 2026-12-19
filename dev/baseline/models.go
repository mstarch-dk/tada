package main

import "fmt"

// price is per million tokens, without VAT.
type price struct {
	Input, CacheRead, CacheWrite, CacheWrite1h, Output float64
}

// model is a route to a provider that takes requests in Anthropic's Messages
// format.
type model struct {
	ID       string // name at the provider
	Provider string // also the name of the key file: <provider>.key
	Upstream string
	Currency string
	Price    price
	// Defaults, which -answer and -effort override. Empty means that the
	// default of OpenHands or of the provider applies.
	Answer int    // limit on the tokens of one answer, with thinking
	Effort string // how much the model thinks
}

// Prices were read on 2026-12-19 from
// https://www.hetzner.com/ai/inference-api and
// https://platform.claude.com/docs/en/about-claude/pricing.
// Hetzner caches by itself and has no price for writing to the cache.
var models = map[string]model{
	"glm-5.3": {
		ID: "zai-org/GLM-5.3", Provider: "hetzner", Upstream: "https://inference.hetzner.com", Currency: "EUR",
		Price: price{Input: 0.63, CacheRead: 0.158, CacheWrite: 0.63, CacheWrite1h: 0.63, Output: 2.52},
		// Hetzner ends a request after 300 seconds, and the model writes 110 to
		// 127 tokens per second. Without an effort it uses max, and then thinks
		// until the limit cuts it off.
		Answer: 32000, Effort: "high",
	},
	"sonnet-5.5": {
		ID: "claude-sonnet-5-5", Provider: "anthropic", Upstream: "https://api.anthropic.com", Currency: "USD",
		Price: price{Input: 2, CacheRead: 0.10, CacheWrite: 2.50, CacheWrite1h: 4, Output: 10},
		// The same as GLM 5.3, so that the two can be compared. The model allows
		// 128,000 tokens, but a request without streaming could then run into
		// our timeout of 10 minutes.
		Answer: 32000, Effort: "high",
	},
	// Answers from a script, for tests without cost. One token costs one unit.
	"fake": {
		ID: "fake-model", Provider: "fake", Upstream: "http://fake:8080", Currency: "FAKE",
		Price: price{Input: 1e6, CacheRead: 1e6, CacheWrite: 1e6, CacheWrite1h: 1e6, Output: 1e6},
	},
}

func lookupModel(name string) (model, error) {
	m, ok := models[name]
	if !ok {
		return model{}, fmt.Errorf("unknown model %q", name)
	}
	return m, nil
}

// usage is the part of a Messages response that decides the cost.
type usage struct {
	InputTokens      int64 `json:"input_tokens"`
	CacheReadTokens  int64 `json:"cache_read_input_tokens"`
	CacheWriteTokens int64 `json:"cache_creation_input_tokens"`
	OutputTokens     int64 `json:"output_tokens"`
	CacheCreation    struct {
		OneHour int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

func (p price) cost(u usage) float64 {
	return (float64(u.InputTokens)*p.Input +
		float64(u.CacheReadTokens)*p.CacheRead +
		float64(u.CacheWriteTokens-u.CacheCreation.OneHour)*p.CacheWrite +
		float64(u.CacheCreation.OneHour)*p.CacheWrite1h +
		float64(u.OutputTokens)*p.Output) / 1e6
}
