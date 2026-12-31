// Package packages finds the packages that a change adds or changes, from the
// files in which package managers name them. The providers of the languages read
// these. It runs nothing, so it needs no sandbox. What nobody can read, it names:
// the gate "dependencies" must not take silence for "nothing new".
package packages

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"tada/internal/language"
)

// Package is one version of a package.
type Package = language.Package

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

// side is the repository before or after a change.
type side struct {
	all      language.Set
	texts    map[string][]byte
	contents map[string]language.Content
	failed   map[string]error
	packages map[Package][]string    // with their files
	asks     map[language.Ask]string // with one of their files
}

// Compare finds what a change does. Each argument has the content of every file
// that names packages for one of the languages.
func Compare(all language.Set, before, after map[string][]byte) Found {
	old, now := newSide(all, before), newSide(all, after)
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
		direct[Package{System: a.System, Name: a.Name}] = true
	}
	for file, c := range now.contents {
		for _, name := range c.Direct {
			direct[Package{System: now.systemOf(file), Name: name}] = true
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
			_, file, _ := all.NamesPackages(name)
			was, _ := file.Read(name, text)
			known = was.Unclear
		}
		for _, text := range c.Unclear {
			if !slices.Contains(known, text) {
				unclear[name+": "+text] = true
			}
		}
	}
	for _, text := range together(old, now) {
		unclear[text] = true
	}
	for a, name := range now.asks {
		if _, ok := old.asks[a]; ok {
			continue
		}
		if text := now.missing(a, name, before); text != "" {
			unclear[name+": "+a.Name+" "+a.Spec+" "+text] = true
		}
	}
	// Without its lock file, an unchanged manifest can get any version.
	left := slices.Sorted(maps.Keys(after))
	for name := range before {
		if _, stays := after[name]; stays {
			continue
		}
		if manifest := unfixed(all, name, left); manifest != "" {
			unclear[name+" was deleted, so nothing fixes the versions of "+manifest] = true
		}
		if _, file, _ := all.NamesPackages(name); !file.Lock {
			continue
		}
		system := now.systemOf(name)
		for a, manifest := range now.asks {
			if a.System == system && !a.Own && now.lockOf(manifest, system) == "" && path.Dir(manifest) == path.Dir(name) {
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

// together returns what is unclear when all files of a provider are read, and was
// not so before, in any file.
func together(old, now *side) (unclear []string) {
	for _, registry := range now.all.Registries() {
		if registry.Together == nil {
			continue
		}
		known := map[string]bool{}
		for _, texts := range registry.Together(old.of(registry)) {
			for _, text := range texts {
				known[text] = true
			}
		}
		for name, texts := range registry.Together(now.of(registry)) {
			for _, text := range texts {
				if !known[text] {
					unclear = append(unclear, name+": "+text)
				}
			}
		}
	}
	return unclear
}

// of returns the files that belong to a registry.
func (s *side) of(registry *language.Packages) map[string][]byte {
	files := map[string][]byte{}
	for name, text := range s.texts {
		if p, _, known := s.all.NamesPackages(name); known && p.Packages == registry {
			files[name] = text
		}
	}
	return files
}

// systemOf returns the registry of a file that a provider reads.
func (s *side) systemOf(name string) string {
	if p, _, known := s.all.NamesPackages(name); known {
		return p.Packages.System
	}
	return ""
}

func newSide(all language.Set, texts map[string][]byte) *side {
	s := &side{all: all, texts: texts, contents: map[string]language.Content{}, failed: map[string]error{}, packages: map[Package][]string{}, asks: map[language.Ask]string{}}
	for name, text := range texts {
		provider, file, known := all.NamesPackages(name)
		if file.Read == nil {
			s.failed[name] = errors.New("tada cannot read this kind of file")
			if !known && provider != nil {
				s.failed[name] = fmt.Errorf("tada cannot read the packages of %s", provider.Name)
			}
			continue
		}
		c, err := file.Read(name, text)
		if err != nil {
			s.failed[name] = err
			continue
		}
		s.contents[name] = c
	}
	modules := s.workspace()
	for name, c := range s.contents {
		for _, p := range c.Packages {
			if !modules[Package{System: p.System, Name: p.Name}] {
				s.packages[p] = append(s.packages[p], name)
			}
		}
		for _, a := range c.Asks {
			if other, ok := s.asks[a]; !ok || name < other {
				s.asks[a] = name
			}
			// Where no lock file says more, the line itself has the version.
			if (a.Exact != "" || a.Source != "") && (a.Own || s.lockOf(name, a.System) == "") {
				p := Package{System: a.System, Name: a.Name, Version: a.Exact, Source: a.Source}
				s.packages[p] = append(s.packages[p], name)
			}
		}
	}
	return s
}

// workspace has the packages that a build takes from the repository.
func (s *side) workspace() map[Package]bool {
	modules := map[Package]bool{}
	for name, c := range s.contents {
		for _, file := range c.Uses {
			if module := s.contents[path.Join(path.Dir(name), file)].Itself; module != "" {
				modules[Package{System: s.systemOf(name), Name: module}] = true
			}
		}
	}
	return modules
}

// lockOf returns the nearest lock file for a manifest, or nothing.
func (s *side) lockOf(manifest, system string) string {
	registry := s.all.Registry(system)
	if registry == nil {
		return ""
	}
	for directory := path.Dir(manifest); ; directory = path.Dir(directory) {
		for _, name := range slices.Sorted(maps.Keys(registry.Files)) {
			if !registry.Files[name].Lock {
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
func (s *side) missing(a language.Ask, manifest string, before map[string][]byte) string {
	lock := ""
	if !a.Own {
		lock = s.lockOf(manifest, a.System)
	}
	if lock == "" {
		if a.Exact == "" && a.Source == "" {
			return "does not fix a version"
		}
		return ""
	}
	if s.failed[lock] != nil && !same(before, s.texts, lock) {
		return "" // it is already named
	}
	c := s.contents[lock]
	listed := slices.Contains(c.Local, a.Name) || slices.ContainsFunc(c.Packages, func(p Package) bool { return p.Name == a.Name })
	// Each of these lock files repeats the lines of the manifests.
	if !listed || same(before, s.texts, lock) {
		return "is not in " + lock + ", which was not brought up to date"
	}
	return ""
}

// unfixed returns a file that stays after the change and that a deleted one, which
// nothing reads, fixed the versions for, or nothing.
func unfixed(all language.Set, deleted string, after []string) string {
	p, _, known := all.NamesPackages(deleted)
	if p == nil || known || !p.Unread.IsFix(deleted) {
		return ""
	}
	for _, name := range after {
		below := path.Dir(deleted) == "." || strings.HasPrefix(name, path.Dir(deleted)+"/")
		if below && p.Unread.IsName(name) {
			return name
		}
	}
	return ""
}
