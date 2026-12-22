// Package architecture_test checks that the diagrams keep up with the code.
package architecture_test

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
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
	// web has no process of its own: api serves it.
	exists := slices.Concat(binaries(t), composeServices(t), agents(t), []string{"web"})
	if _, err := os.Stat(filepath.Join(root, "web/package.json")); err != nil {
		t.Error(err)
	}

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

// TestConnections compares the table of allowed connections in services.md
// with the list from which the chart makes the network policies.
func TestConnections(t *testing.T) {
	var values struct {
		Network struct {
			Connections map[string]map[string]int `yaml:"connections"`
			Outside     map[string]bool           `yaml:"outside"`
		} `yaml:"network"`
	}
	if err := yaml.Unmarshal([]byte(read(t, filepath.Join(root, "deploy/helm/tada-deps/values.yaml"))), &values); err != nil {
		t.Fatal(err)
	}
	var allowed []string
	for client, servers := range values.Network.Connections {
		for server, port := range servers {
			allowed = append(allowed, fmt.Sprintf("%s to %s:%d", client, server, port))
		}
	}
	for client, outside := range values.Network.Outside {
		if outside {
			allowed = append(allowed, client+" to outside:443")
		}
	}
	var documented []string
	table := section(t, "connections")
	for _, row := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\| `([^`]+)` \\|").FindAllStringSubmatch(table, -1) {
		documented = append(documented, row[1]+" to "+row[2])
	}
	if len(allowed) == 0 {
		t.Fatal("no connections found in values.yaml")
	}
	for _, connection := range allowed {
		if !slices.Contains(documented, connection) {
			t.Errorf("%s is allowed in values.yaml, but not in the table in services.md", connection)
		}
	}
	for _, connection := range documented {
		if !slices.Contains(allowed, connection) {
			t.Errorf("%s is in the table in services.md, but not allowed in values.yaml", connection)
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

// posterOnly has the connections on the posters that are not in the table of
// allowed connections, which is about the services in a cluster.
var posterOnly = []string{
	"api to dex", "dex to postgres", // only with the real login
	"tada to api", "web to api", // from the machine of a person
	"orchestrator-worker to docker-proxy", "agent-runner to openhands", // only with Docker
	"forwarder to model-gateway", "forwarder to forgejo", "forwarder to package-mirror",
	"forwarder to agentgateway",
}

// TestPosters compares the names, states and connections on the SVG posters
// with the tables in services.md.
func TestPosters(t *testing.T) {
	posters, err := filepath.Glob("*.svg")
	if err != nil {
		t.Fatal(err)
	}
	overview, states := read(t, "overview.md"), serviceTable(t)
	allowed := slices.Clone(posterOnly)
	for _, row := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\| `([^`:]+):").FindAllStringSubmatch(section(t, "connections"), -1) {
		allowed = append(allowed, row[1]+" to "+row[2])
	}

	drawn, connections := map[string]bool{}, 0
	for _, poster := range posters {
		if !strings.Contains(overview, "]("+poster+")") {
			t.Errorf("%s is missing from overview.md", poster)
		}
		for _, element := range elements(t, poster) {
			if name, ok := element["data-service"]; ok {
				drawn[name] = true
				planned := slices.Contains(strings.Fields(element["class"]), "planned")
				if state, known := states[name]; !known {
					t.Errorf("%s: %s is not in the table in services.md", poster, name)
				} else if planned != (state == "planned") {
					t.Errorf("%s: %s is %s, but its border says planned=%t", poster, name, state, planned)
				}
			}
			if from, ok := element["data-from"]; ok {
				connections++
				if connection := from + " to " + element["data-to"]; !slices.Contains(allowed, connection) {
					t.Errorf("%s: %s is not an allowed connection in services.md", poster, connection)
				}
			}
			// GitHub shows a poster as an image, which can load nothing.
			if link, ok := element["href"]; ok && !strings.HasPrefix(link, "#") {
				t.Errorf("%s refers to %s; put it into the file", poster, link)
			}
		}
	}
	for name := range states {
		if !drawn[name] {
			t.Errorf("%s is in the table in services.md, but on no poster", name)
		}
	}
	if connections == 0 {
		t.Error("no connections found on the posters")
	}
}

// elements returns the attributes of each element in an SVG file.
func elements(t *testing.T, file string) []map[string]string {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(read(t, file)))
	var found []map[string]string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return found
		}
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if start, ok := token.(xml.StartElement); ok {
			attributes := map[string]string{}
			for _, attribute := range start.Attr {
				attributes[attribute.Name.Local] = attribute.Value
			}
			found = append(found, attributes)
		}
	}
}

// serviceTable returns the state of each service in services.md.
func serviceTable(t *testing.T) map[string]string {
	t.Helper()
	table := section(t, "services")
	states := map[string]string{}
	for _, row := range regexp.MustCompile("(?m)^\\| `([^`]+)` \\| *([^|]*?) *\\|").FindAllStringSubmatch(table, -1) {
		if _, twice := states[row[1]]; twice {
			t.Errorf("%s is twice in services.md", row[1])
		}
		states[row[1]] = row[2]
	}
	return states
}

// section returns what is between the markers of this name in services.md.
func section(t *testing.T, name string) string {
	t.Helper()
	_, rest, found := strings.Cut(read(t, "services.md"), "<!-- "+name+"-start")
	content, _, closed := strings.Cut(rest, "<!-- "+name+"-end")
	if !found || !closed {
		t.Fatalf("services.md: the markers %s-start and %s-end are missing", name, name)
	}
	return content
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
// demonstrates hot reload and the MCP server that only tests use.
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
		if !slices.Contains(service.Profiles, "sample") && name != "mcp-fixture" {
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
