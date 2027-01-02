// Package github is the provider for GitHub. tada works there as a private app
// (ADR-0025).
package github

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"tada/internal/gitclone"
	"tada/internal/producthost"
	"tada/internal/producthost/rest"
)

// Provider is GitHub.
var Provider = producthost.Provider{Name: "github", Words: []string{"github"}}

// Host is GitHub, for one credential.
type Host struct {
	rest.API
	tokens Tokens
}

var (
	_ producthost.Host   = &Host{}
	_ producthost.Signer = &Host{}
)

// New returns the host. API is https://api.github.com, and git https://github.com.
func New(api, git string, tokens Tokens) *Host {
	return &Host{rest.API{Name: "GitHub", Base: api, Git: git, Token: tokens.Token}, tokens}
}

// Ready implements producthost.Host.
func (h *Host) Ready(ctx context.Context) error {
	if app, ok := h.tokens.(*App); ok {
		return app.Check(ctx)
	}
	return nil
}

// OpenPull implements producthost.Host. There are no drafts in a private repository
// of an account without a paid plan.
func (h *Host) OpenPull(ctx context.Context, repository, branch, title, body string, draft bool) (producthost.Pull, error) {
	about := map[string]any{"title": title, "body": body, "head": branch, "base": "main"}
	if draft {
		about["draft"] = true
	}
	return h.Open(ctx, repository, about, draft)
}

// PullAddress implements producthost.Host.
func (h *Host) PullAddress(repository string, number int32) string {
	return fmt.Sprintf("%s/%s/pull/%d", h.Git, repository, number)
}

// MergedPulls implements producthost.Host.
func (h *Host) MergedPulls(ctx context.Context, repository string, since time.Time, pages int) ([]producthost.Pull, error) {
	return h.Merged(ctx, repository, since, pages, "sort=updated&direction=desc")
}

// byProgram: GitHub marks its bots, and tada is one.
func byProgram(who producthost.User) bool { return who.Bot }

// Remarks implements producthost.Host.
func (h *Host) Remarks(ctx context.Context, repository string, pull producthost.Pull) ([]producthost.Remark, error) {
	line := func(c rest.Remark) int { return cmp.Or(c.Line, c.Original) }
	comments, err := h.Comments(ctx, repository, pull.Number)
	if err != nil {
		return nil, err
	}
	all := rest.Neutral(producthost.KindComment, comments, line, byProgram)
	reviews, err := rest.Pages(func(page string, answer *[]rest.Remark) error {
		return h.Reviews(ctx, repository, pull.Number, page, answer)
	})
	if err != nil {
		return nil, err
	}
	all = append(all, rest.Neutral(producthost.KindReview, reviews, line, byProgram)...)
	lines, err := rest.Pages(func(page string, answer *[]rest.Remark) error {
		return h.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d/comments%s", pull.Number, page), nil, answer)
	})
	return append(all, rest.Neutral(producthost.KindLine, lines, line, byProgram)...), err
}

// Comment implements producthost.Host.
func (h *Host) Comment(ctx context.Context, repository string, pull producthost.Pull, mark, text string) error {
	return h.Write(ctx, repository, pull.Number, mark, text, byProgram)
}

type apiCommit struct {
	SHA  string `json:"sha"`
	Tree struct {
		SHA string `json:"sha"`
	} `json:"tree"`
	Verification struct {
		Verified bool   `json:"verified"`
		Reason   string `json:"reason"`
	} `json:"verification"`
}

// Sign implements producthost.Signer.
func (h *Host) Sign(ctx context.Context, repository string, commit gitclone.Commit) (string, error) {
	var made apiCommit
	// Without an author: only then does GitHub sign it.
	if err := h.Call(ctx, repository, http.MethodPost, "/git/commits",
		map[string]any{"message": commit.Message, "tree": commit.Tree, "parents": commit.Parents}, &made); err != nil {
		return "", err
	}
	if made.Tree.SHA != commit.Tree || !made.Verification.Verified {
		return "", fmt.Errorf("GitHub made a commit with the tree %s, verified %t (%s)", made.Tree.SHA, made.Verification.Verified, made.Verification.Reason)
	}
	return made.SHA, nil
}

// SetBranch implements producthost.Signer.
func (h *Host) SetBranch(ctx context.Context, repository, branch, commit string) error {
	return h.Call(ctx, repository, http.MethodPatch, "/git/refs/heads/"+branch, map[string]any{"sha": commit, "force": true}, nil)
}

// MoveBranch implements producthost.Signer.
func (h *Host) MoveBranch(ctx context.Context, repository, branch, commit string) error {
	err := h.Call(ctx, repository, http.MethodPatch, "/git/refs/heads/"+branch, map[string]any{"sha": commit, "force": false}, nil)
	var status *producthost.StatusError
	if errors.As(err, &status) && status.Status == http.StatusUnprocessableEntity && strings.Contains(status.Text, "fast forward") {
		return fmt.Errorf("%w: %s", gitclone.ErrMoved, branch)
	}
	return err
}
