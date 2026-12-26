package modelgateway

import (
	"regexp"

	"tada/internal/redact"
)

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
	data, err := encode(redact.MapStrings(redacted, func(s string) string {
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
