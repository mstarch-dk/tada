// Package integrity compares the tests of two versions of a repository. It finds
// the tests from before a change that are gone, skipped or changed, and passes
// only what it knows to be harmless: new tests, new rows of a table that is only
// looped over, and new assertions. It reads files and runs nothing of them.
//
// The provider of a language reads its tests. A test file in a language without a
// reader is named in the result, and never passed in silence.
package integrity

import (
	"bytes"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"tada/internal/language"
	"tada/internal/language/code"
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
	// gone, and that should have been read: they are broken, or belong to no
	// provider, so they can be data of tests that are read.
	Unreadable []string
	// Unread are such files of a language whose provider cannot tell tests apart.
	Unread []string
	// OnlyAdded are files that nobody reads and that only have new lines.
	OnlyAdded []string
	// Ignored are files that did not change and cannot be read, so nobody knows
	// what their tests use.
	Ignored []string
	// Extended are tests that have all that they had, and more.
	Extended []Change
}

// data has the endings of files that have no tests, only what tests read.
var data = regexp.MustCompile(`(?i)(^|/)testdata/|\.(json|jsonl|ndjson|csv|tsv|txt|xml|html?|md|ya?ml|toml|ini|snap|golden|expected|out|sql|dat|bin|png|jpe?g|gif|svg|webp|pdf|xlsx?|ods|zip|gz|parquet|db|sqlite|ics|eml|log|txtar|pem|crt)$`)

// named finds tests of other languages by common names, for a repository whose
// specification does not have them all.
var named = regexp.MustCompile(`(?i)(^|/)(tests?|specs?|__tests__|__snapshots__)/|(^|/)[^/]*([._-](test|tests|spec|specs)\.[a-z0-9]+)$|(Test|Tests|Spec|IT)\.[a-z]+$`)

func inTestdata(name string) bool {
	return strings.HasPrefix(name, "testdata/") || strings.Contains(name, "/testdata/")
}

func readerOf(all language.Set, name string, isTest func(string) bool) code.Reader {
	if inTestdata(name) {
		return nil
	}
	for _, l := range all.Readers() {
		if l.Test(name) || l.Source(name) && isTest(name) {
			return l
		}
	}
	return nil
}

func settingOf(all language.Set, name string) code.Reader {
	if inTestdata(name) {
		return nil
	}
	for _, l := range all.Readers() {
		if l.Setting(name) {
			return l
		}
	}
	return nil
}

// Reads says whether Compare wants a file of both versions, also if it did not
// change: tests can use what is in another file.
func Reads(all language.Set, name string, isTest func(string) bool) bool {
	return readerOf(all, name, isTest) != nil || settingOf(all, name) != nil
}

// Concerns says whether a changed file matters to Compare.
func Concerns(all language.Set, name string, isTest func(string) bool) bool {
	if isTest(name) || Reads(all, name, isTest) {
		return true
	}
	// Source of a language that is read says itself where its tests are.
	return !slices.ContainsFunc(all.Readers(), func(l code.Reader) bool { return l.Source(name) }) && named.MatchString(name)
}

// Tests returns the names of the tests in a file, such as TestX or
// TestClass::test_x. read is false if nothing here can tell them apart.
func Tests(all language.Set, name string, content []byte, isTest func(string) bool) (names []string, read bool) {
	l := readerOf(all, name, isTest)
	if l == nil || content == nil {
		return nil, false
	}
	units, err := l.Read(name, content)
	if err != nil {
		return nil, false
	}
	for _, u := range units {
		if u.Test {
			names = append(names, u.Name)
		}
	}
	return names, true
}

// Compare needs the files for which Reads is true and the changed ones for which
// Concerns is true, by their paths. isTest has the test files that the
// specification of the repository names.
func Compare(all language.Set, before, after map[string][]byte, isTest func(string) bool) Result {
	var result Result
	for _, l := range all.Readers() {
		compareLanguage(all, l, before, after, isTest, &result)
	}
	slices.SortFunc(result.Extended, byName)
	for _, name := range slices.Sorted(maps.Keys(before)) {
		old := before[name]
		now, there := after[name]
		if there && bytes.Equal(old, now) || !Concerns(all, name, isTest) || readerOf(all, name, isTest) != nil || settingOf(all, name) != nil {
			continue
		}
		switch {
		case data.MatchString(name) && !there:
			result.Changed = append(result.Changed, Change{File: name, How: Deleted})
		case data.MatchString(name):
			result.Changed = append(result.Changed, Change{File: name, How: Changed})
		case there && onlyAdds(old, now):
			result.OnlyAdded = append(result.OnlyAdded, name)
		case ByFile(all, name):
			result.Unread = append(result.Unread, name)
		default:
			result.Unreadable = append(result.Unreadable, name)
		}
	}
	slices.SortFunc(result.Changed, byName)
	slices.Sort(result.Unreadable)
	return result
}

// ByFile says whether a test file is in a language whose provider cannot tell its
// tests apart. A file that belongs to no provider is not.
func ByFile(all language.Set, name string) bool {
	p := all.Of(name)
	return p != nil && p.Level(language.TestChanges) == language.ByFile && !data.MatchString(name)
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

// touched is what a change does to the units of a language from before.
type touched struct {
	units []*code.Unit
	tests map[*code.Unit]Change
	// helpers are units that differ, or that use one that does.
	helpers map[*code.Unit]bool
}

func compareLanguage(all language.Set, l code.Reader, before, after map[string][]byte, isTest func(string) bool, result *Result) touched { //nolint:gocognit // one step after the other, all about the same units
	reads := func(name string) bool { return readerOf(all, name, isTest) == l }
	same := func(name string) bool {
		old, ok := before[name]
		now, there := after[name]
		return ok && there && bytes.Equal(old, now)
	}
	broken := map[string]bool{}
	parse := func(files map[string][]byte, known map[string][]*code.Unit) []*code.Unit {
		var units []*code.Unit
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if !reads(name) {
				continue
			}
			found, ok := known[name]
			if !ok || !same(name) {
				var err error
				if found, err = l.Read(name, files[name]); err != nil {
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
	known := map[string][]*code.Unit{}
	old := code.NewSide(parse(before, known))
	now := code.NewSide(parse(after, known))
	for _, name := range slices.Sorted(maps.Keys(broken)) {
		if same(name) {
			result.Ignored = append(result.Ignored, name)
		} else {
			result.Unreadable = append(result.Unreadable, name)
		}
	}

	changed := map[*code.Unit]Change{}
	// What a test uses can differ, and what that uses.
	type reason struct {
		unit  *code.Unit
		cause string
	}
	var reached []reason
	seen := map[*code.Unit]bool{}
	reach := func(u *code.Unit, cause string) {
		if u.Test {
			if _, ok := changed[u]; !ok {
				changed[u] = Change{File: u.File, Name: u.Name, How: Changed, Cause: cause}
			}
			return
		}
		if !seen[u] {
			seen[u] = true
			reached = append(reached, reason{u, cause})
		}
	}
	concerned := func(u *code.Unit, cause string) {
		if u.Concerns == nil {
			return
		}
		for _, test := range old.Units {
			if test.Test && u.Concerns(test) {
				reach(test, cause)
			}
		}
	}

	compared := map[string]bool{}
	for _, u := range old.Units {
		if broken[u.File] || compared[u.Key] {
			continue
		}
		compared[u.Key] = true
		was, is := old.ByKey[u.Key], now.ByKey[u.Key]
		if slices.Equal(was, is) { // files that did not change share their units
			continue
		}
		how := difference(was, is)
		if how == "" {
			c := comparison{}
			for i, u := range was {
				if u.Test && !c.equal(u.Text, is[i].Text) {
					result.Extended = append(result.Extended, Change{File: u.File, Name: u.Name})
				}
			}
			continue
		}
		for _, u := range was {
			if u.Test {
				changed[u] = Change{File: u.File, Name: u.Name, How: how}
			} else {
				reach(u, what(u))
			}
		}
	}
	for _, u := range now.Units {
		if len(old.ByKey[u.Key]) > 0 || broken[u.File] {
			continue
		}
		concerned(u, what(u))
		for _, name := range u.Names {
			for _, user := range old.Users[name] {
				if l.Hides(u, user) {
					reach(user, what(u))
				}
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(union(before, after))) {
		if settingOf(all, name) != l || same(name) {
			continue
		}
		was, wrong := l.Settings(name, before[name])
		is, bad := l.Settings(name, after[name])
		if bad != nil {
			result.Unreadable = append(result.Unreadable, name)
			continue
		}
		if was == is && wrong == nil {
			continue
		}
		for _, u := range old.Units {
			if u.Test && code.Within(u.File, path.Dir(name)) {
				reach(u, "the settings of the tests in "+name)
			}
		}
	}
	for len(reached) > 0 {
		next := reached[0]
		reached = reached[1:]
		concerned(next.unit, next.cause)
		for _, name := range next.unit.Names {
			for _, user := range old.Users[name] {
				if user != next.unit && l.Sees(user, next.unit, old) {
					reach(user, next.cause)
				}
			}
		}
	}
	for _, u := range old.Units {
		if change, ok := changed[u]; ok {
			result.Changed = append(result.Changed, change)
		}
	}
	return touched{units: old.Units, tests: changed, helpers: seen}
}

func what(u *code.Unit) string {
	if u.Name == "" {
		return "code of " + u.File + " that runs before its tests"
	}
	return u.Name + " in " + u.File
}

// difference of a unit, or nothing if the new one has all of the old one.
func difference(was, is []*code.Unit) string {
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
	skips := func(units []*code.Unit) (n int) {
		for _, u := range units {
			for word := range code.Stops {
				if u.Words[word] {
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
