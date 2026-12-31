package language

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// Packages reads the files that name packages.
type Packages struct {
	// System is the registry by the name that deps.dev has for it, and Title the
	// one for people.
	System, Title string
	// Names is what the package mirror takes as a name for this system; see
	// deploy/package-mirror/nginx.conf.
	Names *regexp.Regexp
	// Files by their names, and More for those with a pattern. Nil: no more.
	Files map[string]File
	More  func(file string) (File, bool)
	// Together says what can bring a package only when several files are read: such as
	// a lock file that does not have what a project asks for. It gets the files of
	// this provider and returns texts by file, like Content.Unclear. What main has
	// too, in any file, does not count. Nil: each file says enough.
	Together func(files map[string][]byte) map[string][]string
	// Preview says that a version is one before a release. Nil: as semver has it.
	Preview func(version string) bool
	// Older returns the command that takes only versions from a day or before, and
	// what else to do after it, if anything. Nil: there is none.
	Older func(day string) (command, then string)
}

// File that names packages.
type File struct {
	// Read returns what is in it. Nil: nothing here reads this kind of file, so a
	// change to one does not pass.
	Read func(file string, text []byte) (Content, error)
	// Lock says that it fixes the versions for the files in its directory and below.
	Lock bool
}

// Content of a file that names packages.
type Content struct {
	Packages []Package // with a version, such as those of a lock file
	Direct   []string  // names of Packages that the repository itself asks for
	Local    []string  // names of packages that are in the repository
	Asks     []Ask
	// Unclear says in words what else can bring a package.
	Unclear []string
	// Itself is the name of the package that the file describes, and Uses are files
	// like it, seen from the directory of this one: a build takes those packages
	// from the repository and not from a registry.
	Itself string
	Uses   []string
}

// Package is one version of a package.
type Package struct {
	System  string
	Name    string
	Version string
	// Source is empty for the public registry of the system. Otherwise it says
	// where the package comes from, such as a git address.
	Source string
}

// Ask is a line that asks for a package.
type Ask struct {
	System, Name string
	Spec         string // as written
	Exact        string // the version, if the line fixes one
	Source       string // as in Package
	Own          bool   // no lock file covers it
}

// IsArchive says whether a file is a packed package. Nobody can read one in the
// difference.
func IsArchive(file string) bool {
	for _, suffix := range []string{".tgz", ".tar.gz", ".tar", ".zip", ".whl"} {
		if strings.HasSuffix(strings.ToLower(file), suffix) {
			return true
		}
	}
	return false
}

// Unread has the files that name packages and that nothing here reads. A change to
// one of them does not pass, or a new package would go through without a word.
//
// Its patterns are for path.Match, in lower case, against as many parts of the end
// of a path as they have. They are matched without regard to case, because some of
// these tools do the same. Leave out a name that other projects use for something
// else, such as project.json.
type Unread struct {
	// Names ask for packages, or say what else gets them.
	Names []string
	// Fixes also decide the versions for other files, so without one of them an
	// unchanged file can get any version.
	Fixes []string
}

// IsName says whether a file asks for packages.
func (u Unread) IsName(file string) bool { return ends(u.Names, file) }

// IsFix says whether a file fixes versions.
func (u Unread) IsFix(file string) bool { return ends(u.Fixes, file) }

func ends(patterns []string, file string) bool {
	parts := strings.Split(strings.ToLower(file), "/")
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		from := len(parts) - 1 - strings.Count(pattern, "/")
		if from < 0 {
			return false
		}
		ok, err := path.Match(pattern, strings.Join(parts[from:], "/"))
		return ok && err == nil
	})
}

// NamesPackages returns the provider of a file that names packages, or nil. known
// says that the provider knows this kind of file, and it is false for one that is
// only in Unread. A name counts before a pattern, and Unread comes last.
func (s Set) NamesPackages(name string) (_ *Provider, _ File, known bool) {
	for _, p := range s {
		if p.Packages != nil {
			if file, ok := p.Packages.Files[path.Base(name)]; ok {
				return p, file, true
			}
		}
	}
	for _, p := range s {
		if p.Packages != nil && p.Packages.More != nil {
			if file, ok := p.Packages.More(name); ok {
				return p, file, true
			}
		}
	}
	return s.UnreadOf(name), File{}, false
}

// UnreadOf returns the provider that has a file in Unread, or nil.
func (s Set) UnreadOf(name string) *Provider {
	for _, p := range s {
		if p.Unread.IsName(name) || p.Unread.IsFix(name) {
			return p
		}
	}
	return nil
}

// Registries are the Packages of all providers that have them.
func (s Set) Registries() (found []*Packages) {
	for _, p := range s {
		if p.Packages != nil {
			found = append(found, p.Packages)
		}
	}
	return found
}

// Registry returns the one with this name for deps.dev, or nil.
func (s Set) Registry(system string) *Packages {
	for _, p := range s.Registries() {
		if p.System == system {
			return p
		}
	}
	return nil
}
