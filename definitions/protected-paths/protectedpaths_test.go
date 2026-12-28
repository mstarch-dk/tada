package protectedpaths_test

import (
	"os/exec"
	"strings"
	"testing"

	protectedpaths "tada/definitions/protected-paths"
)

// TestForgejo compares the patterns with those that dev/seed makes, which
// `make dev-protected-paths` tries on a real Forgejo, one by one.
func TestForgejo(t *testing.T) {
	// lib.sh wants jq, which the patterns do not need and a sandbox does not have.
	for name, setting := range map[string]string{"any": "", "tada": "SEED_TADA_PATHS=1; "} {
		out, err := exec.Command("bash", "-c", "set -euo pipefail; jq() { return 1; }; "+setting+"ROOT=../..; source ../../dev/seed/lib.sh; protected_patterns").CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		if got, want := protectedpaths.Forgejo(name), strings.TrimSpace(string(out)); got != want {
			t.Errorf("%s: got  %s\nwant %s", name, got, want)
		}
	}
}

func TestMatch(t *testing.T) {
	for _, test := range []struct {
		pattern, path string
		want          bool
	}{
		{"/.github", ".github/workflows/ci.yml", true},
		{"/.github", "docs/.github/x", false},
		{"CLAUDE.md", "web/CLAUDE.md", true},
		{"CLAUDE.md", "claude.md", true},
		{"CLAUDE.md", "CLAUDE.md.bak", false},
		{"CLAUDE.md", "NOT-CLAUDE.md", false},
		{".claude", "a/.claude/settings.json", true},
		{"vitest.config.*", "web/vitest.config.ts", true},
		{"vitest.config.*", "web/vitestXconfig.ts", false},
		{"*.css", "web/src/styles.css", true},
		{"*.css", "web/src/styles.css.ts", false},
		{"migrations", "db/migrations/1\n.sql", true},
	} {
		if got := protectedpaths.Match(test.pattern, test.path); got != test.want {
			t.Errorf("Match(%q, %q) = %t", test.pattern, test.path, got)
		}
	}
	if len(protectedpaths.For("Tada")) != len(protectedpaths.For("tada")) {
		t.Error("GitHub takes Tada and tada for the same name")
	}
	if len(protectedpaths.For("tada")) <= len(protectedpaths.For("market-radar")) {
		t.Error("the paths of tada's own repository are missing")
	}
}
