// Package changelimits has the limits on the size of a change, for everybody who
// refuses one: the commit of a try and the gate for changed files. What passes
// them, a person can approve (ADR-0042): internal/promotion has no limit of its
// own that refuses. So an agent hears of a change that is too large while it can
// still repair it.
//
// The type of a file is no reason to refuse a change.
package changelimits

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// The limits protect the memory of the worker and the storage. They do not say
// how much a person can judge.
const (
	MaxFiles = 2000
	MaxFile  = 10 << 20 // bytes of one file
	MaxTotal = 32 << 20 // bytes of all new contents
	maxName  = 200      // of a part of a path, in bytes
	maxPath  = 1000
)

// Problems says which limits a change is over, in words for the agent. sizes has
// the size of each changed file by its path, 0 for a deleted one.
func Problems(sizes map[string]int64) []string {
	if len(sizes) > MaxFiles {
		return []string{fmt.Sprintf("The commit changes %d files, and at most %d are allowed.", len(sizes), MaxFiles)}
	}
	var problems, large, long []string
	var total int64
	for _, path := range slices.Sorted(maps.Keys(sizes)) {
		total += sizes[path]
		if sizes[path] > MaxFile {
			large = append(large, path)
		}
		if len(path) > maxPath || slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool { return len(part) > maxName }) {
			long = append(long, path)
		}
	}
	if len(large) > 0 {
		problems = append(problems, fmt.Sprintf("A changed file may have at most %d MB. Too large: %s.", MaxFile>>20, List(large)))
	}
	if total > MaxTotal {
		largest := slices.SortedFunc(maps.Keys(sizes), func(a, b string) int { return int(sizes[b] - sizes[a]) })
		problems = append(problems, fmt.Sprintf("The changed files have %d MB in all, and at most %d are allowed. The largest: %s.",
			total>>20, MaxTotal>>20, List(largest[:min(len(largest), 5)])))
	}
	if len(long) > 0 {
		problems = append(problems, "These paths are too long: "+List(long)+".")
	}
	return problems
}

// List shows names that can come from untrusted code: the first ones, cut, and
// without characters that change how the rest looks.
func List(names []string) string {
	const most = 10
	shown := make([]string, 0, most+1)
	for _, name := range names[:min(len(names), most)] {
		if runes := []rune(name); len(runes) > 120 {
			name = string(runes[:119]) + "…"
		}
		quoted := strconv.QuoteToGraphic(name)
		if quoted == `"`+name+`"` {
			quoted = name
		}
		shown = append(shown, quoted)
	}
	if len(names) > most {
		shown = append(shown, fmt.Sprintf("and %d more", len(names)-most))
	}
	return strings.Join(shown, ", ")
}
