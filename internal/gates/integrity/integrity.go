// Package integrity compares the tests of two versions of a repository. It finds
// the tests from before a change that are gone, skipped or changed, and passes
// only what it knows to be harmless: new tests, new rows of a table that is only
// looped over, and new assertions. It reads files and runs nothing of them.
//
// What a language is, is behind the interface language. A test file in a language
// that nothing here reads is named in the result, and never passed in silence.
package integrity

import (
	"bytes"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// How a test differs.
const (
	Deleted = "deleted"
	Skipped = "skipped"
	Changed = "changed"
)

// Change of a test that existed before.
type Change struct {
	// File before the change, and Name in it, such as TestX or TestClass::test_x.
	// Name is empty for a file with data of tests, which only counts as a whole.
	File, Name string
	How        string
	// Cause is empty if the test itself differs. Otherwise it names what the test
	// uses, such as a helper or the settings.
	Cause string
}

// Result of a comparison.
type Result struct {
	Changed []Change
	// Unreadable are test files from before that lost or changed a line, or are
	// gone, and in which nothing here can tell the tests apart.
	Unreadable []string
	// OnlyAdded are such files that only have new lines.
	OnlyAdded []string
	// Ignored are files that did not change and cannot be read, so nobody knows
	// what their tests use.
	Ignored []string
	// Extended are tests that have all that they had, and more.
	Extended []Change
}

// language reads the tests of a language.
type language interface {
	// test says whether a path is a file with tests, or with help for them, by the
	// conventions of the language alone.
	test(path string) bool
	// source says whether a file is in the language.
	source(path string) bool
	// setting says whether a file can decide which tests run.
	setting(path string) bool
	// read returns the units of a file.
	read(path string, content []byte) ([]*unit, error)
	// settings returns what a file says about tests, or nothing.
	settings(path string, content []byte) (string, error)
	// sees says whether a unit can mean another one when it has its name.
	sees(user, used *unit, in *side) bool
	// hides says whether a new unit gets between an old one and what that used.
	hides(added, old *unit) bool

	// declares returns what a file of the product declares.
	declares(path string, content []byte) ([]declared, error)
	// namesIn returns the names in a file, also those of other things.
	namesIn(content []byte) map[string]bool
	// uses finds the places in the tests that mean something in one of the files of
	// the product. It leaves out a place if it is not sure.
	uses(product, tests map[string][]byte, wanted map[string]bool) []use
	// without returns a file without these units, which nothing else in it uses.
	without(content []byte, units []*unit, out map[*unit]bool) []byte
}

// languages is where another one plugs in.
var languages = []language{golang{}, python{}}

// data has the endings of files that have no tests, only what tests read.
var data = regexp.MustCompile(`(?i)(^|/)testdata/|\.(json|jsonl|ndjson|csv|tsv|txt|xml|html?|md|ya?ml|toml|ini|snap|golden|expected|out|sql|dat|bin|png|jpe?g|gif|svg|webp|pdf|xlsx?|ods|zip|gz|parquet|db|sqlite|ics|eml|log|txtar|pem|crt)$`)

// named finds tests of other languages by common names, for a repository whose
// specification does not have them all.
var named = regexp.MustCompile(`(?i)(^|/)(tests?|specs?|__tests__|__snapshots__)/|(^|/)[^/]*([._-](test|tests|spec|specs)\.[a-z0-9]+)$|(Test|Tests|Spec|IT)\.[a-z]+$`)

func inTestdata(name string) bool {
	return strings.HasPrefix(name, "testdata/") || strings.Contains(name, "/testdata/")
}

func readerOf(name string, isTest func(string) bool) language {
	if inTestdata(name) {
		return nil
	}
	for _, l := range languages {
		if l.test(name) || l.source(name) && isTest(name) {
			return l
		}
	}
	return nil
}

func settingOf(name string) language {
	if inTestdata(name) {
		return nil
	}
	for _, l := range languages {
		if l.setting(name) {
			return l
		}
	}
	return nil
}

// Reads says whether Compare wants a file of both versions, also if it did not
// change: tests can use what is in another file.
func Reads(name string, isTest func(string) bool) bool {
	return readerOf(name, isTest) != nil || settingOf(name) != nil
}

// Concerns says whether a changed file matters to Compare.
func Concerns(name string, isTest func(string) bool) bool {
	if isTest(name) || Reads(name, isTest) {
		return true
	}
	// Source of a language that is read says itself where its tests are.
	return !slices.ContainsFunc(languages, func(l language) bool { return l.source(name) }) && named.MatchString(name)
}

// Tests returns the names of the tests in a file, such as TestX or
// TestClass::test_x. read is false if nothing here can tell them apart.
func Tests(name string, content []byte, isTest func(string) bool) (names []string, read bool) {
	l := readerOf(name, isTest)
	if l == nil || content == nil {
		return nil, false
	}
	units, err := l.read(name, content)
	if err != nil {
		return nil, false
	}
	for _, u := range units {
		if u.test {
			names = append(names, u.name)
		}
	}
	return names, true
}

// Compare needs the files for which Reads is true and the changed ones for which
// Concerns is true, by their paths. isTest has the test files that the
// specification of the repository names.
func Compare(before, after map[string][]byte, isTest func(string) bool) Result {
	var result Result
	for _, l := range languages {
		compareLanguage(l, before, after, isTest, &result)
	}
	slices.SortFunc(result.Extended, byName)
	for _, name := range slices.Sorted(maps.Keys(before)) {
		old := before[name]
		now, there := after[name]
		if there && bytes.Equal(old, now) || !Concerns(name, isTest) || readerOf(name, isTest) != nil || settingOf(name) != nil {
			continue
		}
		switch {
		case data.MatchString(name) && !there:
			result.Changed = append(result.Changed, Change{File: name, How: Deleted})
		case data.MatchString(name):
			result.Changed = append(result.Changed, Change{File: name, How: Changed})
		case there && onlyAdds(old, now):
			result.OnlyAdded = append(result.OnlyAdded, name)
		default:
			result.Unreadable = append(result.Unreadable, name)
		}
	}
	slices.SortFunc(result.Changed, byName)
	slices.Sort(result.Unreadable)
	return result
}

func byName(a, b Change) int {
	return strings.Compare(a.File+"\x00"+a.Name, b.File+"\x00"+b.Name)
}

// switchesOff has the words with which test tools of other languages leave out
// tests, or run only some.
var switchesOff = regexp.MustCompile(`(?i)([.@#\[(]\s*|^\s*)(skip|only|todo|ignore|ignored|disabled?|pending|xfail|exit|abort)\w*\b|\bx(it|test|describe|context)\b`)

// onlyAdds says whether every line is still there, in the same order, and no new
// one seems to switch off a test.
func onlyAdds(before, after []byte) bool {
	if !utf8.Valid(before) || !utf8.Valid(after) || bytes.ContainsRune(after, 0) {
		return false
	}
	old := strings.Split(strings.TrimRight(string(before), "\n"), "\n")
	for line := range strings.SplitSeq(string(after), "\n") {
		if len(old) > 0 && line == old[0] {
			old = old[1:]
		} else if switchesOff.MatchString(line) {
			return false
		}
	}
	return len(old) == 0
}

// unit is a part of a test file with a name of its own: a test, or something
// that tests use.
type unit struct {
	file, name string
	// key is the same in both versions if it is the same unit.
	key string
	// names by which other units use it.
	names []string
	test  bool
	// concerns are tests that depend on it without naming it, such as those of a
	// class or, for some hooks, of a directory. Nil: none.
	concerns func(test *unit) bool
	// fixture: tests get it by naming a parameter.
	fixture bool
	// within: it is a part of what its name means, and not all of it.
	within bool
	// imported: it only gives a name to something of another file.
	imported bool
	text     statement
	// open: something at the end of its text comes after all that was there.
	open bool
	// also are words that no addition may bind, next to those of the text.
	also map[string]bool
	// at is where it is in its file, with its comment or decorators. Parts of one
	// statement have the same.
	at span
	// words that it mentions; bare are those that are looked up in the file, and
	// params those that are looked up as fixtures.
	words, bare, params map[string]bool
}

// side is one version.
type side struct {
	units []*unit
	byKey map[string][]*unit
	// users of a word.
	users map[string][]*unit
	// imports has the words in the import statements of a file.
	imports map[string]map[string]bool
}

func newSide(units []*unit) *side {
	s := &side{units: units, byKey: map[string][]*unit{}, users: map[string][]*unit{}, imports: map[string]map[string]bool{}}
	for _, u := range units {
		s.byKey[u.key] = append(s.byKey[u.key], u)
		for word := range u.words {
			s.users[word] = append(s.users[word], u)
		}
		if first := u.text.tokens; len(first) > 0 && (first[0] == "import" || first[0] == "from") {
			if s.imports[u.file] == nil {
				s.imports[u.file] = map[string]bool{}
			}
			maps.Copy(s.imports[u.file], u.words)
		}
	}
	return s
}

// touched is what a change does to the units of a language from before.
type touched struct {
	units []*unit
	tests map[*unit]Change
	// helpers are units that differ, or that use one that does.
	helpers map[*unit]bool
}

func compareLanguage(l language, before, after map[string][]byte, isTest func(string) bool, result *Result) touched { //nolint:gocognit // one step after the other, all about the same units
	reads := func(name string) bool { return readerOf(name, isTest) == l }
	same := func(name string) bool {
		old, ok := before[name]
		now, there := after[name]
		return ok && there && bytes.Equal(old, now)
	}
	broken := map[string]bool{}
	parse := func(files map[string][]byte, known map[string][]*unit) []*unit {
		var units []*unit
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if !reads(name) {
				continue
			}
			found, ok := known[name]
			if !ok || !same(name) {
				var err error
				if found, err = l.read(name, files[name]); err != nil {
					broken[name] = true
				}
				if known != nil {
					known[name] = found
				}
			}
			units = append(units, found...)
		}
		return units
	}
	known := map[string][]*unit{}
	old := newSide(parse(before, known))
	now := newSide(parse(after, known))
	for _, name := range slices.Sorted(maps.Keys(broken)) {
		if same(name) {
			result.Ignored = append(result.Ignored, name)
		} else {
			result.Unreadable = append(result.Unreadable, name)
		}
	}

	changed := map[*unit]Change{}
	// What a test uses can differ, and what that uses.
	type reason struct {
		unit  *unit
		cause string
	}
	var reached []reason
	seen := map[*unit]bool{}
	reach := func(u *unit, cause string) {
		if u.test {
			if _, ok := changed[u]; !ok {
				changed[u] = Change{File: u.file, Name: u.name, How: Changed, Cause: cause}
			}
			return
		}
		if !seen[u] {
			seen[u] = true
			reached = append(reached, reason{u, cause})
		}
	}
	concerned := func(u *unit, cause string) {
		if u.concerns == nil {
			return
		}
		for _, test := range old.units {
			if test.test && u.concerns(test) {
				reach(test, cause)
			}
		}
	}

	compared := map[string]bool{}
	for _, u := range old.units {
		if broken[u.file] || compared[u.key] {
			continue
		}
		compared[u.key] = true
		was, is := old.byKey[u.key], now.byKey[u.key]
		if slices.Equal(was, is) { // files that did not change share their units
			continue
		}
		how := difference(was, is)
		if how == "" {
			c := comparison{}
			for i, u := range was {
				if u.test && !c.equal(u.text, is[i].text) {
					result.Extended = append(result.Extended, Change{File: u.file, Name: u.name})
				}
			}
			continue
		}
		for _, u := range was {
			if u.test {
				changed[u] = Change{File: u.file, Name: u.name, How: how}
			} else {
				reach(u, what(u))
			}
		}
	}
	for _, u := range now.units {
		if len(old.byKey[u.key]) > 0 || broken[u.file] {
			continue
		}
		concerned(u, what(u))
		for _, name := range u.names {
			for _, user := range old.users[name] {
				if l.hides(u, user) {
					reach(user, what(u))
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(union(before, after))) {
		if settingOf(name) != l || same(name) {
			continue
		}
		was, wrong := l.settings(name, before[name])
		is, bad := l.settings(name, after[name])
		if bad != nil {
			result.Unreadable = append(result.Unreadable, name)
			continue
		}
		if was == is && wrong == nil {
			continue
		}
		for _, u := range old.units {
			if u.test && within(u.file, path.Dir(name)) {
				reach(u, "the settings of the tests in "+name)
			}
		}
	}
	for len(reached) > 0 {
		next := reached[0]
		reached = reached[1:]
		concerned(next.unit, next.cause)
		for _, name := range next.unit.names {
			for _, user := range old.users[name] {
				if user != next.unit && l.sees(user, next.unit, old) {
					reach(user, next.cause)
				}
			}
		}
	}
	for _, u := range old.units {
		if change, ok := changed[u]; ok {
			result.Changed = append(result.Changed, change)
		}
	}
	return touched{units: old.units, tests: changed, helpers: seen}
}

func what(u *unit) string {
	if u.name == "" {
		return "code of " + u.file + " that runs before its tests"
	}
	return u.name + " in " + u.file
}

// difference of a unit, or nothing if the new one has all of the old one.
func difference(was, is []*unit) string {
	if len(is) == 0 {
		return Deleted
	}
	good := len(was) == len(is)
	for i := range min(len(was), len(is)) {
		good = good && extends(was[i], is[i])
	}
	if good {
		return ""
	}
	skips := func(units []*unit) (n int) {
		for _, u := range units {
			for word := range stops {
				if u.words[word] {
					n++
				}
			}
		}
		return n
	}
	if skips(is) > skips(was) {
		return Skipped
	}
	return Changed
}

func union(a, b map[string][]byte) map[string]bool {
	all := map[string]bool{}
	for name := range a {
		all[name] = true
	}
	for name := range b {
		all[name] = true
	}
	return all
}

// within says whether a file is in a directory or below it.
func within(name, directory string) bool {
	return directory == "." || strings.HasPrefix(name, directory+"/")
}

func set(words ...string) map[string]bool {
	all := make(map[string]bool, len(words))
	for _, word := range words {
		all[word] = true
	}
	return all
}
