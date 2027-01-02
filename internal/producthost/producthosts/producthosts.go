// Package producthosts lists the providers of product hosts, and opens the hosts that
// the server administrator has set up.
package producthosts

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"tada/internal/producthost"
	"tada/internal/producthost/forgejo"
	"tada/internal/producthost/github"
	"tada/internal/producthost/hosts"
)

// All providers.
var All = []producthost.Provider{github.Provider, forgejo.Provider}

// Open returns the hosts of the configuration by name: those in the file, or the only
// one, from the variables that there were before the file. An error in one stops all,
// so that a mistake is seen at the start.
func Open(getenv func(string) string) (map[string]producthost.Host, error) {
	all, found, err := hosts.Read(getenv)
	if err != nil {
		return nil, err
	}
	if !found {
		one, err := fromVariables(getenv)
		if err != nil {
			return nil, err
		}
		all = []hosts.Host{one}
	}
	opened := map[string]producthost.Host{}
	for _, h := range all {
		if opened[h.Name], err = open(h); err != nil {
			return nil, fmt.Errorf("the product host %s: %w", h.Name, err)
		}
	}
	return opened, nil
}

// fromVariables: the credential decides which kind it is. The key of an app is for
// GitHub (ADR-0025), and a fixed token for the Forgejo that stands in for it.
func fromVariables(getenv func(string) string) (one hosts.Host, err error) {
	for _, name := range []string{"GITHUB_API_URL", "GITHUB_GIT_URL"} {
		if getenv(name) == "" {
			return one, fmt.Errorf("%s is not set", name)
		}
	}
	token, app := getenv("GITHUB_TOKEN"), getenv("GITHUB_APP_ID")
	one = hosts.Host{Name: hosts.Only, API: getenv("GITHUB_API_URL"), Git: getenv("GITHUB_GIT_URL")}
	switch {
	case (token == "") == (app == ""):
		return one, errors.New("set either GITHUB_APP_ID, or GITHUB_TOKEN for a stand-in")
	case token != "":
		one.Kind, one.Token = forgejo.Provider.Name, token
		return one, nil
	}
	one.Kind, one.App = github.Provider.Name, &hosts.App{ID: app, Installation: getenv("GITHUB_APP_INSTALLATION"), Key: getenv("GITHUB_APP_KEY")}
	if one.App.Installation == "" || one.App.Key == "" {
		return one, errors.New("GITHUB_APP_ID needs GITHUB_APP_INSTALLATION and GITHUB_APP_KEY, the file with the private key")
	}
	return one, nil
}

func open(h hosts.Host) (producthost.Host, error) {
	switch h.Kind {
	case github.Provider.Name:
		if h.App == nil || h.App.ID == "" || h.App.Installation == "" || h.App.Key == "" || h.TokenFile != "" {
			return nil, errors.New("it needs an app with id, installation and key, and no other credential (docs/adr/0025)")
		}
		key := func() ([]byte, error) { return os.ReadFile(h.App.Key) }
		if _, err := key(); err != nil { // to notice a mistake early
			return nil, err
		}
		return github.New(h.API, h.Git, &github.App{API: h.API, ID: h.App.ID, Installation: h.App.Installation, Key: key}), nil
	case forgejo.Provider.Name:
		// A fixed token for GitHub would belong to a person, who may do more than tada should.
		if strings.Contains(strings.ToLower(h.API+h.Git), "github.com") {
			return nil, errors.New("a fixed token is only for a stand-in; GitHub itself needs an app (docs/adr/0025)")
		}
		if h.Token != "" {
			// The hard minimum does not count there, so a real host must not get in this way.
			if !local(h.API) || !local(h.Git) {
				return nil, errors.New("GITHUB_TOKEN is only for a stand-in on this machine or in its network; a real host needs a place in PRODUCT_HOSTS")
			}
			return forgejo.StandIn(h.API, h.Git, h.Token), nil
		}
		if h.TokenFile == "" || h.App != nil {
			return nil, errors.New("it needs a token_file, and no other credential")
		}
		content, err := os.ReadFile(h.TokenFile)
		if err != nil {
			return nil, err
		}
		token := strings.TrimSpace(string(content))
		if token == "" {
			return nil, fmt.Errorf("%s is empty", h.TokenFile)
		}
		return forgejo.New(h.API, h.Git, token), nil
	}
	kinds := make([]string, len(All))
	for i, p := range All {
		kinds[i] = p.Name
	}
	return nil, fmt.Errorf("there is no kind %q; there are %s", h.Kind, strings.Join(kinds, ", "))
}

// local says whether an address is that of this machine, or a name without a dot, as
// services have in compose and in a cluster.
func local(address string) bool {
	at, err := url.Parse(address)
	if err != nil || at.Scheme != "http" || at.Hostname() == "" {
		return false
	}
	if ip := net.ParseIP(at.Hostname()); ip != nil {
		return ip.IsLoopback()
	}
	return !strings.Contains(at.Hostname(), ".")
}
