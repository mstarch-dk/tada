package gates

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"tada/internal/definition"
	"tada/internal/gates/packages"
	"tada/internal/gates/rule"
)

// Tier says how much attention a change needs, and why (ADR-0039). It belongs to
// the tree of its report. It is worked out after the gates and changes nothing
// about them: no code that chooses or judges a gate reads it.
type Tier struct {
	Tier definition.Tier `json:"tier"`
	// Rules are those that set it. Empty: no rule could, and Why says it.
	Rules []TierRule `json:"rules,omitempty"`
	// Why says what the rules read, in the words of tada. It has no name of a file
	// and no other text that an agent chose.
	Why string `json:"why"`
	// AnotherReview: a second reviewer has to look at the change.
	AnotherReview bool `json:"another_review,omitempty"`
}

// TierRule is a rule that matched: its name, and what it asks, from the
// definition.
type TierRule struct {
	Name string `json:"name"`
	When string `json:"when"`
}

// texts for people, by the ending of their name. Not .txt, which can be a list of
// packages or data, and not .mdx, which has code.
var docs = []string{".md", ".markdown", ".rst", ".adoc", ".asciidoc"}

func isDocs(name string) bool { return slices.Contains(docs, strings.ToLower(path.Ext(name))) }

// tierOf works out the tier. The highest one of all rules that match counts.
// Whatever cannot be known gives the most cautious one: a rule that cannot be
// evaluated, a change that no rule matches, and one that could not be measured.
func tierOf(tiers *definition.Tiers, change rule.Change, names []string, unmeasured string) Tier {
	tier := Tier{Why: whyTier(change)}
	cautious := func(why string) Tier {
		tier.Tier, tier.Rules, tier.Why = definition.HighTier, nil, why+" So the most cautious tier counts. "+tier.Why
		tier.AnotherReview = tiers != nil && slices.Contains(tiers.AnotherReview, tier.Tier)
		return tier
	}
	switch {
	case tiers == nil || len(tiers.Rules) == 0:
		return cautious("The definition of the pipeline has no rules for tiers.")
	case unmeasured != "":
		return cautious(unmeasured)
	}
	for _, r := range tiers.Rules {
		matches, err := matchesTier(r, change, names)
		if err != nil {
			return cautious(fmt.Sprintf("tada could not evaluate the rule %s.", r.Name))
		}
		if !matches {
			continue
		}
		switch c := cmp.Compare(r.Tier.Rank(), tier.Tier.Rank()); {
		case c > 0:
			tier.Tier, tier.Rules = r.Tier, []TierRule{{r.Name, r.Text()}}
		case c == 0:
			tier.Rules = append(tier.Rules, TierRule{r.Name, r.Text()})
		}
	}
	if tier.Tier == "" {
		return cautious("No rule for tiers matches this change.")
	}
	tier.AnotherReview = slices.Contains(tiers.AnotherReview, tier.Tier)
	return tier
}

func matchesTier(r definition.TierRule, change rule.Change, names []string) (bool, error) {
	if !r.Tier.Known() {
		return false, fmt.Errorf("there is no tier %q", r.Tier)
	}
	if len(r.Paths) > 0 {
		return slices.ContainsFunc(names, func(name string) bool { return matches(r.Paths, name) }), nil
	}
	when, err := rule.CompileTier(r.When)
	if err != nil {
		return false, err
	}
	return when.Matches(change)
}

func whyTier(c rule.Change) string {
	return fmt.Sprintf("Changed files: %d, of which %d are tests, %d documentation and %d others. Changed lines of the others: %d. Files that name packages: %d. Files that can change what the gates run: %d. Altered tests of the product: %d.",
		c.Files, c.Tests, c.Docs, c.Code, c.Lines, c.Packages, c.Steering, c.AlteredTests)
}

// tier measures the change and asks the rules.
func (j *job) tier(ctx context.Context, tiers *definition.Tiers) (Tier, error) {
	names := changes(j.before.files, j.after.files)
	change := rule.Change{Files: len(names)}
	var others []string
	for _, name := range names {
		switch {
		case j.isTest(name):
			change.Tests++
		case isDocs(name):
			change.Docs++
		default:
			change.Code++
			others = append(others, name)
		}
		if packages.Is(name) {
			change.Packages++
		}
		if matches(steering, name) {
			change.Steering++
		}
	}
	// A change that this gate refuses can be larger than anything that tada reads.
	if first := j.of(ChangedFiles); !first.Outcome.Good() {
		return tierOf(tiers, change, names, "The gate changed_files did not let the change go on, so tada did not measure all of it."), nil
	}
	counted, _, err := j.countable(ctx, others)
	if err != nil {
		return Tier{}, err
	}
	if change.Lines, err = j.change.Repository.lines(ctx, j.before.hash, j.after.hash, counted); err != nil {
		return Tier{}, err
	}
	compared := j.of(TestIntegrity)
	if compared.Judged == nil {
		return tierOf(tiers, change, names, "No gate compared the tests of the product with those of the change."), nil
	}
	var found rule.TestIntegrity
	if err := json.Unmarshal(compared.Judged, &found); err != nil {
		return Tier{}, err
	}
	change.AlteredTests = len(found.Changed) + len(found.Unreadable)
	return tierOf(tiers, change, names, ""), nil
}
