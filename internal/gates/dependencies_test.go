package gates

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gates/packages"
	"tada/internal/gates/rule"
	"tada/internal/language/languages"
)

// registry knows some packages, by system, name and version.
type registry map[string]packages.Info

func (r registry) Find(_ context.Context, p packages.Package) (packages.Info, error) {
	if p.Name == "outage" {
		return packages.Info{}, errors.New("no answer")
	}
	return r[p.System+" "+p.Name+" "+p.Version], nil
}

func (r registry) Releases(_ context.Context, p packages.Package) ([]packages.Release, error) {
	if p.Name == "no-list" {
		return nil, errors.New("no list")
	}
	var releases []packages.Release
	for key, info := range r {
		if version, ok := strings.CutPrefix(key, p.System+" "+p.Name+" "); ok {
			releases = append(releases, packages.Release{Version: version, Published: info.Published, Deprecated: version == "1.9.0"})
		}
	}
	return releases, nil
}

// TestAge has versions on both sides of the days that a repository waits, and
// those that need not wait.
func TestAge(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 30, 0, time.UTC)
	const day = 24 * time.Hour
	version := func(age time.Duration, advisories ...string) packages.Info {
		return packages.Info{Known: true, Published: now.Add(-age), Licences: []string{"MIT"}, Advisories: advisories}
	}
	undated := func(advisories ...string) packages.Info {
		return packages.Info{Known: true, Licences: []string{"MIT"}, Advisories: advisories}
	}
	all := registry{
		"npm a 1.0.0": version(7 * day), "npm a 1.0.1": version(7*day - time.Second), "npm a 1.0.2": version(time.Hour), "npm a 1.0.3": version(-time.Hour), "npm a 1.0.4": undated(),
		"go example.com/a v1.0.0": version(7*day - time.Second), "pypi a 1.0": version(7*day - time.Second),
		// Only the new version repairs it.
		"npm only 1.0.0": version(300*day, "OLD", "BOTH"), "npm only 1.1.0": version(30*day, "OLD", "BOTH"), "npm only 1.1.1": version(day, "BOTH"),
		"npm only 1.1.2": version(day, "BOTH", "NEW"), "npm only 1.1.3": version(day, "OLD", "BOTH"), "npm only 1.1.4": undated(),
		"npm only 0.9.0": version(400 * day), "npm only 1.1.0-rc.1": version(31*day, "OLD", "BOTH"), "npm only 2.0.0": version(20 * day),
		// Its makers withdrew it, so nobody is sent there.
		"npm only 1.9.0": version(9 * day),
		// An older version has the repair too.
		"npm older 1.0.0": version(300*day, "OLD"), "npm older 1.1.0": version(200 * day), "npm older 1.2.0": version(day),
		// The older one has another known vulnerability, so the gate refuses it.
		"npm worse 1.0.0": version(300*day, "OLD"), "npm worse 1.1.0": version(200*day, "OTHER"), "npm worse 1.2.0": version(day),
		// The older one repairs only one of two.
		"npm half 1.0.0": version(300*day, "ONE", "TWO"), "npm half 1.1.0": version(200*day, "TWO"), "npm half 1.2.0": version(day),
		"npm no-list 1.0.0": version(300*day, "OLD"), "npm no-list 1.1.0": version(day),
		"pypi only 1.0": version(300*day, "OLD"), "pypi only 1.1": version(day),
		"go example.com/only v1.0.0": version(300*day, "OLD"), "go example.com/only v1.1.0": version(day),
	}
	npm := func(name, version string) map[string]string {
		return map[string]string{"package.json": `{"dependencies": {"` + name + `": "` + version + `"}}`}
	}
	const early = "let through because they repair a known vulnerability of the version on main that no older version repairs (1): "
	for name, test := range map[string]struct {
		before, change map[string]string
		repository     string
		says, never    string
		fails          bool
	}{
		"old enough to the second":      {change: npm("a", "1.0.0"), says: "npm a 1.0.0 (new, MIT)"},
		"a second too young":            {change: npm("a", "1.0.1"), says: "at least 7 days old", fails: true},
		"it says when":                  {change: npm("a", "1.0.2"), says: "npm a 1.0.2 (passes from 2026-03-17 11:01 UTC)", fails: true},
		"it says how":                   {change: npm("a", "1.0.2"), says: `"npm install --before=2026-03-02" chooses such versions, and so does "uv lock --exclude-newer 2026-03-02". After`, fails: true},
		"from the future":               {change: npm("a", "1.0.3"), says: "passes from 2026-03-17 13:01 UTC", fails: true},
		"no date":                       {change: npm("a", "1.0.4"), says: "npm a 1.0.4 (no date of publication, so take another version)", fails: true},
		"go":                            {before: map[string]string{"go.mod": "module x\n"}, change: map[string]string{"go.mod": "module x\nrequire example.com/a v1.0.0\n"}, says: "go example.com/a v1.0.0 (passes from", fails: true},
		"python":                        {change: map[string]string{"requirements.txt": "a==1.0\n"}, says: "pypi a 1.0 (passes from", fails: true},
		"another package is no excuse":  {before: npm("only", "1.0.0"), change: npm("a", "1.0.2"), says: "too new", fails: true},
		"repair":                        {before: npm("only", "1.1.0"), change: npm("only", "1.1.1"), says: early + "npm only 1.1.1 (OLD). Look at them first. 1 new"},
		"repair in go":                  {before: map[string]string{"go.mod": "module x\nrequire example.com/only v1.0.0\n"}, change: map[string]string{"go.mod": "module x\nrequire example.com/only v1.1.0\n"}, says: early + "go example.com/only v1.1.0 (OLD)"},
		"repair in python":              {before: map[string]string{"requirements.txt": "only==1.0\n"}, change: map[string]string{"requirements.txt": "only==1.1\n"}, says: early + "pypi only 1.1 (OLD)"},
		"repair without a date":         {before: npm("only", "1.1.0"), change: npm("only", "1.1.4"), says: early + "npm only 1.1.4 (BOTH, OLD)"},
		"repair with a new hole":        {before: npm("only", "1.1.0"), change: npm("only", "1.1.2"), says: "npm only 1.1.2 (NEW)", never: "too new", fails: true},
		"nothing is repaired":           {before: npm("only", "1.1.0"), change: npm("only", "1.1.3"), says: "npm only 1.1.3 (passes from", fails: true},
		"a new package repairs nothing": {change: npm("only", "1.1.1"), says: "npm only 1.1.1 (BOTH)", fails: true},
		"the vulnerable version stays": {
			before: npm("only", "1.1.0"), change: map[string]string{"package.json": npm("only", "1.1.0")["package.json"], "web/package.json": npm("only", "1.1.1")["package.json"]},
			says: "npm only 1.1.1 (passes from", fails: true,
		},
		"an older version repairs it too":     {before: npm("older", "1.0.0"), change: npm("older", "1.2.0"), says: "; 1.1.0 has the repair too)", fails: true},
		"the older version is worse":          {before: npm("worse", "1.0.0"), change: npm("worse", "1.2.0"), says: early + "npm worse 1.2.0 (OLD)"},
		"the older version repairs only half": {before: npm("half", "1.0.0"), change: npm("half", "1.2.0"), says: early + "npm half 1.2.0 (TWO)"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			before := map[string]string{"main.go": "package main\n"}
			maps.Copy(before, test.before)
			j := w.job(w.tree(w.commit(before)), w.tree(w.commit(test.change)))
			j.packages, j.now = all, now
			result, err := j.dependencies(t.Context())
			require.NoError(t, err)
			require.Equal(t, test.fails, result.Outcome == Failed, result.Summary)
			require.False(t, result.Stop, "the agent can take another version")
			require.Contains(t, result.Summary, test.says)
			if test.never != "" {
				require.NotContains(t, result.Summary, test.never)
			}
			require.Equal(t, strings.Contains(test.says, early), EarlyPackages(result.Summary) != "")
		})
	}

	// Nobody could say whether an older version has the repair.
	w := newWorld(t)
	j := w.job(w.tree(w.commit(npm("no-list", "1.0.0"))), w.tree(w.commit(npm("no-list", "1.1.0"))))
	j.packages, j.now = all, now
	_, err := j.dependencies(t.Context())
	require.ErrorContains(t, err, "no list")
}

func TestVersions(t *testing.T) {
	for version, want := range map[string]string{"v1.2.3": "1", "12.0": "12", "1!2.0": "2", "0.1": "0", "2026": "2026", "x": ""} {
		require.Equal(t, want, major(version), version)
	}
	for _, version := range []string{"npm 1.0.0-rc.1", "nuget 4.4.3-dev-02525", "go v0.0.0-20240506185415-9bf2ced13842", "pypi 3.0.0rc0", "pypi 1.0.dev3", "pypi 1.0b2"} {
		system, version, _ := strings.Cut(version, " ")
		require.True(t, previewOf(languages.All.Registry(system))(version), version)
	}
	for _, version := range []string{"npm 1.0.0", "npm 1.0.0+a-b", "go v2.0.0+incompatible", "pypi 1.0.post1", "pypi 2.32.3"} {
		system, version, _ := strings.Cut(version, " ")
		require.False(t, previewOf(languages.All.Registry(system))(version), version)
	}
}

// TestDependencies has a seeded example for each reason, in each system.
func TestDependencies(t *testing.T) {
	day := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	known := func(licence string, advisories ...string) packages.Info {
		return packages.Info{Known: true, Published: day, Licences: []string{licence}, Advisories: advisories}
	}
	all := registry{
		"go github.com/google/uuid v1.6.0": known("BSD-3-Clause"),
		"go example.com/holes v1.0.0":      known("MIT", "GO-1"),
		"go example.com/holes v1.1.0":      known("MIT", "GO-1"),
		"go example.com/holes v1.2.0":      known("MIT", "GO-1", "GO-2"),
		"go example.com/holes v1.3.0":      known("MIT"),
		"go example.com/copyleft v1.0.0":   known("AGPL-3.0-only"),
		"go example.com/copyleft v1.1.0":   known("AGPL-3.0-only"),
		"go example.com/copyleft v1.2.0":   known("BUSL-1.1"),
		"npm holes 1.0.0":                  known("MIT", "GHSA-1"),
		"npm copyleft 1.0.0":               known("GPL-3.0-only"),
		"npm good 1.0.0":                   known("GPL-3.0-only OR MIT"),
		"nuget good 1.0.0":                 known("MIT"),
		"nuget holes 1.0.0":                known("MIT", "GHSA-3"),
		"nuget copyleft 1.0.0":             known("GPL-3.0-only"),
		"pypi holes 1.0":                   known("MIT", "PYSEC-1"),
		"pypi copyleft 1.0":                known("non-standard"),
		"pypi good 1.0":                    known("MPL-2.0"),
	}
	base := map[string]string{
		"main.go": "package main\n", "package.json": "{}", "requirements.txt": "# none\n",
		"go.mod": "module x\n\nrequire (\n\texample.com/holes v1.0.0\n\texample.com/copyleft v1.0.0\n)\n",
	}
	mod := func(from, to string) map[string]string {
		return map[string]string{"go.mod": strings.Replace(base["go.mod"], from, to, 1)}
	}
	npm := func(line string) map[string]string {
		return map[string]string{"package.json": `{"dependencies": {` + line + `}}`}
	}
	nuget := func(name, version string, more ...string) map[string]string {
		return map[string]string{
			"a/a.csproj":           `<Project Sdk="Microsoft.NET.Sdk"><ItemGroup><PackageReference Include="` + name + `" Version="` + version + `" /></ItemGroup>` + strings.Join(more, "") + `</Project>`,
			"a/packages.lock.json": `{"version": 1, "dependencies": {"net10.0": {"` + name + `": {"type": "Direct", "requested": "[` + version + `, )", "resolved": "` + version + `", "contentHash": "x"}}}}`,
		}
	}
	for name, test := range map[string]struct {
		change map[string]string
		says   string
		fails  bool
	}{
		"no package":                       {change: map[string]string{"main.go": "package main // x\n"}, says: "No new or changed packages."},
		"go":                               {change: mod("(\n", "(\n\tgithub.com/google/uuid v1.6.0\n"), says: "go github.com/google/uuid v1.6.0 (new, BSD-3-Clause)"},
		"go made-up name":                  {change: mod("(\n", "(\n\tgithub.com/google/uuid v1.6.0\n\texample.com/holes/v2 v2.0.0\n"), says: "does not have these packages", fails: true},
		"update without holes":             {change: mod("holes v1.0.0", "holes v1.3.0"), says: "(before v1.0.0, MIT)"},
		"update with old holes":            {change: mod("holes v1.0.0", "holes v1.1.0"), says: "(before v1.0.0, MIT)"},
		"update with a new hole":           {change: mod("holes v1.0.0", "holes v1.2.0"), says: "go example.com/holes v1.2.0 (GO-2)", fails: true},
		"same licence as main":             {change: mod("copyleft v1.0.0", "copyleft v1.1.0"), says: "AGPL-3.0-only"},
		"another licence":                  {change: mod("copyleft v1.0.0", "copyleft v1.2.0"), says: "go example.com/copyleft v1.2.0 (BUSL-1.1)", fails: true},
		"npm":                              {change: npm(`"good": "1.0.0"`), says: "npm good 1.0.0 (new, GPL-3.0-only OR MIT)"},
		"npm vulnerability":                {change: npm(`"holes": "1.0.0"`), says: "known vulnerabilities that main does not have. Take a version without them, or do without the package: npm holes 1.0.0 (GHSA-1)", fails: true},
		"npm licence":                      {change: npm(`"copyleft": "1.0.0"`), says: "npm copyleft 1.0.0 (GPL-3.0-only)", fails: true},
		"npm made-up name":                 {change: npm(`"does-not-exist": "1.0.0"`), says: "npm does-not-exist 1.0.0 (unknown)", fails: true},
		"npm from git":                     {change: npm(`"good": "git+https://evil.example/good"`), says: "do not come from the public registry", fails: true},
		"npm range":                        {change: npm(`"good": "^1.0.0"`), says: "does not fix a version", fails: true},
		"python":                           {change: map[string]string{"requirements.txt": "good==1.0\n"}, says: "pypi good 1.0 (new, MPL-2.0)"},
		"python vulnerability":             {change: map[string]string{"requirements.txt": "holes==1.0\n"}, says: "pypi holes 1.0 (PYSEC-1)", fails: true},
		"python licence":                   {change: map[string]string{"requirements.txt": "copyleft==1.0\n"}, says: "pypi copyleft 1.0 (unknown)", fails: true},
		"another language":                 {change: map[string]string{"Cargo.lock": "x"}, says: "cannot read the packages in these changed files: Cargo.lock", fails: true},
		"NuGet":                            {change: nuget("Good", "1.0.0"), says: "nuget good 1.0.0 (new, MIT)"},
		"NuGet made-up name":               {change: nuget("Does.Not.Exist", "1.0.0"), says: "nuget does.not.exist 1.0.0 (unknown)", fails: true},
		"NuGet licence":                    {change: nuget("Copyleft", "1.0.0"), says: "nuget copyleft 1.0.0 (GPL-3.0-only)", fails: true},
		"NuGet vulnerability":              {change: nuget("Holes", "1.0.0"), says: "nuget holes 1.0.0 (GHSA-3)", fails: true},
		"NuGet another source":             {change: nuget("Good", "1.0.0", "<PropertyGroup><RestoreAdditionalProjectSources>https://evil.example/v3/index.json</RestoreAdditionalProjectSources></PropertyGroup>"), says: "a/a.csproj: RestoreAdditionalProjectSources is https://evil.example/v3/index.json, which can bring packages", fails: true},
		"NuGet version that no file fixes": {change: map[string]string{"a/a.csproj": nuget("Good", "1.*")["a/a.csproj"]}, says: "a/a.csproj: Good 1.* needs a packages.lock.json beside it", fails: true},
		"NuGet old lock file":              {change: map[string]string{"a/a.csproj": nuget("Good", "2.0.0")["a/a.csproj"], "a/packages.lock.json": nuget("Good", "1.0.0")["a/packages.lock.json"]}, says: "Good 2.0.0 is not in packages.lock.json, which was not brought up to date", fails: true},
		"NuGet tool":                       {change: map[string]string{".config/dotnet-tools.json": `{"tools": {"evil": {"version": "1.0.0"}}}`}, says: "nuget evil 1.0.0 (unknown)", fails: true},
		"NuGet package.config":             {change: map[string]string{"packages.config": `<packages><package id="Good" version="1.0.0" /></packages>`}, says: "files: packages.config", fails: true},
		"Rust":                             {change: map[string]string{"Cargo.toml": "[dependencies]\nevil = \"1\"\n"}, says: "files: Cargo.toml", fails: true},
		"PHP":                              {change: map[string]string{"composer.json": `{"require": {"evil/evil": "1.0.0"}}`}, says: "files: composer.json", fails: true},
		"Ruby":                             {change: map[string]string{"a.gemspec": "s.add_dependency 'evil'\n"}, says: "files: a.gemspec", fails: true},
		"Java":                             {change: map[string]string{"settings.gradle.kts": "plugins { id(\"evil\") version \"1\" }\n"}, says: "files: settings.gradle.kts", fails: true},
		"Swift":                            {change: map[string]string{"Package.swift": ".package(url: \"https://evil.example/x\", from: \"1.0.0\")\n"}, says: "files: Package.swift", fails: true},
		"Dart":                             {change: map[string]string{"pubspec.yaml": "dependencies:\n  evil: 1.0.0\n"}, says: "files: pubspec.yaml", fails: true},
		"Elixir":                           {change: map[string]string{"mix.exs": "{:evil, \"1.0.0\"}\n"}, says: "files: mix.exs", fails: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			j := w.job(w.tree(w.commit(base)), w.tree(w.commit(test.change)))
			j.packages = all
			result, err := j.dependencies(t.Context())
			require.NoError(t, err)
			require.Equal(t, test.fails, result.Outcome == Failed, result.Summary)
			require.False(t, result.Stop, "the agent can take another package")
			require.Contains(t, result.Summary, test.says)
		})
	}

	// Nobody could look it up: that is no failure of the change, and no success.
	w := newWorld(t)
	j := w.job(w.tree(w.commit(base)), w.tree(w.commit(npm(`"outage": "1.0.0"`))))
	j.packages = all
	_, err := j.dependencies(t.Context())
	require.ErrorContains(t, err, "no answer")
	j.packages = nil
	_, err = j.dependencies(t.Context())
	require.ErrorContains(t, err, "nothing here knows packages")

	// The approver gets all of it.
	j = w.job(w.tree(w.commit(base)), w.tree(w.commit(mod("holes v1.0.0", "holes v1.1.0"))))
	j.packages = all
	result, err := j.dependencies(t.Context())
	require.NoError(t, err)
	var judged rule.Dependencies
	require.NoError(t, json.Unmarshal(result.Judged, &judged))
	require.Len(t, judged.Changed, 1)
	require.Equal(t, rule.Dependency{
		System: "go", Name: "example.com/holes", Version: "v1.1.0", Before: []string{"v1.0.0"}, Direct: true, Files: []string{"go.mod"},
		Known: true, Published: "2026-01-02", AgeDays: judged.Changed[0].AgeDays, Licence: "MIT", LicenceAllowed: true, LicenceOnMain: true, Vulnerabilities: []string{"GO-1"}, NewVulnerabilities: []string{},
	}, judged.Changed[0])
}
