package gates

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"tada/definitions"
	"tada/internal/definition"
	"tada/internal/gates/rule"
)

// check gets the typed results of one gate, or of several that share a sandbox.
type check struct {
	names []string // as in rule.Results and in the definitions
	// needs are checks that passed in an earlier stage.
	needs []string
	// run judges each result with job.judge. It can leave out the last ones when
	// one before failed.
	run func(*job, context.Context) ([]Result, error)
}

// checks is where a new check plugs in, together with rule.Results. What runs in
// a sandbox needs changed_files, because that limits the size of a change.
var checks = []check{
	{names: []string{string(ChangedFiles)}, run: one((*job).changedFiles)},
	{names: []string{string(ChangedLines)}, needs: []string{string(ChangedFiles)}, run: one((*job).changedLines)},
	{names: []string{string(OnlyTests)}, needs: []string{string(ChangedFiles)}, run: one((*job).onlyTests)},
	{names: []string{string(Secrets)}, needs: []string{string(ChangedFiles)}, run: one((*job).secrets)},
	{names: []string{string(Dependencies)}, needs: []string{string(ChangedFiles)}, run: one((*job).dependencies)},
	{names: []string{string(TestIntegrity)}, needs: []string{string(ChangedFiles)}, run: one((*job).testIntegrity)},
	{names: []string{string(UnchangedTests)}, needs: []string{string(ChangedFiles)}, run: one((*job).unchangedTests)},
	{names: []string{string(Build), string(Lint), string(Tests)}, needs: []string{string(ChangedFiles)}, run: (*job).whole},
	{names: []string{string(Criteria)}, needs: []string{string(ChangedFiles), string(Tests)}, run: one((*job).criteria)},
	{names: []string{string(Reproduction)}, needs: []string{string(ChangedFiles), string(Tests)}, run: one((*job).reproduction)},
	{names: []string{string(ExistingTests)}, needs: []string{string(ChangedFiles)}, run: one((*job).existing)},
}

// blocking are the checks that no definition can loosen: without them nothing can
// be judged, or a yes could not be taken back (ADR-0046).
var blocking = []string{string(ChangedFiles), string(Secrets), string(Dependencies), string(Build), string(Tests)}

// Blocks says whether the gate is one that nobody can approve in spite of, also
// if a stored result says something else.
func Blocks(gate string) bool { return slices.Contains(blocking, gate) }

func one(run func(*job, context.Context) (Result, error)) func(*job, context.Context) ([]Result, error) {
	return func(j *job, ctx context.Context) ([]Result, error) {
		result, err := run(j, ctx)
		return []Result{result}, err
	}
}

// Plan has the gates for a change, in stages. The next stage begins only if
// every gate of the one before let the change go on.
type Plan struct {
	stages [][]check
	gates  map[string]defined // by check
	order  [][]Gate
}

// defined is a gate of a definition.
type defined struct {
	name Gate
	rule *rule.Rule
	when *rule.When // nil: it always applies
	// warns: a change that does not meet the rule goes on all the same.
	warns bool
	// person can approve a change in spite of the gate.
	person bool
}

// NewPlan makes a plan from the stages of a gate step and the definitions of the
// gates.
func NewPlan(stages [][]string, gates map[string]definition.Gate) (*Plan, error) {
	if len(stages) == 0 {
		return nil, errors.New("a plan needs a gate")
	}
	plan := &Plan{gates: map[string]defined{}}
	var before []string // checks in earlier stages
	for i, stage := range stages {
		var used []string
		var names []Gate
		for _, name := range stage {
			gate, ok := gates[name]
			if !ok {
				return nil, fmt.Errorf("there is no gate %s", name)
			}
			if _, twice := plan.gates[gate.Check]; twice {
				return nil, fmt.Errorf("the gate %s: the check %s is in the plan twice", name, gate.Check)
			}
			made, err := define(name, gate)
			if err != nil {
				return nil, err
			}
			plan.gates[gate.Check] = made
			used, names = append(used, gate.Check), append(names, made.name)
		}
		found, err := checksOf(used, before)
		if err != nil {
			return nil, fmt.Errorf("stage %d%w", i+1, err)
		}
		plan.stages, plan.order = append(plan.stages, found), append(plan.order, names)
		before = append(before, used...)
	}
	return plan, nil
}

// define reads the rules of a gate, and refuses what its check does not allow.
func define(name string, gate definition.Gate) (defined, error) {
	made := defined{name: Gate(name), warns: gate.OnFailure == definition.Warn, person: gate.OnFailure == definition.Person}
	result, ok := rule.Results[gate.Check]
	if !ok {
		return made, fmt.Errorf("the gate %s: there is no check %s", name, gate.Check)
	}
	var err error
	if made.rule, err = rule.Compile(gate.Pass, result); err != nil {
		return made, fmt.Errorf("the rule of the gate %s: %w", name, err)
	}
	if (made.warns || made.person) && slices.Contains(blocking, gate.Check) {
		return made, fmt.Errorf("the gate %s: the check %s always blocks, so on_failure cannot be %s", name, gate.Check, gate.OnFailure)
	}
	if gate.When == "" {
		return made, nil
	}
	if needed(gate.Check) {
		return made, fmt.Errorf("the gate %s: others need its check, so it always applies and can have no when", name)
	}
	if made.when, err = rule.CompileWhen(gate.When); err != nil {
		return made, fmt.Errorf("the rule when of the gate %s: %w", name, err)
	}
	return made, nil
}

// needed says whether another check needs this one, or shares a sandbox with it.
func needed(name string) bool {
	return slices.ContainsFunc(checks, func(c check) bool {
		return slices.Contains(c.needs, name) || len(c.names) > 1 && slices.Contains(c.names, name)
	})
}

// checksOf returns what runs in a stage for the checks that its gates use. Those of
// the stages before have passed by then. The text of an error follows the number
// of the stage.
func checksOf(used, before []string) (found []check, err error) {
	for _, c := range checks {
		if !slices.ContainsFunc(c.names, func(name string) bool { return slices.Contains(used, name) }) {
			continue
		}
		if len(without(c.names, used)) > 0 {
			return nil, fmt.Errorf(": %s share a sandbox, so all of them must be in it", strings.Join(c.names, ", "))
		}
		if missing := without(c.needs, before); len(missing) > 0 {
			return nil, fmt.Errorf(": %s needs %s in an earlier stage", strings.Join(c.names, ", "), missing[0])
		}
		found = append(found, c)
	}
	if len(found) == 0 {
		return nil, errors.New(" has no gate")
	}
	return found, nil
}

// without returns the names that are not in the others.
func without(names, others []string) (rest []string) {
	for _, name := range names {
		if !slices.Contains(others, name) {
			rest = append(rest, name)
		}
	}
	return rest
}

// Phase1 is the plan for a change that has none: the first seven gates (ADR-0034),
// the one for dependencies (ADR-0044) and the one for changed tests (ADR-0045), with the definitions of this version.
var Phase1 = sync.OnceValues(func() (*Plan, error) {
	set, err := definition.Load(definitions.Files, definition.Known)
	if err != nil {
		return nil, err
	}
	return NewPlan([][]string{
		{string(ChangedFiles)},
		{string(Secrets), string(Dependencies), string(TestIntegrity)},
		{string(Build), string(Lint), string(Tests)},
		{string(Reproduction), string(ExistingTests)},
	}, set.Gates)
})

// Stages returns the names of the gates. Which of them apply depends on the
// change: Report.NotApplied has the others.
func (p *Plan) Stages() [][]Gate { return p.order }

// judge applies the rule of a gate to what its check found. problems and good
// are the words for it, for the agent and for people. The rule decides, not they.
func (j *job) judge(check Gate, result *Result, found any, problems []string, good string) error {
	gate := j.plan.gates[string(check)]
	passes, err := gate.rule.Passes(found)
	if err != nil {
		return fmt.Errorf("gate %s: %w", gate.name, err)
	}
	result.Gate, result.Check, result.Rule = gate.name, check, gate.rule.String()
	result.TimedOut = result.TimedOut && !passes
	if slices.Contains(j.change.TimedOut, string(gate.name)) {
		result.NotChecked = append(result.NotChecked, "Why the tests of this gate reached their time limit before. tada repeated the gates on the same change for that reason only. If the tests hang only sometimes, the change can be the cause.")
	}
	if result.Judged, err = json.Marshal(found); err != nil {
		return err
	}
	if !passes {
		if len(problems) == 0 {
			problems = []string{"The change does not meet the rule of this gate: " + gate.rule.String()}
		}
		result.Outcome, result.Summary = Failed, strings.Join(problems, "\n")
		if gate.warns {
			result.Outcome, result.Stop = Warned, false
		}
		result.ForPerson = gate.person && !result.Stop
		return nil
	}
	result.Outcome, result.Summary, result.Stop = Passed, good, false
	if len(problems) > 0 {
		result.NotChecked = append(result.NotChecked, "Found, but the rule of this gate allows it: "+strings.Join(problems, " "))
	}
	// Not up to the rule: nobody may overlook it.
	if quarantined := result.quarantined(); len(quarantined) > 0 {
		result.Outcome = Quarantined
		result.Summary = fmt.Sprintf("Failed, but on the quarantine list (%d): %s. Apart from that: %s", len(quarantined), list(quarantined), good)
		result.NotChecked = append(j.quarantine.reasons(quarantined), result.NotChecked...)
	}
	return nil
}
