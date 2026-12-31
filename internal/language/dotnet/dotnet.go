// Package dotnet is the provider for C#, F# and Visual Basic, with NuGet.
package dotnet

import (
	"path"
	"regexp"

	packagemirror "tada/deploy/package-mirror"
	"tada/internal/language"
)

// system is the name of the registry for deps.dev.
const system = "nuget"

// Provider for .NET. It reads the results of its tests, and not the tests.
var Provider = &language.Provider{
	Name:    ".NET",
	Words:   []string{".cs", ".fs", ".vb", ".razor", ".csproj", "dotnet", "csharp", "fsharp", "nuget", "msbuild", "xunit", "nunit", "mstest"},
	Sandbox: setup,
	Report:  &language.Report{Format: "trx", Ending: ".trx", Read: readTRX},
	Packages: &language.Packages{
		System: system, Title: "NuGet",
		Names: regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`),
		Files: map[string]language.File{
			"packages.lock.json": {Read: lockFile},
			"dotnet-tools.json":  {Read: tools},
			"global.json":        {Read: globalJSON},
		},
		More:     more,
		Together: together,
	},
	Steering: []string{
		// MSBuild: each of them can run a command during a build, and MSBuild loads
		// some by their name alone. A solution says which projects are built and tested.
		"*.*proj", "*.*proj.user", "*.props", "*.targets", "*.tasks", "*.projitems", "*.sln", "*.slnx", "*.slnf",
		// Settings with names that other projects use for something else, such as
		// translations in global.json. So they are not protected paths, except for
		// global.json in the root.
		"global.json", "testconfig.json", "runtimeconfig.template.json",
	},
	// A restore leaves files in obj that say where the packages are, and MSBuild
	// loads them by itself.
	Installed: []string{"project.assets.json", "*.nuget.g.props", "*.nuget.g.targets"},
	Written:   []string{"packages.lock.json", "paket.lock"},
	Protected: []string{
		"nuget.config", "NuGet.config", "NuGet.Config",
		"*.runsettings", "*.testconfig.json", "xunit.runner.json", "*.xunit.runner.json", "*.globalconfig", "*.ruleset", "stylecop.json",
		"/global.json", "Directory.Build.rsp", "MSBuild.rsp",
	},
	Cryptography: []*regexp.Regexp{
		// C#, F# and Visual Basic. Plain hashes count here, because they share a
		// namespace with the rest. Microsoft.AspNetCore.Authorization does not: nearly
		// every page and endpoint of a web application names it.
		regexp.MustCompile(`\busing\s+(static\s+)?(\w+\s*=\s*)?(global::)?(System\.Security\.Cryptography|System\.IdentityModel|Microsoft\.IdentityModel|Microsoft\.Identity|Microsoft\.AspNetCore\.(Authentication|Identity|DataProtection|Cryptography)|Org\.BouncyCastle|BCrypt|Konscious\.Security|Isopoh\.Cryptography|NSec|Sodium|JWT|Jose|IdentityModel|IdentityServer4|Duende|OpenIddict|Fido2NetLib|OtpNet|ITfoxtec\.Identity|Sustainsys\.Saml2)(\.\w+)*\s*;`),
		regexp.MustCompile(`^\s*(open|Imports)\s+(\w+\s*=\s*)?(System\.Security\.Cryptography|System\.IdentityModel|Microsoft\.IdentityModel|Microsoft\.Identity|Microsoft\.AspNetCore\.(Authentication|Identity|DataProtection|Cryptography)|Org\.BouncyCastle|BCrypt|Konscious\.Security|Isopoh\.Cryptography|NSec|Sodium|JWT|Jose|IdentityModel|IdentityServer4|Duende|OpenIddict|Fido2NetLib|OtpNet|ITfoxtec\.Identity|Sustainsys\.Saml2)(\.\w+)*\s*$`),
		// C# needs no import for a full name, and an import can be in a project file.
		regexp.MustCompile(`\b(System\.Security\.Cryptography|Org\.BouncyCastle|Microsoft\.AspNetCore\.(Identity|DataProtection))(\.\w+)+\s*\(`),
		regexp.MustCompile(`<Using\s[^>]*\bInclude\s*=\s*["']([^"']*;\s*)?(System\.Security\.Cryptography|System\.IdentityModel|Microsoft\.IdentityModel|Microsoft\.Identity|Microsoft\.AspNetCore\.(Authentication|Identity|DataProtection|Cryptography)|Org\.BouncyCastle|BCrypt|Konscious\.Security|Isopoh\.Cryptography|NSec|Sodium|JWT|Jose|IdentityModel|IdentityServer4|Duende|OpenIddict|Fido2NetLib|OtpNet|ITfoxtec\.Identity|Sustainsys\.Saml2)[\w.]*["']`),
	},
	Hosts:     []string{"nuget.pkg.github.com", "pkgs.dev.azure.com", "myget.org"},
	Elsewhere: []string{"a line #:package in a C# file", "what .NET fetches by itself for a target framework"},
}

// setup gives NuGet its one configuration file. Only a file can allow a source over
// HTTP, and the same one serves without the mirror: NuGet has no switch for that,
// but a directory without packages as the only source has the same effect. Then a
// restore takes only what the cache has.
func setup(place language.Place) language.Setup {
	file := place.Home + "/.nuget/NuGet/NuGet.Config" // also for commands that do not know RestoreConfigFile
	source := path.Dir(file)
	if place.Mirror {
		source = "http://package-mirror:8080/nuget/v3/index.json"
	}
	return language.Setup{
		Env: map[string]string{
			"DOTNET_CLI_HOME":   place.Home, // an agent has another home directory
			"NUGET_PACKAGES":    place.Home + "/.nuget/packages",
			"RestoreConfigFile": file, // and no file of the repository
			"TADA_NUGET_SOURCE": source,
			// Without these two, the tools wait for hosts that nobody can reach. The
			// signatures of the packages are checked all the same.
			"NUGET_CERT_REVOCATION_MODE":  "offline",
			"DOTNET_CLI_TELEMETRY_OPTOUT": "1",
			// A version means "this one or newer". Without this, a restore that does not
			// find it takes a newer one, and the tests run with that. NuGet says
			// NU1601 where a lock file is, and NU1603 where none is. WarningsAsErrors
			// would not do: a project that sets it replaces the variable.
			"MSBuildWarningsAsErrors": "NU1601;NU1603",
			// After a build, MSBuild and the compiler leave processes for the next one.
			// They would hold memory until the sandbox ends, and an agent that works for
			// hours has several.
			"MSBUILDDISABLENODEREUSE": "1",
			"UseSharedCompilation":    "false",
			// Every file of a sandbox is in memory. The build copies the libraries of the
			// packages into the output of each project, also those for other systems. The
			// same setting for the files of the project itself is left out: a test that
			// writes to its output would then change the code.
			"CreateHardLinksForCopyLocalIfPossible": "true",
			// Each package is there once more as it was downloaded, and a snapshot would
			// keep that.
			"RestoreNoHttpCache": "true",
			// Nobody needs a key for HTTPS on this machine, and a snapshot would have it.
			"DOTNET_GENERATE_ASPNET_CERTIFICATE": "false",
			// The first command of the day looks for news on the network.
			"DOTNET_CLI_WORKLOAD_UPDATE_NOTIFY_DISABLE": "true",
		},
		Files: map[string]string{file: packagemirror.NuGetConfig},
	}
}
