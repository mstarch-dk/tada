package integrity

import (
	"maps"
	"slices"
	"strings"

	"tada/internal/language"
	"tada/internal/language/code"
)

// Rename of something that the product declares.
type Rename struct {
	Old, New string
	// File in which the product declared it before.
	File string
}

// maxRenamed is the longest name that counts. A person has to read it.
const maxRenamed = 100

// ProductFile says whether Renamed wants a file of the product.
func ProductFile(all language.Set, name string, isTest func(string) bool) bool {
	if inTestdata(name) || readerOf(all, name, isTest) != nil || isTest(name) {
		return false
	}
	return settingOf(all, name) != nil || slices.ContainsFunc(all.Readers(), func(l code.Reader) bool { return l.Source(name) || l.Needs(name) })
}

// Renamed returns the tests from before with the new names of what a change
// renamed in the product, and these names. The first four arguments are the tests
// as for Compare and the files for which ProductFile is true, each before and
// after.
//
// A name counts if the product no longer declares the old one at its place,
// declares a thing of the same kind there with the new one, and nothing before
// the change had the new one. Only places that mean this very thing get it. So
// whoever compares the result with the tests of the change finds everything else
// that differs, also a name that was changed in some places only.
func Renamed(all language.Set, before, after, was, is map[string][]byte, isTest func(string) bool) (map[string][]byte, []Rename) {
	made := maps.Clone(before)
	var renames []Rename
	for _, l := range all.Readers() {
		for file, uses := range renamedIn(all, l, before, after, was, is, isTest, &renames) {
			made[file] = code.Replace(before[file], uses)
		}
	}
	slices.SortFunc(renames, func(a, b Rename) int { return strings.Compare(a.Old+"\x00"+a.File, b.Old+"\x00"+b.File) })
	return made, slices.Compact(renames)
}

func renamedIn(all language.Set, l code.Reader, before, after, was, is map[string][]byte, isTest func(string) bool, renames *[]Rename) map[string][]code.Replacement {
	old, now := declarations(l, was), declarations(l, is)
	gone, added := map[string]bool{}, map[string]bool{}
	for t := range old {
		if _, still := now[t]; !still {
			gone[t.Name] = true
		}
	}
	for t := range now {
		if _, before := old[t]; !before && len(t.Name) <= maxRenamed {
			added[t.Name] = true
		}
	}
	if len(gone) == 0 || len(added) == 0 {
		return nil
	}
	pairs := guess(all, l, before, after, isTest, gone, added)
	if len(pairs) == 0 {
		return nil
	}
	// The new name was nowhere, so no other thing can hide behind it.
	for _, files := range []map[string][]byte{was, before} {
		for name, content := range files {
			if !l.Source(name) {
				continue
			}
			for word := range l.NamesIn(content) {
				maps.DeleteFunc(pairs, func(_, now string) bool { return now == word })
			}
		}
	}
	// And no test declares it.
	for name, content := range after {
		if readerOf(all, name, isTest) != l {
			continue
		}
		units, err := l.Read(name, content)
		if err != nil {
			return nil
		}
		for _, u := range units {
			if u.Imported {
				continue
			}
			for _, word := range append(slices.Clone(u.Names), u.Name[strings.LastIndexAny(u.Name, ".:")+1:]) {
				maps.DeleteFunc(pairs, func(_, now string) bool { return now == word })
			}
		}
	}
	if len(pairs) == 0 {
		return nil
	}

	wanted := map[string]bool{}
	for name := range pairs {
		wanted[name] = true
	}
	tests := maps.Clone(before)
	maps.DeleteFunc(tests, func(name string, _ []byte) bool { return readerOf(all, name, isTest) != l })
	found := map[string][]code.Replacement{}
	for _, u := range l.Uses(was, tests, wanted) {
		word, ok := pairs[u.Name]
		if !ok || string(tests[u.File][u.At.From:u.At.To]) != u.Name {
			continue
		}
		_, still := now[u.Thing]
		then := code.Thing{Where: u.Where, In: u.In, Name: word}
		if owner, renamed := pairs[u.In]; renamed && u.In != "" { // its type can have a new name too
			if _, there := now[code.Thing{Where: u.Where, In: "", Name: u.In}]; !there {
				then.In = owner
			}
		}
		if still || now[then].kind == "" || now[then].kind != old[u.Thing].kind {
			continue
		}
		found[u.File] = append(found[u.File], code.Replacement{Span: u.At, Text: word})
		*renames = append(*renames, Rename{Old: u.Name, New: word, File: old[u.Thing].file})
	}
	return found
}

// fact about a thing of the product.
type fact struct{ kind, file string }

func declarations(l code.Reader, files map[string][]byte) map[code.Thing]fact {
	all := map[code.Thing]fact{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !l.Source(name) {
			continue
		}
		found, err := l.Declares(name, files[name])
		if err != nil {
			continue // what it had is gone, and nothing of it is new
		}
		for _, d := range found {
			if known, twice := all[d.Thing]; twice && known.kind != d.Kind {
				d.Kind = "several"
			}
			all[d.Thing] = fact{d.Kind, name}
		}
	}
	return all
}

// guess finds the new name for each old one by its place in the tests. It can be
// wrong: whoever uses it checks the name, and then compares the tests.
func guess(all language.Set, l code.Reader, before, after map[string][]byte, isTest func(string) bool, gone, added map[string]bool) map[string]string {
	names := func(files map[string][]byte, wanted func(string) bool) map[string][]string {
		found := map[string][]string{}
		for _, file := range slices.Sorted(maps.Keys(files)) {
			if readerOf(all, file, isTest) != l {
				continue
			}
			units, _ := l.Read(file, files[file])
			for _, u := range units {
				if u.Imported { // its key is the name
					continue
				}
				each(u.Text, func(token string) {
					if wanted(token) {
						found[u.Key] = append(found[u.Key], token)
					}
				})
			}
		}
		return found
	}
	old := names(before, func(token string) bool { return gone[token] })
	now := names(after, func(token string) bool { return gone[token] || added[token] })
	votes := map[string]map[string]int{}
	for key, words := range old {
		for i, word := range words[:min(len(words), len(now[key]))] {
			if other := now[key][i]; added[other] {
				if votes[word] == nil {
					votes[word] = map[string]int{}
				}
				votes[word][other]++
			}
		}
	}
	pairs, taken := map[string]string{}, map[string]string{}
	for _, word := range slices.Sorted(maps.Keys(votes)) {
		best := ""
		for _, other := range slices.Sorted(maps.Keys(votes[word])) {
			if votes[word][other] > votes[word][best] {
				best = other
			}
		}
		if first, twice := taken[best]; twice { // two things became one
			delete(pairs, first)
			continue
		}
		pairs[word], taken[best] = best, word
	}
	return pairs
}

// each calls do for every token of a statement, in the order of the file.
func each(s code.Statement, do func(string)) {
	block := 0
	for _, token := range s.Tokens {
		if token == code.Hole && block < len(s.Blocks) {
			for _, inner := range s.Blocks[block] {
				each(inner, do)
			}
			block++
			continue
		}
		do(token)
	}
	for ; block < len(s.Blocks); block++ { // the body of a function in Go has no place in the tokens
		for _, inner := range s.Blocks[block] {
			each(inner, do)
		}
	}
}
