package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// TestPrintChange: everything that criterion 4 of TASK-12.12 asks for is there.
func TestPrintChange(t *testing.T) {
	c := &tadav1.GetChangeResponse{
		Repository: "acme/a", Product: "acme/product", Title: "Items missing", Tree: "abc", CostMicroeuro: 1_230_000,
		Explanation: "Before: 2 pages. After: 3 pages.\x1b[2J", Diff: "-old\n+new\u202E\n",
		Files: []*tadav1.ChangedFile{{Path: "a.go", Kind: "changed", AddedLines: 1, RemovedLines: 1}, {Path: "logo.png", Kind: "added", Binary: true, NotShown: "not_text", Type: "image/png", Size: 512, Program: true, Unseen: true}},
		Gates: []*tadav1.GateResult{{Gate: "tests", Outcome: "passed", Summary: "12 tests", NotChecked: []string{"slow tests"}},
			{Gate: "existing_tests", Outcome: "quarantined", Summary: "Failed, but on the quarantine list (1): TestClock.", NotChecked: []string{"What TestClock covers"}},
			{Gate: "changed_lines", Outcome: "warned", Summary: "The change has 401 lines\x1b"}},
		PullRequestTitle: "tada: Items missing", PullRequestBody: "An agent did this",
		ClosingNote: &tadav1.ClosingNote{Done: "Rounds up", Decided: "Not in the caller\u202E", NotChecked: "Large reports"},
		ChangedTests: &tadav1.ChangedTests{Tests: []*tadav1.ChangedTest{
			{File: "a_test.go", Name: "TestPages\x1b", How: "changed", Cause: "count in a_test.go", Criterion: 2, Reason: "Pages begin at 1"},
			{File: "testdata/a.json", How: "deleted", Criterion: 1, Reason: "x"},
		}, Renames: []*tadav1.Rename{{Old: "Pages", New: "PageCount\x1b", File: "pages.go"}}},
		Dependencies: &tadav1.Dependencies{Packages: []*tadav1.Dependency{
			{System: "npm", Name: "left-pad", Version: "1.3.0", Direct: true, Licence: "WTFPL", Published: "2018-04-09"},
			{System: "npm", Name: "lodash\x1b", Version: "4.17.21", Before: []string{"4.17.20"}, Licence: "MIT", Vulnerabilities: []string{"GHSA-1"}, Repairs: []string{"GHSA-2\x1b"}},
		}},
	}
	show := func() string {
		var b strings.Builder
		printChange(&b, "run-1", c)
		return b.String()
	}
	text := show()
	for _, want := range []string{
		"Before: 2 pages. After: 3 pages.<U+001B>[2J", "Nobody has checked", "+new<U+202E>", "a.go (+1 -1)", "logo.png (image/png, 512 bytes, before 0, CAN RUN AS A PROGRAM): the difference does NOT show it", "tada file run-1 2 <new file>",
		"passed: 12 tests", "quarantined: Failed, but on the quarantine list (1): TestClock.", "What TestClock covers", "slow tests", "Not in the caller<U+202E>", "Large reports", "1.2300 EUR", "opens a pull request on acme/product", "tada approve --unseen 1 run-1 abc", "npm left-pad 1.3.0: NEW, licence WTFPL, published 2018-04-09",
		"npm lodash<U+001B> 4.17.21: before 4.17.20, needed by another package, licence MIT, NEWER THAN THIS REPOSITORY WANTS, let through because only it repairs GHSA-2<U+001B>, KNOWN VULNERABILITIES, as before: GHSA-1", "tada reject run-1 abc",
	} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "\x1b")
	first := strings.Index(text, "LOOK HERE FIRST")
	assert.Positive(t, first)
	assert.Less(t, first, strings.Index(text, "== Effect"))
	assert.Contains(t, text, `changed a_test.go::TestPages<U+001B>, through count in a_test.go: criterion 2, "Pages begin at 1"`)
	assert.Contains(t, text, `deleted testdata/a.json: criterion 1, "x"`)
	assert.Contains(t, text, "Pages is now PageCount<U+001B>, from pages.go")
	warned := strings.Index(text, "WARNINGS")
	assert.Positive(t, warned)
	assert.Less(t, warned, strings.Index(text, "== Effect"))
	assert.Contains(t, text, "changed_lines   The change has 401 lines<U+001B>")
	altered := c.ChangedTests
	c.Gates = append(c.Gates[:2:2], &tadav1.GateResult{Gate: "test_integrity", Outcome: "warned", Summary: "These test files"})
	c.ChangedTests = &tadav1.ChangedTests{
		Unread: []*tadav1.UnreadTestFile{{File: "web/a.test.ts\x1b", How: "deleted", Language: "Node", NotRun: true}},
		Levels: []*tadav1.TestLevel{{Language: "Node", Level: "by_file", Means: "A person looks"}},
	}
	text = show()
	assert.Contains(t, text, "LOOK HERE FIRST: test files of the product that this change alters")
	assert.Contains(t, text, "deleted web/a.test.ts<U+001B> (Node): NOT RUN AS IT WAS")
	assert.Contains(t, text, "Node            by file: A person looks")
	assert.NotContains(t, text, "WARNINGS", "it stands above already")
	c.ChangedTests = altered
	c.Gates = c.Gates[:2]
	assert.NotContains(t, show(), "WARNINGS")
	c.ChangedTests = &tadav1.ChangedTests{}
	assert.NotContains(t, show(), "New names in the tests")
	assert.NotContains(t, show(), "LOOK HERE FIRST")

	c.Dependencies = &tadav1.Dependencies{}
	assert.Contains(t, show(), "None.")
	c.Dependencies = nil
	assert.Contains(t, show(), "No gate looked at them")

	c.Files = c.Files[:1]
	assert.Contains(t, show(), "tada approve run-1 abc")

	c.Gates = append(c.Gates, &tadav1.GateResult{Gate: "lint", Outcome: "failed", Summary: "x.go:3 unused\x1b"})
	c.OpenGates = []string{"lint"}
	text = show()
	assert.Less(t, strings.Index(text, "LOOK HERE FIRST: these gates failed"), strings.Index(text, "== Effect"))
	assert.Contains(t, text, "x.go:3 unused<U+001B>")
	assert.Contains(t, text, "If you approve: the findings of the linters go to the product")
	assert.Contains(t, text, `tada approve --in-spite-of lint run-1 abc "why"`)
	c.Decision = &tadav1.Decision{Decision: "approved", Login: "mona", InSpiteOf: []string{"lint"}, Reason: "wrong rule"}
	assert.Contains(t, show(), "in spite of what did not pass: lint")
	c.Decision, c.OpenGates = nil, nil

	c.ClosingNote, c.Explanation, c.Problems = nil, "", []string{"The gate tests has not passed for this tree."}
	text = show()
	assert.Contains(t, text, "gave no explanation")
	assert.Contains(t, text, "THERE IS NONE")
	assert.Contains(t, text, "has not passed")
	assert.NotContains(t, text, "tada approve")
}

// TestPrintReview: what the reviewer said is there, a missing review is no pass,
// and the command that approves names it.
func TestPrintReview(t *testing.T) {
	c := &tadav1.GetChangeResponse{
		Tree: "abc", OpenGates: []string{"lint"}, NotApplied: []*tadav1.SkippedGate{{Gate: "reproduction", When: "work.type == x", Why: "The item is a refactoring\x1b"}},
		Review: &tadav1.Review{
			Result: "blocked", Tree: "def", Summary: "Mostly fine", InSpiteOf: "reviewer:blocked", NotChecked: []string{"speed"},
			Findings: []*tadav1.ReviewFinding{{Severity: "high", Blocks: true, Title: "Wrong sum\x1b", Explanation: "It rounds", File: "a.go", Line: 3}, {Severity: "low", Title: "Name"}},
			Warnings: []*tadav1.WarningAnswer{{Gate: "changed_lines", Answered: true, Acceptable: true, Explanation: "one piece"}, {Gate: "only_tests"}},
		},
	}
	show := func() string {
		var b strings.Builder
		printChange(&b, "run-1", c)
		return b.String()
	}
	text := show()
	for _, want := range []string{
		"LOOK HERE FIRST: the reviewer has findings that block", "[high, BLOCKS] Wrong sum<U+001B> (a.go:3)\n    It rounds", "[low] Name (the whole change)",
		"Warning of changed_lines: it finds this right for the change: one piece", "Warning of only_tests: NOT CHECKED", "reviewer        speed",
		"reproduction    The item is a refactoring<U+001B>", "It applies if: work.type == x", `tada approve --in-spite-of lint,reviewer:blocked run-1 abc "why"`,
	} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "\x1b")
	c.OpenGates, c.Review = nil, &tadav1.Review{Result: "none", InSpiteOf: "reviewer:missing"}
	text = show()
	assert.Contains(t, text, "LOOK HERE FIRST: no reviewer has looked")
	assert.Contains(t, text, "That is no pass")
	assert.Contains(t, text, "--in-spite-of reviewer:missing run-1")
	assert.NotContains(t, text, "no finding that blocks")
	c.Review = &tadav1.Review{Result: "passed"}
	assert.Contains(t, show(), "It has no finding that blocks")
	assert.NotContains(t, show(), "--in-spite-of")
	c.Review = nil
	assert.NotContains(t, show(), "== The reviewer")
}

// TestPrintRequiredChecks: silence never looks like "tada checks the same".
func TestPrintRequiredChecks(t *testing.T) {
	show := func(checks *tadav1.RequiredChecks) string {
		var b strings.Builder
		printChange(&b, "run-1", &tadav1.GetChangeResponse{Tree: "abc", RequiredChecks: checks})
		return b.String()
	}
	assert.Contains(t, show(&tadav1.RequiredChecks{Compared: true, NotCovered: []*tadav1.RequiredCheck{{Name: "Test\x1b", Missing: []string{"Coverage", "Windows"}}}}), "  Test<U+001B>. tada does not check: Coverage. Windows")
	assert.Contains(t, show(&tadav1.RequiredChecks{Compared: true}), "tada checks the same")
	assert.Contains(t, show(&tadav1.RequiredChecks{}), "Nobody has compared them")
}

// TestPrintTier: the tier and its rule are near the top, before the change.
func TestPrintTier(t *testing.T) {
	c := &tadav1.GetChangeResponse{
		Tree: "abc", Review: &tadav1.Review{Result: "passed", InSpiteOf: "reviewer:second", Wanted: 2, Done: 1},
		Tier: &tadav1.RiskTier{Tier: "high", Why: "Changed files: 3.", AnotherReview: true, Rules: []*tadav1.TierRule{{Name: "packages\x1b", When: "change.packages > 0"}}},
	}
	show := func() string {
		var b strings.Builder
		printChange(&b, "run-1", c)
		return b.String()
	}
	text := show()
	for _, want := range []string{
		"== Risk tier: high", "Set by the rule packages<U+001B>: change.packages > 0", "Changed files: 3.", "asks for two reviews. Reviews of this tree: 1",
		"LOOK HERE FIRST: the second review", "If you approve: one reviewer has looked", "--in-spite-of reviewer:second run-1",
	} {
		assert.Contains(t, text, want)
	}
	assert.Less(t, strings.Index(text, "== Risk tier"), strings.Index(text, "LOOK HERE FIRST"))
	assert.NotContains(t, text, "no reviewer has looked")
	c.Tier = &tadav1.RiskTier{Tier: "docs_test_only"}
	assert.Contains(t, show(), "== Risk tier: only documentation or tests")
	c.Tier = nil
	assert.NotContains(t, show(), "Risk tier", "a run from before")
}

// TestPrintCriteria: each criterion has its test and the result of it, and the
// command that approves says what no test shows.
func TestPrintCriteria(t *testing.T) {
	c := &tadav1.GetChangeResponse{
		Tree: "abc", Files: []*tadav1.ChangedFile{{Path: "logo.png", Unseen: true}},
		Gates: []*tadav1.GateResult{{Gate: "criteria", Outcome: "warned", Summary: "Without one: 2, 3."}},
		Criteria: &tadav1.Criteria{ToConfirm: 2, Unknown: []int32{8, 9}, Criteria: []*tadav1.ShownCriterion{
			{Number: 1, Text: "Totals are right\x1b", Shown: true, Tests: []*tadav1.CriterionTest{{File: "a_test.go", Name: "TestA", Result: "passed", OnMain: true}}},
			{Number: 2, Text: "It is fast", Why: "The plan says that no test shows it.", Said: "Look at the time\u202e"},
			{Number: 3, Text: "It is safe", Why: "The tests do not fit.", Tests: []*tadav1.CriterionTest{{File: "b_test.go", Name: "TestB", Result: "skipped", Why: "It was skipped."}}, Review: &tadav1.CriterionReview{Explanation: "It checks nothing"}},
		}},
	}
	show := func() string {
		var b strings.Builder
		printChange(&b, "run-1", c)
		return b.String()
	}
	text := show()
	for _, want := range []string{
		"  1. Totals are right<U+001B>\n     shown by\n       a_test.go::TestA: passed (the product has this test already)\n     No reviewer judged",
		"  2. It is fast\n     NOT SHOWN: The plan says that no test shows it.\n     The agent says: Look at the time<U+202E>\n",
		"b_test.go::TestB: skipped. It was skipped.\n     The reviewer, also an agent, finds that the tests DO NOT FIT: It checks nothing\n",
		"does not have: 8 9", "tada approve --unseen 1 --not-shown 2 run-1 abc\n",
	} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "WARNINGS", "the section says it already")
	c.Criteria = &tadav1.Criteria{}
	assert.Contains(t, show(), "The item has no acceptance criteria")
	assert.NotContains(t, show(), "--not-shown")
	c.Criteria = nil
	assert.Contains(t, show(), "No gate looked at the acceptance criteria")
	assert.Contains(t, show(), "WARNINGS")
}

// TestSaveFile: the file of an agent cannot run and replaces nothing.
func TestSaveFile(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle(tadav1connect.NewChangeServiceHandler(oneFile{}))
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Setenv("TADA_API", server.URL)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	to := filepath.Join(t.TempDir(), "x")
	require.NoError(t, saveFile(t.Context(), []string{"run-1", "2", to}))
	content, err := os.ReadFile(to)
	require.NoError(t, err)
	assert.Equal(t, "evil", string(content))
	about, err := os.Stat(to)
	require.NoError(t, err)
	assert.Zero(t, about.Mode()&0o111)
	require.ErrorIs(t, saveFile(t.Context(), []string{"run-1", "2", to}), os.ErrExist)
	for _, number := range []string{"0", "1", "3", "x"} {
		require.ErrorContains(t, saveFile(t.Context(), []string{"run-1", number, to + "2"}), "is not the number")
	}
}

type oneFile struct {
	tadav1connect.UnimplementedChangeServiceHandler
}

func (oneFile) GetChange(context.Context, *connect.Request[tadav1.GetChangeRequest]) (*connect.Response[tadav1.GetChangeResponse], error) {
	return connect.NewResponse(&tadav1.GetChangeResponse{Tree: "abc", Files: []*tadav1.ChangedFile{{Path: "a.go"}, {Path: "$(evil)", Unseen: true}}}), nil
}

func (oneFile) GetChangedFile(_ context.Context, r *connect.Request[tadav1.GetChangedFileRequest]) (*connect.Response[tadav1.GetChangedFileResponse], error) {
	if r.Msg.Tree != "abc" || r.Msg.Path != "$(evil)" {
		return nil, connect.NewError(connect.CodeNotFound, nil)
	}
	return connect.NewResponse(&tadav1.GetChangedFileResponse{Content: []byte("evil")}), nil
}

// TestAskForReview: the price comes first, and only --yes starts a review.
func TestAskForReview(t *testing.T) {
	about := &tadav1.PreviewReviewResponse{Tree: "abc", Model: "claude", Provider: "anthropic", MostMicroeuro: 2_000_000, ReviewMicroeuro: 800_000, Round: 1, Rounds: 2}
	rounds := &someRounds{about: about}
	mux := http.NewServeMux()
	mux.Handle(tadav1connect.NewRunServiceHandler(rounds))
	server := httptest.NewServer(mux)
	defer server.Close()
	t.Setenv("TADA_API", server.URL)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	var out strings.Builder
	before := stdout
	stdout = terminal{&out}
	defer func() { stdout = before }()
	require.NoError(t, reviewChange(t.Context(), []string{"--ask", "run-1"}))
	assert.Empty(t, rounds.asked)
	assert.Contains(t, out.String(), "Its provider, anthropic, gets the code. It costs at most "+euro(2_000_000))
	require.NoError(t, reviewChange(t.Context(), []string{"--ask", "--yes", "run-1"}))
	require.Len(t, rounds.asked, 1)
	assert.Equal(t, []string{"run-1", "abc"}, []string{rounds.asked[0].RunId, rounds.asked[0].Tree})
	about.Problem = "there can be no more"
	require.ErrorContains(t, reviewChange(t.Context(), []string{"--ask", "--yes", "run-1"}), "there can be no more")
	assert.Len(t, rounds.asked, 1)
	require.ErrorContains(t, reviewChange(t.Context(), []string{"--yes", "run-1"}), "usage")
}

type someRounds struct {
	tadav1connect.UnimplementedRunServiceHandler
	about *tadav1.PreviewReviewResponse
	asked []*tadav1.AskForReviewRequest
}

func (s *someRounds) PreviewReview(context.Context, *connect.Request[tadav1.PreviewReviewRequest]) (*connect.Response[tadav1.PreviewReviewResponse], error) {
	return connect.NewResponse(s.about), nil
}

func (s *someRounds) AskForReview(_ context.Context, r *connect.Request[tadav1.AskForReviewRequest]) (*connect.Response[tadav1.AskForReviewResponse], error) {
	s.asked = append(s.asked, r.Msg)
	return connect.NewResponse(&tadav1.AskForReviewResponse{RunId: "run-2"}), nil
}
