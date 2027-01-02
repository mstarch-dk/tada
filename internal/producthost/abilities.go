package producthost

import "slices"

// Ability is something that a host has to hold, or can do, for tada (ADR-0054). It
// has two halves: a provider that cannot look at one reports nothing about it, and
// one that can says what the host does for this repository now.
type Ability string

// The abilities.
const (
	// The hard minimum: what the account of tada must not be able to do.
	NoMerge Ability = "no_merge"
	NoPush  Ability = "no_push"
	NoTags  Ability = "no_tags"

	UpToDate   Ability = "up_to_date"
	OwnerFirst Ability = "owner_approves"
	RulesWhole Ability = "rules_complete"
	Reach      Ability = "ci_reach"

	Results Ability = "ci_results"
	Signed  Ability = "signed_commits"
	Drafts  Ability = "drafts"
)

// State is what a provider found about an ability.
type State string

// The states. Any other one counts as Unseen.
const (
	Met     State = "met"
	Missing State = "missing"
	// Unseen: tada may not see it, or could not. It never counts as met.
	Unseen State = "unseen"
)

// Finding is what a provider says about one ability. There can be several about the
// same one, and it is met only if all of them say so.
type Finding struct {
	Ability Ability
	State   State
	// Why is for a person, with what to repair. Empty: the words of the ability.
	Why string
}

// need is what happens without an ability.
type need int

const (
	refuses  need = iota // tada delivers nothing to the repository
	approval             // a person approves each change in tada
	shown                // it is only shown
)

// abilities has each of them, in the order in which a person reads them.
var abilities = []struct {
	Ability
	need            need
	missing, unseen string
}{
	{NoMerge, refuses, "the account of tada could merge into main", "tada cannot see whether its account could merge into main"},
	{NoPush, refuses, "the account of tada could push to main", "tada cannot see whether its account could push to main"},
	{NoTags, refuses, "the account of tada could push tags", "tada cannot see whether its account could push tags"},
	{UpToDate, approval, "a branch can be merged without the newest main, so nobody has tested the result", "not checked: whether a branch must have the newest main before a merge"},
	{OwnerFirst, approval, "protected files can be merged without the approval of the owner", "not checked: whether the owner has to approve protected files"},
	{RulesWhole, approval, "the rules of the repository are not complete", "not checked: whether the rules of the repository are complete"},
	{Reach, approval, "CI on a branch of tada can reach something secret", "not checked: what CI on a branch of tada can reach"},
	{Results, shown, "tada cannot read why a check failed", "not checked: whether tada can read what CI says"},
	{Signed, shown, "the commits of tada are not signed", "not checked: whether the commits of tada are signed"},
	{Drafts, shown, "there are no drafts, so work that is not finished stays in tada", "not checked: whether there can be drafts"},
}

// Verdict is what the findings mean for the work, in words for a person.
type Verdict struct {
	// Refused is why tada delivers nothing to the repository, also not with an
	// approval: the hard minimum is not met, or nobody can see that it is.
	Refused []string
	// Approval is why each change needs an approval in tada.
	Approval []string
	// Shown changes nothing.
	Shown []string
}

// Judge is the only place that decides what a missing ability means. What a provider
// does not report is not checked, and never counts as met.
func (c Conditions) Judge() Verdict {
	var v Verdict
	for _, a := range abilities {
		to := map[need]*[]string{refuses: &v.Refused, approval: &v.Approval, shown: &v.Shown}[a.need]
		reported := false
		for _, f := range c.Findings {
			if f.Ability != a.Ability {
				continue
			}
			reported = true
			why := f.Why
			switch {
			case f.State == Met:
				continue
			case why != "":
			case f.State == Missing:
				why = a.missing
			default:
				why = a.unseen
			}
			if !slices.Contains(*to, why) {
				*to = append(*to, why)
			}
		}
		if !reported {
			*to = append(*to, a.unseen)
		}
	}
	if c.NoProduct != "" {
		v.Refused, v.Approval = nil, append([]string{c.NoProduct}, v.Approval...)
	}
	return v
}
