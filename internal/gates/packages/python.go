package packages

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

var (
	pySeparators  = regexp.MustCompile(`[-_.]+`)
	pyRequirement = regexp.MustCompile(`^([A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?)\s*(?:\[[^\]]*\])?\s*(.*)$`)
	pyExact       = regexp.MustCompile(`^={2,3}\s*([0-9][0-9A-Za-z.!+_-]*)$`)
	poetryExact   = regexp.MustCompile(`^(?:==\s*)?([0-9][0-9A-Za-z.!+_-]*)$`)
)

// pyName is the one form of a name that PyPI has several spellings for.
func pyName(name string) string { return strings.ToLower(pySeparators.ReplaceAllString(name, "-")) }

// readTOML takes the way over JSON because that knows "Name" from "name". The
// TOML package takes one for the other, so an agent could show tada another
// version than the package manager reads.
func readTOML(text []byte, to any) error {
	var all map[string]any
	if err := toml.Unmarshal(text, &all); err != nil {
		return err
	}
	data, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, to)
}

// pyAsk reads a requirement as PEP 508 writes it.
func pyAsk(text string, own bool) (ask, error) {
	match := pyRequirement.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return ask{}, fmt.Errorf("the requirement %q", text)
	}
	a := ask{system: PyPI, name: pyName(match[1]), own: own}
	if address, ok := strings.CutPrefix(match[2], "@"); ok {
		a.spec = strings.TrimSpace(match[2])
		a.source, _, _ = strings.Cut(strings.TrimSpace(address), " ")
		return a, nil
	}
	spec, _, _ := strings.Cut(match[2], ";")
	a.spec = strings.Trim(strings.TrimSpace(spec), "()")
	if exact := pyExact.FindStringSubmatch(a.spec); exact != nil {
		a.exact = exact[1]
	}
	return a, nil
}

func pyproject(name string, text []byte) (content, error) {
	var file struct {
		BuildSystem struct {
			Requires []string `json:"requires"`
		} `json:"build-system"`
		Project struct {
			Dependencies         []string            `json:"dependencies"`
			OptionalDependencies map[string][]string `json:"optional-dependencies"`
		} `json:"project"`
		Groups map[string][]any `json:"dependency-groups"`
		Tool   struct {
			UV struct {
				DevDependencies []string         `json:"dev-dependencies"`
				Index           []map[string]any `json:"index"`
				IndexURL        string           `json:"index-url"`
				ExtraIndexURL   []string         `json:"extra-index-url"`
			} `json:"uv"`
			Poetry struct {
				Dependencies    map[string]any `json:"dependencies"`
				DevDependencies map[string]any `json:"dev-dependencies"`
				Group           map[string]struct {
					Dependencies map[string]any `json:"dependencies"`
				} `json:"group"`
				Source []map[string]any `json:"source"`
			} `json:"poetry"`
		} `json:"tool"`
	}
	if err := readTOML(text, &file); err != nil {
		return content{}, err
	}
	var c content
	add := func(own bool, lines ...string) error {
		for _, line := range lines {
			a, err := pyAsk(line, own)
			if err != nil {
				return err
			}
			c.asks = append(c.asks, a)
		}
		return nil
	}
	lines := slices.Concat(file.Project.Dependencies, file.Tool.UV.DevDependencies)
	for _, more := range file.Project.OptionalDependencies {
		lines = append(lines, more...)
	}
	for _, group := range file.Groups {
		for _, entry := range group {
			if line, ok := entry.(string); ok { // otherwise the name of another group
				lines = append(lines, line)
			}
		}
	}
	if err := add(false, lines...); err != nil {
		return content{}, err
	}
	// Installed and run to build the package, and in no lock file.
	if err := add(true, file.BuildSystem.Requires...); err != nil {
		return content{}, err
	}

	poetry := []map[string]any{file.Tool.Poetry.Dependencies, file.Tool.Poetry.DevDependencies}
	for _, group := range file.Tool.Poetry.Group {
		poetry = append(poetry, group.Dependencies)
	}
	for _, group := range poetry {
		for name, value := range group {
			if name == "python" {
				continue
			}
			a := ask{system: PyPI, name: pyName(name), spec: fmt.Sprint(value)}
			version, _ := value.(string)
			if table, ok := value.(map[string]any); ok {
				if directory, ok := table["path"].(string); ok && !isArchive(directory) {
					continue
				}
				version, _ = table["version"].(string)
				for _, key := range []string{"git", "url", "path"} {
					if address, ok := table[key].(string); ok {
						a.source = address
					}
				}
			}
			if exact := poetryExact.FindStringSubmatch(version); exact != nil {
				a.exact = exact[1]
			}
			c.asks = append(c.asks, a)
		}
	}
	// With a lock file, that has the address of each package. Without one, a name
	// can come from any of these. So they are named, and the gate stops.
	uv := file.Tool.UV
	for _, index := range slices.Concat(uv.Index, file.Tool.Poetry.Source) {
		c.unclear = append(c.unclear, fmt.Sprintf("packages can come from the index %v", index["url"]))
	}
	for _, address := range append(uv.ExtraIndexURL, uv.IndexURL) {
		if address != "" {
			c.unclear = append(c.unclear, "packages can come from the index "+address)
		}
	}
	return c, nil
}

func uvLock(_ string, text []byte) (content, error) {
	type file struct {
		URL string `json:"url"`
	}
	var lock struct {
		Package []struct {
			Name    string         `json:"name"`
			Version string         `json:"version"`
			Source  map[string]any `json:"source"`
			Sdist   file           `json:"sdist"`
			Wheels  []file         `json:"wheels"`
		} `json:"package"`
	}
	if err := readTOML(text, &lock); err != nil {
		return content{}, err
	}
	var c content
	for _, entry := range lock.Package {
		p := Package{System: PyPI, Name: pyName(entry.Name), Version: entry.Version}
		registry, isRegistry := entry.Source["registry"].(string)
		switch {
		case entry.Source["virtual"] != nil || entry.Source["editable"] != nil || entry.Source["directory"] != nil:
			c.local = append(c.local, p.Name)
			continue
		case !isRegistry:
			var keys []string
			for _, key := range slices.Sorted(maps.Keys(entry.Source)) {
				keys = append(keys, fmt.Sprint(entry.Source[key]))
			}
			if p.Source = strings.Join(keys, " "); p.Source == "" {
				return content{}, fmt.Errorf("%s has no source", entry.Name)
			}
		case strings.TrimSuffix(registry, "/") != "https://pypi.org/simple":
			p.Source = registry
		default:
			for _, f := range append(entry.Wheels, entry.Sdist) {
				if f.URL != "" && !isPyPIFile(f.URL, entry.Name, entry.Version) {
					p.Source = f.URL
					break
				}
			}
		}
		c.packages = append(c.packages, p)
	}
	return c, nil
}

// isPyPIFile says whether an address is that of a file of this package on PyPI.
// So an entry cannot carry the name of a known package and the file of another.
func isPyPIFile(address, name, version string) bool {
	plain := func(text string) string { return pyName(strings.ReplaceAll(text, "%2B", "+")) }
	return strings.HasPrefix(address, "https://files.pythonhosted.org/packages/") &&
		strings.HasPrefix(plain(path.Base(address)), plain(name+"-"+version)+"-")
}

func poetryLock(_ string, text []byte) (content, error) {
	var lock struct {
		Package []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Source  struct {
				Type      string `json:"type"`
				URL       string `json:"url"`
				Reference string `json:"reference"`
			} `json:"source"`
		} `json:"package"`
	}
	if err := readTOML(text, &lock); err != nil {
		return content{}, err
	}
	var c content
	for _, entry := range lock.Package {
		p := Package{System: PyPI, Name: pyName(entry.Name), Version: entry.Version}
		if entry.Source.Type == "directory" {
			c.local = append(c.local, p.Name)
			continue
		}
		if entry.Source.Type != "" {
			p.Source = strings.TrimSpace(entry.Source.URL + " " + entry.Source.Reference)
		}
		c.packages = append(c.packages, p)
	}
	return c, nil
}

func isRequirements(name string) bool {
	base := path.Base(name)
	return strings.HasSuffix(base, ".txt") &&
		(strings.HasPrefix(base, "requirements") || strings.HasSuffix(base, "requirements.txt") || path.Base(path.Dir(name)) == "requirements")
}

// requirements reads a file for pip.
func requirements(name string, text []byte) (content, error) {
	var c content
	for line := range strings.Lines(strings.ReplaceAll(strings.ReplaceAll(string(text), "\r\n", "\n"), "\\\n", " ")) {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		line, _, _ = strings.Cut(line, " #")
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if strings.HasPrefix(line, "-") {
			option, value, _ := strings.Cut(strings.Replace(line, "=", " ", 1), " ")
			value = strings.TrimSpace(value)
			switch option {
			case "-r", "--requirement":
				if !isRequirements(path.Join(path.Dir(name), value)) {
					c.unclear = append(c.unclear, "tada does not read "+value)
				}
			case "-c", "--constraint", "--require-hashes", "--prefer-binary", "--only-binary", "--no-binary":
			case "-e", "--editable":
				if strings.Contains(value, ":") {
					c.unclear = append(c.unclear, "a package comes from "+value)
				}
			default:
				c.unclear = append(c.unclear, "tada does not know where packages come from with "+line)
			}
			continue
		}
		if strings.HasPrefix(line, ".") || strings.HasPrefix(line, "/") {
			if isArchive(line) {
				c.unclear = append(c.unclear, "a package comes from "+line)
			}
			continue
		}
		line, _, _ = strings.Cut(line, " --") // hashes
		if !pyRequirement.MatchString(line) || strings.Contains(strings.SplitN(line, "@", 2)[0], ":") {
			c.unclear = append(c.unclear, "a package comes from "+line)
			continue
		}
		a, err := pyAsk(line, true)
		if err != nil {
			return content{}, err
		}
		c.asks = append(c.asks, a)
	}
	return c, nil
}
