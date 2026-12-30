// Package unread has the ecosystems that tada only recognises: no provider here
// reads a file or a test. So a change to a file that names packages does not pass,
// and tests that differ are named. One that gets a reader moves to a package of
// its own.
package unread

import (
	"regexp"

	"tada/internal/language"
)

// Providers without readers.
var Providers = []*language.Provider{
	{
		// An Xcode project names packages in project.pbxproj, which looks like a file
		// of .NET. So this comes first.
		Name:  "Swift",
		Words: []string{"swift", "xcode", "cocoapods", "carthage"},
		Unread: language.Unread{
			Names: []string{"package.swift", "package@swift-*.swift", "project.pbxproj", "podfile", "*.podspec", "*.podspec.json", "cartfile", "cartfile.private"},
			Fixes: []string{"package.resolved", "podfile.lock", "cartfile.resolved"},
		},
		Written: []string{"Package.resolved", "Podfile.lock", "Cartfile.resolved"},
	},
	dotnet,
	{
		Name:    "Rust",
		Words:   []string{".rs", "rust", "rustc", "cargo"},
		Unread:  language.Unread{Names: []string{"cargo.toml"}, Fixes: []string{"cargo.lock"}},
		Written: []string{"Cargo.lock"}, Protected: []string{".cargo"},
		Hosts: []string{"crates.io"},
	},
	{
		Name:    "PHP",
		Words:   []string{".php", "php", "packagist", "phpunit"},
		Unread:  language.Unread{Names: []string{"composer.json"}, Fixes: []string{"composer.lock"}},
		Written: []string{"composer.lock"},
		Hosts:   []string{"packagist.org"},
	},
	{
		Name:  "Ruby",
		Words: []string{".rb", "ruby", "rubygems", "bundler", "rspec"},
		Unread: language.Unread{
			Names: []string{"gemfile", "*.gemfile", "gems.rb", "*.gemspec"},
			Fixes: []string{"gemfile.lock", "*.gemfile.lock", "gems.locked"},
		},
		Written: []string{"Gemfile.lock", "gems.locked"},
		Hosts:   []string{"rubygems.org"},
	},
	{
		// Also Kotlin, Scala and Groovy. The wrappers name the build tool itself.
		Name:  "Java",
		Words: []string{".java", "java", "kotlin", "scala", "groovy", "maven", "gradle"},
		Unread: language.Unread{
			Names: []string{
				"pom.xml", "*.gradle", "*.gradle.kts", ".mvn/extensions.xml", "gradle-wrapper.properties", "maven-wrapper.properties",
				"ivy.xml", "*.sbt",
			},
			Fixes: []string{"*.versions.toml", "gradle.properties", "gradle.lockfile", "*-gradle.lockfile", "dependency-locks/*.lockfile"},
		},
		Written: []string{"gradle.lockfile"},
		Hosts:   []string{"repo.maven.apache.org", "repo1.maven.org"},
	},
	{
		Name:    "Dart",
		Words:   []string{"dart", "flutter"},
		Unread:  language.Unread{Names: []string{"pubspec.yaml"}, Fixes: []string{"pubspec.lock", "pubspec_overrides.yaml"}},
		Written: []string{"pubspec.lock"},
	},
	{
		Name:    "Elixir",
		Words:   []string{"elixir", "erlang"},
		Unread:  language.Unread{Names: []string{"mix.exs", "rebar.config"}, Fixes: []string{"mix.lock", "rebar.lock"}},
		Written: []string{"mix.lock", "rebar.lock"},
	},
	{
		Name:    "C++",
		Words:   []string{"conan", "vcpkg", "cmake"},
		Unread:  language.Unread{Names: []string{"conanfile.txt", "conanfile.py", "vcpkg.json"}, Fixes: []string{"conan.lock", "vcpkg-configuration.json"}},
		Written: []string{"conan.lock"},
	},
	{
		Name:    "Haskell",
		Words:   []string{"haskell", "cabal"},
		Unread:  language.Unread{Names: []string{"*.cabal"}, Fixes: []string{"stack.yaml", "stack.yaml.lock", "cabal.project", "cabal.project.freeze"}},
		Written: []string{"stack.yaml.lock"},
	},
}

var dotnet = &language.Provider{
	Name:  ".NET",
	Words: []string{".cs", ".csproj", "dotnet", "csharp", "fsharp", "nuget", "msbuild", "xunit", "nunit", "mstest"},
	Unread: language.Unread{
		// Every MSBuild file can have a PackageReference or an Sdk. packages.* are
		// those of one project among several in a directory.
		Names: []string{
			"*.*proj", "*.*proj.user", "*.projitems", "packages.config", "packages.*.config", "dotnet-tools.json", "*.nuspec",
			"paket.dependencies", "paket.references",
		},
		Fixes: []string{"*.props", "*.targets", "packages.lock.json", "packages.*.lock.json", "paket.lock"},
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
	Hosts:     []string{"nuget.org"},
	Elsewhere: []string{"a line #:package in a C# file"},
}
