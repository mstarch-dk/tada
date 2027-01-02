// Package producthosts lists the product hosts that tada knows, and opens one.
package producthosts

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"tada/internal/producthost"
	"tada/internal/producthost/forgejo"
	"tada/internal/producthost/github"
)

// All providers.
var All = []producthost.Provider{github.Provider, forgejo.Provider}

// Open returns the host that the environment of integrations describes. The
// credential decides which: the key of an app is for GitHub (ADR-0025), and a fixed
// token for the Forgejo that stands in for it. A fixed token for GitHub itself
// would belong to a person, who may do more than tada should.
func Open(getenv func(string) string) (producthost.Host, error) {
	api, git, token, app := getenv("GITHUB_API_URL"), getenv("GITHUB_GIT_URL"), getenv("GITHUB_TOKEN"), getenv("GITHUB_APP_ID")
	for _, name := range []string{"GITHUB_API_URL", "GITHUB_GIT_URL"} {
		if getenv(name) == "" {
			return nil, fmt.Errorf("%s is not set", name)
		}
	}
	switch {
	case (token == "") == (app == ""):
		return nil, errors.New("set either GITHUB_APP_ID, or GITHUB_TOKEN for a stand-in")
	case token != "":
		if strings.Contains(strings.ToLower(api+git), "github.com") {
			return nil, errors.New("GITHUB_TOKEN is only for a stand-in; GitHub itself needs GITHUB_APP_ID (docs/adr/0025)")
		}
		return forgejo.New(api, git, token), nil
	}
	installation, file := getenv("GITHUB_APP_INSTALLATION"), getenv("GITHUB_APP_KEY")
	if installation == "" || file == "" {
		return nil, errors.New("GITHUB_APP_ID needs GITHUB_APP_INSTALLATION and GITHUB_APP_KEY, the file with the private key")
	}
	key := func() ([]byte, error) { return os.ReadFile(file) }
	if _, err := key(); err != nil { // to notice a mistake early
		return nil, err
	}
	return github.New(api, git, &github.App{API: api, ID: app, Installation: installation, Key: key}), nil
}
