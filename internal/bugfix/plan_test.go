package bugfix

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/artifact"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gates/rule"
	"tada/internal/promotion"
)

// TestPlanFormat: the example that an agent gets is a plan that tada accepts, and
// the schema has the types of work of the backlog.
func TestPlanFormat(t *testing.T) {
	text := planFormat(false)
	require.True(t, strings.HasPrefix(planFormat(true), text))
	require.Contains(t, text, PlanFile)
	example := text[strings.Index(text, "{\n"):]
	example = example[:strings.Index(example, "\n}")+2]
	plan, err := artifact.ReadPlan([]byte(example), nil)
	require.NoError(t, err)
	require.Equal(t, artifact.EndChange, plan.End)
	short := regexp.MustCompile(`(?m)^- (\{"end".*\}) if `).FindAllStringSubmatch(text, -1)
	require.Len(t, short, 3)
	for _, match := range short {
		plan, err := artifact.ReadPlan([]byte(match[1]), nil)
		require.NoError(t, err, match[1])
		require.NotEqual(t, artifact.EndChange, plan.End)
	}

	data, err := os.ReadFile("../artifact/schemas/plan.v2.schema.json")
	require.NoError(t, err)
	var schema struct {
		Properties struct {
			Types struct{ Items struct{ Enum []string } }
		}
	}
	require.NoError(t, json.Unmarshal(data, &schema))
	require.ElementsMatch(t, backlog.Works(), schema.Properties.Types.Items.Enum)
}

// TestReadPlan: a wrong plan becomes one that claims nothing, with the reason and
// without what a person cannot see.
func TestReadPlan(t *testing.T) {
	const good = `{"end": "nothing_to_do", "summary": " s\u200B\u0000 ", "reason": "r"}`
	plan, err := readPlan([]byte(good), "")
	require.NoError(t, err)
	require.Equal(t, []string{"s", "r", ""}, []string{plan.Summary, plan.Reason, plan.Problem})
	for name, content := range map[string]string{
		"nothing": "", "no JSON": "all checks passed", "more": `{"end": "change", "gates": [], "\u202Eapproved": true}`, "for tada": `{"problem": "p"}`,
	} {
		plan, err := readPlan([]byte(content), "")
		require.NoError(t, err, name)
		require.NotEmpty(t, plan.Problem, name)
		require.NotContains(t, plan.Problem, "\u202E")
		require.Equal(t, artifact.UnusablePlan(plan.Problem), plan, name)
		text, err := planText(must(json.Marshal(plan)))
		require.NoError(t, err)
		require.Contains(t, text, "could not use the plan")
	}
	plan, err = readPlan([]byte(good), "it is too large")
	require.NoError(t, err)
	require.Equal(t, artifact.UnusablePlan("it is too large"), plan)
	text, err := inputText(definition.Plan, []byte(`{"schema": 2, "summary": "a <b>", "end": "change", "types": ["bug_fix"], "criteria": [], "assumptions": [], "changed_tests": [], "not_done": []}`))
	require.NoError(t, err)
	require.Contains(t, text, `"summary": "a <b>"`)
}

func must(data []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return data
}

// TestHowEnded: what a plan says about the end counts only if nothing speaks
// against it. A change goes on to the gates whatever its plan says.
func TestHowEnded(t *testing.T) {
	plan := func(end string) artifact.Plan { return artifact.Plan{End: end, Summary: "s", Reason: "r"} }
	unusable := artifact.UnusablePlan("it is not JSON")
	for name, test := range map[string]struct {
		plan           artifact.Plan
		now, earlier   bool
		drafts         string
		ended, failure string
	}{
		"a change":                     {plan: plan(artifact.EndChange), now: true},
		"a change without a plan":      {plan: unusable, now: true},
		"no change":                    {plan: plan(artifact.EndChange), failure: "without a change"},
		"nothing at all":               {plan: unusable, failure: "without a change, and tada cannot use its plan: it is not JSON"},
		"a question":                   {plan: plan(artifact.EndQuestion), ended: "question"},
		"a question in the next try":   {plan: plan(artifact.EndQuestion), now: true, earlier: true, ended: "question"},
		"a split":                      {plan: plan(artifact.EndSplit), ended: "split"},
		"a split into something else":  {plan: plan(artifact.EndSplit), drafts: "T-1 is none", failure: "T-1 is none"},
		"nothing to do":                {plan: plan(artifact.EndNothingToDo), ended: "nothing_to_do"},
		"nothing to do, but a change":  {plan: plan(artifact.EndNothingToDo), now: true, failure: "it has made a change"},
		"nothing to do after a change": {plan: plan(artifact.EndNothingToDo), earlier: true, failure: "it has made a change"},
	} {
		ended, failure := howEnded(test.plan, test.now, test.earlier, test.drafts)
		require.Equal(t, test.ended, ended, name)
		require.Contains(t, failure, test.failure, name)
		require.Equal(t, test.failure == "", failure == "", name)
	}
}

// TestCriteriaOf: a reviewer can only take away. A test that it finds not to fit
// shows nothing, and its word does not replace a test.
func TestCriteriaOf(t *testing.T) {
	require.Nil(t, criteriaOf(nil, artifact.ReviewFindings{}))
	require.Empty(t, criteriaOf(&rule.Criteria{}, artifact.ReviewFindings{}).Criteria)
	found := &rule.Criteria{Unknown: []int{9}, Criteria: []rule.Criterion{{Number: 1, Shown: true}, {Number: 2, Shown: true}, {Number: 3, Shown: true}, {Number: 4, Why: "no test"}}}
	got := criteriaOf(found, artifact.ReviewFindings{Criteria: []artifact.CriterionReview{
		{Criterion: 2, Explanation: "It checks nothing"}, {Criterion: 3, Fits: true, Explanation: "It does"}, {Criterion: 4, Fits: true, Explanation: "Trust me"},
	}})
	require.Equal(t, []int{9}, got.Unknown)
	require.Equal(t, []promotion.Criterion{
		{Criterion: rule.Criterion{Number: 1, Shown: true}},
		{Criterion: rule.Criterion{Number: 2, Why: "The reviewer finds that the tests do not fit it."}, Review: &promotion.Judgement{Explanation: "It checks nothing"}},
		{Criterion: rule.Criterion{Number: 3, Shown: true}, Review: &promotion.Judgement{Fits: true, Explanation: "It does"}},
		{Criterion: rule.Criterion{Number: 4, Why: "no test"}},
	}, got.Criteria)
	require.True(t, found.Criteria[1].Shown, "what the gate found stays as it is")
}
