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
	obstacle := func(format string, args ...any) {
		found.Obstacles = append(found.Obstacles, fmt.Sprintf(format, args...))
	}
	about, err := h.about(ctx, product)
	if err != nil {
		return found, err
	}
	found.Private = about.Private && about.Visibility != "internal"
	if about.DefaultBranch != "main" { // the rules are for the default branch
		obstacle("its default branch is %s and not main", about.DefaultBranch)
	}

	if err := h.rules(ctx, product, &found, obstacle); err != nil {
		return found, err
	}
	return found, h.workflows(ctx, product, clone, obstacle)
}

// rules looks whether the app of tada cannot merge or push a tag (ADR-0025).
func (h *Host) rules(ctx context.Context, product string, found *producthost.Conditions, obstacle func(string, ...any)) error {
	products, err := protection.Products()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(products, func(p protection.Product) bool { return strings.EqualFold(p.Repository, product) })
	if i < 0 {
		obstacle("it has no file in definitions/products, so tada does not know which checks main must have")
		return nil
	}
	token, err := h.Token(ctx, product)
	if err != nil {
		return err
	}
	state, err := protection.GitHub{API: h.Base, Token: token}.Check(ctx, products[i])
	if err != nil {
		return err
	}
	for _, d := range state.Differences {
		obstacle("the rules at GitHub are not complete: %s", d.What)
	}
	for _, name := range state.Exempt {
		obstacle("the app of tada has an exception from the ruleset %q", name)
	}
	for _, changed := range state.Changed {
		if changed.After(found.RulesChanged) {
			found.RulesChanged = changed
		}
	}
	return nil
}

// workflows looks at what the code of an agent could reach in GitHub Actions. A
// branch of tada has the workflows of main: they are protected paths, and the app
// has no right to push others.
func (h *Host) workflows(ctx context.Context, product string, clone *gitclone.Clone, obstacle func(string, ...any)) error {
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
	return nil
}
