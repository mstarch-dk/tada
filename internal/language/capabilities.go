package language

import (
	"path"
	"slices"
	"strings"
)

// Ability is something that tada can do in a language, by the name that gates,
// pages and documentation share (ADR-0053).
type Ability string

// The abilities. One that nothing uses does not belong here.
const (
	TestResults Ability = "test_results"
	TestChanges Ability = "test_changes"
	NewPackages Ability = "new_packages"
	Offline     Ability = "offline_tools"
)

// Level says how far an ability goes.
type Level string

// The levels.
const (
	None     Level = "none"
	Full     Level = "full"
	ByFile   Level = "by_file"
	ByTest   Level = "by_test"
	NameOnly Level = "name_only"
)

// Capability is what a provider can do, for people and for gates.
type Capability struct {
	Ability Ability
	Level   Level
	// Title is the name for people.
	Title string
	// Means says in words what it is good for.
	Means string
	// Work says what a level below the best one means for the work. Empty: it is the
	// best one.
	Work string
}

var titles = map[Ability]string{
	TestResults: "Test results",
	TestChanges: "Changes of tests",
	NewPackages: "New packages",
	Offline:     "Tools without a network",
}

// means has every level that an ability can have.
var means = map[Ability]map[Level]string{
	TestResults: {
		Full: "tada runs the tests and gets the result of each.",
	},
	TestChanges: {
		ByFile: "tada sees which test file changed, and not which test. A person looks at a file that lost or changed something.",
		ByTest: "tada finds each test that was changed, skipped or removed, also through what it uses, and the test that a plan names for a criterion.",
	},
	NewPackages: {
		Full:     "tada reads which packages a change adds, and checks them. Files of a tool that it does not read do not pass.",
		NameOnly: "tada knows the files that name packages and cannot read them, so a change to one does not pass.",
		None:     "tada does not notice a new package.",
	},
	Offline: {
		Full: "tada sets up the tools for a sandbox without a network.",
		None: "The tools use their own settings, and can look for a network that is not there.",
	},
}

// work has each level that is below the best one of its ability.
var work = map[Ability]map[Level]string{
	TestChanges: {
		ByFile: "An agent can add tests. A change to an old test waits for a person in every mode, and a test that is removed or renamed does not pass. No test can show that a criterion is met.",
	},
	NewPackages: {
		NameOnly: "A person adds and updates packages, and not an agent.",
		None:     "Whoever approves a change has to look for new packages in the difference.",
	},
	Offline: {
		None: "The environment of the repository has to set up the tools.",
	},
}

// Unknown says what it means that files belong to no provider.
const Unknown = "tada has no provider for these files. The commands of the environment can still build and test them. tada notices no new package there, a change to an old test file does not pass, and a person sees the rest in the difference."

// Means says in words what a level of an ability is good for.
func Means(a Ability, l Level) string { return means[a][l] }

// Capabilities are worked out from what the provider has, so they never say more
// than it does.
func (p *Provider) Capabilities() []Capability {
	packages, offline := None, None
	switch {
	case p.Packages != nil:
		packages = Full
	case len(p.Unread.Names) > 0:
		packages = NameOnly
	}
	if p.Sandbox != nil {
		offline = Full
	}
	var all []Capability
	for _, c := range []struct {
		ability Ability
		level   Level
	}{
		{TestResults, Full}, // the core reads JUnit
		{TestChanges, p.testChanges()},
		{NewPackages, packages},
		{Offline, offline},
	} {
		all = append(all, Capability{c.ability, c.level, titles[c.ability], Means(c.ability, c.level), work[c.ability][c.level]})
	}
	return all
}

// Level of an ability.
func (p *Provider) Level(a Ability) Level {
	for _, c := range p.Capabilities() {
		if c.Ability == a {
			return c.Level
		}
	}
	return None
}

func (p *Provider) testChanges() Level {
	if p.Tests != nil && p.Tests.Reader != nil {
		return ByTest
	}
	return ByFile
}

// Of returns the provider of a file with code, by the ending of its name, or nil.
func (s Set) Of(file string) *Provider {
	ending := strings.ToLower(path.Ext(file))
	for _, p := range s {
		if p.Tests != nil && p.Tests.Source(file) || ending != "" && slices.Contains(p.Words, ending) {
			return p
		}
	}
	return nil
}
