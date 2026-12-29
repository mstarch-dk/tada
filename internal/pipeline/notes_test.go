package pipeline

import (
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/gates"
	"tada/internal/gates/rule"
	"tada/internal/gen/db"
	"tada/internal/promotion"
)

// TestNotesOf: criterion 1 of TASK-30.3. Everything that agents and gates left for
// the reader gets to the pull request, also what the reviewer did not answer.
func TestNotesOf(t *testing.T) {
	plan := &artifact.Plan{Assumptions: []string{"in euros"}, NotDone: []string{"the report"}}
	found := gates.Findings{
		TestIntegrity: &rule.TestIntegrity{Changed: []rule.ChangedTest{{File: "a_test.go", Name: "TestA", Reason: "rounds"}, {File: "data.json"}}},
		Dependencies: &rule.Dependencies{Changed: []rule.Dependency{
			{System: "npm", Name: "deep", Version: "1"}, {System: "npm", Name: "x", Version: "2", Before: []string{"1"}, Direct: true, Licence: "MIT"},
		}},
	}
	review := artifact.ReviewFindings{
		Tree:       "t",
		Findings:   []artifact.Finding{{Severity: "high", Blocks: true, Title: "t", Explanation: "e", File: "a.go", Line: 3}, {Severity: "low", Title: "u", Explanation: "f"}},
		Warnings:   []artifact.WarningReview{{Gate: "size", Explanation: "too much"}, {Gate: "lines", Acceptable: true}},
		NotChecked: []string{"speed"},
	}
	results := []db.ListResultsForTreeRow{{Gate: "size", Outcome: "warned"}, {Gate: "lines", Outcome: "warned"}, {Gate: "age", Outcome: "warned"}, {Gate: "tests", Outcome: "passed"}}
	open := unaccepted(results, review)
	require.Equal(t, []string{"size", "age"}, open, "no answer is no yes")
	require.Equal(t, []string{"size", "lines", "age"}, unaccepted(results, artifact.ReviewFindings{}), "without a review, nothing is accepted")
	require.Equal(t, []promotion.Note{
		{Kind: promotion.NoteAssumption, Text: "in euros"},
		{Kind: promotion.NoteNotDone, Text: "the report"},
		{Kind: promotion.NoteChangedTest, About: "a_test.go::TestA", Text: "rounds"},
		{Kind: promotion.NoteChangedTest, About: "data.json", Text: "The agent gives no reason."},
		{Kind: promotion.NotePackage, About: "npm x 2", Text: "before: 1, licence MIT"},
		{Kind: promotion.NotePackage, About: "npm deep 1", Text: "new, needed by another package, licence unknown"},
		{Kind: promotion.NoteFinding, Blocks: true, About: "a.go:3", Text: "high: t. e"},
		{Kind: promotion.NoteFinding, Text: "low: u. f"},
		{Kind: promotion.NoteWarning, About: "size", Text: "too much"},
		{Kind: promotion.NoteWarning, About: "age", Text: "The reviewer does not say whether it is acceptable."},
		{Kind: promotion.NoteNotChecked, Text: "speed"},
	}, notesOf(plan, found, review, open))
	require.Empty(t, notesOf(nil, gates.Findings{}, artifact.ReviewFindings{}, nil))
}
