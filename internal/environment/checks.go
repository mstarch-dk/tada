package environment

import (
	"context"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"
)

// Check is a check that the git host demands before a merge.
type Check struct {
	Name string
	// NotCovered says what of it tada does not do. Empty: tada does the same.
	NotCovered []string
}

// Uncovered are the required checks that can fail on the git host although every
// command of the specification passes. known is false if nobody has compared them.
func (s Specification) Uncovered() (checks []Check, known bool) {
	for _, name := range slices.Sorted(maps.Keys(s.RequiredChecks)) {
		if missing := s.RequiredChecks[name]; len(missing) > 0 {
			checks = append(checks, Check{name, missing})
		}
	}
	return checks, len(s.RequiredChecks) > 0
}

// Of returns the specification of a product, as owner/name, or of a fixture, which
// belongs to acme. ok is false if there is none.
func Of(product string) (_ Specification, ok bool, err error) {
	_, short, _ := strings.Cut(product, "/")
	for _, name := range Names() {
		spec, err := Load(name)
		if err != nil {
			return Specification{}, false, err
		}
		if spec.Repository == githubPrefix+product || strings.HasPrefix(product, "acme/") && spec.Repository == fixturePrefix+short {
			return spec, true, nil
		}
	}
	return Specification{}, false, nil
}

// required returns the names of the checks that GitHub demands on a branch. There
// are two kinds of rules, and both count. Every reader of a repository may see them.
func (g GitHub) required(ctx context.Context, base, branch string) ([]string, error) {
	var older struct {
		Protection *struct {
			Checks struct {
				Contexts []string `json:"contexts"`
			} `json:"required_status_checks"`
		} `json:"protection"`
	}
	if branch == "" {
		return nil, errors.New("GitHub did not say what the default branch is")
	}
	if err := g.get(ctx, base+"/branches/"+url.PathEscape(branch), &older); err != nil {
		return nil, err
	}
	if older.Protection == nil {
		return nil, errors.New("GitHub did not say how the default branch is protected")
	}
	names := slices.Clone(older.Protection.Checks.Contexts)
	var rules []struct {
		Type       string `json:"type"`
		Parameters struct {
			Checks []struct {
				Context string `json:"context"`
			} `json:"required_status_checks"`
		} `json:"parameters"`
	}
	if err := g.get(ctx, base+"/rules/branches/"+url.PathEscape(branch), &rules); err != nil {
		return nil, err
	}
	if len(rules) >= 100 {
		return nil, errors.New("the default branch has too many rules to list")
	}
	for _, rule := range rules {
		if rule.Type == "required_status_checks" {
			for _, check := range rule.Parameters.Checks {
				names = append(names, check.Context)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}
