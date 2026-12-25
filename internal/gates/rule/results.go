package rule

// Results has the type of the result of each check, which is what a rule can
// read. A new check needs a line here and one in the registry of
// internal/gates.
//
// Names of tests and files can come from an agent. The output of a command is
// left out, so that no rule decides by a text that an agent wrote.
var Results = map[string]any{
	"changed_files":  Files{},
	"secrets":        Secrets{},
	"dependencies":   Dependencies{},
	"test_integrity": TestIntegrity{},
	"build":          Commands{},
	"lint":           Commands{},
	"tests":          Tests{},
	"reproduction":   Reproduction{},
	"existing_tests": Tests{},
}

// Files is what the paths and lines of a change show.
type Files struct {
	// Changed is the number of files.
	Changed int `json:"changed"`
	// OverLimits says which limits of the sandboxes the change is over. Then
	// nothing else was looked at.
	OverLimits []string `json:"over_limits"`
	// Refused are the types of ADR-0006 that the change belongs to, such as R1;
	// R6 is a protected path.
	Refused []string `json:"refused"`
	// Links are symbolic links and submodules.
	Links []string `json:"links"`
	// Installed would replace a dependency.
	Installed []string `json:"installed"`
}

// Secrets is what gitleaks found and the changed files did not have before.
type Secrets struct {
	// Complete is false if the scan did not end, or its report cannot be read.
	Complete bool     `json:"complete"`
	Found    []Secret `json:"found"`
}

// Secret is a place where gitleaks found something. What it found is not here.
type Secret struct {
	Rule string `json:"rule"`
	File string `json:"file"`
	Line int    `json:"line"`
}

// Dependencies are the packages that a change adds or changes.
type Dependencies struct {
	Changed []Dependency `json:"changed"`
	// Unreadable are changed files that name packages in a form that tada does
	// not read.
	Unreadable []string `json:"unreadable"`
	// Unclear is what asks for a package without a fixed version, or without the
	// lock file having it.
	Unclear []string `json:"unclear"`
}

// Dependency is one version of a package that main does not have. Its name and
// version come from an agent, and the rest from the registry data.
type Dependency struct {
	System  string `json:"system"` // go, npm or pypi
	Name    string `json:"name"`
	Version string `json:"version"`
	// Before are the versions on main. Empty: the package is new.
	Before []string `json:"before"`
	// Direct: the repository asks for it, and not only another package.
	Direct bool     `json:"direct"`
	Files  []string `json:"files"`
	// Source is where it comes from, if not from the public registry.
	Source string `json:"source"`
	// Known is false when the registry data does not have this version.
	Known     bool   `json:"known"`
	Published string `json:"published"` // a date, or empty
	Licence   string `json:"licence"`
	// LicenceAllowed says whether it is on the list of the owner, and
	// LicenceOnMain whether a version on main has the same one.
	LicenceAllowed bool `json:"licence_allowed"`
	LicenceOnMain  bool `json:"licence_on_main"`
	// Vulnerabilities are all known ones, and NewVulnerabilities those that no
	// version on main has.
	Vulnerabilities    []string `json:"vulnerabilities"`
	NewVulnerabilities []string `json:"new_vulnerabilities"`
}

// TestIntegrity is what a change does to the tests of main.
type TestIntegrity struct {
	// Changed are tests that are gone, skipped or differ in more than what they
	// got in addition, and tests that use something that differs like this.
	Changed []ChangedTest `json:"changed"`
	// Unreadable are changed test files in which tada cannot tell the tests
	// apart, and that did not only get new lines.
	Unreadable []string `json:"unreadable"`
	// OnlyAdded are those that only got new lines.
	OnlyAdded []string `json:"only_added"`
}

// ChangedTest is a test of main. File and Name are from main, so no agent wrote
// them in this change. The reason is from the plan of the agent.
type ChangedTest struct {
	File string `json:"file"`
	// Name is empty for a file with data of tests.
	Name string `json:"name"`
	How  string `json:"how"` // deleted, skipped or changed
	// Cause is what the test uses and what differs. Empty: the test itself.
	Cause string `json:"cause"`
	// Allowed: the plan names the test with a criterion that the item has.
	Allowed   bool   `json:"allowed"`
	Criterion int    `json:"criterion"`
	Reason    string `json:"reason"`
}

// ID names the test for people.
func (t ChangedTest) ID() string {
	if t.Name == "" {
		return t.File
	}
	return t.File + "::" + t.Name
}

// Commands ran one after the other.
type Commands struct {
	Commands []Command `json:"commands"`
}

// Command of the environment. ExitCode is -1 when its sandbox ended.
type Command struct {
	Run      string  `json:"run"`
	ExitCode int     `json:"exit_code"`
	Seconds  float64 `json:"seconds"`
}

// Tests has a comparison for each command that runs tests.
type Tests struct {
	Comparisons []Comparison `json:"comparisons"`
}

// Comparison of the tests of a change with those of main. The outcomes come from
// code of the agent, so the names of main are what counts: a test that does not
// report is a failure.
type Comparison struct {
	Missing []string `json:"missing,omitempty"`
	Failed  []string `json:"failed,omitempty"`  // and passed on main, or are new
	Skipped []string `json:"skipped,omitempty"` // and were not on main, or are new
	Known   []string `json:"known,omitempty"`   // failed on main too
	New     []string `json:"new,omitempty"`     // not on main, with any outcome
	// Quarantined are tests of main that failed, and that a person has put on
	// the quarantine list. They are in none of the lists above.
	Quarantined []string `json:"quarantined,omitempty"`
	// Unexplained is a command that failed although no test says why.
	Unexplained string `json:"unexplained,omitempty"`
}

// Reproduction is how the new tests went on the code of main. All of them pass
// with the change.
type Reproduction struct {
	Failed   []string `json:"failed"`
	Passed   []string `json:"passed"`
	NoResult []string `json:"no_result"` // missing or skipped
}
