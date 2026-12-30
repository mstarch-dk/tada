// Package golang is the provider for Go.
package golang

import (
	"path"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"

	"tada/internal/language"
)

// system is the name of the registry for deps.dev.
const system = "go"

// Provider for Go.
var Provider = &language.Provider{
	Name:    "Go",
	Words:   []string{".go", "golang", "gofmt", "gopls", "golangci", "GOPROXY", "GOPATH", "GOCACHE", "GOSUMDB", "GOTOOLCHAIN"},
	Sandbox: setup,
	Report:  &language.Report{Format: "go", Read: readJSON},
	Tests: &language.Tests{
		Source:   func(file string) bool { return strings.HasSuffix(file, ".go") },
		Needs:    func(file string) bool { return path.Base(file) == "go.mod" },
		Reported: reported,
		Case:     '/',
		CaseIn:   func(name string) string { return strings.ReplaceAll(name, " ", "_") },
	},
	Packages: &language.Packages{
		System: system, Title: "Go",
		Names: regexp.MustCompile(`^[a-z0-9.-]+(/[A-Za-z0-9_~-][A-Za-z0-9._~-]*)*$`),
		Files: map[string]language.File{"go.mod": {Read: goMod}, "go.work": {Read: goWork}},
	},
	Steering:  []string{"go.mod", "go.sum", "go.work", "vendor"},
	Written:   []string{"go.sum", "go.work.sum"},
	Protected: []string{".golangci.*"},
	Cryptography: []*regexp.Regexp{
		regexp.MustCompile(`^\s*(import\s+)?([\w.]+\s+)?"(crypto/(aes|cipher|des|dsa|ecdh|ecdsa|ed25519|elliptic|hkdf|hmac|mlkem|pbkdf2|rand|rc4|rsa|tls|x509)|golang\.org/x/(crypto|oauth2))[/"]`),
	},
	Copies: []string{"vendor"},
}

// The caches are named, because an agent has another home directory. These are
// the places that the tools choose by themselves with this one.
func setup(place language.Place) language.Setup {
	env := map[string]string{
		"GOPATH": place.Home + "/go", "GOCACHE": place.Home + "/.cache/go-build", "GOLANGCI_LINT_CACHE": place.Home + "/.cache/golangci-lint",
	}
	if !place.Mirror {
		env["GOPROXY"] = "off"
	}
	return language.Setup{Env: env}
}

// reported begins with the path of the package, which go.mod decides.
func reported(file, name string, read func(file string) []byte) []string {
	for root := path.Dir(file); ; root = path.Dir(root) {
		if of := modfile.ModulePath(read(path.Join(root, "go.mod"))); of != "" {
			inside := strings.TrimPrefix(path.Dir(file), root+"/")
			if inside == root {
				inside = ""
			}
			return []string{path.Join(of, inside) + "." + name}
		}
		if root == "." || root == "/" {
			return nil
		}
	}
}
