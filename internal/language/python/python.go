// Package python is the provider for Python.
package python

import (
	"path"
	"regexp"
	"strings"

	"tada/internal/language"
)

// system is the name of the registry for deps.dev.
const system = "pypi"

var preview = regexp.MustCompile(`(?i)[0-9][._-]?(a|b|c|rc|alpha|beta|pre|preview|dev)[._-]?[0-9]*`)

// Provider for Python. Its tools write JUnit.
var Provider = &language.Provider{
	Name:    "Python",
	Words:   []string{".py", "python", "pypi", "pip", "pipenv", "poetry", "uv", "conda", "pytest", "unittest", "mypy", "ruff"},
	Sandbox: setup,
	Tests: &language.Tests{
		Source:   func(file string) bool { return strings.HasSuffix(file, ".py") },
		Reported: func(file, name string, _ func(string) []byte) []string { return language.Dotted(file, name) },
		Case:     '[',
	},
	Packages: &language.Packages{
		System: system, Title: "Python",
		Names: regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`),
		Files: map[string]language.File{
			"pyproject.toml": {Read: pyproject},
			"uv.lock":        {Read: uvLock, Lock: true},
			"poetry.lock":    {Read: poetryLock, Lock: true},

			"pdm.lock": {Lock: true}, "Pipfile.lock": {Lock: true}, "pylock.toml": {Lock: true},
			"Pipfile": {}, "environment.yml": {}, "environment.yaml": {}, "conda-lock.yml": {},
		},
		More: func(file string) (language.File, bool) {
			base := path.Base(file)
			switch {
			case isRequirements(file):
				return language.File{Read: requirements}, true
			case strings.HasPrefix(base, "pylock.") && strings.HasSuffix(base, ".toml"):
				return language.File{Lock: true}, true
			}
			return language.File{}, false
		},
		Preview: preview.MatchString,
		Older: func(day string) (string, string) {
			return "uv lock --exclude-newer " + day, `After that one, run "uv lock" too: it keeps the versions and takes the date out of the lock file`
		},
	},
	Steering:  []string{"pyproject.toml", "uv.lock", "setup.cfg", "setup.py", "requirements*.txt", ".importlinter", "*.pth", "sitecustomize.py"},
	Installed: []string{".venv", "venv", "site-packages"},
	Written:   []string{"uv.lock", "poetry.lock", "pdm.lock", "Pipfile.lock", "pylock.toml", "conda-lock.yml"},
	Protected: []string{
		"pip.conf", "uv.toml",
		"pytest.ini", "pytest.toml", ".pytest.toml", "tox.ini", "conftest.py", ".coveragerc", "mypy.ini", ".mypy.ini", "ruff.toml", ".ruff.toml",
	},
	Cryptography: []*regexp.Regexp{
		regexp.MustCompile(`^\s*(import|from)\s+(cryptography|nacl|bcrypt|argon2|passlib|jwt|jose|authlib|itsdangerous|hmac|secrets|ssl|Crypto(dome)?)\b`),
	},
	Hosts:     []string{"conda.anaconda.org"},
	Elsewhere: []string{"setup.py"},
}

// The cache is named, because an agent has another home directory. This is the
// place that the tool chooses by itself with this one.
func setup(place language.Place) language.Setup {
	env := map[string]string{"UV_CACHE_DIR": place.Home + "/.cache/uv"}
	if !place.Mirror {
		env["UV_OFFLINE"] = "1"
	}
	return language.Setup{Env: env}
}
