package packages

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"tada/internal/language"
)

// Licences are those that a new package may have.
type Licences struct {
	allowed  []string
	packages map[string]string // by system/name
}

// LicencesFor reads the list for every repository, and that of one of them, by
// the name of its environment.
func LicencesFor(languages language.Set, lists fs.FS, repository string) (Licences, error) {
	all := Licences{packages: map[string]string{}}
	var systems []string
	for _, registry := range languages.Registries() {
		systems = append(systems, registry.System)
	}
	for _, name := range []string{"common", repository} {
		data, err := fs.ReadFile(lists, name+".yaml")
		if errors.Is(err, fs.ErrNotExist) && name != "common" {
			continue
		}
		if err != nil {
			return Licences{}, err
		}
		var file struct {
			Allowed  []string          `yaml:"allowed"`
			Packages map[string]string `yaml:"packages"`
		}
		decoder := yaml.NewDecoder(bytes.NewReader(data))
		decoder.KnownFields(true)
		if err := decoder.Decode(&file); err != nil {
			return Licences{}, fmt.Errorf("licences of %s: %w", name, err)
		}
		for _, id := range file.Allowed {
			if !isLicence(id) {
				return Licences{}, fmt.Errorf("licences of %s: %q is not one identifier", name, id)
			}
		}
		all.allowed = append(all.allowed, file.Allowed...)
		for key, licence := range file.Packages {
			system, _, ok := strings.Cut(key, "/")
			if !ok || !slices.Contains(systems, system) || licence == "" {
				return Licences{}, fmt.Errorf("licences of %s: %q: want one of %s, then / and a name, and a licence", name, key, strings.Join(systems, ", "))
			}
			all.packages[key] = licence
		}
	}
	return all, nil
}

var licenceTokens = regexp.MustCompile(`[()]|[^\s()]+`)

func isLicence(text string) bool {
	return regexp.MustCompile(`^[A-Za-z0-9.+-]+$`).MatchString(text) && !slices.Contains([]string{"AND", "OR", "WITH"}, text)
}

// Of returns the licence of a package as one expression, and whether it is
// allowed. found has what the registry says; a package needs all of them.
func (l Licences) Of(p Package, found []string) (licence string, allowed bool) {
	// What deps.dev says when it does not recognise the text.
	unknown := func(text string) bool { return text == "" || text == "non-standard" }
	if read := l.packages[p.System+"/"+p.Name]; read != "" {
		if len(found) == 0 {
			found = []string{read}
		}
		found = slices.Clone(found)
		for i, text := range found {
			if unknown(text) {
				found[i] = read
			}
		}
	}
	if len(found) == 0 {
		return "unknown", false
	}
	allowed = true
	parts := make([]string, len(found))
	for i, text := range found {
		allowed = allowed && l.allows(text)
		if parts[i] = text; unknown(text) {
			parts[i] = "unknown"
		} else if len(found) > 1 && strings.Contains(text, " ") {
			parts[i] = "(" + text + ")"
		}
	}
	return strings.Join(parts, " AND "), allowed
}

// allows evaluates an expression of SPDX. What it cannot read is not allowed.
func (l Licences) allows(expression string) bool {
	tokens := licenceTokens.FindAllString(expression, -1)
	good := true // of the syntax
	next := func() string {
		if len(tokens) == 0 {
			return ""
		}
		return tokens[0]
	}
	take := func() string {
		token := next()
		if token != "" {
			tokens = tokens[1:]
		}
		return token
	}
	var either func() bool
	one := func() bool {
		token := take()
		if token == "(" {
			allowed := either()
			good = good && take() == ")"
			return allowed
		}
		good = good && isLicence(token)
		if next() == "WITH" { // an exception only adds rights
			take()
			good = good && isLicence(take())
		}
		return slices.Contains(l.allowed, token)
	}
	both := func() bool {
		allowed := one()
		for next() == "AND" {
			take()
			allowed = one() && allowed
		}
		return allowed
	}
	depth := 0
	either = func() bool {
		if depth++; depth > 50 {
			good = false
			return false
		}
		allowed := both()
		for next() == "OR" {
			take()
			allowed = both() || allowed
		}
		return allowed
	}
	return either() && good && len(tokens) == 0
}
