package modelgateway

import (
	"math"
	"net/http"
)

// Anthropic, approved for the level standard: its direct API has no region in
// the EU (ADR-0004). Terms checked on 2026-12-18, prices on 2026-12-20 at
// https://platform.claude.com/docs/en/models/sonnet-5-5/overview.
var _ = register(Provider{
	Name: "anthropic",
	Models: []Model{{
		Name: "claude-sonnet-5-5",
		// The model allows 128,000. Without streaming, such an answer takes
		// longer than the time limit of a request.
		MaxTokens: 32000,
		Effort:    "high",
		Routes: []Route{{
			Levels:   []string{levelStandard},
			Endpoint: "https://api.anthropic.com/v1/messages",
			Price:    Price{Input: dollar(2), CacheRead: dollar(0.10), CacheWrite: dollar(2.50), Output: dollar(10)},
		}},
	}},
	Authorize: func(h http.Header, key string) {
		h.Set("x-api-key", key)
		h.Set("anthropic-version", "2023-06-01")
	},
	Encode:  encodeMessages,
	Decode:  decodeMessages,
	TooLong: "prompt is too long",
})

// dollar converts a price in dollars per million tokens, rounded up. The rate is
// the reference rate of the ECB of 2026-12-18. Update it with the prices.
func dollar(price float64) int64 {
	const dollarsPerEuro = 1.0704
	return int64(math.Ceil(price / dollarsPerEuro * 1e6))
}
