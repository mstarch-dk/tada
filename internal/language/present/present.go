// Package present says which languages the files of a repository are in. It is only
// for people to read: all providers count in every repository (ADR-0053), so no gate
// and nothing else that decides may use it. A test sees to it.
package present

import (
	"cmp"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"tada/internal/language"
)

// Files of a repository, as numbers. The names stay where they are.
type Files struct {
	// All of them, without what package managers installed.
	All int `json:"all"`
	// Languages with the most files first.
	Languages []Language `json:"languages"`
	// Others are the endings that no provider knows, the most frequent first.
	Others []Ending `json:"others"`
}

// Language is a provider with files in the repository.
type Language struct {
	Name  string `json:"name"` // of the provider
	Files int    `json:"files"`
	// Endings that say so, the most frequent first. Empty: only files that name packages.
	Endings []string `json:"endings"`
}

// Ending of files that no provider knows.
type Ending struct {
	Ending string `json:"ending"`
	Files  int    `json:"files"`
}

// most endings that are kept in a list.
const most = 10

// ending is what can be shown. A repository chooses the names of its files.
var ending = regexp.MustCompile(`^\.[a-z][a-z0-9_+-]{0,11}$`)

// Count looks only at the names. A file belongs to the provider that knows its
// ending, or else to the one that reads or recognises it as a file with packages.
func Count(all language.Set, names []string) Files {
	var installed []string
	for _, pattern := range all.Installed() {
		installed = append(installed, strings.ToLower(pattern))
	}
	found := Files{}
	files, others, endings := map[string]int{}, map[string]int{}, map[string]map[string]int{}
	for _, name := range names {
		if isInstalled(installed, name) {
			continue
		}
		found.All++
		end := strings.ToLower(path.Ext(name))
		known := ending.MatchString(end) && end != strings.ToLower(path.Base(name)) // .gitignore has none
		p := all.Of(name)
		byEnding := p != nil
		if p == nil {
			p, _, _ = all.NamesPackages(name)
		}
		switch {
		case p == nil && known:
			others[end]++
		case p != nil:
			files[p.Name]++
			if endings[p.Name] == nil {
				endings[p.Name] = map[string]int{}
			}
			if byEnding && known {
				endings[p.Name][end]++
			}
		}
	}
	for _, name := range frequent(files) {
		found.Languages = append(found.Languages, Language{name, files[name], first(frequent(endings[name]))})
	}
	for _, end := range first(frequent(others)) {
		found.Others = append(found.Others, Ending{end, others[end]})
	}
	return found
}

func isInstalled(patterns []string, name string) bool {
	for part := range strings.SplitSeq(strings.ToLower(name), "/") {
		if slices.ContainsFunc(patterns, func(pattern string) bool {
			ok, err := path.Match(pattern, part)
			return ok && err == nil
		}) {
			return true
		}
	}
	return false
}

func first(names []string) []string { return names[:min(len(names), most)] }

// frequent returns the names, the one with the most first.
func frequent(counted map[string]int) []string {
	return slices.SortedFunc(maps.Keys(counted), func(a, b string) int {
		return cmp.Or(cmp.Compare(counted[b], counted[a]), cmp.Compare(a, b))
	})
}
