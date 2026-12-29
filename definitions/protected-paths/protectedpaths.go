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
	if own(repository) {
		all = append(all, lines(tada)...)
	}
	return all
}

// own says whether the longer list counts. GitHub takes upper and lower case for
// the same name.
func own(repository string) bool { return strings.EqualFold(repository, "tada") }

// Codeowners returns .github/CODEOWNERS for a repository, which GitHub reads on
// main: a change to a file on the lists needs the approval of the owner.
func Codeowners(repository, owner string) string {
	made := "definitions/protected-paths/ by `make codeowners`"
	if !own(repository) {
		made = "definitions/protected-paths/ of tada by `go run ./cmd/protection codeowners " + repository + "`"
	}
	var text strings.Builder
	text.WriteString("# Made from " + made + "; do not edit.\n" +
		"# A change to one of these files needs the approval of the owner (ADR-0016).\n")
	add := func(name, list string) {
		text.WriteString("\n# " + name + "\n")
		for _, pattern := range lines(list) {
			text.WriteString(pattern + " @" + owner + "\n")
		}
	}
	add("common.txt", common)
	if own(repository) {
		add("tada.txt", tada)
	}
	return text.String()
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

// Forgejo returns the patterns for a repository as Forgejo wants it in a branch rule: separated by
// semicolons, where * stops at a dot or a slash and ** does not, and **/name
// does not match a name in the root. protected_patterns in dev/seed/lib.sh does
// the same for the local stack.
func Forgejo(repository string) string {
	var patterns []string
	for _, line := range For(repository) {
		line = strings.ReplaceAll(line, "*", "**")
		if name, inRoot := strings.CutPrefix(line, "/"); inRoot {
			patterns = append(patterns, name, name+"/**")
		} else {
			patterns = append(patterns, line, line+"/**", "**/"+line, "**/"+line+"/**")
		}
	}
	return strings.Join(patterns, ";")
}
