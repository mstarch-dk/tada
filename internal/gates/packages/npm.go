package packages

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var npmExact = regexp.MustCompile(`^[=v]*([0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?)$`)

func packageJSON(_ string, text []byte) (content, error) {
	// Not peerDependencies: whoever uses this package installs them, or the lock
	// file has them.
	var file struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		return content{}, err
	}
	var c content
	for _, group := range []map[string]string{file.Dependencies, file.DevDependencies, file.OptionalDependencies} {
		for name, spec := range group {
			a := ask{system: NPM, name: name, spec: spec}
			if alias, ok := strings.CutPrefix(spec, "npm:"); ok {
				if at := strings.LastIndex(alias, "@"); at > 0 {
					a.name, spec = alias[:at], alias[at+1:]
				} else {
					a.name, spec = alias, ""
				}
			}
			switch {
			case isLocal(spec):
				continue
			case strings.HasPrefix(spec, "catalog:"): // the lock file has the version
			case strings.ContainsAny(spec, ":/"): // git, GitHub or any address
				a.source = spec
			default:
				if match := npmExact.FindStringSubmatch(spec); match != nil {
					a.exact = match[1]
				}
			}
			c.asks = append(c.asks, a)
		}
	}
	return c, nil
}

// isLocal says whether a package is a directory of the repository. An archive in
// it is not: nobody can read that in the difference.
func isLocal(spec string) bool {
	for _, prefix := range []string{"workspace:", "link:", "portal:"} {
		if strings.HasPrefix(spec, prefix) {
			return true
		}
	}
	file, ok := strings.CutPrefix(spec, "file:")
	return ok && !isArchive(file)
}

func isArchive(name string) bool {
	for _, suffix := range []string{".tgz", ".tar.gz", ".tar", ".zip", ".whl"} {
		if strings.HasSuffix(strings.ToLower(name), suffix) {
			return true
		}
	}
	return false
}

func packageLock(_ string, text []byte) (content, error) {
	var file struct {
		Packages map[string]struct {
			Name     string `json:"name"`
			Version  string `json:"version"`
			Resolved string `json:"resolved"`
			Link     bool   `json:"link"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(text, &file); err != nil {
		return content{}, err
	}
	if file.Packages == nil {
		return content{}, errors.New("a lock file of npm 6 or older; npm 7 or newer writes one that tada can read")
	}
	var c content
	for key, entry := range file.Packages {
		if key == "" {
			continue // the repository itself
		}
		name := entry.Name
		at := strings.LastIndex("/"+key, "/node_modules/")
		if name == "" && at >= 0 {
			name = key[at+len("node_modules/"):]
		}
		if at < 0 || entry.Link {
			if name == "" {
				name = path.Base(key)
			}
			c.local = append(c.local, name)
			continue
		}
		if entry.Version == "" && entry.Resolved == "" {
			return content{}, fmt.Errorf("%s has no version", key)
		}
		c.packages = append(c.packages, Package{System: NPM, Name: name, Version: entry.Version, Source: npmSource(name, entry.Version, entry.Resolved)})
	}
	return c, nil
}

// npmSource returns nothing for the address that the public registry has for
// exactly this package, and the address for every other one. So an entry cannot
// carry the name of a known package and the address of another.
func npmSource(name, version, address string) string {
	number, _, _ := strings.Cut(version, "+")
	if address == "" || address == "https://registry.npmjs.org/"+name+"/-/"+path.Base(name)+"-"+number+".tgz" {
		return ""
	}
	return address
}

func pnpmLock(_ string, text []byte) (content, error) {
	var c content
	decoder := yaml.NewDecoder(bytes.NewReader(text))
	for documents := 0; ; documents++ { // pnpm can keep its own version in one before
		var file struct {
			LockfileVersion string `yaml:"lockfileVersion"`
			Importers       map[string]pnpmImporter
			Root            pnpmImporter `yaml:",inline"` // without a workspace, before version 9
			Packages        map[string]struct {
				Name, Version string
				Resolution    struct{ Tarball, Type, Repo, Commit, Directory string }
			}
		}
		err := decoder.Decode(&file)
		if errors.Is(err, io.EOF) && documents > 0 {
			return c, nil
		}
		if err != nil {
			return content{}, err
		}
		if version, err := strconv.ParseFloat(file.LockfileVersion, 64); err != nil || version < 6 {
			return content{}, fmt.Errorf("the version %q of the lock file; tada reads 6 and newer", file.LockfileVersion)
		}
		for _, importer := range file.Importers {
			c.local = append(c.local, importer.local()...)
		}
		c.local = append(c.local, file.Root.local()...)
		for key, entry := range file.Packages {
			id, _, _ := strings.Cut(strings.TrimPrefix(key, "/"), "(") // without the peers
			at := strings.Index(id[min(1, len(id)):], "@") + 1
			if at < 1 {
				return content{}, fmt.Errorf("the entry %q", key)
			}
			p := Package{System: NPM, Name: id[:at], Version: id[at+1:]}
			r := entry.Resolution
			switch {
			case r.Directory != "" || r.Type == "directory":
				c.local = append(c.local, p.Name)
				continue
			case r.Repo != "":
				p.Source = r.Repo + "#" + r.Commit
			case r.Tarball != "":
				p.Source = npmSource(p.Name, p.Version, r.Tarball)
			case !npmExact.MatchString(p.Version):
				p.Source = p.Version
			}
			if p.Source != "" && entry.Version != "" {
				p.Version = entry.Version
			}
			c.packages = append(c.packages, p)
		}
	}
}

type pnpmImporter struct {
	Dependencies         map[string]pnpmEntry
	DevDependencies      map[string]pnpmEntry `yaml:"devDependencies"`
	OptionalDependencies map[string]pnpmEntry `yaml:"optionalDependencies"`
}

type pnpmEntry struct{ Version string }

func (i pnpmImporter) local() (names []string) {
	for _, group := range []map[string]pnpmEntry{i.Dependencies, i.DevDependencies, i.OptionalDependencies} {
		for name, entry := range group {
			if strings.HasPrefix(entry.Version, "link:") {
				names = append(names, name)
			}
		}
	}
	return names
}
