// Package definition reads the definitions of agents, pipelines, gates,
// prompts and guides, and refuses those that are wrong or not safe. The language is
// described in definitions/schemas and ADR-0030. See README.md.
package definition

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Artifact is a kind of thing that steps hand to each other.
type Artifact string

// The artifacts. The first three come from people, GateResults from a gate step,
// and the others from agents.
const (
	WorkItem         Artifact = "work-item"
	Answers          Artifact = "answers"
	PRFeedback       Artifact = "pr-feedback"
	GateResults      Artifact = "gate-results"
	Plan             Artifact = "plan"
	ReproductionTest Artifact = "reproduction-test"
	Diff             Artifact = "diff"
	ReviewFindings   Artifact = "review-findings"
	Questions        Artifact = "questions"
	// Request is what a person wants to have changed in a plan.
	Request Artifact = "request"
	// Drafts are items of the backlog. They are there and not in the storage of
	// artifacts. An agent of a rework reads those of its plan.
	Drafts Artifact = "drafts"
)

// Need says whether an input must exist.
type Need string

// Values of Need.
const (
	Required Need = "required"
	Optional Need = "optional"
)

// Inputs are what an agent or a gate reads, and nothing else.
type Inputs map[Artifact]Need

// Trifecta has the parts of the lethal trifecta (docs/threat-model.md).
type Trifecta struct {
	PrivateData      bool `yaml:"private_data"`
	UntrustedContent bool `yaml:"untrusted_content"`
	OutboundChannel  bool `yaml:"outbound_channel"`
}

// Access is a right on the repository of the run.
type Access string

// Values of Access, from the least to the most.
const (
	NoAccess   Access = "none"
	Read       Access = "read"
	WriteTests Access = "write_tests"
	Write      Access = "write"
)

// Agent says who does a step.
type Agent struct {
	Name         string       `yaml:"name"`
	Role         string       `yaml:"role"`
	Executor     string       `yaml:"executor"`
	Model        Model        `yaml:"model"`
	Prompt       string       `yaml:"prompt"`
	Guides       []string     `yaml:"guides"`
	Inputs       Inputs       `yaml:"inputs"`
	Outputs      []Artifact   `yaml:"outputs"`
	Repository   Access       `yaml:"repository"`
	Tools        []string     `yaml:"tools"` // server/tool
	Sandbox      Sandbox      `yaml:"sandbox"`
	Budget       Budget       `yaml:"budget"`
	Independence Independence `yaml:"independence"`
	Trifecta     Trifecta     `yaml:"trifecta"`
}

// Model is the policy for the model of an agent. Without ChosenAtStart, there is
// a Primary. It counts while nobody has set or chosen another model for the role
// (ADR-0043).
type Model struct {
	ChosenAtStart bool   `yaml:"chosen_at_start"`
	Primary       string `yaml:"primary"`
	Fallback      string `yaml:"fallback"`
}

// Sandbox is where an agent works.
type Sandbox struct {
	Profile string `yaml:"profile"`
	Egress  Egress `yaml:"egress"`
}

// Egress is what a sandbox reaches besides the services that every run needs.
type Egress struct {
	Packages  bool     `yaml:"packages"`
	Addresses []string `yaml:"addresses"`
}

// Budget of one step of an agent.
type Budget struct {
	CostEUR      float64 `yaml:"cost_eur"`
	ModelCalls   int     `yaml:"model_calls"`
	Minutes      int     `yaml:"minutes"`
	QuietMinutes int     `yaml:"quiet_minutes"`
}

// Independence from other roles in the same pipeline.
type Independence struct {
	OtherModelFamilyThan []string `yaml:"other_model_family_than"`
}

// Gate is a check that tada does and judges itself.
type Gate struct {
	Name  string `yaml:"name"`
	Check string `yaml:"check"`
	// Pass is the rule in CEL over the typed result of the check.
	Pass string `yaml:"pass"`
	// When is a rule in CEL that says whether the gate applies to a change. Empty:
	// always (ADR-0039).
	When string `yaml:"when"`
	// OnFailure is Block, Warn, Person or empty, which is Block.
	OnFailure string `yaml:"on_failure"`
	Inputs    Inputs `yaml:"inputs"`
}

// What a gate does with a change that does not meet its rule.
const (
	Block  = "block"
	Warn   = "warn"   // the change goes on, and people see it
	Person = "person" // the agent tries again, and after its last try a person can approve all the same
)

// Prompt is the task of an agent.
type Prompt struct {
	Name     string    `yaml:"name"`
	Sections []Section `yaml:"sections"`
}

// Fill returns the text for an agent, with what text returns in the places of
// the artifacts, and without the sections of those that do not exist. It goes
// over a section once, so that a text cannot have a place for another one.
func (p Prompt) Fill(text func(Artifact) (text string, exists bool)) (string, error) {
	var b strings.Builder
	var missing error
	for _, section := range p.Sections {
		if section.When != "" {
			if _, exists := text(section.When); !exists {
				continue
			}
		}
		b.WriteString(placeholder.ReplaceAllStringFunc(section.Text, func(found string) string {
			name := Artifact(found[2 : len(found)-2])
			filled, exists := text(name)
			if !exists {
				missing = fmt.Errorf("the prompt %s needs %s, and there is none", p.Name, name)
			}
			return filled
		}))
	}
	return b.String(), missing
}

// Guide is advice for one kind of work. An agent can read it, and nothing checks
// whether it did (ADR-0039).
type Guide struct {
	Name     string `yaml:"name"`
	ReadWhen string `yaml:"read_when"`
	Text     string `yaml:"text"`
}

// GuidesOf returns the guides of an agent, in the order of its definition.
func (s *Set) GuidesOf(a Agent) []Guide {
	guides := make([]Guide, len(a.Guides))
	for i, name := range a.Guides {
		guides[i] = s.Guides[name]
	}
	return guides
}

// Section of a prompt. It is left out while the artifact When does not exist.
type Section struct {
	When Artifact `yaml:"when"`
	Text string   `yaml:"text"`
}

// Pipeline has the steps of a run in their order.
type Pipeline struct {
	Name      string         `yaml:"name"`
	TaskTypes []string       `yaml:"task_types"`
	Budget    PipelineBudget `yaml:"budget"`
	Trifecta  Trifecta       `yaml:"trifecta"`
	Steps     []Step         `yaml:"steps"`
	// Tiers can be missing: then every change has the most cautious tier.
	Tiers *Tiers `yaml:"tiers" json:",omitempty"`
}

// Tier says how much attention a change needs.
type Tier string

// The tiers, from the least to the most attention.
const (
	DocsTestOnlyTier Tier = "docs_test_only"
	LowTier          Tier = "low"
	MediumTier       Tier = "medium"
	HighTier         Tier = "high"
)

var tiers = []Tier{DocsTestOnlyTier, LowTier, MediumTier, HighTier}

// Known says whether there is such a tier.
func (t Tier) Known() bool { return slices.Contains(tiers, t) }

// Rank orders the tiers. It is 0 for one that does not exist, and higher for more
// attention.
func (t Tier) Rank() int { return slices.Index(tiers, t) + 1 }

// Tiers says how a change of a pipeline gets its tier (ADR-0039), and what a tier
// asks for in addition. There is no field that takes something away.
type Tiers struct {
	Rules []TierRule `yaml:"rules"`
	// AnotherReview are the tiers whose changes need a second look by the reviewer.
	AnotherReview []Tier `yaml:"another_review"`
}

// TierRule gives a change a tier. The highest tier of all rules that match counts.
type TierRule struct {
	Name string `yaml:"name"`
	Tier Tier   `yaml:"tier"`
	// When is a rule in CEL over what tada measured in the change: rule.Change.
	When string `yaml:"when" json:",omitempty"`
	// Paths are patterns as in definitions/protected-paths. One changed file that
	// one of them covers is enough. A rule has either When or Paths.
	Paths []string `yaml:"paths" json:",omitempty"`
}

// Text says what the rule asks, for people.
func (r TierRule) Text() string {
	if len(r.Paths) > 0 {
		return "a changed file is one of " + strings.Join(r.Paths, ", ")
	}
	return r.When
}

// PipelineBudget is for a whole run.
type PipelineBudget struct {
	CostEUR float64 `yaml:"cost_eur"`
	Minutes int     `yaml:"minutes"`
}

// StepKind says what a step does.
type StepKind string

// The seven kinds of steps. There are no others (ADR-0030).
const (
	AgentStep     StepKind = "agent"
	LoopUntil     StepKind = "loop_until"
	GateStep      StepKind = "gate"
	HumanApproval StepKind = "human_approval"
	AwaitInput    StepKind = "await_input"
	Promote       StepKind = "promote"
	PRFollowup    StepKind = "pr_followup"
)

// Step of a pipeline. Which fields it has depends on Kind.
type Step struct {
	ID   string   `yaml:"id"`
	Kind StepKind `yaml:"kind"`

	Agent     string     `yaml:"agent"`      // AgentStep
	Stages    [][]string `yaml:"stages"`     // GateStep
	Shows     []Artifact `yaml:"shows"`      // HumanApproval
	MaxRounds int        `yaml:"max_rounds"` // LoopUntil, AwaitInput and PRFollowup
	Steps     []Step     `yaml:"steps"`      // LoopUntil and PRFollowup
	// Optional: the review policy decides whether the reviewer of this AgentStep
	// works (ADR-0039). Without it, no change goes on without a review.
	Optional bool `yaml:"optional"`
}

// Set has all definitions, by name.
type Set struct {
	Agents    map[string]Agent
	Gates     map[string]Gate
	Guides    map[string]Guide
	Pipelines map[string]Pipeline
	Prompts   map[string]Prompt
}

// AgentsOf returns the agents of the steps of a pipeline in their order, each once.
func (s *Set) AgentsOf(p Pipeline) (agents []Agent) {
	var walk func([]Step)
	walk = func(steps []Step) {
		for _, step := range steps {
			if step.Kind == AgentStep && !slices.ContainsFunc(agents, func(a Agent) bool { return a.Name == step.Agent }) {
				agents = append(agents, s.Agents[step.Agent])
			}
			walk(step.Steps)
		}
	}
	walk(p.Steps)
	return agents
}

// OptionalRoles are the roles whose agents a run of the pipeline can do without:
// they work only in optional steps.
func (s *Set) OptionalRoles(p Pipeline) (roles []string) {
	needed := map[string]bool{}
	var walk func([]Step)
	walk = func(steps []Step) {
		for _, step := range steps {
			if step.Kind == AgentStep {
				role := s.Agents[step.Agent].Role
				needed[role] = needed[role] || !step.Optional
			}
			walk(step.Steps)
		}
	}
	walk(p.Steps)
	for _, role := range slices.Sorted(maps.Keys(needed)) {
		if !needed[role] {
			roles = append(roles, role)
		}
	}
	return roles
}

// ReadsElsewhere returns the tools of a pipeline that read private data without a
// mark of what may be seen in public. Unknown tools are among them.
func (s *Set) ReadsElsewhere(p Pipeline) (names []string) {
	for _, agent := range s.AgentsOf(p) {
		for _, name := range agent.Tools {
			tool, known := Known.Tools[name]
			if (!known || tool.PrivateData && !tool.Marked) && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}
