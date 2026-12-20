// Package protectedpaths has the lists of files that no agent may change
// (docs/adr/0016-protected-paths-and-dogfooding-rules.md).
package protectedpaths

import (
	_ "embed"
	"regexp"
	"strings"
)

var (
	//go:embed common.txt
	common string
	//go:embed tada.txt
	tada string
)

// For returns the patterns for a repository, by the name of its environment.
func For(repository string) []string {
	all := lines(common)
	if repository == "tada" {
		all = append(all, lines(tada)...)
	}
	return all
}

// Match says whether a pattern covers a path. Upper and lower case are the
// same, as for Forgejo.
func Match(pattern, path string) bool {
	name, inRoot := strings.CutPrefix(pattern, "/")
	expression := strings.ReplaceAll(regexp.QuoteMeta(name), `\*`, "[^/]*")
	start := "(^|/)"
	if inRoot {
		start = "^"
	}
	return regexp.MustCompile("(?is)" + start + expression + "(/|$)").MatchString(path)
}

func lines(list string) []string {
	var patterns []string
	for line := range strings.Lines(list) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			patterns = append(patterns, line)
		}
	}
	return patterns
}

// Forgejo returns common.txt as Forgejo wants it in a branch rule: separated by
// semicolons, where * stops at a dot or a slash and ** does not, and **/name
// does not match a name in the root. protected_patterns in dev/seed/lib.sh does
// the same for the local stack.
func Forgejo() string {
	var patterns []string
	for _, line := range lines(common) {
		line = strings.ReplaceAll(line, "*", "**")
		if name, inRoot := strings.CutPrefix(line, "/"); inRoot {
			patterns = append(patterns, name, name+"/**")
		} else {
			patterns = append(patterns, line, line+"/**", "**/"+line, "**/"+line+"/**")
		}
	}
	return strings.Join(patterns, ";")
}
