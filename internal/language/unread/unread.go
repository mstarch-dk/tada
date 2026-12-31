// Package unread has the ecosystems that tada only recognises: no provider here
// reads a file or a test. So a change to a file that names packages does not pass,
// and tests that differ are named. One that gets a reader moves to a package of
// its own.
package unread

import "tada/internal/language"

// Providers without readers.
var Providers = []*language.Provider{
	{
		Name:  "Swift",
		Words: []string{".swift", "swift", "xcode", "cocoapods", "carthage"},
		Unread: language.Unread{
			Names: []string{"package.swift", "package@swift-*.swift", "project.pbxproj", "podfile", "*.podspec", "*.podspec.json", "cartfile", "cartfile.private"},
			Fixes: []string{"package.resolved", "podfile.lock", "cartfile.resolved"},
		},
		Written: []string{"Package.resolved", "Podfile.lock", "Cartfile.resolved"},
	},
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
		Words: []string{".java", ".kt", ".kts", ".scala", ".groovy", "java", "kotlin", "scala", "groovy", "maven", "gradle"},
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
		Words:   []string{".dart", "dart", "flutter"},
		Unread:  language.Unread{Names: []string{"pubspec.yaml"}, Fixes: []string{"pubspec.lock", "pubspec_overrides.yaml"}},
		Written: []string{"pubspec.lock"},
	},
	{
		Name:    "Elixir",
		Words:   []string{".ex", ".exs", ".erl", "elixir", "erlang"},
		Unread:  language.Unread{Names: []string{"mix.exs", "rebar.config"}, Fixes: []string{"mix.lock", "rebar.lock"}},
		Written: []string{"mix.lock", "rebar.lock"},
	},
	{
		Name:    "C++",
		Words:   []string{".c", ".h", ".cc", ".cpp", ".cxx", ".hpp", "conan", "vcpkg", "cmake"},
		Unread:  language.Unread{Names: []string{"conanfile.txt", "conanfile.py", "vcpkg.json"}, Fixes: []string{"conan.lock", "vcpkg-configuration.json"}},
		Written: []string{"conan.lock"},
	},
	{
		Name:    "Haskell",
		Words:   []string{".hs", "haskell", "cabal"},
		Unread:  language.Unread{Names: []string{"*.cabal"}, Fixes: []string{"stack.yaml", "stack.yaml.lock", "cabal.project", "cabal.project.freeze"}},
		Written: []string{"stack.yaml.lock"},
	},
}
