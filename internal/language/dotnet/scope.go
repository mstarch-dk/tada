package dotnet

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// scope has the files that count for one of them.
type scope struct {
	repository repository
	files      []string // the first is the file itself
}

// scope returns what MSBuild can load for a file: of those that it finds by their
// name, the nearest one, and one further up if that imports something. Any project
// can import the others, so they count everywhere.
func (r repository) scope(file string) scope {
	s := scope{repository: r, files: []string{file}}
	nearest := map[string][]string{} // by name
	for name := range r.builds {
		base := strings.ToLower(path.Base(name))
		switch {
		case name == file || isProject.MatchString(base):
		case strings.HasSuffix(base, ".user"):
			if strings.EqualFold(name, file+".user") {
				s.files = append(s.files, name)
			}
		case strings.HasPrefix(base, "directory."):
			if directory := path.Dir(name); directory == "." || strings.HasPrefix(file, directory+"/") {
				nearest[base] = append(nearest[base], name)
			}
		default:
			s.files = append(s.files, name)
		}
	}
	for _, names := range nearest {
		slices.SortFunc(names, func(a, b string) int { return len(path.Dir(b)) - len(path.Dir(a)) })
		for _, name := range names {
			s.files = append(s.files, name)
			if len(r.builds[name].imports) == 0 {
				break
			}
		}
	}
	return s
}

// most of what one text can become.
const most = 50

// expand puts the values of properties into a text. A property can have several,
// with conditions. One that no file sets, or a function, stays as it is.
func (s scope) expand(text string) []string {
	done, left := []string{}, []string{text}
	for steps := 0; len(left) > 0 && steps < most; steps++ {
		one := left[0]
		left = left[1:]
		values := []string(nil)
		var at []int
		for _, match := range property.FindAllStringSubmatchIndex(one, -1) {
			if values = s.values(one[match[2]:match[3]]); len(values) > 0 {
				at = match
				break
			}
		}
		if at == nil || len(one) > 1000 {
			done = append(done, one)
			continue
		}
		for _, value := range values {
			left = append(left, one[:at[0]]+value+one[at[1]:])
		}
	}
	if len(left) > 0 {
		return []string{text} // too many, or one that names itself
	}
	slices.Sort(done)
	return slices.Compact(done)
}

func (s scope) values(name string) (values []string) {
	for _, file := range s.files {
		values = append(values, s.repository.builds[file].properties[strings.ToLower(name)]...)
	}
	slices.Sort(values)
	return slices.Compact(values)
}

func (s scope) all(of func(*build) []item) (found []item) {
	for _, file := range s.files {
		found = append(found, of(s.repository.builds[file])...)
	}
	return found
}

// versions returns the versions that a package can be asked for with, as written,
// from the lines of one kind.
func (s scope) versions(name string, items []item) (found []string) {
	for _, one := range items {
		for _, other := range s.expand(one.name) {
			if !strings.EqualFold(strings.TrimSpace(other), name) {
				continue
			}
			for _, version := range one.versions {
				found = append(found, s.expand(version)...)
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func central(b *build) []item { return b.central }

// asked returns the versions of a package in this scope.
func (s scope) asked(name string) []string {
	asks := s.all(func(b *build) []item { return slices.Concat(b.asks, b.updates) })
	found := s.versions(name, asks)
	if len(found) == 0 || slices.ContainsFunc(asks, func(i item) bool {
		return len(i.versions) == 0 && slices.ContainsFunc(s.expand(i.name), func(n string) bool { return strings.EqualFold(n, name) })
	}) {
		found = append(found, s.versions(name, s.all(central))...)
	}
	return found
}

// says is the version of a line in words, with a space before it.
func (s scope) says(ask item) string {
	var versions []string
	for _, name := range s.expand(ask.name) {
		versions = append(versions, s.asked(name)...)
	}
	if len(versions) == 0 {
		return ""
	}
	slices.Sort(versions)
	return " " + strings.Join(slices.Compact(versions), " or ")
}

// unknown says that a text still has something that only MSBuild can work out.
func unknown(text string) bool { return strings.ContainsAny(text, "$@%") }

// places finds what leads past the lock file.
func (r repository) places(file string, b *build, s scope, say func(file, text string)) {
	for _, name := range sources {
		for _, value := range b.properties[strings.ToLower(name)] {
			if value != "" {
				say(file, fmt.Sprintf("%s is %s, which can bring packages from elsewhere. Leave it out", name, strings.Join(s.expand(value), " or ")))
			}
		}
	}
	for _, address := range b.imports {
		for _, one := range s.expand(address) {
			name := one
			if above := fileAbove.FindStringSubmatch(one); above != nil {
				name = above[1]
			}
			if !isBuild.MatchString(strings.ToLower(strings.TrimSpace(name))) {
				say(file, "it imports "+one+", which tada does not read")
			}
		}
	}
	for _, d := range b.downloads {
		if len(d.fixed()) > 0 {
			continue
		}
		say(file, fmt.Sprintf("the download %s%s does not fix a version", strings.Join(s.expand(d.name), " or "), " "+strings.Join(s.versions(d.name, []item{d}), " or ")))
	}
}

// lockOf returns the lock file of a project, which is always beside it.
func (r repository) lockOf(project string) (string, lock, bool) {
	base := path.Base(project)
	own := "packages." + strings.ReplaceAll(strings.TrimSuffix(base, path.Ext(base)), " ", "_") + ".lock.json"
	for _, name := range []string{own, "packages.lock.json"} {
		name = path.Join(path.Dir(project), name)
		if _, ok := r.texts[name]; ok {
			l, read := r.locks[name]
			return name, l, read
		}
	}
	return "", lock{}, false
}

// project compares what a project asks for with its lock file.
func (r repository) project(file string, s scope, shared map[string]map[string]bool, say func(file, text string)) {
	lockName, l, ok := r.lockOf(file)
	missing := func(name string, versions []string) {
		text := strings.TrimSpace(name + " " + strings.Join(versions, " or "))
		if ok && slices.ContainsFunc(versions, unknown) {
			say(file, text+" has a version that only MSBuild can work out. Write it down as it is")
		} else if ok {
			say(file, text+" is not in "+path.Base(lockName)+", which was not brought up to date")
		} else {
			say(file, text+" needs a packages.lock.json beside it, from dotnet restore --use-lock-file")
		}
	}
	// fits says whether each target framework that has a package has it as asked for.
	fits := func(name string, versions []string) (listed, fit bool) {
		fit = true
		for _, entries := range l.Dependencies {
			for key, e := range entries {
				if !strings.EqualFold(key, name) || e.Type != "Direct" {
					continue
				}
				listed = true
				fit = fit && slices.ContainsFunc(versions, func(v string) bool { return !unknown(v) && asked(v) == asked(e.Requested) })
			}
		}
		return listed, fit
	}
	for _, from := range s.files {
		own := from == file || strings.HasSuffix(strings.ToLower(from), ".user")
		for _, ask := range r.builds[from].asks {
			for _, name := range s.expand(ask.name) {
				versions := s.asked(name)
				listed, fit := fits(name, versions)
				switch {
				case listed && fit:
					if !own {
						// Seen from the other file, the versions can be fewer.
						if shared[from] == nil {
							shared[from] = map[string]bool{}
						}
						shared[from][name+r.scope(from).says(ask)] = true
					}
				case own || listed:
					missing(name, versions)
				}
			}
		}
	}
	r.central(s, l, ok, missing)
}

// central compares the central versions with a lock file, if there is one. They also
// count for packages that only other packages need.
func (repository) central(s scope, l lock, ok bool, missing func(name string, versions []string)) {
	pinned := slices.ContainsFunc(s.values("CentralPackageTransitivePinningEnabled"), func(v string) bool { return strings.EqualFold(v, "true") })
	// A large repository has hundreds of central versions, for each of hundreds of
	// projects, so they are read once and not for each name.
	names, versions := []string{}, map[string][]string{}
	for _, line := range s.all(central) {
		var these []string
		for _, version := range line.versions {
			these = append(these, s.expand(version)...)
		}
		for _, name := range s.expand(line.name) {
			name = strings.TrimSpace(name)
			names = append(names, name)
			versions[strings.ToLower(name)] = append(versions[strings.ToLower(name)], these...)
		}
	}
	for name, all := range versions {
		slices.Sort(all)
		versions[name] = slices.Compact(all)
	}
	for _, name := range names {
		versions := versions[strings.ToLower(name)]
		if !ok {
			if pinned {
				missing(name, versions)
			}
			continue
		}
		for _, entries := range l.Dependencies {
			for key, e := range entries {
				if !strings.EqualFold(key, name) {
					continue
				}
				old := e.Type == "CentralTransitive" && !slices.ContainsFunc(versions, func(v string) bool { return !unknown(v) && asked(v) == asked(e.Requested) })
				if old || e.Type == "Transitive" && pinned {
					missing(name, versions)
				}
			}
		}
	}
}
