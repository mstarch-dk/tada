// Package forgejo is the provider for Forgejo. So far only its stand-in for GitHub
// gets changes, in tests and on a machine for development: on a real one, tada cannot
// see all of the hard minimum (docs/research/product-hosts-forgejo-trial.md).
package forgejo

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"tada/internal/gitclone"
	"tada/internal/producthost"
	"tada/internal/producthost/rest"
)

// Provider is Forgejo. Its name is not forbidden in the core: staging is a Forgejo.
var Provider = producthost.Provider{Name: "forgejo", Words: []string{"standin", "stand-in"}}

// Host is a Forgejo, for one account.
type Host struct {
	rest.API
	standIn bool
}

var _ producthost.Host = &Host{}

// New returns the host. API ends with /api/v1, and the token is that of an account.
func New(api, git, token string) *Host {
	return &Host{API: rest.API{Name: "Forgejo", Base: api, Git: git, Token: func(context.Context, string) (string, error) { return token, nil }}}
}

// StandIn returns a Forgejo that plays GitHub in development and in tests. It has no
// product, so the hard minimum does not count there. Nobody can choose it in the file
// of the product hosts, and it must have a local address: producthosts.open.
func StandIn(api, git, token string) *Host {
	h := New(api, git, token)
	h.standIn = true
	return h
}

// Ready implements producthost.Host. Check says whether the token works.
func (h *Host) Ready(context.Context) error { return nil }

// Conditions implements producthost.Host, with what the account of tada can see
// itself. The rules for tags, an up-to-date branch, protected files and CI are not
// among it, so tada delivers nothing to a real Forgejo yet: that needs the second
// credential of 68.5 [Forgejo provider].
func (h *Host) Conditions(ctx context.Context, repository string, _ *gitclone.Clone) (found producthost.Conditions, err error) {
	find := func(ability producthost.Ability, met bool, why string) {
		state := producthost.Missing
		if met {
			state = producthost.Met
		}
		found.Findings = append(found.Findings, producthost.Finding{Ability: ability, State: state, Why: why})
	}
	find(producthost.Results, false, "tada sees that a check failed, and not why: Forgejo gives no log")
	find(producthost.Signed, false, "")
	find(producthost.Drafts, true, "")
	if h.standIn {
		found.NoProduct = "the product is on a stand-in for GitHub, which has no rules that hold back tada"
		return found, nil
	}

	var about struct {
		Private     bool `json:"private"`
		Permissions *struct {
			Admin bool `json:"admin"`
		} `json:"permissions"`
	}
	if err := h.Call(ctx, repository, http.MethodGet, "", nil, &about); err != nil {
		return found, err
	}
	found.Private = about.Private
	var main struct {
		Push  *bool `json:"user_can_push"`
		Merge *bool `json:"user_can_merge"`
	}
	if err := h.Call(ctx, repository, http.MethodGet, "/branches/main", nil, &main); err != nil {
		return found, err
	}
	if about.Permissions != nil && main.Push != nil { // otherwise nobody has seen it
		find(producthost.NoPush, !*main.Push, "")
	}
	if about.Permissions != nil && main.Merge != nil {
		find(producthost.NoMerge, !*main.Merge, "")
	}
	if about.Permissions != nil && about.Permissions.Admin {
		for _, ability := range []producthost.Ability{producthost.NoMerge, producthost.NoPush, producthost.NoTags} {
			find(ability, false, "the account of tada is an administrator of the repository, so it can change every rule")
		}
	}
	return found, nil
}

// OpenPull implements producthost.Host. Forgejo knows a draft by its title.
func (h *Host) OpenPull(ctx context.Context, repository, branch, title, body string, draft bool) (producthost.Pull, error) {
	if draft {
		title = "WIP: " + title
	}
	return h.Open(ctx, repository, map[string]any{"title": title, "body": body, "head": branch, "base": "main"}, draft)
}

// PullAddress implements producthost.Host.
func (h *Host) PullAddress(repository string, number int32) string {
	return fmt.Sprintf("%s/%s/pulls/%d", h.Git, repository, number)
}

// MergedPulls implements producthost.Host.
func (h *Host) MergedPulls(ctx context.Context, repository string, since time.Time, pages int) ([]producthost.Pull, error) {
	return h.Merged(ctx, repository, since, pages, "sort=recentupdate")
}

// byProgram: Forgejo does not mark bots, so tada is who opened the pull request.
func byProgram(pull producthost.Pull) func(producthost.User) bool {
	return func(who producthost.User) bool { return who.Bot || strings.EqualFold(who.Login, pull.Author.Login) }
}

// Remarks implements producthost.Host. Forgejo has the comments on lines only below
// their reviews.
func (h *Host) Remarks(ctx context.Context, repository string, pull producthost.Pull) ([]producthost.Remark, error) {
	line, program := func(c rest.Remark) int { return c.Position }, byProgram(pull)
	comments, err := h.Comments(ctx, repository, pull.Number)
	if err != nil {
		return nil, err
	}
	all := rest.Neutral(producthost.KindComment, comments, line, program)
	reviews, err := rest.Pages(func(page string, answer *[]rest.Remark) error {
		return h.Reviews(ctx, repository, pull.Number, page, answer)
	})
	if err != nil {
		return nil, err
	}
	all = append(all, rest.Neutral(producthost.KindReview, reviews, line, program)...)
	for _, review := range reviews {
		var lines []rest.Remark
		if err := h.Reviews(ctx, repository, pull.Number, fmt.Sprintf("/%d/comments", review.ID), &lines); err != nil {
			return nil, err
		}
		if !review.Pending() {
			all = append(all, rest.Neutral(producthost.KindLine, lines, line, program)...)
		}
	}
	return all, nil
}

// Comment implements producthost.Host.
func (h *Host) Comment(ctx context.Context, repository string, pull producthost.Pull, mark, text string) error {
	return h.Write(ctx, repository, pull.Number, mark, text, byProgram(pull))
}

// ReadsChecks implements producthost.Host.
func (h *Host) ReadsChecks(context.Context, string) error { return nil }

// Checks implements producthost.Host. Forgejo Actions writes a status for each job.
func (h *Host) Checks(ctx context.Context, repository, commit string) ([]producthost.Check, error) {
	return h.Statuses(ctx, repository, commit)
}

// Why implements producthost.Host. The API has no log.
func (h *Host) Why(_ context.Context, _ string, check producthost.Check) string {
	return producthost.Short(check.Text, 2000)
}
