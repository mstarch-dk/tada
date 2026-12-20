package modelgateway

import (
	"encoding/json"
	"regexp"
	"strings"
)

const removed = "[secret removed]"

// secretPatterns find secrets that the gateway does not know. They are narrow,
// because a wrong match changes the answer in the replay, such as the code that
// an agent wrote. README.md says what they miss.
var secretPatterns = []struct {
	find    *regexp.Regexp
	replace string
}{
	{regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----[\s\S]*?(?:-----END [A-Z0-9 ]*PRIVATE KEY(?: BLOCK)?-----|$)`), removed},
	{regexp.MustCompile(`\beyJ[\w-]{8,}\.eyJ[\w-]{8,}\.[\w-]{8,}`), removed}, // JWT, such as a run token
	{regexp.MustCompile(`\bsk-[\w-]{20,}`), removed},                         // Anthropic, OpenAI
	{regexp.MustCompile(`\b[sr]k_(?:live|test)_\w{10,}`), removed},           // Stripe
	{regexp.MustCompile(`\b(?:gh[pousr]_\w{20,}|github_pat_\w{20,}|glpat-[\w-]{20,})`), removed},
	{regexp.MustCompile(`\b(?:AKIA|ASIA)[A-Z0-9]{16}\b`), removed},
	{regexp.MustCompile(`\bxox[a-z]-[\w-]{10,}`), removed},
	{regexp.MustCompile(`\bAIza[\w-]{35}`), removed},
	// The password in an address.
	{regexp.MustCompile(`(\b[a-zA-Z][\w+.-]*://[^\s/:@"']*:)[^\s/@"']+@`), "${1}" + removed + "@"},
	{regexp.MustCompile(`(?i)(\bauthorization["']?\s*[:=]\s*["']?(?:basic|bearer|token)\s+)[^\s"'$<{]+`), "${1}" + removed},
	// A line of an environment, such as DB_PASSWORD=... Not code, which has
	// spaces or lower case, and not a reference such as $OTHER.
	{regexp.MustCompile(`(\b[A-Z][A-Z0-9_]*(?:PASSWORD|PASSWD|SECRET|TOKEN|API_?KEY|ACCESS_KEY|PRIVATE_KEY)[A-Z0-9_]*=["']?)[^\s"'$<({\[]{6,}`), "${1}" + removed},
}

// redact returns v as decoded JSON without secrets. It works on the decoded
// text, because an escape could hide a secret.
func redact(v any, secrets []string) (any, error) {
	data, err := encode(v)
	if err != nil {
		return nil, err
	}
	var decoded any
	if err := decodeStrict(data, &decoded); err != nil {
		return nil, err
	}
	return mapStrings(decoded, func(s string) string { return Redact(s, secrets) }), nil
}

// Redact returns a text without the given secrets, and without those that have
// a known form.
func Redact(s string, secrets []string) string {
	for _, secret := range secrets {
		if secret != "" {
			s = strings.ReplaceAll(s, secret, removed)
		}
	}
	for _, p := range secretPatterns {
		s = p.find.ReplaceAllString(s, p.replace)
	}
	return s
}

// RedactJSON does the same with every string in a JSON value.
func RedactJSON(data json.RawMessage, secrets []string) (json.RawMessage, error) {
	redacted, err := redact(data, secrets)
	if err != nil {
		return nil, err
	}
	return encode(redacted)
}

// volatile is what changes when the same run is done again: when something
// happened, how long it took, and generated names. Everything else counts. If
// something is missing here, a replay fails. If there were too much, it could
// give the answer to another question.
var volatile = []struct {
	find *regexp.Regexp
	name string
}{
	{regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`), "[id]"},
	// 2026-12-20, 2026-12-20T10:11:12.345Z, 2026-12-20 10:11:12 +0100
	{regexp.MustCompile(`\b\d{4}-\d\d-\d\d(?:[T ]\d\d:\d\d(?::\d\d(?:[.,]\d+)?)?(?: ?(?:Z\b|[+-]\d\d:?\d\d\b))?)?`), "[time]"},
	// Dec 20 10:11 from ls, and Sun Dec 20 10:11:12 2026 from git and date
	{regexp.MustCompile(`\b(?:(?:Mon|Tue|Wed|Thu|Fri|Sat|Sun),? )?(?:Jan|Feb|Mar|Apr|May|Jun|Jul|Aug|Sep|Oct|Nov|Dec) {1,2}\d{1,2} {1,2}(?:\d\d:\d\d(?::\d\d)?(?: [A-Z]{3,4})?(?: \d{4})?|\d{4})\b`), "[time]"},
	{regexp.MustCompile(`\b\d\d:\d\d:\d\d(?:[.,]\d+)?\b`), "[time]"},
	{regexp.MustCompile(`\b(?:\d+m)?\d+(?:\.\d+)? ?(?:ns|µs|ms|s|seconds)\b`), "[duration]"},
	// The first part below /tmp, if it has a digit or is from mktemp
	{regexp.MustCompile(`/tmp/(?:tmp\.\w+|[\w.-]*\d[\w.-]*)`), "/tmp/[name]"},
}

// matchHash says which requests are the same for replay: those that are equal
// after redaction, apart from what is volatile. It includes the model and all
// settings, because another question gets another answer.
func matchHash(redacted any) (string, error) {
	data, err := encode(mapStrings(redacted, func(s string) string {
		for _, v := range volatile {
			s = v.find.ReplaceAllString(s, v.name)
		}
		return s
	}))
	if err != nil {
		return "", err
	}
	return hash(data), nil
}

// mapStrings returns v, which is decoded JSON, with every string changed. Keys
// of objects count too: an agent chooses those of a tool's input.
func mapStrings(v any, change func(string) string) any {
	switch v := v.(type) {
	case string:
		return change(v)
	case json.Number:
		return v
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = mapStrings(e, change)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, e := range v {
			out[change(key)] = mapStrings(e, change)
		}
		return out
	}
	return v
}
