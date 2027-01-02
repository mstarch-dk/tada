// Package failures says why a run failed and whose cause it was (TASK-21.22):
// fixed rules first, then a model that proposes, and a person who has the last
// word. See README.md.
package failures

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Class is the name of a row of failure_classes, which also has its cause.
type Class string

// The classes that this package names itself. The others come from a model or a person.
const (
	Environment   Class = "environment_failure"
	ReviewerMiss  Class = "reviewer_miss"
	ModelError    Class = "model_error"
	BudgetTimeout Class = "budget_timeout"
	Outage        Class = "provider_outage"
	TadaError     Class = "tada_error"
)

// Facts are what tada and model-gateway noted about a run that failed. A rule
// reads nothing that an agent or a repository wrote, or either could choose the
// class of its own failure.
type Facts struct {
	// Reason is why the run ended. Only its beginning is from tada: a name of a
	// file, a result of a gate or a word of an agent can follow.
	Reason string
	Steps  []Step // in their order
}

// Step is an attempt at a step of a run.
type Step struct {
	ID    uuid.UUID
	Name  string
	Agent bool // an agent worked, or should have
	// Ended is why the agent stopped, as in internal/executor. Empty: it did not
	// get so far.
	Ended       string
	WritesAFile bool // a reviewer: it leaves findings and no change
	Model       string
	Call        Call // the last one of the step that ended
}

// Call is how a call of a model ended, from model-gateway.
type Call struct {
	Status string // succeeded, failed or refused; empty without a call
	Stop   string
	// Error begins with a text of model-gateway. The text of the provider can follow.
	Error string
}

// Rule names the class of the failures that it knows.
type Rule struct {
	// Name is stored with the class. Do not use it again for another rule.
	Name  string
	Class Class
	// Why is for the person who checks it.
	Why   string
	Match func(Facts) bool
}

// Rules, in their order: the first one that matches counts. A failure that none
// knows for sure has no rule, and goes to a model or a person. After a change,
// tada looks again at the runs that had no class.
var Rules = []Rule{
	// Before the limits of a run: whoever waits for a provider can reach them.
	{"provider-outage", Outage, "the last call of the model got no answer, or an error of the provider", stopped(func(s Step) bool {
		return s.Call.Status == "failed" && outage.MatchString(s.Call.Error)
	})},
	{"provider-access", TadaError, "the provider refused the key or the account of tada, or tada has no key for it", stopped(func(s Step) bool {
		return s.Call.Status == "failed" && access.MatchString(s.Call.Error) || s.Call.Status == "refused" && strings.HasPrefix(s.Call.Error, "the gateway has no key for the provider ")
	})},
	{"sandbox-lost", Environment, "the sandbox of the agent disappeared, again and again", stopped(func(s Step) bool { return s.Ended == "sandbox_lost" })},
	// TASK-33.3 will tell a lack of memory from the other limits of a sandbox.
	{"sandbox-limit", Environment, "the sandbox reached its limit of memory or processes", stopped(func(s Step) bool { return s.Ended == "sandbox_limit" })},
	{"over-limit", BudgetTimeout, "the agent reached its limit of time, steps or money", stopped(func(s Step) bool { return s.Ended == "over_limit" })},
	{"answer-cut-off", ModelError, "the last answer of the model was longer than allowed, so the agent stopped in the middle", stopped(func(s Step) bool {
		return s.Ended == "failed" && s.Call.Status == "succeeded" && s.Call.Stop == "max_tokens"
	})},
	{"repository-unusable", Environment, "the repository or its environment cannot be used, also without a change", begins(
		"main does not pass its own checks, so nothing can be compared with it: ",
		"staging does not pass its own checks, so nothing can be compared with it: ", // until 2026-12-25, like the others with staging
		"staging cannot be used: ",
		"the git data of the repository is refused: ",
		"the instructions for agents ",
	)},
	{"no-snapshot", Environment, "the environment of the repository was not built", func(f Facts) bool { return noSnapshot.MatchString(f.Reason) }},
	{"no-service-image", Environment, "the image of a service of the environment is not on the sandbox server", func(f Facts) bool { return noService.MatchString(f.Reason) }},
	{"newer-change", TadaError, "another change was faster, and this one did not fit on it", begins(
		"the change does not fit on the main of now; ",
		"the change does not fit on a newer change in staging; ",
		"the change passed the gates, but not together with a newer change in staging: ",
	)},
	{"staging-moved", TadaError, "other changes were faster, again and again", func(f Facts) bool { return stagingMoved.MatchString(f.Reason) }},
	{"no-sign-of-life", TadaError, "the run hung, and tada ended it", begins("no sign of life for ", "it did not end within the time for a whole run")},
	{"no-agent", TadaError, "the run failed before an agent worked", func(f Facts) bool { return f.lastAgent() == nil }},
	{"could-not-go-on", TadaError, "tada itself failed", func(f Facts) bool {
		// After an agent, the code of its change runs in the gates. It can break
		// its sandbox, which looks like an error of tada, so nobody knows here.
		return strings.HasPrefix(f.Reason, "tada could not go on: ") && len(f.Steps) > 0 && f.Steps[len(f.Steps)-1].Agent
	}},
}

var (
	outage       = regexp.MustCompile(`^(no answer|status (408|429|5[0-9][0-9]):)`)
	access       = regexp.MustCompile(`^status (401|402|403):`)
	noService    = regexp.MustCompile(`^the environment [A-Za-z0-9._-]+ lacks the image of a service `)
	noSnapshot   = regexp.MustCompile(`^the environment [A-Za-z0-9._-]+ has no snapshot; `)
	stagingMoved = regexp.MustCompile(`^staging moved [0-9]+ times while the gates ran`)
)

// begins matches a run whose reason has one of these texts of tada in front.
func begins(texts ...string) func(Facts) bool {
	return func(f Facts) bool {
		for _, text := range texts {
			if strings.HasPrefix(f.Reason, text) {
				return true
			}
		}
		return false
	}
}

// stopped matches a run whose last agent did not finish, if that is why.
func stopped(why func(Step) bool) func(Facts) bool {
	return func(f Facts) bool {
		last := f.lastAgent()
		return last != nil && last.Ended != "" && last.Ended != "finished" && why(*last)
	}
}

func (f Facts) lastAgent() *Step {
	for i := len(f.Steps) - 1; i >= 0; i-- {
		if f.Steps[i].Agent {
			return &f.Steps[i]
		}
	}
	return nil
}

// Find returns the first rule that knows this failure.
func Find(f Facts) (Rule, bool) {
	for _, rule := range Rules {
		if rule.Match(f) {
			return rule, true
		}
	}
	return Rule{}, false
}

// CountsFor returns the step of the agent for whose model a failure of this class
// counts, or none if no agent worked: the one that stopped, or else the last one
// that made the change. A mistake of a reviewer counts for the reviewer.
func (f Facts) CountsFor(class Class) uuid.UUID {
	last := f.lastAgent()
	if last == nil {
		return uuid.Nil
	}
	if class != ReviewerMiss && last.Ended != "finished" {
		return last.ID
	}
	for _, s := range slices.Backward(f.Steps) {
		if s.Agent && s.WritesAFile == (class == ReviewerMiss) {
			return s.ID
		}
	}
	return last.ID
}

// rulesHash changes when tada should look again at the runs without a class. A
// rule that only matches more needs a new name for that.
func rulesHash() string {
	sum := sha256.New()
	for _, rule := range Rules {
		sum.Write([]byte(rule.Name + "\x00" + string(rule.Class) + "\x00"))
	}
	return hex.EncodeToString(sum.Sum(nil))
}
