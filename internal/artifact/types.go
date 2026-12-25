package artifact

import (
	"encoding/base64"
	"unicode/utf8"

	"tada/internal/definition"
)

// Content is one of the types below. Their fields are described in schemas/.
type Content interface {
	kind() definition.Artifact
}

// Plan is what an agent says about its change and about the end of its work.
// Each field is a claim, so whoever uses one may only add a check because of it.
// The one exception is ChangedTests, by the rule of gates.AllowedTests.
type Plan struct {
	Summary      string          `json:"summary"`
	End          string          `json:"end"`
	Reason       string          `json:"reason,omitempty"`
	Types        []string        `json:"types"`
	Criteria     []PlanCriterion `json:"criteria"`
	Assumptions  []string        `json:"assumptions"`
	ChangedTests []ChangedTest   `json:"changed_tests"`
	NotDone      []string        `json:"not_done"`
	Questions    []Question      `json:"questions,omitempty"`
	Drafts       []string        `json:"drafts,omitempty"`
	Steps        []PlanStep      `json:"steps,omitempty"`
	Risks        []string        `json:"risks,omitempty"`
	// Problem is set by tada if the agent left no plan that can be used. Then the
	// other fields say nothing.
	Problem string `json:"problem,omitempty"`
}

// How the work of an agent ended: Plan.End.
const (
	EndChange      = "change"
	EndQuestion    = "question"
	EndSplit       = "split"
	EndNothingToDo = "nothing_to_do"
)

// PlanCriterion says which tests show a criterion of the work item, or why none
// does. Criterion 0 is the whole item, if it has no criteria.
type PlanCriterion struct {
	Criterion int       `json:"criterion"`
	Tests     []TestRef `json:"tests,omitempty"`
	NotShown  string    `json:"not_shown,omitempty"`
}

// TestRef names a test. Name is empty if the file is one test.
type TestRef struct {
	File string `json:"file"`
	Name string `json:"name,omitempty"`
}

// ChangedTest is a test from before the change that the change touches.
type ChangedTest struct {
	TestRef
	Criterion int    `json:"criterion"`
	Reason    string `json:"reason"`
}

// PlanStep is a part of a Plan.
type PlanStep struct {
	Description string   `json:"description"`
	Files       []string `json:"files,omitempty"`
}

// ReproductionTest fails because of the bug.
type ReproductionTest struct {
	Base        string   `json:"base"`
	Commit      string   `json:"commit"`
	Files       []string `json:"files"`
	Tests       []string `json:"tests"`
	Failure     string   `json:"failure"`
	Explanation string   `json:"explanation"`
}

// Diff is a change of the repository. Use SetPatch and PatchBytes for the
// patch, because it can have bytes that JSON cannot.
type Diff struct {
	Base        string   `json:"base"`
	Commit      string   `json:"commit"`
	Tree        string   `json:"tree"`
	Files       []string `json:"files"`
	Encoding    string   `json:"encoding"`
	Patch       string   `json:"patch"`
	Explanation string   `json:"explanation,omitempty"`
}

const (
	encodingUTF8   = "utf-8"
	encodingBase64 = "base64"
)

// SetPatch stores the patch without changing a byte.
func (d *Diff) SetPatch(patch []byte) {
	d.Encoding, d.Patch = encodingUTF8, string(patch)
	if !utf8.Valid(patch) {
		d.Encoding, d.Patch = encodingBase64, base64.StdEncoding.EncodeToString(patch)
	}
}

// PatchBytes returns what SetPatch got.
func (d *Diff) PatchBytes() ([]byte, error) {
	if d.Encoding == encodingBase64 {
		return base64.StdEncoding.DecodeString(d.Patch)
	}
	return []byte(d.Patch), nil
}

// ReviewFindings is what a reviewer found in a change.
type ReviewFindings struct {
	Tree       string    `json:"tree"`
	Summary    string    `json:"summary"`
	Findings   []Finding `json:"findings"`
	NotChecked []string  `json:"not_checked"`
	// Criteria are those of the work item whose tests the reviewer has judged.
	Criteria []CriterionReview `json:"criteria,omitempty"`
	// Warnings are the gates that warned, with the answer of the reviewer.
	Warnings []WarningReview `json:"warnings,omitempty"`
}

// WarningReview says whether what a gate warned about is right for this change.
type WarningReview struct {
	Gate        string `json:"gate"`
	Acceptable  bool   `json:"acceptable"`
	Explanation string `json:"explanation"`
}

// CriterionReview says whether the tests of a criterion fit it.
type CriterionReview struct {
	Criterion   int    `json:"criterion"`
	Fits        bool   `json:"fits"`
	Explanation string `json:"explanation"`
}

// Finding of a reviewer. File and Line are empty for one about the whole change.
type Finding struct {
	Severity    string `json:"severity"` // critical, high, medium or low
	Blocks      bool   `json:"blocks"`
	Title       string `json:"title"`
	Explanation string `json:"explanation"`
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitempty"`
}

// GateResults is what the gates of a step decided about a tree.
type GateResults struct {
	Tree    string       `json:"tree"`
	Results []GateResult `json:"results"`
	NotRun  []string     `json:"not_run,omitempty"` // because one before them failed
	// Criteria of the work item, if a gate looked at them.
	Criteria []CriterionResult `json:"criteria,omitempty"`
}

// CriterionResult says how a criterion is shown. The text is from the backlog,
// and the tests are those that the plan of the agent names.
type CriterionResult struct {
	Criterion int          `json:"criterion"`
	Text      string       `json:"text"`
	Shown     bool         `json:"shown"`
	Why       string       `json:"why,omitempty"` // it is not
	Tests     []TestResult `json:"tests"`
}

// TestResult is how a test went that a plan names.
type TestResult struct {
	TestRef
	Result string `json:"result"` // passed, failed, skipped, missing or unclear
}

// GateResult is the decision of one gate.
type GateResult struct {
	Gate       string   `json:"gate"`
	Outcome    string   `json:"outcome"` // passed, failed, quarantined, warned or error
	Summary    string   `json:"summary"`
	NotChecked []string `json:"not_checked"`
	// Feedback tells the next try what to repair, with the output of commands.
	Feedback string `json:"feedback,omitempty"`
	// ForPerson: a person can approve the change in spite of this failure.
	ForPerson bool `json:"for_person,omitempty"`
}

// Questions are what an agent must know before it can go on.
type Questions struct {
	Questions []Question `json:"questions"`
}

// Question of an agent.
type Question struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Reason  string   `json:"reason"`
	Options []string `json:"options,omitempty"`
}

func (Plan) kind() definition.Artifact             { return definition.Plan }
func (ReproductionTest) kind() definition.Artifact { return definition.ReproductionTest }
func (Diff) kind() definition.Artifact             { return definition.Diff }
func (ReviewFindings) kind() definition.Artifact   { return definition.ReviewFindings }
func (GateResults) kind() definition.Artifact      { return definition.GateResults }
func (Questions) kind() definition.Artifact        { return definition.Questions }
