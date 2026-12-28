package promotion

import (
	"encoding/json"
	"fmt"
	"strings"

	"tada/internal/gates"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// Tier is the risk tier of a change, as runs.tier keeps it. Its texts are from
// tada and the definitions, which only the owner changes. judge does not get it:
// whatever it says, the same checks have to pass.
type Tier struct {
	Schema int `json:"schema"`
	// Tree that the tier is about, and no other.
	Tree string `json:"tree"`
	gates.Tier
}

const tierSchema = 1

// Store returns what runs.tier has. Nil stores nothing.
func (t *Tier) Store() ([]byte, error) {
	if t == nil {
		return nil, nil
	}
	t.Schema = tierSchema
	return json.Marshal(t)
}

// readTier returns nil for a run that has none.
func readTier(data []byte) (*Tier, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var t Tier
	if err := json.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("the risk tier: %w", err)
	}
	if t.Schema != tierSchema || !t.Tier.Tier.Known() {
		return nil, fmt.Errorf("the risk tier has the schema %d and the value %q, which this tada does not know", t.Schema, t.Tier.Tier)
	}
	return &t, nil
}

func tierMessage(t *Tier) *tadav1.RiskTier {
	if t == nil {
		return nil
	}
	m := &tadav1.RiskTier{Tier: string(t.Tier.Tier), Why: t.Why, AnotherReview: t.AnotherReview}
	for _, r := range t.Rules {
		m.Rules = append(m.Rules, &tadav1.TierRule{Name: r.Name, When: r.When})
	}
	return m
}

// pullTier says near the top of a pull request how much attention it needs.
func pullTier(t *Tier) string {
	if t == nil {
		return ""
	}
	name := strings.ReplaceAll(string(t.Tier.Tier), "_", " ")
	if t.Tier.Tier == "docs_test_only" {
		name = "only documentation or tests"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "**Risk tier: %s.** ", name)
	if len(t.Rules) > 0 {
		var rules []string
		for _, r := range t.Rules {
			rules = append(rules, fmt.Sprintf("`%s` (`%s`)", harmless(r.Name), harmless(r.When)))
		}
		fmt.Fprintf(&b, "Set by the rule %s. ", strings.Join(rules, ", "))
	}
	fmt.Fprintf(&b, "%s tada measured this in the change. A tier takes no check away.\n\n", harmless(t.Why))
	return b.String()
}
