// Package redact removes secrets from texts before they are stored or shown.
package redact

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Removed stands where a secret was.
const Removed = "[secret removed]"

// secretPatterns find secrets that the caller does not know. They are narrow,
// because a wrong match changes the answer in the replay, such as the code that
// an agent wrote. internal/modelgateway/README.md
// says what they miss.
var secretPatterns = []struct {
	find    *regexp.Regexp
	replace string
}{
	{regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----[\s\S]*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|$)`), Removed},
	{regexp.MustCompile(`\beyJ[\w-]{8,}\.eyJ[\w-]{8,}\.[\w-]{8,}`), Removed}, // JWT, such as a run token
	{regexp.MustCompile(`\bsk-[\w-]{20,}`), Removed},                         // Anthropic, OpenAI
	{regexp.MustCompile(`\b[sr]k_(?:live|test)_\w{10,}`), Removed},           // Stripe
	{regexp.MustCompile(`\b(?:gh[pousr]_\w{20,}|github_pat_\w{20,}|glpat-[\w-]{20,})`), Removed},
	{regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`), Removed},
	{regexp.MustCompile(`\bxox[a-z]-[\w-]{10,}`), Removed},
	{regexp.MustCompile(`\bAIza[\w-]{35}`), Removed},
	// The password in an address.
	{regexp.MustCompile(`(\b[a-zA-Z][\w+.-]*://[^\s/:@"']*:)[^\s/@"']+@`), "${1}" + Removed + "@"},
	{regexp.MustCompile(`(?i)(\bauthorization["']?\s*[:=]\s*["']?(?:basic|bearer|token)\s+)[^\s"'$<{]+`), "${1}" + Removed},
	// A line of an environment, such as DB_PASSWORD=... Not code, which has
	// spaces or lower case, and not a reference such as $OTHER.
	{regexp.MustCompile(`(\b[A-Z][A-Z0-9_]*(?:PASSWORD|PASSWD|SECRET|TOKEN|API_?KEY|ACCESS_KEY|PRIVATE_KEY)[A-Z0-9_]*=["']?)[^\s"'$<({\[]{6,}`), "${1}" + Removed},
}

// Text returns a text without the given secrets, and without those that have a
// known form.
func Text(s string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, Removed)
		}
	}
	for _, p := range secretPatterns {
		s = p.find.ReplaceAllString(s, p.replace)
	}
	return s
}

// Value returns v as decoded JSON without secrets. It works on the decoded
// text, because an escape could hide a secret.
func Value(v any, secrets []string) (any, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return nil, err
	}
	return MapStrings(decoded, func(s string) string { return Text(s, secrets) }), nil
}

// JSON does the same with every string in a JSON value.
func JSON(data json.RawMessage, secrets []string) (json.RawMessage, error) {
	redacted, err := Value(data, secrets)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(redacted); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// MapStrings returns v, which is decoded JSON, with every string changed. Keys
// of objects count too: an agent chooses those of a tool's input.
func MapStrings(v any, change func(string) string) any {
	switch v := v.(type) {
	case string:
		return change(v)
	case json.Number:
		return v
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = MapStrings(e, change)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, e := range v {
			out[change(key)] = MapStrings(e, change)
		}
		return out
	}
	return v
}
