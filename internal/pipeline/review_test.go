package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"tada/internal/agentrun"
	"tada/internal/artifact"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gates"
)

func TestWorkCanRun(t *testing.T) {
	flow, err := flowOf(followed(shipped(t)), workName, false)
	require.NoError(t, err)
	require.Equal(t, []string{"review"}, flow.Reviewers)
	require.True(t, flow.OptionalReview)
	flow, err = flowOf(followed(shipped(t)), pipelineName, false)
	require.NoError(t, err)
	require.Empty(t, flow.Reviewers)
}

// playWork runs the shipped pipeline work on activities that answer from lists.
// The last answer of a list repeats. Each step in the result has its attempt.
func playWork(t *testing.T, efforts []string, commits []Committed, verdicts []Verdict, reviews []Reviewed, deliveries []Delivery) (steps []string, inputs map[string]StepInput, ending Ending) {
	t.Helper()
	return playPolicy(t, func(string) bool { return true }, efforts, commits, verdicts, reviews, deliveries)
}

// playPolicy is playWork with a review policy: due says it for each tree.
func playPolicy(t *testing.T, due func(tree string) bool, efforts []string, commits []Committed, verdicts []Verdict, reviews []Reviewed, deliveries []Delivery) (steps []string, inputs map[string]StepInput, ending Ending) {
	t.Helper()
	flow, err := flowOf(followed(shipped(t)), workName, false)
	require.NoError(t, err)
	env := newEnvironment(t)
	var a *Activities
	inputs = map[string]StepInput{}
	note := func(name string, in StepInput) {
		name = fmt.Sprintf("%s %d", name, in.Attempt)
		steps, inputs[name] = append(steps, name), in
	}
	env.OnActivity(a.Definition, mock.Anything, mock.Anything).Return(flow, nil)
	env.OnActivity(a.Start, mock.Anything, mock.Anything, mock.Anything).Return(Plan{Base: Point{"base", "t0"}, Typed: true}, nil)
	env.OnActivity(a.Baseline, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) error { note("baseline", in); return nil })
	env.OnActivity(a.Implement, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (agentrun.Outcome, error) {
		note(in.Name, in)
		return agentrun.Outcome{Reason: agentrun.Finished, Ended: pick(efforts, in.Attempt)}, nil
	})
	env.OnActivity(a.Commit, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Committed, error) {
		note("commit", in)
		return pick(commits, in.Attempt), nil
	})
	env.OnActivity(a.Judge, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Verdict, error) {
		note(in.Name, in)
		return pick(verdicts, in.Attempt), nil
	})
	env.OnActivity(a.ReviewDue, mock.Anything, mock.Anything).Return(func(_ context.Context, in ReviewDueInput) (bool, error) { return due(in.Tree), nil }).Maybe()
	env.OnActivity(a.Review, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Reviewed, error) {
		note(in.Name, in)
		return pick(reviews, in.Attempt), nil
	}).Maybe()
	env.OnActivity(a.Deliver, mock.Anything, mock.Anything).Return(func(_ context.Context, in StepInput) (Delivery, error) {
		note("deliver", in)
		return pick(deliveries, in.Attempt), nil
	}).Maybe()
	env.OnActivity(a.End, mock.Anything, mock.Anything).Return(func(_ context.Context, e Ending) error { ending = e; return nil }).Once()
	env.ExecuteWorkflow(Pipeline, PipelineInput{Run: uuid.New()})
	require.NoError(t, env.GetWorkflowError())
	return steps, inputs, ending
}

func reviewed(tree string, blocks int) Reviewed {
	return Reviewed{Outcome: agentrun.Outcome{Reason: agentrun.Finished}, Tree: tree, Blocks: blocks}
}

var (
	change   = []string{""}
	useless  = Reviewed{Outcome: agentrun.Outcome{Reason: agentrun.Failed, Detail: "the findings cannot be used"}}
	allGood  = []Verdict{good}
	accepted = []Delivery{delivered}
)

func TestReviewerPasses(t *testing.T) {
	steps, inputs, ending := playWork(t, change, []Committed{first}, allGood, []Reviewed{reviewed("t1", 0)}, accepted)
	require.Equal(t, []string{"baseline 1", "implement 1", "commit 1", "gates 1", "review 1", "deliver 1"}, steps)
	require.Equal(t, "succeeded", ending.Status)
	require.Equal(t, "reviewer", inputs["review 1"].Definition)
	require.Equal(t, "implement", inputs["deliver 1"].Agent, "the reviewer made no change")
	require.Equal(t, reviewPassed, inputs["deliver 1"].Review.verdict())
	require.Equal(t, "t1", inputs["deliver 1"].Review.Tree)
}

// TestNoReviewDue: by its policy the change needs no review. Nothing about it looks
// like a pass, and a policy that counts later in the run brings the reviewer.
func TestNoReviewDue(t *testing.T) {
	never := func(string) bool { return false }
	steps, inputs, ending := playPolicy(t, never, change, []Committed{first}, allGood, []Reviewed{reviewed("t1", 0)}, accepted)
	require.Equal(t, []string{"baseline 1", "implement 1", "commit 1", "gates 1", "deliver 1"}, steps)
	require.Equal(t, "succeeded", ending.Status)
	left := inputs["deliver 1"].Review
	tree := inputs["deliver 1"].Tree
	require.True(t, left.notDue(tree))
	require.False(t, left.notDue("another"))
	require.Empty(t, left.verdict())
	require.Zero(t, left.done(tree))
	require.False(t, left.blocks())
}

func TestReviewDue(t *testing.T) {
	tier := func(name definition.Tier) *gates.Tier { return &gates.Tier{Tier: name} }
	for policy, want := range map[string][3]bool{ // low, high, unknown
		backlog.ReviewNever: {}, backlog.ReviewByHand: {}, backlog.ReviewHighRisk: {false, true, true},
		backlog.ReviewAlways: {true, true, true}, "": {true, true, true}, "something new": {true, true, true},
	} {
		require.Equal(t, want, [3]bool{reviewDue(policy, tier("low")), reviewDue(policy, tier(definition.HighTier)), reviewDue(policy, nil)}, policy)
	}
}

// TestFindingIsAFailedTry: the agent works again with the finding, and the gates
// and the reviewer look at its new change.
func TestFindingIsAFailedTry(t *testing.T) {
	steps, inputs, ending := playWork(t, change, []Committed{first, second}, allGood, []Reviewed{reviewed("t1", 2), reviewed("t2", 0)}, accepted)
	require.Equal(t, []string{
		"baseline 1", "implement 1", "commit 1", "gates 1", "review 1",
		"implement 2", "commit 2", "gates 2", "review 2", "deliver 1",
	}, steps)
	require.Equal(t, "succeeded", ending.Status)
	again := inputs["implement 2"]
	require.Equal(t, []any{"review", 1, first.Head}, []any{again.From, again.Source, again.Head})
	require.True(t, again.Review.blocks())
	require.Nil(t, inputs["gates 2"].Review, "the findings were about another change")
	require.Equal(t, reviewPassed, inputs["deliver 1"].Review.verdict())
}

// TestFindingStands: after the last try the change goes to a person, and never as
// one that passed.
func TestFindingStands(t *testing.T) {
	steps, inputs, ending := playWork(t, change, []Committed{first}, allGood, []Reviewed{reviewed("t1", 1)}, accepted)
	require.Len(t, steps, 1+4*maxTries+1)
	require.Equal(t, "succeeded", ending.Status, "a person decides")
	require.Equal(t, reviewBlocked, inputs["deliver 1"].Review.verdict())
}

// TestNoUsableReview: tada tries once more in a new sandbox. The agent has done
// nothing wrong, so it does not work again.
func TestNoUsableReview(t *testing.T) {
	lost := Reviewed{Outcome: agentrun.Outcome{Reason: agentrun.SandboxLost}}
	steps, inputs, ending := playWork(t, change, []Committed{first}, allGood, []Reviewed{useless, lost}, accepted)
	require.Equal(t, []string{"baseline 1", "implement 1", "commit 1", "gates 1", "review 1", "review 2", "deliver 1"}, steps)
	require.Equal(t, "succeeded", ending.Status)
	require.Equal(t, reviewNone, inputs["deliver 1"].Review.verdict())
	require.False(t, inputs["deliver 1"].Review.blocks())

	steps, inputs, _ = playWork(t, change, []Committed{first}, allGood, []Reviewed{useless, reviewed("t1", 0)}, accepted)
	require.Contains(t, steps, "review 2")
	require.Equal(t, reviewPassed, inputs["deliver 1"].Review.verdict())
	require.Equal(t, 2, inputs["deliver 1"].Review.Attempt)

	stopped := Reviewed{Outcome: agentrun.Outcome{Reason: agentrun.Interrupted, Detail: "a person told the agent to stop"}}
	steps, _, ending = playWork(t, change, []Committed{first}, allGood, []Reviewed{stopped}, accepted)
	require.NotContains(t, steps, "deliver 1")
	require.Contains(t, ending.Reason, "a person told the agent to stop")
}

// TestOldFindings: gates that fail after a review send the change back without a
// new one, and a commit that was refused keeps the review of the change before.
func TestOldFindings(t *testing.T) {
	steps, inputs, _ := playWork(t, change, []Committed{first, second, {Head: Point{"three", "t3"}}}, []Verdict{good, bad, good}, []Reviewed{reviewed("t1", 1), reviewed("t3", 0)}, accepted)
	require.NotContains(t, steps, "review 3")
	require.Nil(t, inputs["implement 3"].Review)
	require.Equal(t, "gates", inputs["implement 3"].From)
	require.Equal(t, "t3", inputs["deliver 1"].Review.Tree)

	_, inputs, _ = playWork(t, change, []Committed{first, {Refused: "a protected file"}, second}, allGood, []Reviewed{reviewed("t1", 1), reviewed("t2", 0)}, accepted)
	require.True(t, inputs["implement 3"].Review.blocks())
	require.Equal(t, "commit", inputs["implement 3"].From)
}

// TestWrongFinding: an agent can leave its change as it is. Then the same change
// is judged and reviewed again, with the reason in its plan.
func TestWrongFinding(t *testing.T) {
	steps, inputs, ending := playWork(t, []string{"", endUnchanged}, []Committed{first}, allGood, []Reviewed{reviewed("t1", 1), reviewed("t1", 0)}, accepted)
	require.Equal(t, []string{
		"baseline 1", "implement 1", "commit 1", "gates 1", "review 1",
		"implement 2", "gates 2", "review 2", "deliver 1",
	}, steps)
	require.Equal(t, "succeeded", ending.Status)
	require.Equal(t, first.Head, inputs["review 2"].Head)
	require.Equal(t, reviewPassed, inputs["deliver 1"].Review.verdict())
}

// TestStagingMovesAfterTheReview: the gates judge again and the reviewer does not.
// What it said stays, with the tree that it saw.
func TestStagingMovesAfterTheReview(t *testing.T) {
	moved := []Delivery{{Moved: "newer"}, delivered}
	steps, inputs, ending := playWork(t, change, []Committed{first}, []Verdict{good, {Passed: true, Tree: "both"}}, []Reviewed{reviewed("t1", 0)}, moved)
	require.Equal(t, []string{"baseline 1", "implement 1", "commit 1", "gates 1", "review 1", "deliver 1", "baseline 2", "gates 2", "deliver 2"}, steps)
	require.Equal(t, "succeeded", ending.Status)
	in := inputs["deliver 2"]
	require.Equal(t, []any{"both", "t1", "implement", reviewPassed}, []any{in.Tree, in.Review.Tree, in.Agent, in.Review.verdict()})
}

// TestAnotherReview: the tier of a change can ask for a second review. It is
// another look at the same tree, after the first one has passed.
func TestAnotherReview(t *testing.T) {
	high := func(tree string) Verdict { return Verdict{Passed: true, Tree: tree, AnotherReview: true} }
	commits := []Committed{first, second}

	steps, inputs, ending := playWork(t, change, commits, []Verdict{high("t1")}, []Reviewed{reviewed("t1", 0)}, accepted)
	require.Equal(t, []string{"baseline 1", "implement 1", "commit 1", "gates 1", "review 1", "review 2", "deliver 1"}, steps)
	require.Equal(t, "succeeded", ending.Status)
	require.Equal(t, inputs["review 1"].Head, inputs["review 2"].Head)
	require.Nil(t, inputs["review 2"].Review, "it does not know of the first one")
	done := inputs["deliver 1"].Review
	require.Equal(t, []any{reviewPassed, 2, 1, 2}, []any{done.verdict(), done.done("t1"), done.Attempt, done.Another.Attempt})
	require.Zero(t, done.done("t2"), "another tree")
	require.NotEmpty(t, inputs["gates 1"].Tiers.Rules, "the gates get the rules of the definition")
	require.Nil(t, inputs["review 1"].Tiers)

	// What the second one finds is a failed try like any other, and the tier of
	// the new tree counts for the new tree.
	steps, inputs, _ = playWork(t, change, commits, []Verdict{high("t1"), {Passed: true, Tree: "t2"}}, []Reviewed{reviewed("t1", 0), reviewed("t1", 1), reviewed("t2", 0)}, accepted)
	require.Equal(t, []string{
		"baseline 1", "implement 1", "commit 1", "gates 1", "review 1", "review 2",
		"implement 2", "commit 2", "gates 2", "review 3", "deliver 1",
	}, steps)
	require.True(t, inputs["implement 2"].Review.blocks())
	require.Equal(t, []any{"review", 2}, []any{inputs["implement 2"].From, inputs["implement 2"].Source})
	require.Nil(t, inputs["deliver 1"].Review.Another)

	steps, _, _ = playWork(t, change, commits, []Verdict{{Passed: true, Tree: "t1"}, high("t2")}, []Reviewed{reviewed("t1", 1), reviewed("t2", 0)}, accepted)
	require.Equal(t, []string{"gates 2", "review 2", "review 3", "deliver 1"}, steps[len(steps)-4:], "the tier went up with the new tree")

	// It costs nothing if the first one blocks, and a finding stands like before.
	steps, inputs, _ = playWork(t, change, []Committed{first}, []Verdict{high("t1")}, []Reviewed{reviewed("t1", 1)}, accepted)
	require.Len(t, steps, 1+4*maxTries+1)
	require.Equal(t, reviewBlocked, inputs["deliver 1"].Review.verdict())
	blocksInTheEnd := []Reviewed{reviewed("t1", 0), reviewed("t1", 1)}
	_, inputs, _ = playWork(t, change, []Committed{first}, []Verdict{high("t1")}, blocksInTheEnd, accepted)
	require.Equal(t, reviewBlocked, inputs["deliver 1"].Review.verdict())

	// A second one that cannot be used is no second one. The promotion then says so.
	steps, inputs, ending = playWork(t, change, commits, []Verdict{high("t1")}, []Reviewed{reviewed("t1", 0), useless}, accepted)
	require.Equal(t, []string{"review 1", "review 2", "review 3", "deliver 1"}, steps[4:], "tada tries it twice")
	require.Equal(t, "succeeded", ending.Status)
	done = inputs["deliver 1"].Review
	require.Equal(t, []any{reviewPassed, 1}, []any{done.verdict(), done.done("t1")})
	steps, _, _ = playWork(t, change, commits, []Verdict{high("t1")}, []Reviewed{useless}, accepted)
	require.Equal(t, []string{"review 1", "review 2", "deliver 1"}, steps[4:], "without a first one there is no second")
}

// TestBothReviews: what one of them doubts, the other cannot take away.
func TestBothReviews(t *testing.T) {
	one := artifact.ReviewFindings{
		Tree: "t", Summary: "Fine", Findings: []artifact.Finding{{Title: "A name"}}, NotChecked: []string{"speed"},
		Criteria: []artifact.CriterionReview{{Criterion: 1, Fits: true}, {Criterion: 2, Explanation: "no"}},
		Warnings: []artifact.WarningReview{{Gate: "size", Acceptable: true}, {Gate: "lint"}},
	}
	two := artifact.ReviewFindings{
		Tree: "t", Summary: strings.Repeat("x", 20_000), Findings: []artifact.Finding{{Title: "A sum", Blocks: true}},
		Criteria: []artifact.CriterionReview{{Criterion: 2, Fits: true}, {Criterion: 1, Explanation: "it rounds"}, {Criterion: 3, Fits: true}},
		Warnings: []artifact.WarningReview{{Gate: "size"}, {Gate: "lint", Acceptable: true}},
	}
	for _, all := range []artifact.ReviewFindings{both(one, two), both(two, one)} {
		require.Len(t, all.Findings, 2)
		require.Equal(t, []string{"speed"}, all.NotChecked)
		fits, accepted := map[int]bool{}, map[string]bool{}
		for _, c := range all.Criteria {
			fits[c.Criterion] = c.Fits
		}
		for _, w := range all.Warnings {
			accepted[w.Gate] = w.Acceptable
		}
		require.Equal(t, map[int]bool{1: false, 2: false, 3: true}, fits)
		require.Equal(t, map[string]bool{"size": false, "lint": false}, accepted)
		require.Less(t, len(all.Summary), 10_000)
		require.Contains(t, all.Summary, "First reviewer: ")
		require.Contains(t, all.Summary, "Second reviewer: ")
	}
	require.Len(t, one.Criteria, 2, "the first one stays as it is")
	require.True(t, one.Criteria[0].Fits)
}

// TestUnsupportedReviewer: a place where a reviewer would not see what a person
// gets.
func TestUnsupportedReviewer(t *testing.T) {
	loop := func(p *definition.Pipeline) *definition.Step { return &p.Steps[0] }
	for want, change := range map[string]func(*definition.Set, *definition.Pipeline){
		"only one step with a reviewer": func(_ *definition.Set, p *definition.Pipeline) {
			again := loop(p).Steps[3]
			again.ID = "again"
			loop(p).Steps = append(loop(p).Steps, again)
		},
		"gates directly before it": func(_ *definition.Set, p *definition.Pipeline) {
			s := loop(p).Steps
			s[2], s[3] = s[3], s[2]
		},
		"no agent can change the code after": func(_ *definition.Set, p *definition.Pipeline) {
			polish := loop(p).Steps[0]
			polish.ID = "polish"
			loop(p).Steps = append(loop(p).Steps, polish)
		},
		"a person must decide": func(_ *definition.Set, p *definition.Pipeline) { p.Steps = []definition.Step{p.Steps[0], p.Steps[2]} },
		"needs the right read": func(set *definition.Set, _ *definition.Pipeline) {
			a := set.Agents["reviewer"]
			a.Repository = definition.Write
			set.Agents["reviewer"] = a
		},
	} {
		t.Run(want, func(t *testing.T) {
			set := shipped(t)
			pipeline := set.Pipelines[workName]
			change(set, &pipeline)
			require.ErrorContains(t, supported(set, pipeline), want)
		})
	}
}

// TestSettingsOfRole: the reviewer of a run can have its own model, executor and
// script. A run from before has one for all.
func TestSettingsOfRole(t *testing.T) {
	s := Settings{
		Executor: "fake:fix", Model: "mistral-5-flash", Models: map[string]string{"implementer": "mistral-5-flash", "reviewer": "claude-sonnet-5-5"},
		Executors: map[string]string{"reviewer": "openhands"}, GatewayMode: "fake", FakeScript: "stockroom-fix", FakeScripts: map[string]string{"reviewer": "review-agent-pass"}, Pipeline: workName,
	}
	require.NoError(t, s.check("none", false))
	own, err := s.of("implementer")
	require.NoError(t, err)
	require.Equal(t, []string{"fake:fix", "mistral-5-flash", "stockroom-fix"}, []string{own.Executor, own.Model, own.FakeScript})
	own, err = s.of("reviewer")
	require.NoError(t, err)
	require.Equal(t, []string{"openhands", "claude-sonnet-5-5", "review-agent-pass"}, []string{own.Executor, own.Model, own.claims(uuid.New(), uuid.New()).Script})

	for want, change := range map[string]func(*Settings){
		`executor of the role "reviewer"`: func(s *Settings) { s.Executors = map[string]string{"reviewer": "bash"} },
		"no name of a script":             func(s *Settings) { s.FakeScripts = map[string]string{"reviewer": "../x"} },
		"belongs to the mode fake":        func(s *Settings) { s.GatewayMode, s.FakeScript = "live", "" },
		"there is no pipeline":            func(s *Settings) { s.Pipeline = "other" },
	} {
		wrong := s
		change(&wrong)
		require.ErrorContains(t, wrong.check("internal", true), want)
	}
}

func TestWorkTypeOf(t *testing.T) {
	all := shipped(t).Pipelines
	for _, c := range []struct{ pipeline, confirmed, released, want, problem string }{
		{pipelineName, "", "", "bug_fix", ""},
		{pipelineName, "refactoring", "", "", "not for the type of work"},
		{workName, "", "", "", "say which one it is: bug_fix, small_feature, test_addition, refactoring"},
		{workName, "", "bug_fix", "bug_fix", ""},
		{workName, "refactoring", "bug_fix", "refactoring", ""},
		{workName, "dependency_upgrade", "", "", "not for the type of work"},
		{"planner", "", "", "", ""},
		{"planner", "bug_fix", "", "", "has no type of work"},
	} {
		got, err := workTypeOf(all[c.pipeline], c.confirmed, c.released)
		require.Equal(t, c.want, got, c)
		if c.problem != "" {
			require.ErrorContains(t, err, c.problem)
		} else {
			require.NoError(t, err)
		}
	}
}

func TestFindingsText(t *testing.T) {
	content, err := json.Marshal(artifact.ReviewFindings{Tree: "t1", Summary: "One fault.", Findings: []artifact.Finding{{Severity: "high", Blocks: true, Title: "The last page is lost", Explanation: "Count(5, 2) is 2."}}})
	require.NoError(t, err)
	text, err := findingsText(content, "t1")
	require.NoError(t, err)
	require.Contains(t, text, "Count(5, 2) is 2.")
	require.NotContains(t, text, "before its last change")
	text, err = findingsText(content, "t2")
	require.NoError(t, err)
	require.Contains(t, text, "before its last change")
}

// TestRealModelInWork: criteria 1, 3 and 4 of TASK-21.35. The general pipeline
// needs the decision and the data level, and the refusal names what is missing.
func TestRealModelInWork(t *testing.T) {
	recorded := uuid.New()
	for _, s := range []Settings{{GatewayMode: "live"}, {GatewayMode: "record"}, {GatewayMode: "fake", FakeScript: "s"}, {GatewayMode: "replay", RecordedRun: &recorded}} {
		s.Executor = "openhands"
		require.NoError(t, s.check("eu", false), s.GatewayMode)
		s.Pipeline = workName
		require.NoError(t, s.check("eu", true), s.GatewayMode)
		if s.GatewayMode != "live" && s.GatewayMode != "record" {
			require.NoError(t, s.check("none", false), s.GatewayMode)
			continue
		}
		require.ErrorContains(t, s.check("eu", false), "tada repositories real-model")
		require.NotContains(t, s.check("eu", false).Error(), "data level")
		require.ErrorContains(t, s.check("none", true), "its data level is none")
		require.NotContains(t, s.check("none", true).Error(), "real-model")
		require.ErrorContains(t, s.check("none", false), "tada repositories real-model")
		require.ErrorContains(t, s.check("none", false), "its data level is none")
	}
}
