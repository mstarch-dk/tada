package rule

// Results has the type of the result of each check, which is what a rule can
// read. A new check needs a line here and one in the registry of
// internal/gates.
//
// Names of tests and files can come from an agent. The output of a command is
// left out, so that no rule decides by a text that an agent wrote.
var Results = map[string]any{
	"changed_files":   Files{},
	"changed_lines":   Lines{},
	"only_tests":      OnlyTests{},
	"secrets":         Secrets{},
	"dependencies":    Dependencies{},
	"test_integrity":  TestIntegrity{},
	"unchanged_tests": TestIntegrity{},
	"build":           Commands{},
	"lint":            Commands{},
	"tests":           Tests{},
	"criteria":        Criteria{},
	"reproduction":    Reproduction{},
	"existing_tests":  ExistingTests{},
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

// Lines is the size of a change as ADR-0006 counts it.
type Lines struct {
	// Counted are added and removed lines, without those of tests, lock files and
	// generated code. A changed line counts as one of each.
	Counted int `json:"counted"`
	// NotCounted are the files that were left out for that reason.
	NotCounted []string `json:"not_counted"`
}

// OnlyTests says which files a change has.
type OnlyTests struct {
	Tests int `json:"tests"`
	// Others belong to no test.
	Others []string `json:"others"`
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
	// WaitDays is how old a version must be. 0: it need not wait.
	WaitDays int          `json:"wait_days"`
	Changed  []Dependency `json:"changed"`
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
	// AgeDays are the full days since then. Without a date, it is 0.
	AgeDays int `json:"age_days"`
	// PassesFrom is when a version that is too young will be old enough.
	PassesFrom string `json:"passes_from"`
	// Fixes is only filled for a version that is not old enough: the known
	// vulnerabilities of the versions on main that it replaces, that it does not
	// have, and that every version has that is old enough.
	Fixes []string `json:"fixes"`
	// FixedBy is a version that is old enough and fixes some of them too.
	FixedBy string `json:"fixed_by"`
	Licence string `json:"licence"`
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
	// Unreadable are changed test files that tada should read and cannot, such as
	// a broken one, and that did not only get new lines.
	Unreadable []string `json:"unreadable"`
	// Unread are such files of a language in which tada cannot tell tests apart.
	// Not up to the rule: they always need a person.
	Unread []UnreadFile `json:"unread"`
	// Levels say how tada compares the tests of the languages in the change.
	Levels []LanguageLevel `json:"levels"`
	// OnlyAdded are those that only got new lines.
	OnlyAdded []string `json:"only_added"`
	// Extended are tests that have all that they had, and more. They are not in
	// Changed.
	Extended []string `json:"extended"`
	// Renames are names of the product that the tests use, and that changed there
	// and in the tests. A test that differs in nothing else is not in Changed.
	Renames []Rename `json:"renames"`
}

// UnreadFile is a test file of main that lost or changed something.
type UnreadFile struct {
	File     string `json:"file"`
	How      string `json:"how"` // deleted or changed
	Language string `json:"language"`
	// NotRun: the environment does not name it as a test, so existing_tests does
	// not run it as it was.
	NotRun bool `json:"not_run"`
}

// LanguageLevel is a level of language.TestChanges.
type LanguageLevel struct {
	Language string `json:"language"`
	Level    string `json:"level"`
}

// Rename of something that the product declares. Old is from main, and New from
// the change: a word, and no other text.
type Rename struct {
	Old string `json:"old"`
	New string `json:"new"`
	// File of the product in which main declares it.
	File string `json:"file"`
}

// String shows it to people.
func (r Rename) String() string { return r.Old + " → " + r.New }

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

// Criteria says how the acceptance criteria of the item are shown.
type Criteria struct {
	Criteria []Criterion `json:"criteria"`
	// Unknown are the numbers in the plan that the item does not have.
	Unknown []int `json:"unknown"`
}

// Criterion of an item. Text is from the backlog, and the names of the tests are
// from the plan of the agent.
type Criterion struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
	// Shown: the plan names tests for it, and each is there and passed.
	Shown bool        `json:"shown"`
	Tests []NamedTest `json:"tests"`
	// Why it is not shown, in the words of tada, and Said what the agent says
	// about it.
	Why  string `json:"why"`
	Said string `json:"said"`
}

// NamedTest is a test that a plan names.
type NamedTest struct {
	File   string `json:"file"`
	Name   string `json:"name"`
	Result string `json:"result"`
	// Why it does not count, in the words of tada. Empty: it passed.
	Why string `json:"why"`
	// OnMain: a test with this name ran on main already.
	OnMain bool `json:"on_main"`
}

// Results of a NamedTest.
const (
	TestPassed  = "passed"
	TestFailed  = "failed"
	TestSkipped = "skipped"
	TestMissing = "missing"
	TestUnclear = "unclear" // tada cannot tell
)

// ID names the test for people.
func (t NamedTest) ID() string {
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
	// FailedOnMain is only set for linters.
	FailedOnMain bool `json:"failed_on_main"`
}

// Tests has a comparison for each command that runs tests.
type Tests struct {
	Comparisons []Comparison `json:"comparisons"`
	// Removed are the tests of main that the change took away, and that the plan
	// names with a criterion of the item.
	Removed []ChangedTest `json:"removed"`
}

// ExistingTests is how the tests of main went with the new code.
type ExistingTests struct {
	Comparisons []Comparison `json:"comparisons"`
	// LeftOut are the tests of main that did not run, because they changed and the
	// plan names them with a criterion of the item.
	LeftOut []ChangedTest `json:"left_out"`
	// Renames that the tests of main got before they ran.
	Renames []Rename `json:"renames"`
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
	// LeftOut are tests of main that did not run, because the plan names them.
	LeftOut []string `json:"left_out,omitempty"`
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
