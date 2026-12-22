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

// Plan is how a change will be made.
type Plan struct {
	Summary string     `json:"summary"`
	Steps   []PlanStep `json:"steps"`
	Risks   []string   `json:"risks,omitempty"`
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
}

// GateResult is the decision of one gate.
type GateResult struct {
	Gate       string   `json:"gate"`
	Outcome    string   `json:"outcome"` // passed, failed, quarantined or error
	Summary    string   `json:"summary"`
	NotChecked []string `json:"not_checked"`
	// Feedback tells the next try what to repair, with the output of commands.
	Feedback string `json:"feedback,omitempty"`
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
