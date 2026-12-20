// Package architecture_test checks that the diagrams keep up with the code.
package architecture_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const root = "../.."

// TestServiceTable compares the table in services.md with cmd/ and compose.
func TestServiceTable(t *testing.T) {
	states := serviceTable(t)
	exists := slices.Concat(binaries(t), composeServices(t), agents(t))

	for _, name := range exists {
		if states[name] != "built" {
			t.Errorf("%s exists but is not marked built in services.md (state %q); update its diagram too", name, states[name])
		}
	}
	for name, state := range states {
		switch {
		case state != "built" && state != "planned":
			t.Errorf("%s has state %q in services.md, want built or planned", name, state)
		case state == "built" && !slices.Contains(exists, name):
			t.Errorf("%s is marked built in services.md, but is neither in cmd/, in compose nor in internal/executor/", name)
		}
	}
}

// TestIndex checks that README.md links to every other file.
func TestIndex(t *testing.T) {
	index := read(t, "README.md")
	files, err := filepath.Glob("*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file != "README.md" && !strings.Contains(index, "\n| ["+file+"]("+file+") |") {
			t.Errorf("%s is missing from the table in README.md", file)
		}
	}
}

// serviceTable returns the state of each service in services.md.
func serviceTable(t *testing.T) map[string]string {
	t.Helper()
	_, rest, found := strings.Cut(read(t, "services.md"), "<!-- services-start")
	table, _, closed := strings.Cut(rest, "<!-- services-end")
	if !found || !closed {
		t.Fatal("services.md: the markers services-start and services-end are missing")
	}
	states := map[string]string{}
	for _, row := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\| *([^|]*?) *\\|").FindAllStringSubmatch(table, -1) {
		if _, twice := states[row[1]]; twice {
			t.Errorf("%s is twice in services.md", row[1])
		}
		states[row[1]] = row[2]
	}
	return states
}

// binaries returns the directories in cmd/.
func binaries(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "cmd"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// agents returns the agents that tada can run, each with a package of its own.
func agents(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "internal/executor"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "fake" {
			names = append(names, entry.Name())
		}
	}
	return names
}

// composeServices returns the services in compose, without the sample that only
// demonstrates hot reload.
func composeServices(t *testing.T) []string {
	t.Helper()
	var file struct {
		Services map[string]struct {
			Profiles []string `yaml:"profiles"`
		} `yaml:"services"`
	}
	if err := yaml.Unmarshal([]byte(read(t, filepath.Join(root, "dev/compose/compose.yaml"))), &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Services) == 0 {
		t.Fatal("no services found in compose.yaml")
	}
	var names []string
	for name, service := range file.Services {
		if !slices.Contains(service.Profiles, "sample") {
			names = append(names, name)
		}
	}
	return names
}

func read(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
