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
