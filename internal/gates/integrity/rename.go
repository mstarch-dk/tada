package integrity

import (
	"maps"
	"slices"
	"strings"
)

// Rename of something that the product declares.
type Rename struct {
	Old, New string
	// File in which the product declared it before.
	File string
}

// thing is a declaration of the product. In says where: the directory or file
// and, for a part of a type, the name of that.
type thing struct{ where, in, name string }

// declared is a thing with the place of its name.
type declared struct {
	thing
	kind string // two things with different kinds are no rename
	at   int
}

// use is a place in a test that means a thing of the product.
type use struct {
	thing
	file string
	at   span
}

// maxRenamed is the longest name that counts. A person has to read it.
const maxRenamed = 100

// ProductFile says whether Renamed wants a file of the product.
func ProductFile(name string, isTest func(string) bool) bool {
	if inTestdata(name) || readerOf(name, isTest) != nil || isTest(name) {
		return false
	}
	return strings.HasSuffix(name, "go.mod") || settingOf(name) != nil || slices.ContainsFunc(languages, func(l language) bool { return l.source(name) })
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
func Renamed(before, after, was, is map[string][]byte, isTest func(string) bool) (map[string][]byte, []Rename) {
	made := maps.Clone(before)
	var all []Rename
	for _, l := range languages {
		for file, uses := range renamedIn(l, before, after, was, is, isTest, &all) {
			made[file] = replaced(before[file], uses)
		}
	}
	slices.SortFunc(all, func(a, b Rename) int { return strings.Compare(a.Old+"\x00"+a.File, b.Old+"\x00"+b.File) })
	return made, slices.Compact(all)
}

// replacement is a new text for a part of a file.
type replacement struct {
	span
	text string
}

// replaced writes them into a file. Of two that overlap, the first one counts.
func replaced(content []byte, all []replacement) []byte {
	slices.SortStableFunc(all, func(a, b replacement) int { return a.from - b.from })
	var made []byte
	from := 0
	for _, r := range all {
		if r.from < from {
			continue
		}
		made = append(append(made, content[from:r.from]...), r.text...)
		from = r.to
	}
	return append(made, content[from:]...)
}

func renamedIn(l language, before, after, was, is map[string][]byte, isTest func(string) bool, all *[]Rename) map[string][]replacement {
	old, now := declarations(l, was), declarations(l, is)
	gone, added := map[string]bool{}, map[string]bool{}
	for t := range old {
		if _, still := now[t]; !still {
			gone[t.name] = true
		}
	}
	for t := range now {
		if _, before := old[t]; !before && len(t.name) <= maxRenamed {
			added[t.name] = true
		}
	}
	if len(gone) == 0 || len(added) == 0 {
		return nil
	}
	pairs := guess(l, before, after, isTest, gone, added)
	if len(pairs) == 0 {
		return nil
	}
	// The new name was nowhere, so no other thing can hide behind it.
	for _, files := range []map[string][]byte{was, before} {
		for name, content := range files {
			if !l.source(name) {
				continue
			}
			for word := range l.namesIn(content) {
				maps.DeleteFunc(pairs, func(_, now string) bool { return now == word })
			}
		}
	}
	// And no test declares it.
	for name, content := range after {
		if readerOf(name, isTest) != l {
			continue
		}
		units, err := l.read(name, content)
		if err != nil {
			return nil
		}
		for _, u := range units {
			if u.imported {
				continue
			}
			for _, word := range append(slices.Clone(u.names), u.name[strings.LastIndexAny(u.name, ".:")+1:]) {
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
	maps.DeleteFunc(tests, func(name string, _ []byte) bool { return readerOf(name, isTest) != l })
	found := map[string][]replacement{}
	for _, u := range l.uses(was, tests, wanted) {
		word, ok := pairs[u.name]
		if !ok || string(tests[u.file][u.at.from:u.at.to]) != u.name {
			continue
		}
		_, still := now[u.thing]
		then := thing{u.where, u.in, word}
		if owner, renamed := pairs[u.in]; renamed && u.in != "" { // its type can have a new name too
			if _, there := now[thing{u.where, "", u.in}]; !there {
				then.in = owner
			}
		}
		if still || now[then].kind == "" || now[then].kind != old[u.thing].kind {
			continue
		}
		found[u.file] = append(found[u.file], replacement{u.at, word})
		*all = append(*all, Rename{Old: u.name, New: word, File: old[u.thing].file})
	}
	return found
}

// fact about a thing of the product.
type fact struct{ kind, file string }

func declarations(l language, files map[string][]byte) map[thing]fact {
	all := map[thing]fact{}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !l.source(name) {
			continue
		}
		found, err := l.declares(name, files[name])
		if err != nil {
			continue // what it had is gone, and nothing of it is new
		}
		for _, d := range found {
			if known, twice := all[d.thing]; twice && known.kind != d.kind {
				d.kind = "several"
			}
			all[d.thing] = fact{d.kind, name}
		}
	}
	return all
}

// guess finds the new name for each old one by its place in the tests. It can be
// wrong: whoever uses it checks the name, and then compares the tests.
func guess(l language, before, after map[string][]byte, isTest func(string) bool, gone, added map[string]bool) map[string]string {
	names := func(files map[string][]byte, wanted func(string) bool) map[string][]string {
		found := map[string][]string{}
		for _, file := range slices.Sorted(maps.Keys(files)) {
			if readerOf(file, isTest) != l {
				continue
			}
			units, _ := l.read(file, files[file])
			for _, u := range units {
				if u.imported { // its key is the name
					continue
				}
				each(u.text, func(token string) {
					if wanted(token) {
						found[u.key] = append(found[u.key], token)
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
func each(s statement, do func(string)) {
	block := 0
	for _, token := range s.tokens {
		if token == hole && block < len(s.blocks) {
			for _, inner := range s.blocks[block] {
				each(inner, do)
			}
			block++
			continue
		}
		do(token)
	}
	for ; block < len(s.blocks); block++ { // the body of a function in Go has no place in the tokens
		for _, inner := range s.blocks[block] {
			each(inner, do)
		}
	}
}
