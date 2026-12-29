package definition

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"tada/internal/gates/rule"
)

// check applies the rules that a schema cannot express. A file with errors in
// its form is left out, and so is what refers to it.
func (c *checker) check() {
	for name, prompt := range c.set.Prompts {
		c.prompt(c.files["prompts/"+name+".yaml"], prompt)
	}
	for name, gate := range c.set.Gates {
		f := c.files["gates/"+name+".yaml"]
		result, ok := c.known.Checks[gate.Check]
		if !ok {
			c.report(f.name, f.line("check"), RuleReference, "tada has no check %q; there are: %s", gate.Check, strings.Join(slices.Sorted(maps.Keys(c.known.Checks)), ", "))
			continue
		}
		if _, err := rule.Compile(gate.Pass, result); err != nil {
			c.report(f.name, f.line("pass"), RulePass, "%s", err)
		}
		if gate.When != "" {
			if _, err := rule.CompileWhen(gate.When); err != nil {
				c.report(f.name, f.line("when"), RuleWhen, "%s", err)
			}
		}
	}
	for name, agent := range c.set.Agents {
		c.agent(c.files["agents/"+name+".yaml"], agent)
	}
	for name, p := range c.set.Pipelines {
		c.pipeline(c.files["pipelines/"+name+".yaml"], p)
	}
}

// refer returns the definition with a name. It reports one that does not exist,
// and is silent about one with errors of its own.
func refer[T any](c *checker, all map[string]T, dir, name string, f *file, at ...any) (T, bool) {
	definition, ok := all[name]
	if _, exists := c.files[dir+"/"+name+".yaml"]; !exists {
		c.report(f.name, f.line(at...), RuleReference, "there is no file %s/%s.yaml", dir, name)
	}
	return definition, ok
}

// placeholder is where an artifact goes. Anything else in double braces is a
// mistake, and would reach the agent as it is.
var placeholder = regexp.MustCompile(`(?s)\{\{(.*?)\}\}`)

func (c *checker) prompt(f *file, prompt Prompt) {
	for i, section := range prompt.Sections {
		for _, name := range placeholders(section) {
			if !slices.Contains(artifacts, name) {
				c.report(f.name, f.line("sections", i, "text"), RuleReference, "{{%s}} is not an artifact", name)
			}
		}
	}
}

func placeholders(section Section) []Artifact {
	var names []Artifact
	for _, found := range placeholder.FindAllStringSubmatch(section.Text, -1) {
		names = append(names, Artifact(found[1]))
	}
	return names
}

var artifacts = []Artifact{WorkItem, Answers, PRFeedback, GateResults, Plan, ReproductionTest, Diff, ReviewFindings, Questions, Request, Drafts}

func (c *checker) agent(f *file, a Agent) {
	c.agentPrompt(f, a)
	for i, name := range a.Guides {
		refer(c, c.set.Guides, "guides", name, f, "guides", i)
	}

	role := roles[a.Role]
	if ranks[a.Repository] > ranks[role.access] {
		c.report(f.name, f.line("repository"), RuleRole, "the role %s may have at most the right %s", a.Role, role.access)
	}
	for i, output := range a.Outputs {
		if need := writes(output); ranks[a.Repository] < ranks[need] {
			c.report(f.name, f.line("outputs", i), RuleRole, "the output %s needs the right %s on the repository", output, need)
		}
	}
	for _, model := range []struct{ field, name string }{{"primary", a.Model.Primary}, {"fallback", a.Model.Fallback}} {
		if _, ok := c.known.Models[model.name]; model.name != "" && !ok {
			c.report(f.name, f.line("model", model.field), RuleReference, "model-gateway has no model %q", model.name)
		}
	}
	for i, tool := range a.Tools {
		if _, ok := c.known.Tools[tool]; !ok {
			c.report(f.name, f.line("tools", i), RuleReference, "the tool %q is unknown, so nobody can say what it brings in or lets out", tool)
		}
	}
	for _, other := range role.family {
		if !slices.Contains(a.Independence.OtherModelFamilyThan, other) {
			c.report(f.name, f.line("independence", "other_model_family_than"), RuleIndependence, "the role %s must use another model family than the role %s", a.Role, other)
		}
	}
	c.agentTrifecta(f, a, role)
}

// writes returns the right that an output needs.
func writes(output Artifact) Access {
	if changesTree(output) {
		return WriteTests
	}
	return NoAccess
}

// changesTree says whether the output goes into the branch of the run.
func changesTree(output Artifact) bool { return output == Diff || output == ReproductionTest }

func (c *checker) agentPrompt(f *file, a Agent) {
	prompt, ok := refer(c, c.set.Prompts, "prompts", a.Prompt, f, "prompt")
	if !ok {
		return
	}
	for _, section := range prompt.Sections {
		used := placeholders(section)
		if section.When != "" {
			used = append(used, section.When)
		}
		for _, name := range used {
			need, ok := a.Inputs[name]
			switch {
			case !slices.Contains(artifacts, name): // reported there
			case !ok:
				c.report(f.name, f.line("prompt"), RuleReference, "the prompt %s uses %s, which is not an input of this agent", a.Prompt, name)
			case need == Optional && section.When != name:
				c.report(f.name, f.line("inputs", string(name)), RuleReference, "the prompt %s uses the optional input %s in a section without when: %s", a.Prompt, name, name)
			}
		}
	}
}

// pipeline checks the steps in their order. There are no branches, so what
// holds after a step holds for everything after it.
func (c *checker) pipeline(f *file, p Pipeline) {
	w := walk{checker: c, f: f, ids: map[string]bool{}, have: map[Artifact]bool{WorkItem: true}}
	if slices.Contains(p.TaskTypes, "plan") { // a person asks for a change of one that exists
		w.have[Request], w.have[Drafts] = true, true
	}
	w.steps(p.Steps, "steps")
	c.families(f, w.agents)
	if p.Tiers != nil {
		c.tiers(f, *p.Tiers, w)
	}
	if !w.unknown {
		c.pipelineTrifecta(f, p, w.agents)
	}
}

// tiers refuses rules that could never work, so that nobody relies on them, and a
// second review that nobody would do.
func (c *checker) tiers(f *file, t Tiers, w walk) {
	seen := map[string]bool{}
	for i, r := range t.Rules {
		if seen[r.Name] {
			c.report(f.name, f.line("tiers", "rules", i, "name"), RuleName, "there are two rules for tiers with the name %s", r.Name)
		}
		seen[r.Name] = true
		if r.When == "" { // then it has paths: the schema
			continue
		}
		if _, err := rule.CompileTier(r.When); err != nil {
			c.report(f.name, f.line("tiers", "rules", i, "when"), RuleTier, "%s", err)
		}
	}
	reviewer := slices.ContainsFunc(w.agents, func(a used) bool { return slices.Contains(a.Outputs, ReviewFindings) })
	if len(t.AnotherReview) > 0 && !reviewer && !w.unknown {
		c.report(f.name, f.line("tiers", "another_review"), RuleTier, "the pipeline has no reviewer, so there can be no second review")
	}
}

// used is an agent with the place of its step.
type used struct {
	Agent
	step string
	at   []any
}

// walk goes through the steps of a pipeline.
type walk struct {
	*checker
	f      *file
	ids    map[string]bool
	agents []used
	// unknown: an agent is missing or has errors, so not everything can be judged.
	unknown bool

	have map[Artifact]bool // exists for sure
	// About the newest tree of the run.
	changed  bool // an agent made one
	judged   bool // the gates passed for it
	approved bool // a person approved it
	promoted bool // there is a pull request
}

func (w *walk) problem(rule Rule, at []any, format string, args ...any) {
	w.report(w.f.name, w.f.line(at...), rule, format, args...)
}

func (w *walk) steps(steps []Step, at ...any) {
	for i, step := range steps {
		here := join(at, i)
		if w.ids[step.ID] {
			w.problem(RuleName, join(here, "id"), "the pipeline has two steps with the id %s", step.ID)
		}
		w.ids[step.ID] = true
		switch step.Kind {
		case AgentStep:
			var next Step
			if i+1 < len(steps) {
				next = steps[i+1]
			}
			w.agent(step, next, here)
		case GateStep:
			w.gate(step, here)
		case LoopUntil:
			if !slices.ContainsFunc(step.Steps, func(s Step) bool { return s.Kind == GateStep }) {
				w.problem(RuleFlow, join(here, "steps"), "a loop without a gate never repeats")
			}
			w.steps(step.Steps, join(here, "steps")...)
		case HumanApproval:
			w.approval(step, here)
		case AwaitInput:
			w.await(steps[:i], here)
		case Promote:
			w.promote(here)
		case PRFollowup:
			w.followup(step, here)
		}
	}
}

// join does not change at, which several steps share.
func join(at []any, more ...any) []any { return append(slices.Clip(at), more...) }

func (w *walk) inputs(inputs Inputs, who string, at []any) {
	for name, need := range inputs {
		if need == Required && !w.have[name] {
			w.problem(RuleFlow, at, "%s needs %s, which no step before makes", who, name)
		}
	}
}

func (w *walk) agent(step, next Step, here []any) {
	at := join(here, "agent")
	a, ok := refer(w.checker, w.set.Agents, "agents", step.Agent, w.f, at...)
	if !ok {
		// Its outputs are not known. Assume the best, so that one mistake does
		// not lead to others.
		for _, name := range artifacts {
			w.have[name] = true
		}
		w.changed, w.judged, w.approved, w.unknown = true, false, false, true
		return
	}
	w.agents = append(w.agents, used{a, step.ID, at})
	if step.Optional && !slices.Equal(a.Outputs, []Artifact{ReviewFindings}) {
		w.problem(RuleFlow, join(here, "optional"), "only the step of a reviewer can be optional, and the agent %s does other work", a.Name)
	}
	w.inputs(a.Inputs, "the agent "+a.Name, at)
	for _, output := range a.Outputs {
		w.have[output] = true
		if changesTree(output) {
			w.changed, w.judged, w.approved = true, false, false
		}
	}
	if slices.Contains(a.Outputs, Questions) && next.Kind != AwaitInput {
		w.problem(RuleFlow, at, "the agent %s may ask, so the next step must be await_input", a.Name)
	}
}

func (w *walk) gate(step Step, here []any) {
	seen := map[string]bool{}
	for i, stage := range step.Stages {
		for j, name := range stage {
			at := join(here, "stages", i, j)
			if seen[name] {
				w.problem(RuleName, at, "the step has the gate %s twice", name)
			}
			seen[name] = true
			if gate, ok := refer(w.checker, w.set.Gates, "gates", name, w.f, at...); ok {
				w.inputs(gate.Inputs, "the gate "+name, at)
			}
		}
	}
	w.have[GateResults], w.judged = true, true
}

func (w *walk) approval(step Step, here []any) {
	for i, name := range step.Shows {
		if !w.have[name] {
			w.problem(RuleFlow, join(here, "shows", i), "no step before makes %s", name)
		}
	}
	switch {
	case !w.changed:
		w.problem(RuleFlow, join(here, "kind"), "there is no change to approve")
	case !w.judged:
		w.problem(RuleFlow, join(here, "kind"), "no gate has judged the newest change")
	}
	w.approved = slices.Contains(step.Shows, Diff)
}

func (w *walk) await(before []Step, here []any) {
	at := join(here, "kind")
	if len(before) == 0 || before[len(before)-1].Kind != AgentStep {
		w.problem(RuleFlow, at, "await_input must follow the agent that asks")
		return
	}
	asks, ok := w.set.Agents[before[len(before)-1].Agent]
	if !ok {
		return // reported there
	}
	if !slices.Contains(asks.Outputs, Questions) && !slices.Contains(asks.Outputs, Plan) { // a plan can have questions
		w.problem(RuleFlow, at, "the agent %s never asks: neither questions nor plan is one of its outputs", asks.Name)
	}
	if asks.Inputs[Answers] != Optional {
		w.problem(RuleFlow, at, "the agent %s must have answers as an optional input", asks.Name)
	}
	w.have[Answers] = true
}

func (w *walk) promote(here []any) {
	at := join(here, "kind")
	switch {
	case !w.changed:
		w.problem(RuleFlow, at, "there is no change to promote")
	case !w.approved:
		w.problem(RuleTrifecta3, at, "a pull request can be read by outsiders, so a human_approval that shows the diff must come after the last change")
	}
	w.promoted, w.approved = true, false // the next one needs its own approval
}

func (w *walk) followup(step Step, here []any) {
	if !w.promoted {
		w.problem(RuleFlow, join(here, "kind"), "there is no pull request before a promote")
	}
	if step.Steps[len(step.Steps)-1].Kind != Promote {
		w.problem(RuleFlow, join(here, "steps"), "the last step must be promote, or the new change never reaches the pull request")
	}
	w.have[PRFeedback] = true
	w.steps(step.Steps, join(here, "steps")...)
	delete(w.have, PRFeedback) // perhaps nobody wrote any
}

// families checks the independence of the agents of one pipeline, as far as their
// definitions name models. For the others, and for every model that somebody chose
// instead, Independent looks again when a run is made.
func (c *checker) families(f *file, agents []used) {
	for _, a := range agents {
		for _, b := range agents {
			if !slices.Contains(a.Independence.OtherModelFamilyThan, b.Role) || a.step == b.step {
				continue
			}
			for _, one := range c.models(a.Agent) {
				for _, other := range c.models(b.Agent) {
					if one.family == other.family {
						c.report(f.name, f.line(a.at...), RuleIndependence, "%s must use another model family than %s, but %s and %s are both of the family %s",
							a.Name, b.Name, one.name, other.name, one.family)
					}
				}
			}
		}
	}
}

// Independent says why these agents may not work in one pipeline with these models,
// which are those of their roles. An agent that has two steps is there twice.
func (c Catalog) Independent(agents []Agent, models map[string]string) error {
	for i, a := range agents {
		for j, b := range agents {
			if i == j || !slices.Contains(a.Independence.OtherModelFamilyThan, b.Role) {
				continue
			}
			one, other := models[a.Role], models[b.Role]
			family, others := c.Models[one], c.Models[other]
			switch {
			case family == "" || others == "":
				return fmt.Errorf("the role %s must use another model family than the role %s, but the family of %q or of %q is not known", a.Role, b.Role, one, other)
			case family == others:
				return fmt.Errorf("the role %s must use another model family than the role %s, but %s and %s are both of the family %s", a.Role, b.Role, one, other, family)
			}
		}
	}
	return nil
}

type model struct{ name, family string }

// models returns those that an agent can use. Unknown ones are reported before.
func (c *checker) models(a Agent) []model {
	var all []model
	for _, name := range []string{a.Model.Primary, a.Model.Fallback} {
		if family, ok := c.known.Models[name]; ok {
			all = append(all, model{name, family})
		}
	}
	return all
}
