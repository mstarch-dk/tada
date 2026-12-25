package gates

import (
	"fmt"
	"slices"
	"strings"

	"tada/internal/gates/packages"
	"tada/internal/gates/rule"
)

// NotApplied is a gate of the pipeline that a change did not have to pass.
type NotApplied struct {
	Gate Gate `json:"gate"`
	// When is the rule of its definition, and Why what it read.
	When string `json:"when"`
	Why  string `json:"why"`
}

// applying returns the plan without the gates that this change does not need, and
// says which these are. tada asks each rule without the plan of the agent and
// then with it (ADR-0039). One yes is enough, so a plan can only add a gate. A
// rule that cannot be asked is a yes, and so is an item whose type nobody has
// confirmed: then nobody knows what has to be shown.
func (p *Plan) applying(w Work, paths rule.Paths) (*Plan, []NotApplied) {
	without := rule.Work{Type: w.Type, HasCriteria: len(w.Criteria) > 0, PlanTypes: []string{}}
	with := without
	if w.Plan != nil && w.Plan.Problem == "" {
		with.PlanTypes = slices.Clone(w.Plan.Types)
	}
	yes := func(when *rule.When) bool {
		for _, work := range []rule.Work{without, with} {
			if applies, err := when.Applies(work, paths); applies || err != nil {
				return true
			}
		}
		return false
	}
	chosen := &Plan{gates: p.gates}
	var not []NotApplied
	for i, stage := range p.stages {
		var here []check
		order := slices.Clone(p.order[i])
		for _, c := range stage {
			// Only a check that is alone in its sandbox can have a rule: NewPlan.
			gate := p.gates[c.names[0]]
			if w.Type == "" || gate.when == nil || yes(gate.when) {
				here = append(here, c)
				continue
			}
			order = slices.DeleteFunc(order, func(name Gate) bool { return name == gate.name })
			not = append(not, NotApplied{Gate: gate.name, When: gate.when.String(), Why: why(with, paths)})
		}
		if len(here) > 0 {
			chosen.stages, chosen.order = append(chosen.stages, here), append(chosen.order, order)
		}
	}
	return chosen, not
}

// why says what a rule read.
func why(w rule.Work, paths rule.Paths) string {
	criteria := "without acceptance criteria"
	if w.HasCriteria {
		criteria = "with acceptance criteria"
	}
	plan := "The plan of the agent names no type."
	if len(w.PlanTypes) > 0 {
		plan = "The plan of the agent names " + strings.Join(w.PlanTypes, ", ") + "."
	}
	return fmt.Sprintf("The item is a %s %s. %s The change has %d files: %d of the tests, %d others, and %d of these name packages.",
		w.Type, criteria, plan, paths.Changed, paths.Tests, paths.Code, paths.Packages)
}

// paths counts the changed files for the rules.
func (j *job) paths() rule.Paths {
	var found rule.Paths
	for _, name := range changes(j.before.files, j.after.files) {
		found.Changed++
		if j.isTest(name) {
			found.Tests++
		} else {
			found.Code++
		}
		if packages.Is(name) {
			found.Packages++
		}
	}
	return found
}
