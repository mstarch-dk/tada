package packages

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/require"

	"tada/definitions/licences"
	packageage "tada/definitions/package-age"
	"tada/internal/environment"
	"tada/internal/language/languages"
)

func namesPackages(file string) bool {
	p, _, _ := languages.All.NamesPackages(file)
	return p != nil
}

type texts map[string]string

func (t texts) bytes() map[string][]byte {
	all := map[string][]byte{}
	for name, text := range t {
		all[name] = []byte(text)
	}
	return all
}

const (
	mod      = "module example.com/a\n\ngo 1.27\n\nrequire github.com/google/uuid v1.5.0\n"
	manifest = `{"dependencies": {"lodash": "^4.17.20"}}`
	lock     = `{"lockfileVersion": 3, "packages": {"": {"name": "a"},
		"node_modules/lodash": {"version": "4.17.20", "resolved": "https://registry.npmjs.org/lodash/-/lodash-4.17.20.tgz"}}}`
	pnpm = "lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies:\n      lodash:\n        specifier: ^4.17.20\n        version: 4.17.20\npackages:\n  lodash@4.17.20:\n    resolution: {integrity: sha512-x}\n"
	py   = "[project]\nname = \"a\"\ndependencies = [\"requests>=2\"]\n"
	uv   = "version = 1\n[[package]]\nname = \"a\"\nversion = \"0\"\nsource = { virtual = \".\" }\n" +
		"[[package]]\nname = \"requests\"\nversion = \"2.32.0\"\nsource = { registry = \"https://pypi.org/simple\" }\n" +
		"wheels = [{ url = \"https://files.pythonhosted.org/packages/aa/bb/cc/requests-2.32.0-py3-none-any.whl\" }]\n"
)

// npmEntry adds an entry to lock.
func npmEntry(key, fields string) string {
	return strings.Replace(lock, `"packages": {`, `"packages": {"`+key+`": {`+fields+`},`, 1)
}

func uvEntry(fields string) string { return uv + "[[package]]\n" + fields }

func TestCompare(t *testing.T) {
	const leftPad = `{"dependencies": {"lodash": "^4.17.20", "left-pad": "1.3.0"}}`
	for name, test := range map[string]struct {
		before, after texts
		changes       []string // as "system name version source", with < before the versions of main
		unreadable    string
		unclear       string
	}{
		"nothing":          {before: texts{"go.mod": mod}, after: texts{"go.mod": mod + "\n// x\n"}},
		"go new":           {before: texts{"go.mod": mod}, after: texts{"go.mod": mod + "require golang.org/x/text v0.3.0\n"}, changes: []string{"go golang.org/x/text v0.3.0"}},
		"go changed":       {before: texts{"go.mod": mod}, after: texts{"go.mod": strings.Replace(mod, "v1.5.0", "v1.6.0", 1)}, changes: []string{"go github.com/google/uuid v1.6.0 <v1.5.0"}},
		"go removed":       {before: texts{"go.mod": mod}, after: texts{"go.mod": "module example.com/a\n"}},
		"go second module": {before: texts{"go.mod": mod}, after: texts{"go.mod": mod, "tools/go.mod": strings.Replace(mod, "/a", "/b", 1)}},
		"go replaced": {
			before: texts{"go.mod": mod}, after: texts{"go.mod": mod + "replace github.com/google/uuid => github.com/evil/uuid v1.0.0\n"},
			changes: []string{"go github.com/evil/uuid v1.0.0"},
		},
		"go one version replaced": {
			before: texts{"go.mod": mod}, after: texts{"go.mod": mod + "replace (\n\tgithub.com/google/uuid v1.5.0 => github.com/evil/uuid v1.0.0\n\tgithub.com/google/uuid => ./here\n)\n"},
			changes: []string{"go github.com/evil/uuid v1.0.0"},
		},
		"go directory": {before: texts{"go.mod": mod}, after: texts{"go.mod": mod + "require example.com/b v0.0.0\nreplace example.com/b => ./b\n"}},
		"go workspace": {
			before: texts{"go.mod": mod},
			after:  texts{"go.mod": mod + "require example.com/b v0.0.0\n", "b/go.mod": "module example.com/b\n", "go.work": "go 1.27\n\nuse (\n\t.\n\t./b\n)\n"},
		},
		"go module that only claims to be here": {
			before: texts{"go.mod": mod}, after: texts{"go.mod": mod + "require github.com/evil/b v1.0.0\n", "b/go.mod": "module github.com/evil/b\n"},
			changes: []string{"go github.com/evil/b v1.0.0"},
		},
		"go work replaces": {
			before: texts{"go.mod": mod}, after: texts{"go.mod": mod, "go.work": "go 1.27\n\nuse .\n\nreplace github.com/google/uuid => github.com/evil/uuid v1.0.0\n"},
			changes: []string{"go github.com/evil/uuid v1.0.0"},
		},
		"go broken": {before: texts{"go.mod": mod}, after: texts{"go.mod": mod + "require x\n"}, unreadable: "go.mod"},

		"npm new": {
			before: texts{"package.json": manifest, "package-lock.json": lock},
			after: texts{"package.json": leftPad, "package-lock.json": npmEntry("node_modules/left-pad",
				`"version": "1.3.0", "resolved": "https://registry.npmjs.org/left-pad/-/left-pad-1.3.0.tgz"`)},
			changes: []string{"npm left-pad 1.3.0"},
		},
		"npm in the lock file only": {
			before: texts{"package.json": manifest, "package-lock.json": lock},
			after: texts{"package.json": manifest, "package-lock.json": npmEntry("node_modules/lodash/node_modules/@x/y",
				`"version": "1.0.0", "resolved": "https://registry.npmjs.org/@x/y/-/y-1.0.0.tgz"`)},
			changes: []string{"npm @x/y 1.0.0 indirect"},
		},
		"npm other address": {
			before: texts{"package.json": manifest, "package-lock.json": lock},
			after:  texts{"package.json": manifest, "package-lock.json": strings.Replace(lock, "registry.npmjs.org", "evil.example", 1)}, changes: []string{"npm lodash 4.17.20 https://evil.example/lodash/-/lodash-4.17.20.tgz <4.17.20"},
		},
		"npm address of another package": {
			before: texts{"package.json": manifest, "package-lock.json": lock},
			after:  texts{"package.json": manifest, "package-lock.json": strings.Replace(lock, "org/lodash/-/lodash", "org/evil/-/evil", 1)}, changes: []string{"npm lodash 4.17.20 https://registry.npmjs.org/evil/-/evil-4.17.20.tgz <4.17.20"},
		},
		"npm alias": {
			before: texts{"package.json": manifest, "package-lock.json": lock},
			after: texts{"package.json": `{"dependencies": {"lodash": "^4.17.20", "x": "npm:evil@^1"}}`, "package-lock.json": npmEntry("node_modules/x",
				`"name": "evil", "version": "1.0.0", "resolved": "https://registry.npmjs.org/evil/-/evil-1.0.0.tgz"`)},
			changes: []string{"npm evil 1.0.0"},
		},
		// npm knows "Link" from "link", so tada must too.
		"npm field in other letters": {
			before:  texts{"package.json": manifest, "package-lock.json": lock},
			after:   texts{"package.json": manifest, "package-lock.json": npmEntry("node_modules/evil", `"version": "1.0.0", "Link": true, "Version": "2.0.0"`)},
			changes: []string{"npm evil 1.0.0 indirect"},
		},
		"npm field twice": {
			before:     texts{"package.json": manifest, "package-lock.json": lock},
			after:      texts{"package.json": manifest, "package-lock.json": npmEntry("node_modules/evil", `"version": "1.0.0", "version": "2.0.0"`)},
			unreadable: "package-lock.json",
		},
		"npm workspace": {
			before: texts{"package.json": manifest, "package-lock.json": lock},
			after: texts{
				"package.json": manifest, "web/package.json": `{"dependencies": {"b": "1.0.0", "c": "workspace:*"}}`,
				"package-lock.json": strings.Replace(npmEntry("node_modules/b", `"resolved": "b", "link": true`), `"packages": {`, `"packages": {"b": {"version": "1.0.0"},`, 1),
			},
		},
		"npm lock file forgotten": {
			before: texts{"package.json": manifest, "package-lock.json": lock}, after: texts{"package.json": leftPad, "package-lock.json": lock},
			unclear: "package.json: left-pad 1.3.0 is not in package-lock.json",
		},
		"npm old lock file": {
			before: texts{"package.json": manifest}, after: texts{"package.json": manifest, "package-lock.json": `{"lockfileVersion": 1, "dependencies": {}}`},
			unreadable: "package-lock.json",
		},
		"npm lock file deleted":        {before: texts{"package.json": manifest, "package-lock.json": lock}, after: texts{"package.json": manifest}, unclear: "package-lock.json was deleted"},
		"npm exact without lock file":  {before: texts{"package.json": manifest}, after: texts{"package.json": leftPad}, changes: []string{"npm left-pad 1.3.0"}},
		"npm range without lock file":  {before: texts{"package.json": "{}"}, after: texts{"package.json": manifest}, unclear: "lodash ^4.17.20 does not fix a version"},
		"npm git without lock file":    {before: texts{"package.json": "{}"}, after: texts{"package.json": `{"dependencies": {"x": "evil/x"}}`}, changes: []string{"npm x  evil/x"}},
		"npm archive in the change":    {before: texts{"package.json": "{}"}, after: texts{"package.json": `{"dependencies": {"x": "file:x.tgz", "y": "file:../y"}}`}, changes: []string{"npm x  file:x.tgz"}},
		"npm moved to devDependencies": {before: texts{"package.json": manifest}, after: texts{"package.json": strings.Replace(manifest, "dep", "devDep", 1)}},
		"yarn":                         {before: texts{"package.json": manifest, "yarn.lock": "x"}, after: texts{"package.json": leftPad, "yarn.lock": "y"}, unreadable: "yarn.lock"},
		"yarn forgotten":               {before: texts{"package.json": manifest, "yarn.lock": "x"}, after: texts{"package.json": leftPad, "yarn.lock": "x"}, unclear: "left-pad"},
		"yarn as before":               {before: texts{"package.json": manifest, "yarn.lock": "x"}, after: texts{"package.json": manifest + "\n", "yarn.lock": "x"}},

		"pnpm new": {
			before: texts{"package.json": manifest, "pnpm-lock.yaml": pnpm},
			after: texts{"package.json": manifest, "pnpm-lock.yaml": pnpm + "  '@x/y@1.0.0(react@19.0.0)':\n    resolution: {integrity: sha512-x}\n" +
				"  z@https://codeload.github.com/evil/z/tar.gz/abc:\n    version: 1.0.0\n    resolution: {tarball: https://codeload.github.com/evil/z/tar.gz/abc}\n" +
				"  w@1.0.0:\n    resolution: {type: git, repo: https://evil.example/w, commit: abc}\n"},
			changes: []string{"npm @x/y 1.0.0 indirect", "npm w 1.0.0 https://evil.example/w#abc indirect", "npm z 1.0.0 https://codeload.github.com/evil/z/tar.gz/abc indirect"},
		},
		"pnpm 8": {
			before:  texts{"pnpm-lock.yaml": pnpm},
			after:   texts{"pnpm-lock.yaml": "lockfileVersion: '6.0'\npackages:\n  /lodash@4.17.21:\n    resolution: {integrity: x}\n  /@x/y@1.0.0(z@1.0.0):\n    resolution: {integrity: x}\n"},
			changes: []string{"npm @x/y 1.0.0 indirect", "npm lodash 4.17.21 indirect <4.17.20"},
		},
		"pnpm 7": {before: texts{}, after: texts{"pnpm-lock.yaml": "lockfileVersion: 5.4\npackages: {}\n"}, unreadable: "5.4"},

		"uv new": {
			before:  texts{"pyproject.toml": py, "uv.lock": uv},
			after:   texts{"pyproject.toml": strings.Replace(py, `>=2"`, `>=2", "Typing_Extensions"`, 1), "uv.lock": uvEntry("name = \"typing-extensions\"\nversion = \"4.12.2\"\nsource = { registry = \"https://pypi.org/simple\" }\nsdist = { url = \"https://files.pythonhosted.org/packages/a/b/c/typing_extensions-4.12.2.tar.gz\" }\n")},
			changes: []string{"pypi typing-extensions 4.12.2"},
		},
		"uv file of another package": {
			before: texts{"uv.lock": uv}, after: texts{"uv.lock": strings.Replace(uv, "requests-2.32.0-py3", "evil-2.32.0-py3", 1)},
			changes: []string{"pypi requests 2.32.0 https://files.pythonhosted.org/packages/aa/bb/cc/evil-2.32.0-py3-none-any.whl indirect <2.32.0"},
		},
		"uv other index": {
			before: texts{"uv.lock": uv}, after: texts{"uv.lock": uvEntry("name = \"x\"\nversion = \"1\"\nsource = { registry = \"https://evil.example/simple\" }\n")},
			changes: []string{"pypi x 1 https://evil.example/simple indirect"},
		},
		"uv git": {
			before: texts{"uv.lock": uv}, after: texts{"uv.lock": uvEntry("name = \"x\"\nversion = \"1\"\nsource = { git = \"https://evil.example/x#abc\" }\n")},
			changes: []string{"pypi x 1 https://evil.example/x#abc indirect"},
		},
		"uv field in other letters": {
			before: texts{"uv.lock": uv}, after: texts{"uv.lock": uvEntry("name = \"x\"\nversion = \"1\"\nVersion = \"2\"\nsource = { registry = \"https://pypi.org/simple\" }\n")},
			changes: []string{"pypi x 1 indirect"},
		},
		"uv lock file forgotten":     {before: texts{"pyproject.toml": py, "uv.lock": uv}, after: texts{"pyproject.toml": strings.Replace(py, `>=2"`, `>=2", "x==1"`, 1), "uv.lock": uv}, unclear: "x ==1 is not in uv.lock"},
		"build requirement":          {before: texts{"pyproject.toml": py, "uv.lock": uv}, after: texts{"pyproject.toml": py + "[build-system]\nrequires = [\"hatchling\", \"wheel==0.45.1\"]\n", "uv.lock": uv}, changes: []string{"pypi wheel 0.45.1"}, unclear: "hatchling"},
		"index without a lock file":  {before: texts{"pyproject.toml": py}, after: texts{"pyproject.toml": py + "[[tool.uv.index]]\nurl = \"https://evil.example\"\n"}, unclear: "https://evil.example"},
		"dependency group":           {before: texts{"pyproject.toml": py}, after: texts{"pyproject.toml": py + "[dependency-groups]\ndev = [\"x==1.0\", {include-group = \"y\"}]\n"}, changes: []string{"pypi x 1.0"}},
		"poetry":                     {before: texts{}, after: texts{"poetry.lock": "[[package]]\nname = \"X\"\nversion = \"1\"\n[[package]]\nname = \"y\"\nversion = \"1\"\n[package.source]\ntype = \"git\"\nurl = \"https://evil.example/y\"\n"}, changes: []string{"pypi x 1 indirect", "pypi y 1 https://evil.example/y indirect"}},
		"poetry without a lock file": {before: texts{}, after: texts{"pyproject.toml": "[tool.poetry.dependencies]\npython = \"^3.12\"\nx = \"1.0\"\ny = {path = \"../y\"}\nz = {version = \"^2\", extras = [\"a\"]}\n"}, changes: []string{"pypi x 1.0"}, unclear: "z"},
		"requirements": {
			before:  texts{"requirements.txt": "a==1 # why\n"},
			after:   texts{"requirements.txt": "# all\na==1\nB_c[x]==2.0 \\\n    --hash=sha256:aa ; python_version > '3'\nd @ https://evil.example/d.whl\n-r requirements/dev.txt\n-e .\n", "requirements/dev.txt": "e>=1\n"},
			changes: []string{"pypi b-c 2.0", "pypi d  https://evil.example/d.whl"}, unclear: "requirements/dev.txt: e >=1 does not fix a version",
		},
		"requirements from elsewhere":  {before: texts{"requirements.txt": "a==1\n"}, after: texts{"requirements.txt": "--extra-index-url https://evil.example\na==1\n"}, unclear: "--extra-index-url https://evil.example"},
		"requirements from git":        {before: texts{}, after: texts{"requirements.txt": "git+https://evil.example/x\n"}, unclear: "git+https://evil.example/x"},
		"requirements in another file": {before: texts{}, after: texts{"requirements.txt": "-r more.lst\n"}, unclear: "more.lst"},
		"another language":             {before: texts{}, after: texts{"Cargo.lock": "x"}, unreadable: "Cargo.lock: tada cannot read the packages of Rust"},
		"another language as before":   {before: texts{"a/a.csproj": "x"}, after: texts{"a/a.csproj": "x", "go.mod": "module x\n"}},
		"another language, removed":    {before: texts{"a/a.csproj": "x", "a/packages.lock.json": "x", "b/b.csproj": "x"}, after: texts{"b/b.csproj": "x"}},
		"its lock file deleted":        {before: texts{"Cargo.toml": "x", "Cargo.lock": "x"}, after: texts{"Cargo.toml": "x"}, unclear: "Cargo.lock was deleted, so nothing fixes the versions of Cargo.toml"},
		"its versions deleted":         {before: texts{"src/gradle/libs.versions.toml": "x", "src/gradle/a.gradle": "x"}, after: texts{"src/gradle/a.gradle": "x"}, unclear: "src/gradle/libs.versions.toml was deleted"},
		"lock file of another place":   {before: texts{"a/Cargo.toml": "x", "a/Cargo.lock": "x", "ab/Cargo.toml": "x"}, after: texts{"ab/Cargo.toml": "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			found := Compare(languages.All, test.before.bytes(), test.after.bytes())
			var changes []string
			for _, c := range found.Changes {
				text := strings.TrimRight(strings.Join([]string{c.System, c.Name, c.Version, c.Source}, " "), " ")
				if !c.Direct {
					text += " indirect"
				}
				if len(c.Before) > 0 {
					text += " <" + strings.Join(c.Before, ",")
				}
				require.NotEmpty(t, c.Files)
				changes = append(changes, text)
			}
			require.ElementsMatch(t, test.changes, changes)
			for _, check := range []struct {
				want string
				got  []string
			}{{test.unreadable, found.Unreadable}, {test.unclear, found.Unclear}} {
				if check.want == "" {
					require.Empty(t, check.got)
				} else {
					require.Len(t, check.got, 1)
					require.Contains(t, check.got[0], check.want)
				}
			}
		})
	}
}

// TestIs has the whole family of names of each ecosystem that nothing here reads,
// and names that look like them.
func TestIs(t *testing.T) {
	for of, names := range map[string]string{
		"Rust":    "Cargo.toml crates/a/Cargo.toml Cargo.lock",
		"PHP":     "composer.json composer.lock",
		"Ruby":    "Gemfile Gemfile.lock gems.rb gems.locked a.gemspec gemfiles/rails_8.gemfile gemfiles/rails_8.gemfile.lock",
		"Java":    "pom.xml build.gradle settings.gradle build.gradle.kts app/settings.gradle.kts gradle/libs.versions.toml gradle.properties gradle.lockfile buildscript-gradle.lockfile gradle/dependency-locks/a.lockfile .mvn/extensions.xml gradle/wrapper/gradle-wrapper.properties .mvn/wrapper/maven-wrapper.properties ivy.xml build.sbt",
		"Swift":   "Package.swift Package@swift-5.9.swift Package.resolved App.xcodeproj/project.pbxproj Podfile Podfile.lock a.podspec Cartfile Cartfile.resolved",
		"Dart":    "pubspec.yaml pubspec.lock pubspec_overrides.yaml",
		"Elixir":  "mix.exs mix.lock rebar.config",
		"C++":     "conanfile.txt conanfile.py vcpkg.json",
		"Haskell": "a.cabal stack.yaml cabal.project",
	} {
		for name := range strings.FieldsSeq(names) {
			found := Compare(languages.All, nil, texts{name: "x"}.bytes())
			require.True(t, namesPackages(name), name)
			require.Len(t, found.Unreadable, 1, name)
			require.Contains(t, found.Unreadable[0], name+": tada cannot read the packages of "+of)
		}
	}
	// Known, and still nobody reads them.
	for name := range strings.FieldsSeq("yarn.lock Pipfile packages.config packages.a.config a.nuspec paket.dependencies paket.references paket.lock PACKAGES.LOCK.JSON") {
		found := Compare(languages.All, nil, texts{name: "x"}.bytes())
		require.Len(t, found.Unreadable, 1, name)
		require.Contains(t, found.Unreadable[0], name+": tada cannot read this kind of file")
	}
	for name := range strings.FieldsSeq("src/a/a.csproj a.fsproj a.vbproj build.proj web.esproj A.CSPROJ a.csproj.user a.projitems Directory.Build.props directory.packages.props Directory.Build.targets " +
		"eng/Versions.props packages.lock.json packages.a.lock.json .config/dotnet-tools.json") {
		require.Len(t, Compare(languages.All, nil, texts{name: "x"}.bytes()).Unreadable, 1, "%s: it is read, and this is not one", name)
	}
	for name := range strings.FieldsSeq("main.go go.sum a.py setup.py setup.cfg a.ts tsconfig.json vite.config.ts pnpm-workspace.yaml PACKAGE.json project.json Makefile a.cs a.rs a.swift " +
		"web/props.ts props targets extensions.xml a.properties a.lockfile gemfile/a.go a.csproj/x.go a.proj.md App.xcodeproj/x.xcscheme README.md config.toml packages/config.ts") {
		require.False(t, namesPackages(name), name)
	}
}

func TestLicences(t *testing.T) {
	lists := fstest.MapFS{
		"common.yaml": {Data: []byte("allowed: [MIT, Apache-2.0, ISC]\npackages: {pypi/read: MIT, npm/copyleft: MIT}\n")},
		"one.yaml":    {Data: []byte("allowed: [LGPL-3.0-only]\n")},
	}
	common, err := LicencesFor(languages.All, lists, "other")
	require.NoError(t, err)
	one, err := LicencesFor(languages.All, lists, "one")
	require.NoError(t, err)
	for _, test := range []struct {
		name  string
		found []string
		says  string
		want  bool
	}{
		{"x", []string{"MIT"}, "MIT", true},
		{"x", []string{"GPL-3.0-only"}, "GPL-3.0-only", false},
		{"x", []string{"GPL-3.0-only OR MIT"}, "GPL-3.0-only OR MIT", true},
		{"x", []string{"GPL-3.0-only AND MIT"}, "GPL-3.0-only AND MIT", false},
		{"x", []string{"MIT", "GPL-3.0-only"}, "MIT AND GPL-3.0-only", false},
		{"x", []string{"MIT OR GPL-3.0-only", "ISC"}, "(MIT OR GPL-3.0-only) AND ISC", true},
		{"x", []string{"(GPL-3.0-only AND MIT) OR (ISC AND Apache-2.0 WITH LLVM-exception)"}, "(GPL-3.0-only AND MIT) OR (ISC AND Apache-2.0 WITH LLVM-exception)", true},
		{"x", []string{"MIT AND"}, "MIT AND", false},
		{"x", []string{"(MIT"}, "(MIT", false},
		{"x", []string{"MIT GPL-3.0-only"}, "MIT GPL-3.0-only", false},
		{"x", []string{"MIT OR"}, "MIT OR", false},
		{"x", nil, "unknown", false},
		{"x", []string{"non-standard"}, "unknown", false},
		{"read", nil, "MIT", true},
		{"read", []string{"non-standard", "ISC"}, "MIT AND ISC", true},
		{"read", []string{"GPL-3.0-only"}, "GPL-3.0-only", false}, // it replaces nothing
	} {
		says, allowed := common.Of(Package{System: "pypi", Name: test.name}, test.found)
		require.Equal(t, test.want, allowed, "%s %q", test.name, test.found)
		require.Equal(t, test.says, says)
	}
	_, allowed := one.Of(Package{System: "go", Name: "x"}, []string{"LGPL-3.0-only"})
	require.True(t, allowed)
	_, allowed = common.Of(Package{System: "go", Name: "x"}, []string{strings.Repeat("(", 100) + "MIT" + strings.Repeat(")", 100)})
	require.False(t, allowed)

	for _, content := range []string{"allowed: [MIT OR ISC]", "packages: {x: MIT}", "packages: {npm/x: ''}", "denied: [x]"} {
		_, err := LicencesFor(languages.All, fstest.MapFS{"common.yaml": {Data: []byte(content)}}, "x")
		require.Error(t, err, content)
	}
	for _, name := range environment.Names() {
		_, err := LicencesFor(languages.All, licences.Files, name)
		require.NoError(t, err)
	}
}

func TestDaysFor(t *testing.T) {
	lists := fstest.MapFS{"common.yaml": {Data: []byte("days: 7")}, "one.yaml": {Data: []byte("days: 0")}, "two.yaml": {Data: []byte("days: 30")}}
	for name, want := range map[string]int{"other": 7, "one": 0, "two": 30} {
		days, err := DaysFor(lists, name)
		require.NoError(t, err)
		require.Equal(t, want, days, name)
	}
	for _, content := range []string{"", "days:", "days: -1", "days: 366", "days: x", "day: 7"} {
		_, err := DaysFor(fstest.MapFS{"common.yaml": {Data: []byte("days: 7")}, "x.yaml": {Data: []byte(content)}}, "x")
		require.Error(t, err, content)
	}
	_, err := DaysFor(fstest.MapFS{}, "x")
	require.Error(t, err)
	// Each file is for a repository that exists, and tada can read it.
	files, err := fs.Glob(packageage.Files, "*.yaml")
	require.NoError(t, err)
	for _, file := range files {
		name := strings.TrimSuffix(file, ".yaml")
		require.True(t, name == "common" || slices.Contains(environment.Names(), name), file)
		_, err := DaysFor(packageage.Files, name)
		require.NoError(t, err, file)
	}
}

func TestMirror(t *testing.T) {
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.RequestURI {
		case "/deps/npm/%40x%2Fy/1.0.0":
			_, _ = w.Write([]byte(`{"versionKey": {}, "publishedAt": "2020-08-13T16:53:54Z", "licenses": ["MIT"], "advisoryKeys": [{"id": "GHSA-b"}, {"id": "GHSA-a"}]}`))
		case "/deps/go/example.com%2Fx/v2.0.0%2Bincompatible":
			if asked.Add(1) < 3 {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			_, _ = w.Write([]byte(`{}`))
		case "/deps/npm/%40x%2Fy":
			_, _ = w.Write([]byte(`{"versions": [{"versionKey": {"version": "1.0.0"}, "publishedAt": "2020-08-13T16:53:54Z"}, {"versionKey": {"version": "2.0.0"}, "isDeprecated": true}]}`))
		case "/deps/npm/refused/1.0.0":
			w.WriteHeader(http.StatusForbidden)
		case "/deps/npm/broken/1.0.0":
			_, _ = w.Write([]byte(`<html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	mirror := Mirror{Address: strings.TrimPrefix(server.URL, "http://"), Pause: time.Millisecond}
	find := func(system, name, version string) (Info, error) {
		return mirror.Find(t.Context(), Package{System: system, Name: name, Version: version})
	}
	info, err := find("npm", "@x/y", "1.0.0")
	require.NoError(t, err)
	require.Equal(t, Info{Known: true, Published: time.Date(2020, 8, 13, 16, 53, 54, 0, time.UTC), Licences: []string{"MIT"}, Advisories: []string{"GHSA-a", "GHSA-b"}}, info)
	releases, err := mirror.Releases(t.Context(), Package{System: "npm", Name: "@x/y"})
	require.NoError(t, err)
	require.Equal(t, []Release{{Version: "1.0.0", Published: info.Published}, {Version: "2.0.0", Deprecated: true}}, releases)
	for _, name := range []string{"gone", "../x"} {
		releases, err = mirror.Releases(t.Context(), Package{System: "npm", Name: name})
		require.NoError(t, err)
		require.Empty(t, releases)
	}
	info, err = find("go", "example.com/x", "v2.0.0+incompatible")
	require.NoError(t, err)
	require.True(t, info.Known)
	require.EqualValues(t, 3, asked.Load())
	for _, name := range []string{"gone", "../../x", "a b", "x?y", "x%2Fy", ""} {
		info, err = find("npm", name, "1.0.0")
		require.NoError(t, err)
		require.False(t, info.Known, name)
	}
	// Nobody could answer: that is not the fault of the change.
	for _, name := range []string{"refused", "broken"} {
		_, err = find("npm", name, "1.0.0")
		require.Error(t, err, name)
	}
}
