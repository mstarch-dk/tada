package main

import (
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// TestTerminal: whatever a field holds, nothing reaches the terminal that it
// would act on.
func TestTerminal(t *testing.T) {
	var b strings.Builder
	in := []byte("ok Grüße 🎉\n\tx \x1b]52;c;aGk=\x07 \u009b31m \x9b31m \u202Eevil \x7f \r")
	n, err := terminal{&b}.Write(in)
	assert.NoError(t, err)
	assert.Equal(t, len(in), n, "the whole input counts as written")
	assert.Equal(t, "ok Grüße 🎉\n\tx <U+001B>]52;c;aGk=<U+0007> <U+009B>31m <0x9B>31m <U+202E>evil <U+007F> <U+000D>", b.String())
}

func TestRevealed(t *testing.T) {
	assert.Equal(t, "Grüße, 世界 🎉\n\tx", revealed("Grüße, 世界 🎉\n\tx"))
	assert.Equal(t, "a<U+202E>b<U+200B><U+001B>[8m<U+000D><U+3164><U+00A0><U+E000>", revealed("a\u202Eb\u200B\x1b[8m\r\u3164\u00A0\uE000"))
	assert.Equal(t, "a<U+000A>b", name("a\nb"))
}

// TestMessage: a refusal says which role is missing and how to get one.
func TestMessage(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir()) // not the login of the person who runs the test
	refused := connect.NewError(connect.CodePermissionDenied, errors.New("to steer a run you need the role operator; you have: viewer"))
	text := message(refused)
	for _, want := range []string{"refused", "you need the role operator", "you have: viewer", "tada whoami", "tada role grant"} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "permission_denied")
	assert.Contains(t, message(connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))), "tada login")
}

func failedRun() *tadav1.GetRunResponse {
	return &tadav1.GetRunResponse{
		WorkItemId: "item-1", WorkItemState: "needs_person", Repository: "acme/a\x1b[2J", Title: "Items\u202E missing",
		Status: "failed", EndReason: "the agent was interrupted\x1b[8m", CostMicroeuro: 1_230_000, Branch: "tada/run-1",
		Steps: []*tadav1.Step{
			{Id: "s1", Name: "baseline", Attempt: 1, Status: "succeeded", Gates: []*tadav1.StepGate{
				{Gate: "tests", TreeHash: "t1", Outcome: "passed", Summary: "12 tests\x07", NotChecked: []string{"slow tests"}, EvidenceKey: "s1/evidence/e.json"},
			}},
			{Id: "s2", Name: "implement", Attempt: 1, Status: "failed", EndReason: "interrupted", CostMicroeuro: 1_230_000, Agent: &tadav1.Agent{
				Events: 34, Reason: "interrupted", Detail: "a person told the agent to stop", PatchKey: "s2/patch/abc.patch", Messages: 2, UndeliveredMessages: 1, CutModelAnswers: 1, CutToolAnswers: 4,
			}},
		},
	}
}

// TestPrintRun: criterion 2 of TASK-12.13.
func TestPrintRun(t *testing.T) {
	show := func(run *tadav1.GetRunResponse) string {
		var b strings.Builder
		printRun(terminal{&b}, "run-1", run)
		return b.String()
	}
	run := failedRun()
	text := show(run)
	for _, want := range []string{
		"Items<U+202E> missing", "Why it ended: the agent was interrupted<U+001B>[8m", "Cost: 1.2300 EUR",
		"gate tests: passed for the tree t1: 12 tests<U+0007>", "not checked: slow tests", "artifacts/s1/evidence/e.json",
		"agent: 34 events, interrupted: a person told the agent to stop", "2 messages from people; 1 did not reach the agent",
		"artifacts/s2/patch/abc.patch", "orchestrator-worker patch run-1", "34 events of the agents. tada transcript run-1",
		"cut off at their limit: 1", "did not get as a whole: 4",
		"The work item item-1 has the state needs_person",
	} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "\x1b")
	assert.NotContains(t, text, "\x07")

	run.Status, run.EndReason, run.StagingCommit, run.StagingTree = "succeeded", "", "c1", "t1"
	text = show(run)
	for _, want := range []string{"its change went to staging", "commit c1 with the tree t1, on the branch tada/run-1", "in staging: commit c1, tree t1", "tada review run-1"} {
		assert.Contains(t, text, want)
	}
	assert.NotContains(t, text, "orchestrator-worker patch")

	// Only a change that nobody has decided about waits for an approver.
	run.PullRequestNumber = 7
	for change, want := range map[string]string{
		"undecided": "No person has decided about it yet",
		"approved":  "A person approved it. It has no pull request yet",
		"opening":   "A person approved it, and tada opens the pull request",
		"open":      "A person approved it, and pull request 7 is open",
		"merged":    "It was merged with pull request 7",
		"closed":    "pull request 7 was closed without a merge",
		"rejected":  "A person rejected it: too<U+000A>large<U+001B>",
		"withdrawn": "It was withdrawn: too<U+000A>large<U+001B>",
		"":          "This server does not say what became of it", // an older one
	} {
		run.Change, run.WithdrawnReason = change, ""
		if change == "rejected" || change == "withdrawn" {
			run.WithdrawnReason = "too\nlarge\x1b"
		}
		text := show(run)
		assert.Contains(t, text, want, change)
		assert.Equal(t, change == "undecided", strings.Contains(text, "An approver decides now: tada review run-1"), change)
	}

	// A plan has no change.
	planned := show(&tadav1.GetRunResponse{Status: "succeeded", EndReason: "the plan is MR-20, with 3 drafts"})
	assert.Contains(t, planned, "Why it ended: the plan is MR-20, with 3 drafts")
	assert.Contains(t, planned, "A person decides about each draft")
	assert.NotContains(t, planned, "in staging: commit")

	run.TranscriptDeleted = true
	assert.Contains(t, show(run), "Transcript: deleted")
	assert.Contains(t, show(&tadav1.GetRunResponse{Status: "running"}), "It has not ended. tada follow run-1")
}

func TestFateWithoutApproval(t *testing.T) {
	assert.Equal(t, "Its mode, auto, asks for no approval, and pull request 7 is open. A person merges it on GitHub",
		fate(&tadav1.GetRunResponse{Mode: "auto", Change: "open", PullRequestNumber: 7}))
}

// TestNews: following a run says each thing once.
func TestNews(t *testing.T) {
	seen := map[string]string{}
	step := &tadav1.Step{Id: "s", Name: "implement", Attempt: 1, Status: "running", Agent: &tadav1.Agent{Events: 3, Messages: 1, UndeliveredMessages: 1}}
	assert.Equal(t, []string{"implement 1: running", "implement 1: the agent works: 3 events, 0.0000 EUR so far", "implement 1: the agent has got 0 of 1 messages"}, news(step, seen))
	assert.Empty(t, news(step, seen))
	step.Agent.Events, step.Agent.UndeliveredMessages, step.Agent.InterruptRequested = 5, 0, true
	assert.Equal(t, []string{"implement 1: the agent is told to stop", "implement 1: the agent has got 1 of 1 messages"}, news(step, seen))
	step.Status, step.EndReason = "failed", "interrupted\x1b"
	assert.Equal(t, []string{"implement 1: failed: interrupted<U+001B>"}, news(step, seen))
}
