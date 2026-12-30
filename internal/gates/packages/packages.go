// Package packages finds the packages that a change adds or changes, from the
// files in which Go, npm, pnpm, uv, Poetry and pip name them. It reads text and
// runs nothing, so it needs no sandbox. What it cannot read, it names: the gate
// "dependencies" must not take silence for "nothing new".
package packages

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// The registries, by the names that deps.dev has for them.
const (
	Go   = "go"
	NPM  = "npm"
	PyPI = "pypi"
)

// Package is one version of a package.
type Package struct {
	System  string
	Name    string
	Version string
	// Source is empty for the public registry of the system. Otherwise it says
	// where the package comes from, such as a git address.
	Source string
}

// Change is a package that main does not have in this version from this source.
type Change struct {
	Package
	// Before are the versions on main. Empty: the package is new.
	Before []string
	// Gone are those of Before that the change removes everywhere.
	Gone []string
	// Direct says that the repository asks for it, and not only another package.
	Direct bool
	Files  []string
}

// Found is what a change does to the packages of a repository.
type Found struct {
	Changes []Change
	// Unreadable are changed files that name packages in a form that nothing
	// here reads.
	Unreadable []string
	// Unclear says what asks for a package without fixing the version, or
	// without the lock file having it.
	Unclear []string
}

// ask is a line of a manifest, such as package.json.
type ask struct {
	system, name string
	spec         string // as written
	exact        string // the version, if the line fixes one
	source       string // as in Package
	own          bool   // no lock file covers it
}

// content of a file.
type content struct {
	packages []Package // of a lock file, or of go.mod
	direct   []string  // names in go.mod that are not only indirect
	local    []string  // names of packages that are in the repository
	asks     []ask
	unclear  []string
	module   string   // of go.mod
	uses     []string // directories of go.work
}

type reader func(path string, text []byte) (content, error)

// kind of a file, by its name.
type kind struct {
	read reader // nil: nothing here reads it
	// lock is the system whose versions the file fixes for the manifests in its
	// directory and below.
	lock string
	// of is the ecosystem of a file that nothing here reads, if it is in unread.
	of string
}

// kinds are the files of Go, Node and Python. unread has the others.
var kinds = map[string]kind{
	"go.mod":              {read: goMod},
	"go.work":             {read: goWork},
	"package.json":        {read: packageJSON},
	"package-lock.json":   {read: packageLock, lock: NPM},
	"npm-shrinkwrap.json": {read: packageLock, lock: NPM},
	"pnpm-lock.yaml":      {read: pnpmLock, lock: NPM},
	"pyproject.toml":      {read: pyproject},
	"uv.lock":             {read: uvLock, lock: PyPI},
	"poetry.lock":         {read: poetryLock, lock: PyPI},

	"yarn.lock": {lock: NPM}, "bun.lock": {lock: NPM}, "bun.lockb": {lock: NPM},
	"pdm.lock": {lock: PyPI}, "Pipfile.lock": {lock: PyPI}, "pylock.toml": {lock: PyPI},
	"deno.lock": {}, "Pipfile": {}, "environment.yml": {}, "environment.yaml": {}, "conda-lock.yml": {},
}

func kindOf(name string) (kind, bool) {
	base := path.Base(name)
	if k, ok := kinds[base]; ok {
		return k, true
	}
	if isRequirements(name) {
		return kind{read: requirements}, true
	}
	if strings.HasPrefix(base, "pylock.") && strings.HasSuffix(base, ".toml") {
		return kinds["pylock.toml"], true
	}
	if e := unreadOf(name); e != nil {
		return kind{of: e.name}, true
	}
	return kind{}, false
}

// Is says whether a file names packages.
func Is(name string) bool {
	_, ok := kindOf(name)
	return ok
}

// side is the repository before or after a change.
type side struct {
	texts    map[string][]byte
	contents map[string]content
	failed   map[string]error
	packages map[Package][]string // with their files
	asks     map[ask]string       // with one of their files
}

// Compare finds what a change does. Each argument has the content of every file
// for which Is is true.
func Compare(before, after map[string][]byte) Found {
	old, now := newSide(before), newSide(after)
	var found Found
	for _, name := range slices.Sorted(maps.Keys(after)) {
		if err := now.failed[name]; err != nil && !same(before, after, name) {
			found.Unreadable = append(found.Unreadable, fmt.Sprintf("%s: %v", name, err))
		}
	}

	versions := map[Package][]string{} // on main, by system and name
	for p := range old.packages {
		key := Package{System: p.System, Name: p.Name}
		versions[key] = append(versions[key], p.Version)
	}
	stays := map[Package]bool{} // after the change, from any source
	for p := range now.packages {
		p.Source = ""
		stays[p] = true
	}
	direct := map[Package]bool{}
	for a := range now.asks {
		direct[Package{System: a.system, Name: a.name}] = true
	}
	for _, c := range now.contents {
		for _, name := range c.direct {
			direct[Package{System: Go, Name: name}] = true
		}
	}
	for p, files := range now.packages {
		if _, ok := old.packages[p]; ok {
			continue
		}
		key := Package{System: p.System, Name: p.Name}
		slices.Sort(files)
		had := slices.Clone(versions[key])
		slices.Sort(had)
		had = slices.Compact(had)
		gone := slices.DeleteFunc(slices.Clone(had), func(version string) bool {
			return stays[Package{System: p.System, Name: p.Name, Version: version}]
		})
		found.Changes = append(found.Changes, Change{Package: p, Before: had, Gone: gone, Direct: direct[key], Files: slices.Compact(files)})
	}
	// What the repository asks for comes first: the rest follows from it.
	slices.SortFunc(found.Changes, func(a, b Change) int {
		if a.Direct != b.Direct {
			if a.Direct {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.System, b.System), cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version), cmp.Compare(a.Source, b.Source))
	})

	unclear := map[string]bool{}
	for name, c := range now.contents {
		var known []string
		if text, ok := before[name]; ok {
			k, _ := kindOf(name)
			was, _ := k.read(name, text)
			known = was.unclear
		}
		for _, text := range c.unclear {
			if !slices.Contains(known, text) {
				unclear[name+": "+text] = true
			}
		}
	}
	for a, name := range now.asks {
		if _, ok := old.asks[a]; ok {
			continue
		}
		if text := now.missing(a, name, before); text != "" {
			unclear[name+": "+a.name+" "+a.spec+" "+text] = true
		}
	}
	// Without its lock file, an unchanged manifest can get any version.
	left := slices.Sorted(maps.Keys(after))
	for name := range before {
		k, _ := kindOf(name)
		if _, stays := after[name]; stays {
			continue
		}
		if manifest := unfixed(name, left); manifest != "" {
			unclear[name+" was deleted, so nothing fixes the versions of "+manifest] = true
		}
		if k.lock == "" {
			continue
		}
		for a, manifest := range now.asks {
			if a.system == k.lock && !a.own && now.lockOf(manifest, k.lock) == "" && path.Dir(manifest) == path.Dir(name) {
				unclear[name+" was deleted, so nothing fixes the versions of "+manifest] = true
			}
		}
	}
	found.Unclear = slices.Sorted(maps.Keys(unclear))
	return found
}

func same(before, after map[string][]byte, name string) bool {
	old, ok := before[name]
	return ok && string(old) == string(after[name])
}

func newSide(texts map[string][]byte) *side {
	s := &side{texts: texts, contents: map[string]content{}, failed: map[string]error{}, packages: map[Package][]string{}, asks: map[ask]string{}}
	for name, text := range texts {
		k, _ := kindOf(name)
		if k.read == nil {
			s.failed[name] = errors.New("tada cannot read this kind of file")
			if k.of != "" {
				s.failed[name] = fmt.Errorf("tada cannot read the packages of %s", k.of)
			}
			continue
		}
		c, err := k.read(name, text)
		if err != nil {
			s.failed[name] = err
			continue
		}
		s.contents[name] = c
	}
	modules := s.workspace()
	for name, c := range s.contents {
		for _, p := range c.packages {
			if p.System != Go || !modules[p.Name] {
				s.packages[p] = append(s.packages[p], name)
			}
		}
		for _, a := range c.asks {
			if other, ok := s.asks[a]; !ok || name < other {
				s.asks[a] = name
			}
			// Where no lock file says more, the line itself has the version.
			if (a.exact != "" || a.source != "") && (a.own || s.lockOf(name, a.system) == "") {
				p := Package{System: a.system, Name: a.name, Version: a.exact, Source: a.source}
				s.packages[p] = append(s.packages[p], name)
			}
		}
	}
	return s
}

// workspace has the Go modules that a go.work takes from the repository.
func (s *side) workspace() map[string]bool {
	modules := map[string]bool{}
	for name, c := range s.contents {
		for _, directory := range c.uses {
			if module := s.contents[path.Join(path.Dir(name), directory, "go.mod")].module; module != "" {
				modules[module] = true
			}
		}
	}
	return modules
}

// lockOf returns the nearest lock file for a manifest, or nothing.
func (s *side) lockOf(manifest, system string) string {
	for directory := path.Dir(manifest); ; directory = path.Dir(directory) {
		for _, name := range slices.Sorted(maps.Keys(kinds)) {
			if kinds[name].lock != system {
				continue
			}
			lock := path.Join(directory, name)
			if _, ok := s.texts[lock]; ok {
				return lock
			}
		}
		if directory == "." || directory == "/" {
			return ""
		}
	}
}

// missing says why the version of a new line is not known, or nothing.
func (s *side) missing(a ask, manifest string, before map[string][]byte) string {
	lock := ""
	if !a.own {
		lock = s.lockOf(manifest, a.system)
	}
	if lock == "" {
		if a.exact == "" && a.source == "" {
			return "does not fix a version"
		}
		return ""
	}
	if s.failed[lock] != nil && !same(before, s.texts, lock) {
		return "" // it is already named
	}
	c := s.contents[lock]
	listed := slices.Contains(c.local, a.name) || slices.ContainsFunc(c.packages, func(p Package) bool { return p.Name == a.name })
	// Each of these lock files repeats the lines of the manifests.
	if !listed || same(before, s.texts, lock) {
		return "is not in " + lock + ", which was not brought up to date"
	}
	return ""
}
