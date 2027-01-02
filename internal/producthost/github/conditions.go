package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path"
	"slices"
	"strings"

	"tada/internal/environment"
	"tada/internal/gitclone"
	"tada/internal/producthost"
	"tada/internal/protection"
)

// workflowSize is more than any workflow needs.
const workflowSize = 1 << 20

// about is what the settings of a repository say to everybody who can read it.
type about struct {
	Private bool `json:"private"`
	// Visibility is public, private, or internal: for everybody in an enterprise.
	Visibility    string `json:"visibility"`
	DefaultBranch string `json:"default_branch"`
}

func (h *Host) about(ctx context.Context, repository string) (about, error) {
	var about about
	err := h.Call(ctx, repository, http.MethodGet, "", nil, &about)
	return about, err
}

// Conditions implements producthost.Host, with what GitHub says now.
func (h *Host) Conditions(ctx context.Context, product string, clone *gitclone.Clone) (found producthost.Conditions, err error) {
	find := func(ability producthost.Ability, state producthost.State, why string) {
		found.Findings = append(found.Findings, producthost.Finding{Ability: ability, State: state, Why: why})
	}
	about, err := h.about(ctx, product)
	if err != nil {
		return found, err
	}
	found.Private = about.Private && about.Visibility != "internal"
	if err := h.rules(ctx, product, about.DefaultBranch, &found, find); err != nil {
		return found, err
	}
	if err := h.workflows(ctx, product, clone, find); err != nil {
		return found, err
	}

	find(producthost.Signed, producthost.Met, "") // Sign takes no other commit
	switch err := h.ReadsChecks(ctx, product); {
	case err == nil:
		find(producthost.Results, producthost.Met, "")
	case errors.Is(err, producthost.ErrNoChecks):
		find(producthost.Results, producthost.Missing, "")
	default:
		find(producthost.Results, producthost.Unseen, "")
	}
	if found.Private {
		find(producthost.Drafts, producthost.Unseen, "not checked: whether there can be drafts. In a private repository, GitHub has them only with a paid plan")
	} else {
		find(producthost.Drafts, producthost.Met, "")
	}
	return found, nil
}

type finds func(ability producthost.Ability, state producthost.State, why string)

// rules looks whether the app of tada cannot merge or push a tag (ADR-0025), and
// whether the other rules are there.
func (h *Host) rules(ctx context.Context, product, defaultBranch string, found *producthost.Conditions, find finds) error {
	products, err := protection.Products()
	if err != nil {
		return err
	}
	token, err := h.Token(ctx, product)
	if err != nil {
		return err
	}
	rules := protection.GitHub{API: h.Base, Token: token}
	var state protection.State
	i := slices.IndexFunc(products, func(p protection.Product) bool { return strings.EqualFold(p.Repository, product) })
	if i < 0 {
		const unknown = "it has no file in definitions/products, so tada does not know which checks main must have"
		find(producthost.RulesWhole, producthost.Unseen, unknown)
		if state.Enforced, err = rules.Enforced(ctx, product); err != nil {
			return err
		}
	} else {
		if state, err = rules.Check(ctx, products[i]); err != nil {
			return err
		}
		if len(state.Differences)+len(state.Exempt) == 0 {
			find(producthost.RulesWhole, producthost.Met, "")
		}
	}
	for _, d := range state.Differences {
		find(producthost.RulesWhole, producthost.Missing, "the rules at GitHub are not complete: "+d.What)
	}
	for _, name := range state.Exempt {
		find(producthost.RulesWhole, producthost.Missing, fmt.Sprintf("the app of tada has an exception from the ruleset %q", name))
	}
	for _, changed := range state.Changed {
		if changed.After(found.RulesChanged) {
			found.RulesChanged = changed
		}
	}

	says := func(held protection.Held, abilities ...producthost.Ability) {
		for _, ability := range abilities {
			find(ability, map[protection.Held]producthost.State{protection.Yes: producthost.Met, protection.No: producthost.Missing}[held], "")
		}
	}
	if defaultBranch != "main" { // the rules are for the default branch
		find(producthost.NoMerge, producthost.Missing, fmt.Sprintf("its default branch is %s and not main, and the rules are for the default branch", defaultBranch))
	}
	// A merge changes main too, so one rule stops both. A rule that only wants a pull
	// request does not stop a merge.
	says(state.Enforced.Main, producthost.NoMerge, producthost.NoPush)
	says(state.Enforced.Tags, producthost.NoTags)
	says(state.Enforced.UpToDate, producthost.UpToDate)
	says(state.Enforced.CodeOwner, producthost.OwnerFirst)
	return nil
}

// workflows looks at what the code of an agent could reach in GitHub Actions. A
// branch of tada has the workflows of main: they are protected paths, and the app
// has no right to push others.
func (h *Host) workflows(ctx context.Context, product string, clone *gitclone.Clone, find finds) error {
	fine := true
	obstacle := func(format string, args ...any) {
		fine = false
		find(producthost.Reach, producthost.Missing, fmt.Sprintf(format, args...))
	}
	remote, err := h.Remote(ctx, product, "main")
	if err != nil {
		return err
	}
	main, err := clone.Fetch(ctx, remote, "refs/sync/look")
	if err != nil {
		return err
	}
	files, err := clone.List(ctx, main)
	if err != nil {
		return err
	}
	for _, file := range files {
		if ext := path.Ext(file.Path); path.Dir(file.Path) != ".github/workflows" || ext != ".yml" && ext != ".yaml" {
			continue
		}
		content, err := clone.Content(ctx, file, workflowSize)
		if errors.Is(err, gitclone.ErrRefused) {
			obstacle("the workflow %s cannot be read: it is too large, or no normal file", file.Path)
			continue
		}
		if err != nil {
			return err
		}
		reach, err := environment.WorkflowReach([]byte(content), environment.Branches)
		if err != nil {
			obstacle("the workflow %s cannot be judged: %v", file.Path, err)
		}
		if len(reach) > 0 {
			obstacle("a branch or pull request of tada can start the workflow %s, which reaches: %s", file.Path, strings.Join(reach, ", "))
		}
	}
	if fine {
		find(producthost.Reach, producthost.Met, "")
	}
	return nil
}
