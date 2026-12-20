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
	out, err := exec.Command("bash", "-c", "set -euo pipefail; ROOT=../..; source ../../dev/seed/lib.sh; protected_patterns").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got, want := protectedpaths.Forgejo(), strings.TrimSpace(string(out)); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
