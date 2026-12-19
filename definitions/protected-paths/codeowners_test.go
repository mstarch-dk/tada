// Package protectedpaths_test keeps .github/CODEOWNERS equal to the lists of
// protected paths (docs/adr/0016-protected-paths-and-dogfooding-rules.md).
package protectedpaths_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	root  = "../.."
	owner = "@mstarch-dk"
)

var update = flag.Bool("update", false, "write .github/CODEOWNERS instead of checking it")

// TestCodeowners compares the file with the lists; `make codeowners` writes it.
func TestCodeowners(t *testing.T) {
	want := "# Made from definitions/protected-paths/ by `make codeowners`; do not edit.\n" +
		"# A change to one of these files needs the approval of the owner (ADR-0016).\n"
	for _, list := range []string{"common.txt", "tada.txt"} {
		want += "\n# " + list + "\n"
		for _, pattern := range patterns(t, list) {
			want += pattern + " " + owner + "\n"
		}
	}

	file := filepath.Join(root, ".github/CODEOWNERS")
	if *update {
		if err := os.WriteFile(file, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Error(".github/CODEOWNERS differs from definitions/protected-paths: run `make codeowners` and commit the result")
	}
}

// TestTadaPathsExist finds entries that protect nothing after a file was moved.
func TestTadaPathsExist(t *testing.T) {
	for _, pattern := range patterns(t, "tada.txt") {
		if _, err := os.Stat(filepath.Join(root, pattern)); err != nil {
			t.Errorf("tada.txt names %s, which does not exist", pattern)
		}
	}
}

// patterns returns the lines of a list without comments. It refuses syntax that
// CODEOWNERS reads differently: GitHub skips such a line or splits it.
func patterns(t *testing.T, list string) []string {
	t.Helper()
	content, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for line := range strings.Lines(string(content)) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.ContainsAny(line, " \t![]\\#") {
			t.Errorf("%s: %q does not work in CODEOWNERS", list, line)
		}
		found = append(found, line)
	}
	if len(found) == 0 {
		t.Fatalf("%s has no patterns", list)
	}
	return found
}
