// Package protectedpaths has the lists of files that no agent may change
// (docs/adr/0016-protected-paths-and-dogfooding-rules.md).
package protectedpaths

import (
	_ "embed"
	"strings"
)

//go:embed common.txt
var common string

// Forgejo returns common.txt as Forgejo wants it in a branch rule: separated by
// semicolons, where * stops at a dot or a slash and ** does not, and **/name
// does not match a name in the root. protected_patterns in dev/seed/lib.sh does
// the same for the local stack.
func Forgejo() string {
	var patterns []string
	for line := range strings.Lines(common) {
		line = strings.ReplaceAll(strings.TrimSpace(line), "*", "**")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if name, inRoot := strings.CutPrefix(line, "/"); inRoot {
			patterns = append(patterns, name, name+"/**")
		} else {
			patterns = append(patterns, line, line+"/**", "**/"+line, "**/"+line+"/**")
		}
	}
	return strings.Join(patterns, ";")
}
