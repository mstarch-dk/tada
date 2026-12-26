package modelgateway

import (
	"fmt"
	"math"
	"net/http"
	"slices"

	"tada/internal/runtoken"
)

// Provider is everything that the gateway knows about one provider. Each has
// its own file, which registers it. Nothing else names a provider, so a new one
// is a new file and changes no other code.
type Provider struct {
	Name   string // also the name of its key file, <name>.key
	Models []Model
	// Authorize puts the key in the request.
	Authorize func(h http.Header, key string)
	// Encode returns the body to send, as a value for JSON. It refuses what the
	// provider does not have. The run id can help the provider to cache.
	Encode func(req Request, runID string) (any, error)
	// Decode reads an answer with status 200. With an error, the answer still
	// has the usage if it is known, because it must be paid for. It names the
	// limit on tokens StopCutOff, and leaves the input of a call of a tool as it
	// is: checkCalls looks at it.
	Decode func(body []byte) (Answer, error)
	// TooLong is in the provider's error when a conversation no longer fits.
	TooLong string
	// Catalog tells the versions of the models. Nil: a name is always the same
	// model, or the provider does not say.
	Catalog *Catalog
}

// Model is a model under the name that agents ask for, which is its name at
// the provider.
type Model struct {
	Name string
	// MaxTokens is the highest limit per answer. A higher one is refused:
	// providers lower it without an error, or run into a time limit.
	MaxTokens int64
	// Effort is the thinking level if the agent names none.
	Effort string
	Routes []Route
}

// Route is an address of the model, and the data levels whose code may go there
// (ADR-0004). A repository at the level none has no route.
type Route struct {
	Levels   []string
	Endpoint string
	Price    Price
}

// Data levels that allow a provider.
const (
	levelEU       = "eu"
	levelStandard = "standard"
)

// Price is in millionths of a euro per million tokens, without VAT.
type Price struct {
	Input, CacheRead, CacheWrite, Output int64
}

// euro converts a price in euros per million tokens.
func euro(price float64) int64 { return int64(math.Round(price * 1e6)) }

// dollar converts a price in dollars per million tokens, rounded up. The rate is
// the reference rate of the ECB of 2026-12-18. Update it with the prices.
func dollar(price float64) int64 {
	const dollarsPerEuro = 1.0704
	return int64(math.Ceil(price / dollarsPerEuro * 1e6))
}

// Usage is what an answer is paid by. Input is without the cached tokens.
type Usage struct {
	Input      int64 `json:"input_tokens"`
	CacheRead  int64 `json:"cache_read_input_tokens"`
	CacheWrite int64 `json:"cache_creation_input_tokens"`
	Output     int64 `json:"output_tokens"`
}

// cost is in millionths of a euro, rounded up.
func (p Price) cost(u Usage) int64 {
	sum := u.Input*p.Input + u.CacheRead*p.CacheRead + u.CacheWrite*p.CacheWrite + u.Output*p.Output
	return (sum + 999_999) / 1_000_000
}

// highest is the cost of a request before it is sent, with the longest possible
// answer and nothing read from the cache. The number of input tokens is an
// estimate: Anthropic counts about 2.5 characters per token.
func (p Price) highest(body []byte, maxTokens int64) int64 {
	input := max(p.Input, p.CacheWrite)
	return Price{Input: input, Output: p.Output}.cost(Usage{Input: tokens(body), Output: maxTokens})
}

// tokens is an estimate.
func tokens(text []byte) int64 { return int64(len(text))*2/5 + 1 }

// Answer is an answer in Anthropic's Messages format. Agents get it made from
// these fields, and nothing else that a provider sent.
type Answer struct {
	ID           string  `json:"id"`
	Type         string  `json:"type"`
	Role         string  `json:"role"`
	Model        string  `json:"model"`
	Content      []Block `json:"content"`
	StopReason   string  `json:"stop_reason"`
	StopSequence *string `json:"stop_sequence"`
	Usage        *Usage  `json:"usage"`
}

type target struct {
	provider *Provider
	model    Model
}

// targets has every model of every provider, by its name.
var targets = map[string]target{}

// register adds a provider. It panics on a mistake, which the first start or
// test shows. The result only allows calling it in a variable declaration.
func register(p Provider) bool { //nolint:unparam // see above
	if p.Name == runtoken.Fake || p.Name == runtoken.Replay {
		panic("provider " + p.Name + ": model_calls uses this name for calls that no provider answered")
	}
	for _, m := range p.Models {
		if _, twice := targets[m.Name]; twice || m.Name == "" || m.MaxTokens <= 0 || len(m.Routes) == 0 {
			panic(fmt.Sprintf("provider %s: model %q is incomplete or exists twice", p.Name, m.Name))
		}
		for _, r := range m.Routes {
			if r.Price.Input <= 0 || r.Price.CacheRead <= 0 || r.Price.CacheWrite <= 0 || r.Price.Output <= 0 {
				panic(fmt.Sprintf("provider %s: model %q has no price", p.Name, m.Name))
			}
		}
		targets[m.Name] = target{&p, m}
	}
	return true
}

// route returns the address for a data level. There is no fallback to another.
func (t target) route(level string) (Route, bool) {
	for _, r := range t.model.Routes {
		if slices.Contains(r.Levels, level) {
			return r, true
		}
	}
	return Route{}, false
}

// About returns the provider of a model, and the data levels that allow it: none
// for a model that is not approved yet.
func About(model string) (provider string, levels []string) {
	t, ok := targets[model]
	if !ok {
		return "", nil
	}
	for _, r := range t.model.Routes {
		levels = append(levels, r.Levels...)
	}
	slices.Sort(levels)
	return t.provider.Name, slices.Compact(levels)
}

// NamesVersions says whether a provider tells which version of a model answers.
func NamesVersions(provider string) bool {
	for _, t := range targets {
		if t.provider.Name == provider {
			return t.provider.Catalog != nil
		}
	}
	return false
}

// Allows says whether the code of a repository with this data level may go to a
// model. The gateway asks the same for each call; whoever starts something can ask
// before it costs money.
func Allows(model, level string) bool {
	_, ok := targets[model].route(level)
	return ok
}

// Providers returns the names of those that may see the code of a repository with
// this data level.
func Providers(level string) (names []string) {
	for _, t := range targets {
		if _, ok := t.route(level); ok {
			names = append(names, t.provider.Name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}
