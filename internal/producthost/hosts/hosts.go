// Package hosts reads which product hosts the server administrator has set up. The
// file has no secret, only the places where they are. Only integrations has those
// and opens a host (producthosts); api uses the names.
package hosts

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"slices"

	"gopkg.in/yaml.v3"
)

// Host is how to reach one product host.
type Host struct {
	// Name is what a repository has in the database.
	Name string `yaml:"name"`
	// Kind is the name of its provider.
	Kind string `yaml:"kind"`
	// API and Git are its addresses, as rest.API wants them.
	API string `yaml:"api"`
	Git string `yaml:"git"`
	// App is a credential for GitHub (ADR-0025), and TokenFile one for others. Each
	// kind wants its own.
	App       *App   `yaml:"app"`
	TokenFile string `yaml:"token_file"`
	// Token is only for the variables from before the file.
	Token string `yaml:"-"`
}

// App is a GitHub App.
type App struct {
	ID           string `yaml:"id"`
	Installation string `yaml:"installation"`
	Key          string `yaml:"key"` // the file with the private key
}

// Only is the name of the one host of an installation without a file, as the
// migration has written it for each repository of before.
const Only = "github"

// name as the column product_host wants it.
var name = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,61}[a-z0-9])?$`)

// Read returns the hosts in the file PRODUCT_HOSTS. found is false without one.
func Read(getenv func(string) string) (all []Host, found bool, err error) {
	path := getenv("PRODUCT_HOSTS")
	if path == "" {
		return nil, false, nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, true, err
	}
	if all, err = parse(content); err != nil {
		return nil, true, fmt.Errorf("%s: %w", path, err)
	}
	return all, true, nil
}

// Names returns the name of each host.
func Names(getenv func(string) string) ([]string, error) {
	all, found, err := Read(getenv)
	if err != nil {
		return nil, err
	}
	if !found {
		return []string{Only}, nil
	}
	names := make([]string, len(all))
	for i, h := range all {
		names[i] = h.Name
	}
	return names, nil
}

func parse(content []byte) ([]Host, error) {
	var file struct {
		Hosts []Host `yaml:"hosts"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	if err := decoder.Decode(&file); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if len(file.Hosts) == 0 {
		return nil, errors.New("it names no host")
	}
	for i, h := range file.Hosts {
		if !name.MatchString(h.Name) {
			return nil, fmt.Errorf("the name %q: want small letters, digits, dots and hyphens, at most 63", h.Name)
		}
		if slices.ContainsFunc(file.Hosts[:i], func(before Host) bool { return before.Name == h.Name }) {
			return nil, fmt.Errorf("two hosts have the name %s", h.Name)
		}
		if h.Kind == "" {
			return nil, fmt.Errorf("%s: it has no kind", h.Name)
		}
		for _, address := range []string{h.API, h.Git} {
			at, err := url.Parse(address)
			if err != nil || at.Scheme != "https" && at.Scheme != "http" || at.Host == "" || at.User != nil || at.RawQuery != "" || at.Fragment != "" || address[len(address)-1] == '/' {
				return nil, fmt.Errorf("%s: api and git want an address such as https://git.example, without a slash at the end and without a credential", h.Name)
			}
		}
	}
	return file.Hosts, nil
}
