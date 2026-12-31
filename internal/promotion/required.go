package promotion

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"tada/internal/gates"
	"tada/internal/gen/db"
)

// Requirements is what a change of the general pipeline had to show (ADR-0039).
// tada stores it at the delivery, so that a later version of the definitions
// changes nothing for a change that waits. It has no text of an agent.
type Requirements struct {
	Schema int `json:"schema"`
	// Tree that the gates judged.
	Tree string `json:"tree"`
	// Gates are those that applied.
	Gates []RequiredGate `json:"gates"`
	// NotApplied are the other gates of the pipeline.
	NotApplied []SkippedGate `json:"not_applied,omitempty"`
	// Reviewer says that the pipeline has a reviewer. Its result is in runs.review.
	Reviewer bool `json:"reviewer"`
	// NotDue: by the review policy, no reviewer had to look at this tree.
	NotDue bool `json:"not_due,omitempty"`
	// ChangedTests is how many tests of main the change alters.
	ChangedTests int `json:"changed_tests,omitempty"`
	// UnreadTests is how many test files of main changed in a language in which tada
	// cannot tell tests apart. Only a person can judge them, whatever a reviewer says.
	UnreadTests int `json:"unread_tests,omitempty"`
	// Reviews is how many reviews the change needs, and Reviewed how many looked at
	// this tree and gave a usable answer. Reviews is 0 in a record from before
	// TASK-21.13: then one is enough. More are only ever an addition.
	Reviews  int `json:"reviews,omitempty"`
	Reviewed int `json:"reviewed,omitempty"`
	// Doubted are the numbers of the criteria whose tests do not fit, in the
	// opinion of the reviewer.
	Doubted []int `json:"doubted,omitempty"`
	// NotRun are gates that applied and did not run, because one before them
	// failed. Only a draft has some.
	NotRun []string `json:"not_run,omitempty"`
	// Unaccepted are gates that warned, and the reviewer did not say that this is
	// right for the change. For a person they are a line to read; without one, the
	// change is not finished.
	Unaccepted []string `json:"unaccepted,omitempty"`
}

// RequiredGate has the check too, because a definition can give a gate any name.
type RequiredGate struct {
	Gate  string `json:"gate"`
	Check string `json:"check"`
}

// SkippedGate is a gate that the change did not have to pass.
type SkippedGate struct {
	Gate string `json:"gate"`
	// When is the rule of its definition, and Why what the rule read.
	When string `json:"when"`
	Why  string `json:"why"`
}

const requirementsSchema = 1

// Store returns what runs.requirements has. Nil stores nothing.
func (r *Requirements) Store() ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	r.Schema = requirementsSchema
	return json.Marshal(r)
}

// readRequirements returns nil for a run that has none. What this code cannot
// read is an error and never less strict.
func readRequirements(data []byte) (*Requirements, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var r Requirements
	if err := json.Unmarshal(data, &r); err != nil {
		return nil, fmt.Errorf("what the change had to show: %w", err)
	}
	if r.Schema != requirementsSchema {
		return nil, fmt.Errorf("what the change had to show has the schema %d, and this tada knows %d", r.Schema, requirementsSchema)
	}
	return &r, nil
}

// always are the checks that every change needs. No definition can take one away.
// They are those of ADR-0039 and, decided by the owner on 2026-12-25,
// dependencies: the code of a package runs in CI before anybody merges.
// test_integrity is not among them, also by that decision.
var always = []gates.Gate{gates.ChangedFiles, gates.Secrets, gates.Dependencies, gates.Build, gates.Lint, gates.Tests, gates.ExistingTests}

// minimum of a type that a person confirmed. Without a type that needs no
// failing test, the work counts as a bug fix.
func minimum(workType string) []gates.Gate {
	switch workType {
	case "small_feature", "test_addition", "refactoring":
		return always
	}
	return append(slices.Clone(always), gates.Reproduction)
}

// The values of runs.review, as internal/pipeline writes them. Only passed speaks
// for a change.
const (
	reviewPassed  = "passed"
	reviewBlocked = "blocked"
	reviewNone    = "none"
	reviewNotDue  = "not_due" // only for people, and never in runs.review
)

// What an approval in spite of the reviewer names, in the list with the gates
// that failed. The two differ, so that a yes to one is no yes to the other. No
// gate can have a colon in its name.
const (
	inSpiteOfFinding   = "reviewer:blocked"
	inSpiteOfNoReview  = "reviewer:missing"
	inSpiteOfNoSecond  = "reviewer:second" // one has passed, and the tier asks for two
	reviewerPrefix     = "reviewer:"
	noReviewerProblem  = "No reviewer has looked at this change, although its pipeline has one."
	reviewStopsProblem = "The reviewer has findings that block this change."
)

// judge says why a change cannot be promoted, and what a person can accept: gates
// that failed, and a review that did not pass. workType is the one that a person
// confirmed for the run, and review is runs.review.
func judge(required *Requirements, tree, workType, review string, results []db.ListResultsForTreeRow) (problems, open []string) {
	good := map[string]bool{}
	for _, r := range results {
		outcome := gates.Outcome(r.Outcome)
		good[r.Gate] = outcome.Good()
		if r.ForPerson && outcome == gates.Failed && !gates.Blocks(r.Gate) {
			open = append(open, r.Gate)
		}
	}
	needs := func(gate string) {
		if !good[gate] && !slices.Contains(open, gate) {
			problems = append(problems, fmt.Sprintf("The gate %s has not passed for this tree.", gate))
		}
	}

	if required == nil { // a run of the older pipeline, or from before the record
		for _, gate := range gates.All {
			needs(string(gate))
		}
		switch review {
		case reviewNone:
			problems = append(problems, noReviewerProblem)
		case reviewBlocked:
			problems = append(problems, reviewStopsProblem)
		}
		slices.Sort(open)
		return problems, open
	}

	if required.Tree != tree {
		problems = append(problems, "tada stored what the change had to show for another tree than this one.")
	}
	for _, gate := range required.Gates {
		needs(gate.Gate)
	}
	for _, gate := range required.NotRun {
		needs(gate)
	}
	for _, r := range results { // a failure counts, also of a gate that nobody asked for
		if !slices.ContainsFunc(required.Gates, func(g RequiredGate) bool { return g.Gate == r.Gate }) {
			needs(r.Gate)
		}
	}
	for _, check := range minimum(workType) {
		if !slices.ContainsFunc(required.Gates, func(g RequiredGate) bool { return g.Check == string(check) }) {
			problems = append(problems, fmt.Sprintf("The check %s was not part of this run, and tada always asks for it. The definitions cannot leave it out.", check))
		}
	}
	switch {
	case !required.Reviewer:
		problems = append(problems, "The pipeline of this run had no reviewer, and tada always asks for one. The definitions cannot leave it out.")
	case required.NotDue:
	case review == reviewPassed && required.lacksReview():
		open = append(open, inSpiteOfNoSecond)
	case review == reviewPassed:
	case review == reviewBlocked:
		open = append(open, inSpiteOfFinding)
	default: // also a value that this code does not know
		open = append(open, inSpiteOfNoReview)
	}
	slices.Sort(open)
	return problems, open
}

// lacksReview: fewer reviewers have looked than the tier of the change asks for.
func (r *Requirements) lacksReview() bool { return r.Reviewed < r.Reviews }

// openGates and openReview are the two parts of what a person can accept.
func openGates(open []string) (names []string) {
	for _, name := range open {
		if !strings.HasPrefix(name, reviewerPrefix) {
			names = append(names, name)
		}
	}
	return names
}

func openReview(open []string) string {
	if at := slices.IndexFunc(open, func(name string) bool { return strings.HasPrefix(name, reviewerPrefix) }); at >= 0 {
		return open[at]
	}
	return ""
}

// openText says in words what an approval has to accept.
func openText(open []string) string {
	var parts []string
	if names := openGates(open); len(names) > 0 {
		parts = append(parts, "these gates failed: "+strings.Join(names, ", "))
	}
	switch openReview(open) {
	case inSpiteOfFinding:
		parts = append(parts, "the reviewer has findings that block ("+inSpiteOfFinding+")")
	case inSpiteOfNoReview:
		parts = append(parts, "no reviewer has looked ("+inSpiteOfNoReview+")")
	case inSpiteOfNoSecond:
		parts = append(parts, "the second review that its risk tier asks for is missing ("+inSpiteOfNoSecond+")")
	}
	return strings.Join(parts, ", and ")
}

// alteredUnseen: the change alters tests of main, and no reviewer had to look. Then
// a person has to, in every mode (ADR-0039).
func (r *Requirements) alteredUnseen() bool {
	return r != nil && r.NotDue && r.ChangedTests > 0
}

// unreadTests: only a person can judge what the change does to tests of main. The
// older pipeline has no record, and its gate says it in its result.
func (c *Change) unreadTests() bool {
	return c.required != nil && c.required.UnreadTests > 0 || slices.ContainsFunc(c.Results, func(r db.ListResultsForTreeRow) bool {
		return r.Gate == string(gates.TestIntegrity) && gates.UnreadTests(r.Summary) != ""
	})
}

// pullNotReviewed says that nobody but the gates has looked at the change.
func pullNotReviewed(r *Requirements) string {
	if r == nil || !r.NotDue {
		return ""
	}
	return "**No reviewer of tada has looked at this change.** Its review policy did not ask for one.\n\n"
}

// The parts of a pull request about the requirements. They have no text of an
// agent: a finding stays in tada, and the reviewer gives only numbers.

// pullInSpiteOf says first what a person accepted. Empty: nothing.
func pullInSpiteOf(open []string, reason string) string {
	var b strings.Builder
	if names := openGates(open); len(names) > 0 {
		fmt.Fprintf(&b, "**A person accepted this change although these gates of tada failed:** `%s`. ", strings.Join(names, "`, `"))
	}
	switch openReview(open) {
	case inSpiteOfFinding:
		b.WriteString("**A person accepted this change although the reviewer, an agent, still has findings that block it.** ")
	case inSpiteOfNoReview:
		b.WriteString("**No reviewer has looked at this change, and a person accepted that.** ")
	case inSpiteOfNoSecond:
		b.WriteString("**The second review that the risk tier of this change asks for is missing, and a person accepted that.** ")
	}
	if b.Len() == 0 {
		return ""
	}
	fmt.Fprintf(&b, "Reason of the approver: `%s`\n\n", harmless(reason))
	return b.String()
}

// pullDoubts names the criteria whose tests the reviewer doubts.
func pullDoubts(r *Requirements) string {
	if r == nil || len(r.Doubted) == 0 {
		return ""
	}
	return fmt.Sprintf("**The reviewer, an agent, doubts that the tests show these acceptance criteria of the item: %s.**\n\n", strings.Trim(strings.ReplaceAll(fmt.Sprint(r.Doubted), " ", ", "), "[]"))
}

// pullNotApplied are rows of the table: the gates that did not apply, by the
// reason, which is the same for most of them.
func pullNotApplied(r *Requirements) string {
	if r == nil {
		return ""
	}
	var reasons []string
	byReason := map[string][]string{}
	for _, gate := range r.NotApplied {
		if byReason[gate.Why] == nil {
			reasons = append(reasons, gate.Why)
		}
		byReason[gate.Why] = append(byReason[gate.Why], "`"+gate.Gate+"`")
	}
	var b strings.Builder
	for _, why := range reasons {
		fmt.Fprintf(&b, "| Did not apply | %s. %s |\n", strings.Join(byReason[why], ", "), strings.ReplaceAll(harmless(why), "|", "/"))
	}
	return b.String()
}
