package gates

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"tada/internal/artifact"
	"tada/internal/environment"
	"tada/internal/gates/integrity"
	"tada/internal/gates/rule"
	"tada/internal/language"
)

// criteria looks for the tests that the plan of the agent names for each
// acceptance criterion. That the plan names one proves nothing: the test has to
// be in the file, and to have passed in the sandbox of the gates. Every doubt
// means that the criterion is not shown. It needs no sandbox.
func (j *job) criteria(ctx context.Context) (Result, error) {
	result := Result{NotChecked: []string{"Whether a test proves what its criterion asks for. tada only knows that the test exists and passed."}}
	work := j.change.Work
	if work.Type == "" && len(work.Criteria) > 0 {
		result.NotChecked = append(result.NotChecked, "Whether a person agrees to these criteria: the item has no release now.")
	}
	found := rule.Criteria{Criteria: []rule.Criterion{}, Unknown: []int{}}
	claims, why := claimed(work.Plan)
	for _, claim := range claims {
		if claim.Criterion != 0 && !slices.Contains(work.Criteria, claim.Criterion) {
			found.Unknown = append(found.Unknown, claim.Criterion)
		}
	}
	tests, err := j.namedTests(ctx, claims)
	if err != nil {
		return Result{}, err
	}
	for _, number := range work.Criteria {
		c := rule.Criterion{Number: number, Text: work.Texts[number], Tests: []rule.NamedTest{}, Why: why}
		at := slices.IndexFunc(claims, func(p artifact.PlanCriterion) bool { return p.Criterion == number })
		switch {
		case why != "":
		case at < 0:
			c.Why = "The plan does not name it."
		case len(claims[at].Tests) == 0:
			c.Why, c.Said = "The plan says that no test shows it.", claims[at].NotShown
		default:
			c.Shown = true
			for _, ref := range claims[at].Tests {
				test := tests.find(ref)
				c.Tests = append(c.Tests, test)
				c.Shown = c.Shown && test.Result == rule.TestPassed
			}
			if !c.Shown {
				c.Why = "Not every test that the plan names for it is there and passed."
			}
		}
		found.Criteria = append(found.Criteria, c)
	}
	if len(found.Unknown) > 0 {
		result.NotChecked = append(result.NotChecked, "The plan names criteria that the item does not have: "+numbers(found.Unknown)+".")
	}
	summary := summaryOf(found)
	var problems []string
	if slices.ContainsFunc(found.Criteria, func(c rule.Criterion) bool { return !c.Shown }) {
		problems = []string{summary}
	}
	err = j.judge(Criteria, &result, found, problems, summary)
	return result, err
}

// claimed is what a plan says about the criteria, or why it says nothing.
func claimed(plan *artifact.Plan) (claims []artifact.PlanCriterion, why string) {
	switch {
	case plan == nil:
		return nil, "There is no plan."
	case plan.Problem != "":
		return nil, "tada cannot use the plan."
	case plan.End != artifact.EndChange:
		return nil, "The plan is not about a change."
	}
	return plan.Criteria, ""
}

// ranTests are the tests of a change, as far as a plan names them. A plan can
// name very many, so everything is looked up and nothing searched.
type ranTests struct {
	isThere   func(file string) bool
	languages language.Set
	read      func(file string) []byte // those that decide how tests are named
	names     map[string][]string      // of the tests in each file that was read
	// results of a test and of its cases, by the name in the report.
	results map[string]map[environment.Outcome]bool
	onMain  map[string]bool
	// files that have a test which is reported by this name.
	files map[string]int
}

// namedTests reads the files that the plan names, and those whose tests could
// have the same name in a report.
func (j *job) namedTests(ctx context.Context, claims []artifact.PlanCriterion) (ranTests, error) {
	named, near := map[string]bool{}, map[string]bool{} // near: names of files, and directories
	for _, claim := range claims {
		for _, ref := range claim.Tests {
			named[ref.File], near[path.Base(ref.File)], near[path.Dir(ref.File)+"/"] = true, true, true
		}
	}
	wanted := j.after.files.filter(func(name string) bool {
		if named[name] || j.languages.NeededForNames(name) {
			return true
		}
		return (near[path.Base(name)] || near[path.Dir(name)+"/"]) && integrity.Reads(j.languages, name, j.isTest)
	})
	contents := map[string][]byte{} // by object
	if len(named) > 0 {
		if err := j.change.Repository.contents(ctx, contents, wanted); err != nil {
			return ranTests{}, err
		}
	}
	found := ranTests{
		isThere:   func(file string) bool { _, there := j.after.files[file]; return there },
		languages: j.languages,
		read:      func(file string) []byte { return contents[wanted[file].object] },
		names:     map[string][]string{}, results: map[string]map[environment.Outcome]bool{}, onMain: map[string]bool{}, files: map[string]int{},
	}
	ran := j.of(Tests)
	for i, command := range ran.Commands {
		added := map[string]bool{}
		for _, name := range ran.Comparison[i].New {
			added[name] = true
		}
		for name, outcome := range command.Outcomes {
			for _, id := range j.wholes(name) {
				if found.results[id] == nil {
					found.results[id] = map[environment.Outcome]bool{}
				}
				found.results[id][outcome] = true
				found.onMain[id] = found.onMain[id] || !added[name]
			}
		}
	}
	for file, f := range wanted {
		names, ok := integrity.Tests(j.languages, file, contents[f.object], j.isTest)
		if !ok {
			continue
		}
		found.names[file] = names
		here := map[string]bool{}
		for _, name := range names {
			here[found.reportedAs(file, name)] = true
		}
		for id := range here {
			found.files[id]++
		}
	}
	return found, nil
}

// wholes are the names of everything that a result is a part of, itself
// included: TestX/a/b is a part of TestX/a and of TestX.
func (j *job) wholes(name string) []string {
	all := []string{name}
	if len(name) > 4000 { // no name that a plan can have
		return all
	}
	for i, r := range name {
		if j.languages.BeginsCase(r) {
			all = append(all, name[:i])
		}
	}
	return all
}

// find says how a test that a plan names went.
func (r ranTests) find(ref artifact.TestRef) rule.NamedTest {
	test := rule.NamedTest{File: ref.File, Name: ref.Name, Result: rule.TestUnclear}
	names, read := r.names[ref.File]
	whole, one := r.caseOf(ref.File, ref.Name)
	at := slices.IndexFunc(names, func(name string) bool { return sameTest(ref.File, whole, name) })
	switch {
	case !r.isThere(ref.File):
		test.Result, test.Why = rule.TestMissing, "The change has no such file."
		return test
	case !read:
		test.Why = "tada cannot tell the tests in this file apart."
		return test
	case at < 0:
		test.Result, test.Why = rule.TestMissing, "The file has no such test."
		return test
	}
	id := r.reportedAs(ref.File, names[at])
	if id == "" {
		test.Result, test.Why = rule.TestMissing, "The test did not run: no report has it."
		return test
	}
	if r.files[id] > 1 {
		test.Why = "A test in another file has the same name in the report, so tada cannot tell them apart."
		return test
	}
	results := r.results[id+one]
	test.OnMain = r.onMain[id+one]
	switch {
	case results[environment.Failed]:
		test.Result, test.Why = rule.TestFailed, "It failed."
	case results[environment.Skipped]:
		test.Result, test.Why = rule.TestSkipped, "It was skipped, or a part of it."
	case !results[environment.Passed]:
		test.Result, test.Why = rule.TestMissing, "The report has the test, but not this case of it."
	default:
		test.Result = rule.TestPassed
	}
	return test
}

// reportedAs returns the name of a test in the reports, or nothing. Of several
// that it could have, the longest that is there is its own.
func (r ranTests) reportedAs(file, name string) string {
	for _, id := range r.languages.Reported(file, name, r.read) {
		if len(r.results[id]) > 0 {
			return id
		}
	}
	return ""
}

// caseOf splits a name into that of the test and that of one case in it, such as
// TestX/empty or test_x[1]. The language of the file says how it begins.
func (r ranTests) caseOf(file, name string) (test, one string) {
	name = strings.TrimPrefix(name, file+"::")
	tests := r.languages.TestsOf(file)
	if tests == nil {
		return name, ""
	}
	if at := strings.IndexRune(name, tests.Case); at > 0 {
		one = name[at:]
		if tests.CaseIn != nil {
			one = tests.CaseIn(one)
		}
		return name[:at], one
	}
	return name, ""
}

const (
	shownByTests = "Acceptance criteria with a test that passed: "
	notByTests   = ". Without one: "
	none         = "none"
)

// summaryOf begins with the numbers, which CriteriaByTest reads again.
func summaryOf(found rule.Criteria) string {
	if len(found.Criteria) == 0 {
		return "The item has no acceptance criteria."
	}
	var shown, not []int
	var lines []string
	for _, c := range found.Criteria {
		if c.Shown {
			shown = append(shown, c.Number)
			continue
		}
		not = append(not, c.Number)
		var line strings.Builder
		fmt.Fprintf(&line, "%d: %s", c.Number, c.Why)
		for _, t := range c.Tests {
			if t.Result != rule.TestPassed {
				fmt.Fprintf(&line, " %s: %s", list([]string{t.ID()}), t.Why)
			}
		}
		lines = append(lines, line.String())
	}
	return strings.Join(append([]string{shownByTests + numbers(shown) + notByTests + numbers(not) + "."}, lines...), "\n")
}

func numbers(all []int) string {
	if len(all) == 0 {
		return none
	}
	texts := make([]string, len(all))
	for i, n := range all {
		texts[i] = strconv.Itoa(n)
	}
	return strings.Join(texts, ", ")
}

var criteriaSummary = regexp.MustCompile(`^` + regexp.QuoteMeta(shownByTests) + `(none|[0-9, ]+)` + regexp.QuoteMeta(notByTests) + `(none|[0-9, ]+)\.`)

// CriteriaByTest returns the numbers of the criteria with a test that passed, and
// of those without one, from the summary of a result of the gate criteria. Empty:
// there is none. No other text gets through.
func CriteriaByTest(summary string) (with, without string) {
	found := criteriaSummary.FindStringSubmatch(summary)
	if found == nil {
		return "", ""
	}
	clean := func(s string) string { return strings.TrimPrefix(s, none) }
	return clean(found[1]), clean(found[2])
}
