// Package language is the contract between tada and what it knows about a
// language (ADR-0053). The core names no language: it asks the providers. Each
// has a package of its own below this one, and the package languages has them all.
//
// A provider does not build, lint or test: those commands are in the environment
// of a repository. The lists of all providers count in every repository, so that
// nothing depends on a guess of its language.
//
// Every ability can be missing. Then the core says in its result what it did not
// check, or stops the change. How to add a language: docs/languages.md.
package language

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"tada/internal/language/code"
)

// Provider is what tada knows about one ecosystem. Patterns are those of
// definitions/protected-paths/common.txt, unless a field says something else.
type Provider struct {
	// Name as people read it, such as "Python".
	Name string
	// Words are names of the language and its tools, and the endings of its files,
	// with a dot and in lower case: they say which provider a file belongs to. The
	// core may not have them; a test sees to it. Leave out those that mean something
	// else too, such as "go".
	Words []string

	// Sandbox makes the tools work in a sandbox. Nil: they need nothing.
	Sandbox func(Place) Setup
	// Report reads a format for the results of tests that only this ecosystem has.
	// Nil: its tools write JUnit, which the core reads.
	Report *Report
	// Tests knows the names of tests in the results. Nil: Dotted.
	Tests *Tests
	// Packages reads the files that name packages. Nil: nothing reads them, and a
	// change to one in Unread does not pass.
	Packages *Packages
	Unread   Unread

	// Steering can change what the commands of the gates do, but supported work
	// changes them too. They stop no change, and the approver gets their names.
	Steering []string
	// Installed is where package managers put dependencies. In a commit they would
	// replace what tada installed, so they stop a change.
	Installed []string
	// Written are the names of lock files. Their lines do not count for the size of
	// a change.
	Written []string
	// Protected are the files of this ecosystem that no agent may change. They count
	// only through definitions/protected-paths/common.txt, and a test compares both.
	Protected []string
	// Cryptography finds lines that use it (type R5 of definitions/refused-files).
	Cryptography []*regexp.Regexp
	// Hosts are package registries that the package mirror does not fetch from.
	Hosts []string
	// Elsewhere are places that name packages and that nothing here reads, and
	// Copies directories with copies of packages. The approver reads both.
	Elsewhere, Copies []string
}

// Place is what a provider gets to know about a sandbox.
type Place struct {
	Home string
	// Mirror says that the package mirror can be reached. Without it nothing can,
	// and the tools must not try.
	Mirror bool
}

// Setup is what the tools need in a sandbox.
type Setup struct {
	// Env is added to that of the package mirror, and wins over it. The environment
	// of the repository wins over both.
	Env map[string]string
	// Files have their content by their path, which is below the home directory.
	// They are written before anything runs, over what the snapshot has there.
	Files map[string]string
}

// Report is a format for the results of tests.
type Report struct {
	// Format is its name in the environment of a repository.
	Format string
	// Ending of the files with reports, when a command leaves several, such as ".xml".
	Ending string
	// Read adds the outcomes. It also returns the tests that began and did not end,
	// if the format shows them; as outcomes they have failed. A report that is cut off
	// or that says that something went wrong beside the tests is an error.
	Read func(content []byte, into Outcomes) (unfinished []string, err error)
}

// Outcome of one test.
type Outcome string

// The outcomes, from best to worst.
const (
	Passed  Outcome = "passed"
	Skipped Outcome = "skipped"
	Failed  Outcome = "failed"
)

// Outcomes by the name of the test. They come from the code under test, so they
// are claims and not proof (threat T18): a caller that judges must compare them
// with the exit code and with the tests it expects.
type Outcomes map[string]Outcome

// Add keeps the worst outcome of tests with the same name.
func (o Outcomes) Add(name string, outcome Outcome) { o[name] = Worse(o[name], outcome) }

// Worse of two outcomes. Any is worse than none.
func Worse(a, b Outcome) Outcome {
	rank := map[Outcome]int{"": 0, Passed: 1, Skipped: 2, Failed: 3}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

// Tests connects a test in the code with its name in the results.
type Tests struct {
	// Source says whether a file is in this language.
	Source func(file string) bool
	// Reader tells the tests in a file apart, and finds what they use. Nil: nothing
	// does, so a changed test needs a person, and none can show a criterion.
	Reader code.Reader
	// Needs are files that Reported reads, by their paths. Nil: none.
	Needs func(file string) bool
	// Reported returns the names that a test can have in the results, the longest
	// first. read returns the content of a file that is in Needs, or nothing.
	Reported func(file, name string, read func(file string) []byte) []string
	// Case begins the name of one case in that of a test.
	Case rune
	// CaseIn returns the name of a case as the results have it. Nil: the same.
	CaseIn func(name string) string
}

// Dotted returns the names that most tools give to a test: the path of the file
// with dots, from the directory where the tool begins. That can be one below that
// of the repository.
func Dotted(file, name string) []string {
	parts := strings.Split(strings.TrimSuffix(file, path.Ext(file)), "/")
	test := strings.ReplaceAll(name, "::", ".")
	var all []string
	for i := range parts {
		all = append(all, strings.Join(parts[i:], ".")+"."+test)
	}
	return all
}

// Set has all providers. Their order decides which one a file belongs to that
// two of them know, and the order of names in a text.
type Set []*Provider

func (s Set) all(of func(*Provider) []string) (found []string) {
	for _, p := range s {
		found = append(found, of(p)...)
	}
	return found
}

// Steering of all providers.
func (s Set) Steering() []string { return s.all(func(p *Provider) []string { return p.Steering }) }

// Installed of all providers.
func (s Set) Installed() []string { return s.all(func(p *Provider) []string { return p.Installed }) }

// Written of all providers.
func (s Set) Written() []string { return s.all(func(p *Provider) []string { return p.Written }) }

// Hosts of all providers.
func (s Set) Hosts() []string { return s.all(func(p *Provider) []string { return p.Hosts }) }

// Elsewhere of all providers.
func (s Set) Elsewhere() []string { return s.all(func(p *Provider) []string { return p.Elsewhere }) }

// Copies of all providers.
func (s Set) Copies() []string { return s.all(func(p *Provider) []string { return p.Copies }) }

// Cryptography of all providers.
func (s Set) Cryptography() (found []*regexp.Regexp) {
	for _, p := range s {
		found = append(found, p.Cryptography...)
	}
	return found
}

// Reports of all providers.
func (s Set) Reports() (found []*Report) {
	for _, p := range s {
		if p.Report != nil {
			found = append(found, p.Report)
		}
	}
	return found
}

// Readers of the tests, of all providers that have one.
func (s Set) Readers() (found []code.Reader) {
	for _, p := range s {
		if p.testChanges() == ByTest {
			found = append(found, p.Tests.Reader)
		}
	}
	return found
}

// TestsOf returns what is known about the tests in a file, or nil.
func (s Set) TestsOf(file string) *Tests {
	for _, p := range s {
		if p.Tests != nil && p.Tests.Source(file) {
			return p.Tests
		}
	}
	return nil
}

// NeededForNames says whether Reported can read a file.
func (s Set) NeededForNames(file string) bool {
	return slices.ContainsFunc(s, func(p *Provider) bool { return p.Tests != nil && p.Tests.Needs != nil && p.Tests.Needs(file) })
}

// Reported returns the names that a test can have in the results. Data of tests
// has no name, and is not in the results.
func (s Set) Reported(file, name string, read func(file string) []byte) []string {
	if name == "" {
		return nil
	}
	if t := s.TestsOf(file); t != nil {
		return t.Reported(file, name, read)
	}
	return Dotted(file, name)
}

// BeginsCase says whether a case can begin with this in the name of a test, in
// any language: a name in the results does not say which one it is.
func (s Set) BeginsCase(r rune) bool {
	return slices.ContainsFunc(s, func(p *Provider) bool { return p.Tests != nil && p.Tests.Case == r })
}
