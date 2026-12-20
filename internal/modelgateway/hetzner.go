package modelgateway

import "net/http"

// Hetzner, approved for eu and standard: it runs open models in Germany and
// Finland and stores nothing (ADR-0004). Terms checked on 2026-12-18, prices on
// 2026-12-19 at https://www.hetzner.com/ai/inference-api. It caches by itself
// and has no price for writing to the cache.
//
// A name that no longer exists gets status 401, like a wrong key.
var _ = register(Provider{
	Name: "hetzner",
	Models: []Model{{
		Name: "zai-org/GLM-5.3",
		// Hetzner ends a request after 300 seconds, which is enough for about
		// 33,000 tokens. Above 65,536 it lowers the limit without an error.
		MaxTokens: 32000,
		// Without a level the model uses max, and then thinks until it is cut off.
		Effort: "high",
		Routes: []Route{{
			Levels:   []string{levelEU, levelStandard},
			Endpoint: "https://inference.hetzner.com/v1/messages",
			Price:    Price{Input: euro(0.63), CacheRead: euro(0.158), CacheWrite: euro(0.63), Output: euro(2.52)},
		}},
	}},
	Authorize: func(h http.Header, key string) {
		h.Set("Authorization", "Bearer "+key)
		h.Set("anthropic-version", "2023-06-01")
	},
	Encode:  encodeMessages,
	Decode:  decodeMessages,
	TooLong: "maximum context length",
})
