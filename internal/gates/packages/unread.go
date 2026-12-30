package packages

import (
	"path"
	"slices"
	"strings"
)

// ecosystem has the files that name packages of a language that nothing here
// reads. A change to one of them does not pass, or a new package would go through
// without a word. Its patterns are for path.Match, in lower case, against as many
// parts of the end of a path as they have.
type ecosystem struct {
	name string
	// names ask for packages, or say what else gets them.
	names []string
	// fixes also decide the versions for other files, so without one of them an
	// unchanged file can get any version.
	fixes []string
}

// unread are matched without regard to case, because some of these tools do the
// same. A name that other projects use for something else is not here:
// project.json, which Nx has, or DESCRIPTION of R.
var unread = []ecosystem{
	{
		// An Xcode project names packages in project.pbxproj, which looks
		// like a file of .NET. So this comes first.
		name:  "Swift",
		names: []string{"package.swift", "package@swift-*.swift", "project.pbxproj", "podfile", "*.podspec", "*.podspec.json", "cartfile", "cartfile.private"},
		fixes: []string{"package.resolved", "podfile.lock", "cartfile.resolved"},
	},
	{
		// Every MSBuild file can have a PackageReference or an Sdk. packages.*
		// are those of one project among several in a directory.
		name: ".NET",
		names: []string{
			"*.*proj", "*.*proj.user", "*.projitems", "packages.config", "packages.*.config", "dotnet-tools.json", "*.nuspec",
			"paket.dependencies", "paket.references",
		},
		fixes: []string{"*.props", "*.targets", "packages.lock.json", "packages.*.lock.json", "paket.lock"},
	},
	{name: "Rust", names: []string{"cargo.toml"}, fixes: []string{"cargo.lock"}},
	{name: "PHP", names: []string{"composer.json"}, fixes: []string{"composer.lock"}},
	{
		name:  "Ruby",
		names: []string{"gemfile", "*.gemfile", "gems.rb", "*.gemspec"},
		fixes: []string{"gemfile.lock", "*.gemfile.lock", "gems.locked"},
	},
	{
		// Also Kotlin, Scala and Groovy. The wrappers name the build tool itself.
		name: "Java",
		names: []string{
			"pom.xml", "*.gradle", "*.gradle.kts", ".mvn/extensions.xml", "gradle-wrapper.properties", "maven-wrapper.properties",
			"ivy.xml", "*.sbt",
		},
		fixes: []string{"*.versions.toml", "gradle.properties", "gradle.lockfile", "*-gradle.lockfile", "dependency-locks/*.lockfile"},
	},
	{name: "Dart", names: []string{"pubspec.yaml"}, fixes: []string{"pubspec.lock", "pubspec_overrides.yaml"}},
	{name: "Elixir", names: []string{"mix.exs", "rebar.config"}, fixes: []string{"mix.lock", "rebar.lock"}},
	{name: "C++", names: []string{"conanfile.txt", "conanfile.py", "vcpkg.json"}, fixes: []string{"conan.lock", "vcpkg-configuration.json"}},
	{name: "Haskell", names: []string{"*.cabal"}, fixes: []string{"stack.yaml", "stack.yaml.lock", "cabal.project", "cabal.project.freeze"}},
}

func ends(patterns []string, name string) bool {
	parts := strings.Split(strings.ToLower(name), "/")
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		from := len(parts) - 1 - strings.Count(pattern, "/")
		if from < 0 {
			return false
		}
		ok, err := path.Match(pattern, strings.Join(parts[from:], "/"))
		return ok && err == nil
	})
}

// unreadOf returns the ecosystem of a file that nothing here reads, or nothing.
func unreadOf(name string) *ecosystem {
	for i := range unread {
		if ends(unread[i].names, name) || ends(unread[i].fixes, name) {
			return &unread[i]
		}
	}
	return nil
}

// unfixed returns a file that stays after the change and that a deleted one fixed
// the versions for, or nothing.
func unfixed(deleted string, after []string) string {
	e := unreadOf(deleted)
	if e == nil || !ends(e.fixes, deleted) {
		return ""
	}
	for _, name := range after {
		below := path.Dir(deleted) == "." || strings.HasPrefix(name, path.Dir(deleted)+"/")
		if below && ends(e.names, name) {
			return name
		}
	}
	return ""
}
