package dotnet_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/gates/packages"
	"tada/internal/language"
	"tada/internal/language/dotnet"
)

type texts map[string]string

func (t texts) with(more texts) texts {
	all := maps.Clone(t)
	maps.Copy(all, more)
	return all
}

func (t texts) bytes() map[string][]byte {
	all := map[string][]byte{}
	for name, text := range t {
		all[name] = []byte(text)
	}
	return all
}

func xmlOf(items string) string {
	return "\ufeff<Project Sdk=\"Microsoft.NET.Sdk\">\n  <PropertyGroup><TargetFramework>net10.0</TargetFramework></PropertyGroup>\n  <ItemGroup>" + items + "</ItemGroup>\n</Project>\n"
}

func properties(text string) string {
	return "<Project><PropertyGroup>" + text + "</PropertyGroup></Project>"
}

func ref(name, version string) string {
	return `<PackageReference Include="` + name + `" Version="` + version + `" />`
}

// locked makes a lock file from lines such as "Direct Serilog [4.2.0, ) 4.2.0".
func locked(lines ...string) string {
	var entries []string
	for _, line := range lines {
		kind, rest, _ := strings.Cut(line, " ")
		name, rest, _ := strings.Cut(rest, " ")
		at := strings.LastIndex(rest, " ")
		requested := ""
		if at >= 0 {
			requested = `"requested": "` + rest[:at] + `", `
		}
		if kind == "Project" {
			entries = append(entries, `"`+name+`": {"type": "Project"}`)
			continue
		}
		entries = append(entries, `"`+name+`": {"type": "`+kind+`", `+requested+`"resolved": "`+rest[at+1:]+`", "contentHash": "x"}`)
	}
	return `{"version": 2, "dependencies": {"net10.0": {` + strings.Join(entries, ", ") + `}, "net10.0/linux-x64": {}}}`
}

func TestCompare(t *testing.T) {
	const serilog = "Direct Serilog [4.2.0, ) 4.2.0"
	base := texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.2")), "src/a/packages.lock.json": locked(serilog)}
	bare := texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.2.0"))}
	centrally := texts{
		"src/a/a.csproj":               xmlOf(`<PackageReference Include="Serilog" />`),
		"src/a/packages.lock.json":     locked(serilog, "CentralTransitive Polly [8.0.0, ) 7.0.0"),
		"src/Directory.Packages.props": xmlOf(`<PackageVersion Include="serilog" Version="$(SerilogVersion)" /><PackageVersion Include="Polly" Version="8.0.0" />`),
		"src/Directory.Build.props":    properties("<SerilogVersion>4.2.0</SerilogVersion>"),
	}
	const stale = " is not in packages.lock.json, which was not brought up to date"
	const needs = " needs a packages.lock.json beside it"
	for name, test := range map[string]struct {
		before, change texts
		without        string // a file that the change deletes
		changes        []string
		unreadable     string
		unclear        []string // how each begins
	}{
		"as before":              {before: base, change: texts{"src/a/a.csproj": xmlOf(ref("serilog", "4.2.0")) + "<!-- x -->"}},
		"a project from nothing": {before: texts{}, change: base, changes: []string{"serilog 4.2.0"}},
		"new, with what it needs": {
			before: base, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.2") + ref("X.Y", "1.0")), "src/a/packages.lock.json": locked(serilog, "Direct X.Y [1.0.0, ) 1.0.0", "Transitive Z 2.0.0.1-beta+abc", "Project b")},
			changes: []string{"x.y 1.0.0", "z 2.0.0.1-beta indirect"},
		},
		"only in the lock file":      {before: base, change: texts{"src/a/packages.lock.json": locked(serilog, "Transitive Evil 1.0.0")}, changes: []string{"evil 1.0.0 indirect"}},
		"lock file forgotten":        {before: base, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.3.0"))}, unclear: []string{"src/a/a.csproj: Serilog 4.3.0" + stale}},
		"new and not locked":         {before: base, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.2") + ref("X", "1"))}, unclear: []string{"src/a/a.csproj: X 1" + stale}},
		"version as an element":      {before: base, change: texts{"src/a/a.csproj": xmlOf(`<PackageReference Include="Serilog"><Version>4.3.0</Version></PackageReference>`)}, unclear: []string{"src/a/a.csproj: Serilog 4.3.0" + stale}},
		"in letters of another case": {before: base, change: texts{"src/a/a.csproj": xmlOf(`<packageReference Include="Serilog" version="4.3.0" />`)}, unclear: []string{"src/a/a.csproj: Serilog 4.3.0" + stale}},
		"two versions in one line":   {before: base, change: texts{"src/a/a.csproj": xmlOf(`<PackageReference Include="Serilog;X" Version="4.2.0" version="9" />`)}, unclear: []string{"src/a/a.csproj: X 4.2.0 or 9" + stale}},
		"updated in the project":     {before: base, change: texts{"src/a/a.csproj": xmlOf(`<PackageReference Include="Serilog" /><PackageReference Update="Serilog" Version="4.3.0" />`)}, unclear: []string{"src/a/a.csproj: Serilog 4.3.0" + stale}},
		"by a task":                  {before: base, change: texts{"src/a/a.csproj": strings.Replace(base["src/a/a.csproj"], "</Project>", `<Target Name="x"><T><Output TaskParameter="A" ItemName="PackageReference" /></T></Target></Project>`, 1)}, unclear: []string{"src/a/a.csproj: a task makes items of the type PackageReference"}},
		"in a target":                {before: base, change: texts{"src/a/a.csproj": strings.Replace(base["src/a/a.csproj"], "</Project>", `<Target Name="x"><ItemGroup>`+ref("X", "1")+`</ItemGroup></Target></Project>`, 1)}, unclear: []string{"src/a/a.csproj: X 1" + stale}},
		"in the file of a user":      {before: base, change: texts{"src/a/a.csproj.user": xmlOf(ref("X", "1"))}, unclear: []string{"src/a/a.csproj: X 1" + stale, "src/a/a.csproj.user: X 1 is in no packages.lock.json"}},
		"any version, locked": {
			before: base, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.*")), "src/a/packages.lock.json": locked("Direct Serilog [4.*, ) 4.4.2")},
			changes: []string{"serilog 4.4.2 <4.2.0"},
		},
		"a range, locked": {before: base, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "( 4.1, 4.2 ]")), "src/a/packages.lock.json": locked("Direct Serilog (4.1.0, 4.2.0] 4.2.0")}},
		"exactly, locked": {before: base, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "[4.2]")), "src/a/packages.lock.json": locked("Direct Serilog [4.2.0, 4.2.0] 4.2.0")}},
		"locked under its own name": {
			before: base, without: "src/a/packages.lock.json", change: texts{"src/a/packages.a.lock.json": locked(serilog)},
		},
		"lock file deleted":              {before: base, without: "src/a/packages.lock.json", unclear: []string{"src/a/a.csproj: Serilog 4.2" + needs}},
		"lock file of a directory above": {before: texts{}, change: bare.with(texts{"packages.lock.json": locked(serilog)}), changes: []string{"serilog 4.2.0"}, unclear: []string{"src/a/a.csproj: Serilog 4.2.0" + needs}},
		"broken lock file, as before":    {before: bare.with(texts{"src/a/packages.lock.json": "x"}), change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.3.0"))}, unclear: []string{"src/a/a.csproj: Serilog 4.3.0" + needs}},
		"newer lock file":                {before: base, change: texts{"src/a/packages.lock.json": `{"version": 9}`}, unreadable: "src/a/packages.lock.json: the version 9", unclear: []string{"src/a/a.csproj: Serilog 4.2" + needs}},
		"unknown kind in the lock file":  {before: texts{}, change: texts{"packages.lock.json": locked("Magic X 1.0.0")}, unreadable: "Magic"},

		"without lock files, nothing new":     {before: bare, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.2.0") + "<Compile Remove=\"x\" />")}},
		"without lock files, removed":         {before: bare, change: texts{"src/a/a.csproj": xmlOf("")}},
		"without lock files, moved":           {before: bare, without: "src/a/a.csproj", change: texts{"src/b/b.csproj": bare["src/a/a.csproj"]}},
		"without lock files, a newer version": {before: bare, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "4.3.0"))}, unclear: []string{"src/a/a.csproj: Serilog 4.3.0" + needs}},
		"without lock files, a central version": {
			before: texts{"a.csproj": xmlOf(`<PackageReference Include="X" />`), "Directory.Packages.props": xmlOf(`<PackageVersion Include="X" Version="1.0" />`)},
			change: texts{"Directory.Packages.props": xmlOf(`<PackageVersion Include="X" Version="2.0" />`)}, unclear: []string{"a.csproj: X 2.0" + needs},
		},
		"without lock files, a pinned version": {
			before: texts{"a.csproj": xmlOf(""), "Directory.Build.props": properties("<CentralPackageTransitivePinningEnabled>true</CentralPackageTransitivePinningEnabled>")},
			change: texts{"Directory.Packages.props": xmlOf(`<PackageVersion Include="X" Version="2.0" />`)}, unclear: []string{"a.csproj: X 2.0" + needs},
		},

		"central, as before":                 {before: texts{}, change: centrally, changes: []string{"polly 7.0.0 indirect", "serilog 4.2.0"}},
		"central version forgotten":          {before: centrally, change: texts{"src/Directory.Build.props": properties("<SerilogVersion>4.3.0</SerilogVersion>")}, unclear: []string{"src/a/a.csproj: Serilog 4.3.0" + stale}},
		"central version of an indirect one": {before: centrally, change: texts{"src/Directory.Packages.props": strings.Replace(centrally["src/Directory.Packages.props"], "8.0.0", "8.1.0", 1)}, unclear: []string{"src/a/a.csproj: Polly 8.1.0" + stale}},
		"central versions deleted":           {before: centrally, without: "src/Directory.Packages.props", unclear: []string{"src/a/a.csproj: Serilog" + stale}},
		"central version replaced":           {before: centrally, change: texts{"src/a/a.csproj": xmlOf(`<PackageReference Include="Serilog" VersionOverride="4.3.0" />`)}, unclear: []string{"src/a/a.csproj: Serilog 4.3.0" + stale}},
		"nearer central versions":            {before: centrally, change: texts{"src/a/Directory.Packages.props": xmlOf(`<PackageVersion Include="Serilog" Version="5.0.0" />`)}, unclear: []string{"src/a/a.csproj: Serilog 5.0.0" + stale}},
		"central versions of another place":  {before: centrally, change: texts{"tools/Directory.Packages.props": xmlOf(`<PackageVersion Include="Serilog" Version="5.0.0" />`)}},
		"for all projects":                   {before: base, change: texts{"Directory.Packages.props": xmlOf(`<GlobalPackageReference Include="X" Version="1.0" />`)}, unclear: []string{"Directory.Packages.props: X 1.0 is in no packages.lock.json"}},
		"for all projects, and locked": {
			before: base, change: texts{"Directory.Packages.props": xmlOf(`<GlobalPackageReference Include="X" Version="1.0" />`), "src/a/packages.lock.json": locked(serilog, "Direct X [1.0.0, ) 1.0.0")},
			changes: []string{"x 1.0.0"},
		},
		"for all projects, one forgotten": {
			before:  base.with(texts{"Directory.Build.targets": xmlOf(ref("X", "1.0.0")), "src/a/packages.lock.json": locked(serilog, "Direct X [1.0.0, ) 1.0.0"), "b/b.csproj": xmlOf(""), "b/packages.lock.json": locked("Direct X [1.0.0, ) 1.0.0")}),
			change:  texts{"Directory.Build.targets": xmlOf(ref("X", "1.1.0")), "b/packages.lock.json": locked("Direct X [1.1.0, ) 1.1.0")},
			changes: []string{"x 1.1.0 <1.0.0"}, unclear: []string{"src/a/a.csproj: X 1.1.0" + stale},
		},
		"a version from a function": {before: base, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "$([System.String]::Copy(4.2.0))"))}, unclear: []string{"src/a/a.csproj: Serilog $([System.String]::Copy(4.2.0)) has a version that only MSBuild can work out"}},
		"a property of itself":      {before: base, change: texts{"src/a/a.csproj": xmlOf(ref("Serilog", "$(V)")), "x.props": properties("<V>$(V)1</V>")}, unclear: []string{"src/a/a.csproj: Serilog $(V) has a version that only"}},

		"another source":              {before: base, change: texts{"eng/x.props": properties("<Evil>https://evil.example</Evil><RestoreSources>$(RestoreSources);$(Evil)</RestoreSources>")}, unclear: []string{"eng/x.props: RestoreSources is "}},
		"another address, same line":  {before: base.with(texts{"x.props": properties("<E>https://a.example</E><RestoreSources>$(E)</RestoreSources>")}), change: texts{"x.props": properties("<E>https://b.example</E><RestoreSources>$(E)</RestoreSources>")}, unclear: []string{"x.props: RestoreSources is https://b.example"}},
		"the lock file elsewhere":     {before: base, change: texts{"x.props": properties("<NuGetLockFilePath>y.json</NuGetLockFilePath>")}, unclear: []string{"x.props: NuGetLockFilePath is y.json"}},
		"imports a file of any name":  {before: base, change: texts{"x.props": `<Project><Import Project="deps.txt" /></Project>`}, unclear: []string{"x.props: it imports deps.txt, which tada does not read"}},
		"imports others":              {before: base, change: texts{"x.props": `<Project><Import Project="$(MSBuildThisFileDirectory)..\y.props" /><Import Project="$([MSBuild]::GetPathOfFileAbove('Directory.Build.props', '$(MSBuildThisFileDirectory)../'))" /></Project>`}},
		"an SDK":                      {before: base, change: texts{"b/b.proj": `<Project Sdk="Microsoft.Build.NoTargets/3.7.56;Other"><Sdk Name="X" Version="1.0" /><Import Sdk="Y/2" Project="Sdk.props" /></Project>`}, changes: []string{"microsoft.build.notargets 3.7.56", "x 1.0.0", "y 2.0.0"}},
		"an SDK in global.json":       {before: base, change: texts{"global.json": `{"sdk": {"version": "10.0.100"}, "msbuild-sdks": {"X": "1.0.0"}}`}, changes: []string{"x 1.0.0"}},
		"translations in global.json": {before: base, change: texts{"web/global.json": "[\"a\", // b\n]"}},
		"a download":                  {before: base, change: texts{"b.proj": xmlOf(`<PackageDownload Include="X" Version="[1.0];[2.0, 2.0]" /><PackageDownload Include="Y" Version="[$(YV)]" />`), "y.props": properties("<YV>3.0</YV>")}, changes: []string{"x 1.0.0", "x 2.0.0"}, unclear: []string{"b.proj: the download Y [3.0] does not fix a version"}},
		"tools":                       {before: base, change: texts{".config/dotnet-tools.json": "\ufeff" + `{"version": 1, "tools": {"Dotnet-EF": {"version": "9.0.0", "commands": ["x"]}, "y": {"version": "1.*"}}}`}, changes: []string{"dotnet-ef 9.0.0"}, unclear: []string{".config/dotnet-tools.json: the tool y 1.* does not fix a version"}},
		"tools, twice":                {before: base, change: texts{"dotnet-tools.json": `{"tools": {"x": {"version": "1.0.0", "version": "2.0.0"}}}`}, unreadable: "dotnet-tools.json"},
		"an old tool":                 {before: base, change: texts{"b.csproj": xmlOf(`<DotNetCliToolReference Include="X" Version="1" />`)}, unclear: []string{"b.csproj: tada does not read the tool X 1"}},
		"not a project":               {before: base, change: texts{"b.csproj": "<Workspace />"}, unreadable: "b.csproj: it begins with <Workspace>"},
		"a declaration":               {before: base, change: texts{"b.csproj": `<!DOCTYPE x [<!ENTITY e "Evil">]>` + xmlOf(ref("&e;", "1"))}, unreadable: "b.csproj"},
		"half a file":                 {before: base, change: texts{"b.csproj": `<Project>`}, unreadable: "b.csproj"},
	} {
		t.Run(name, func(t *testing.T) {
			after := test.before.with(test.change)
			delete(after, test.without)
			found := packages.Compare(language.Set{dotnet.Provider}, test.before.bytes(), after.bytes())
			var changes []string
			for _, c := range found.Changes {
				require.Equal(t, "nuget", c.System)
				require.Empty(t, c.Source)
				text := c.Name + " " + c.Version
				if !c.Direct {
					text += " indirect"
				}
				if len(c.Before) > 0 {
					text += " <" + strings.Join(c.Before, ",")
				}
				changes = append(changes, text)
			}
			require.ElementsMatch(t, test.changes, changes)
			if test.unreadable == "" {
				require.Empty(t, found.Unreadable)
			} else {
				require.Len(t, found.Unreadable, 1)
				require.Contains(t, found.Unreadable[0], test.unreadable)
			}
			require.Len(t, found.Unclear, len(test.unclear), "%q", found.Unclear)
			for _, want := range test.unclear {
				require.True(t, slices.ContainsFunc(found.Unclear, func(got string) bool { return strings.HasPrefix(got, want) }), "%q is not in %q", want, found.Unclear)
			}
		})
	}
}

// TestFixture reads what dotnet restore wrote for a real solution.
func TestFixture(t *testing.T) {
	const root = "../../../dev/fixtures/dotnet-node-bookings/repo"
	all := texts{}
	for _, name := range []string{
		"api/Directory.Build.props", "api/src/Bookings/Bookings.csproj", "api/src/Bookings/packages.lock.json",
		"api/tests/Bookings.Tests/Bookings.Tests.csproj", "api/tests/Bookings.Tests/packages.lock.json",
		"api/tests/Bookings.Database.Tests/Bookings.Database.Tests.csproj", "api/tests/Bookings.Database.Tests/packages.lock.json",
	} {
		content, err := os.ReadFile(filepath.Join(root, name))
		require.NoError(t, err)
		all[name] = string(content)
	}
	found := packages.Compare(language.Set{dotnet.Provider}, nil, all.bytes())
	require.Empty(t, found.Unreadable)
	require.Empty(t, found.Unclear)
	var direct []string
	for _, c := range found.Changes {
		if c.Direct {
			direct = append(direct, c.Name)
		}
	}
	require.ElementsMatch(t, []string{"npgsql", "microsoft.net.test.sdk", "xunit", "xunit.runner.visualstudio"}, direct)
	require.Greater(t, len(found.Changes), len(direct), "and what they need")

	const project = "api/src/Bookings/Bookings.csproj"
	forgotten := all.with(texts{project: strings.Replace(all[project], `"Npgsql" Version="`, `"Npgsql" Version="9`, 1)})
	require.NotEqual(t, all[project], forgotten[project])
	found = packages.Compare(language.Set{dotnet.Provider}, all.bytes(), forgotten.bytes())
	require.Len(t, found.Unclear, 1)
	require.Contains(t, found.Unclear[0], "which was not brought up to date")
}

// FuzzCompare: files of a stranger never stop tada.
func FuzzCompare(f *testing.F) {
	f.Add(xmlOf(ref("Serilog", "$(V)")), locked("Direct Serilog [4.2.0, ) 4.2.0"), properties("<V>4.2.0;$(V)</V>"))
	f.Fuzz(func(_ *testing.T, project, lock, props string) {
		packages.Compare(language.Set{dotnet.Provider}, nil, texts{"a/a.csproj": project, "a/packages.lock.json": lock, "x.props": props}.bytes())
	})
}
