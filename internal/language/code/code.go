// Package code is what the reader of a language makes of its tests: units with
// their statements, in a form that is the same for each language. The gate
// "test_integrity" compares two versions of them (internal/gates/integrity).
package code

import (
	"maps"
	"slices"
	"strings"
)

// Reader reads the tests of a language.
type Reader interface {
	// Test says whether a path is a file with tests, or with help for them, by the
	// conventions of the language alone.
	Test(path string) bool
	// Source says whether a file is in the language.
	Source(path string) bool
	// Needs says whether Uses wants a file of the product that is not source.
	Needs(path string) bool
	// Setting says whether a file can decide which tests run.
	Setting(path string) bool
	// Read returns the units of a file.
	Read(path string, content []byte) ([]*Unit, error)
	// Settings returns what a file says about tests, or nothing.
	Settings(path string, content []byte) (string, error)
	// Sees says whether a unit can mean another one when it has its name.
	Sees(user, used *Unit, in *Side) bool
	// Hides says whether a new unit gets between an old one and what that used.
	Hides(added, old *Unit) bool

	// Declares returns what a file of the product declares.
	Declares(path string, content []byte) ([]Declared, error)
	// NamesIn returns the names in a file, also those of other things.
	NamesIn(content []byte) map[string]bool
	// Uses finds the places in the tests that mean something in one of the files of
	// the product. It leaves out a place if it is not sure.
	Uses(product, tests map[string][]byte, wanted map[string]bool) []Use
	// Without returns a file without these units, which nothing else in it uses.
	Without(content []byte, units []*Unit, out map[*Unit]bool) []byte
}

// Unit is a part of a test file with a name of its own: a test, or something
// that tests use.
type Unit struct {
	File, Name string
	// Key is the same in both versions if it is the same unit.
	Key string
	// Names by which other units use it.
	Names []string
	Test  bool
	// Concerns are tests that depend on it without naming it, such as those of a
	// class or, for some hooks, of a directory. Nil: none.
	Concerns func(test *Unit) bool
	// Fixture: tests get it by naming a parameter.
	Fixture bool
	// Within: it is a part of what its name means, and not all of it.
	Within bool
	// Imported: it only gives a name to something of another file.
	Imported bool
	Text     Statement
	// Open: something at the end of its text comes after all that was there.
	Open bool
	// Also are words that no addition may bind, next to those of the text.
	Also map[string]bool
	// At is where it is in its file, with its comment or decorators. Parts of one
	// statement have the same.
	At Span
	// Words that it mentions. Bare are those that are looked up in the file, and
	// Params those that are looked up as fixtures.
	Words, Bare, Params map[string]bool
}

// Side is one version.
type Side struct {
	Units []*Unit
	ByKey map[string][]*Unit
	// Users of a word.
	Users map[string][]*Unit
	// Imports has the words in the import statements of a file.
	Imports map[string]map[string]bool
}

// NewSide looks up what the other fields have.
func NewSide(units []*Unit) *Side {
	s := &Side{Units: units, ByKey: map[string][]*Unit{}, Users: map[string][]*Unit{}, Imports: map[string]map[string]bool{}}
	for _, u := range units {
		s.ByKey[u.Key] = append(s.ByKey[u.Key], u)
		for word := range u.Words {
			s.Users[word] = append(s.Users[word], u)
		}
		if first := u.Text.Tokens; len(first) > 0 && (first[0] == "import" || first[0] == "from") {
			if s.Imports[u.File] == nil {
				s.Imports[u.File] = map[string]bool{}
			}
			maps.Copy(s.Imports[u.File], u.Words)
		}
	}
	return s
}

// Thing is a declaration of the product. In says where: the directory or file
// and, for a part of a type, the name of that.
type Thing struct{ Where, In, Name string }

// Declared is a thing with the place of its name.
type Declared struct {
	Thing
	Kind string // two things with different kinds are no rename
	At   int
}

// Use is a place in a test that means a thing of the product.
type Use struct {
	Thing
	File string
	At   Span
}

// Span is a part of a file, in bytes.
type Span struct{ From, To int }

// Replacement is a new text for a part of a file.
type Replacement struct {
	Span
	Text string
}

// Replace writes them into a file. Of two that overlap, the first one counts.
func Replace(content []byte, all []Replacement) []byte {
	slices.SortStableFunc(all, func(a, b Replacement) int { return a.From - b.From })
	var made []byte
	from := 0
	for _, r := range all {
		if r.From < from {
			continue
		}
		made = append(append(made, content[from:r.From]...), r.Text...)
		from = r.To
	}
	return append(made, content[from:]...)
}

// Within says whether a file is in a directory or below it.
func Within(name, directory string) bool {
	return directory == "." || strings.HasPrefix(name, directory+"/")
}

// Set of words.
func Set(words ...string) map[string]bool {
	all := make(map[string]bool, len(words))
	for _, word := range words {
		all[word] = true
	}
	return all
}
