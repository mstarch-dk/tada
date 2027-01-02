// Package rest has the calls that GitHub and Forgejo answer in the same way:
// Forgejo took over the paths of GitHub for most of them. A provider embeds API
// and adds where its host differs.
package rest

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"tada/internal/gitclone"
	"tada/internal/producthost"
)

// API is such a host.
type API struct {
	Name string // what people call the host
	// Base is what comes before /repos in an address of the API. Git is what comes
	// before the name of a repository in an address for git.
	Base, Git string
	// Token gives the credential for one repository.
	Token func(ctx context.Context, repository string) (string, error)
}

// Title implements producthost.Host.
func (a API) Title() string { return a.Name }

// Address implements producthost.Host.
func (a API) Address() string { return a.Git }

// Call asks for a path below a repository.
func (a API) Call(ctx context.Context, repository, method, path string, body, answer any) error {
	token, err := a.Token(ctx, repository)
	if err != nil {
		return err
	}
	return Call(ctx, "token "+token, method, a.Base+"/repos/"+repository+path, body, answer)
}

// Client is for every call to a product host. Tests replace its transport.
var Client = &http.Client{
	Timeout: 30 * time.Second,
	// A redirect would send the token to another address.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Call sends a request with JSON. An answer that is not a success is a
// producthost.StatusError.
func Call(ctx context.Context, authorization, method, address string, body, answer any) error {
	var content bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&content).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, address, &content)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "tada")
	resp, err := Client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	text, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return &producthost.StatusError{Status: resp.StatusCode, Text: fmt.Sprintf("%s %s: status %d: %.500s", method, req.URL.Path, resp.StatusCode, text)}
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(text, answer)
}

// Check implements producthost.Host.
func (a API) Check(ctx context.Context, repository string) error {
	remote, err := a.Remote(ctx, repository, "main")
	if err != nil {
		return err
	}
	// What git asks first. The addresses of git are not those of the API.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, remote.URL+"/info/refs?service=git-upload-pack", nil)
	if err != nil {
		return err
	}
	req.SetBasicAuth(remote.User, remote.Token)
	req.Header.Set("User-Agent", "git/tada") // GitHub sends others to a page
	resp, err := Client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &producthost.StatusError{Status: resp.StatusCode, Text: fmt.Sprintf("git at %s: status %d", remote.URL, resp.StatusCode)}
	}
	return nil
}

// Remote implements producthost.Host.
func (a API) Remote(ctx context.Context, repository, branch string) (gitclone.Remote, error) {
	token, err := a.Token(ctx, repository)
	return gitclone.Remote{URL: a.Git + "/" + repository + ".git", Branch: branch, User: "x-access-token", Token: token}, err
}

// User is who wrote something, as the API says it.
type User struct {
	Login string `json:"login"`
	Type  string `json:"type"` // User or Bot; only GitHub has it
}

func (u User) neutral() producthost.User {
	return producthost.User{Login: u.Login, Bot: u.Type == "Bot" || strings.HasSuffix(u.Login, "[bot]")}
}

// Pull is a pull request, as the API says it.
type Pull struct {
	Number      int32      `json:"number"`
	State       string     `json:"state"` // open or closed
	Draft       bool       `json:"draft"`
	Merged      bool       `json:"merged"`
	MergedAt    *time.Time `json:"merged_at"`
	MergeCommit string     `json:"merge_commit_sha"`
	Body        string     `json:"body"`
	UpdatedAt   time.Time  `json:"updated_at"`
	User        User       `json:"user"`
	Head        struct {
		Ref  string `json:"ref"`
		SHA  string `json:"sha"`
		Repo struct {
			Name string `json:"full_name"`
		} `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

func (p Pull) neutral() producthost.Pull {
	return producthost.Pull{
		Number: p.Number, State: p.State, Draft: p.Draft, Merged: p.Merged, MergedAt: p.MergedAt, MergeCommit: p.MergeCommit,
		Body: p.Body, UpdatedAt: p.UpdatedAt, Author: p.User.neutral(), Branch: p.Head.Ref, Head: p.Head.SHA, Base: p.Base.Ref,
	}
}

// Pull implements producthost.Host.
func (a API) Pull(ctx context.Context, repository string, number int32) (producthost.Pull, error) {
	var pull Pull
	err := a.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d", number), nil, &pull)
	return pull.neutral(), err
}

// FindPull implements producthost.Host. The pull request is among the newest.
func (a API) FindPull(ctx context.Context, repository, branch string) (*producthost.Pull, error) {
	var pulls []Pull
	// GitHub reads per_page, and Forgejo limit.
	if err := a.Call(ctx, repository, http.MethodGet, "/pulls?state=all&per_page=50&limit=50", nil, &pulls); err != nil {
		return nil, err
	}
	for _, pull := range pulls {
		// A fork can have a branch with the same name.
		if pull.Head.Ref == branch && strings.EqualFold(pull.Head.Repo.Name, repository) {
			// The list does not say whether it was merged.
			full, err := a.Pull(ctx, repository, pull.Number)
			return &full, err
		}
	}
	return nil, nil
}

// Open opens a pull request with what the host calls its fields. Draft says
// that it has to become a draft, and the error is ErrNoDrafts if there can be none.
func (a API) Open(ctx context.Context, repository string, about map[string]any, draft bool) (producthost.Pull, error) {
	var pull Pull
	err := a.Call(ctx, repository, http.MethodPost, "/pulls", about, &pull)
	var status *producthost.StatusError
	if draft && errors.As(err, &status) && status.Status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(status.Text), "draft pull request") {
		return pull.neutral(), fmt.Errorf("%s %w", a.Name, producthost.ErrNoDrafts)
	}
	if err == nil && draft && !pull.Draft {
		// It must not look finished. Whoever called withdraws the change, and that
		// closes it.
		return pull.neutral(), fmt.Errorf("%s %w: it opened pull request %d as a normal one", a.Name, producthost.ErrNoDrafts, pull.Number)
	}
	return pull.neutral(), err
}

// ClosePull implements producthost.Host.
func (a API) ClosePull(ctx context.Context, repository string, pull producthost.Pull, why string) error {
	body := pull.Body
	if note := "**tada closed this pull request:** " + why; !strings.Contains(body, note) {
		body = strings.TrimSpace(body) + "\n\n" + note + "\n"
	}
	return a.Call(ctx, repository, http.MethodPatch, fmt.Sprintf("/pulls/%d", pull.Number), map[string]any{"state": "closed", "body": body}, nil)
}

// Merged is MergedPulls of producthost.Host, with the words of the host for the
// newest change first.
func (a API) Merged(ctx context.Context, repository string, since time.Time, pages int, sort string) ([]producthost.Pull, error) {
	var merged []producthost.Pull
	for page := 1; page <= pages; page++ {
		var pulls []Pull
		if err := a.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls?state=closed&%s&per_page=50&limit=50&page=%d", sort, page), nil, &pulls); err != nil {
			return nil, err
		}
		for _, pull := range pulls {
			if pull.UpdatedAt.Before(since) {
				return merged, nil
			}
			// The list of GitHub has no field merged, only the time.
			if pull.MergedAt != nil && pull.MergeCommit != "" && pull.Base.Ref == "main" {
				pull.Merged = true
				merged = append(merged, pull.neutral())
			}
		}
		if len(pulls) < 50 {
			return merged, nil
		}
	}
	return merged, fmt.Errorf("more than %d pull requests changed since %s", pages*50, since.Format(time.RFC3339))
}

// PullCommit is a commit of a pull request, as the API says it.
type PullCommit struct {
	SHA     string     `json:"sha"`
	Parents []struct{} `json:"parents"`
	Commit  struct {
		Message string `json:"message"`
		Author  struct {
			Date time.Time `json:"date"`
		} `json:"author"`
	} `json:"commit"`
}

// PullCommits implements producthost.Host. GitHub lists the oldest first and gives
// at most 250, and Forgejo lists the newest first.
func (a API) PullCommits(ctx context.Context, repository string, number int32) ([]producthost.PullCommit, error) {
	var all []producthost.PullCommit
	for page := 1; page <= 5; page++ {
		var commits []PullCommit
		if err := a.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d/commits?per_page=50&limit=50&page=%d", number, page), nil, &commits); err != nil {
			return nil, err
		}
		for _, c := range commits {
			all = append(all, producthost.PullCommit{Message: c.Commit.Message, Authored: c.Commit.Author.Date, Parents: len(c.Parents)})
		}
		if len(commits) < 50 {
			break
		}
	}
	return all, nil
}

var validLogin = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}(\[bot\])?$`)

// ValidLogin implements producthost.Host.
func (a API) ValidLogin(login string) bool { return validLogin.MatchString(login) }

// CanWrite implements producthost.Host.
func (a API) CanWrite(ctx context.Context, repository, login string) (bool, error) {
	if !a.ValidLogin(login) {
		return false, nil
	}
	var answer struct {
		Permission string `json:"permission"`
	}
	err := a.Call(ctx, repository, http.MethodGet, "/collaborators/"+login+"/permission", nil, &answer)
	var status *producthost.StatusError
	if errors.As(err, &status) && status.Status == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// GitHub says admin, write, read or none; Forgejo also owner.
	return answer.Permission == "admin" || answer.Permission == "write" || answer.Permission == "owner", nil
}

// PullMark implements producthost.Host.
func (a API) PullMark() string { return "#" }

// The button writes "Reverts <owner>/<repository>#<n>".
var reverts = regexp.MustCompile(`(?m)^Reverts ([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)?#([0-9]{1,9})[ \t]*$`)

// Reverts implements producthost.Host.
func (a API) Reverts(text, repository string) []int32 {
	var found []int32
	for _, match := range reverts.FindAllStringSubmatch(text, -1) {
		if match[1] != "" && !strings.EqualFold(match[1], repository) {
			continue // another repository
		}
		if n, err := strconv.ParseInt(match[2], 10, 32); err == nil {
			found = append(found, int32(n))
		}
	}
	return found
}

// mostPages of 50 of one kind are read. What comes after that has to wait for a person.
const mostPages = 20

// Pages reads a list to its end.
func Pages[T any](read func(page string, answer *[]T) error) (all []T, err error) {
	for page := 1; page <= mostPages; page++ {
		var some []T
		if err := read(fmt.Sprintf("?per_page=50&limit=50&page=%d", page), &some); err != nil {
			return nil, err
		}
		if all = append(all, some...); len(some) < 50 {
			break
		}
	}
	return all, nil
}

// Remark is a comment, a comment on a line or a review, as the API says it.
type Remark struct {
	ID          int64     `json:"id"`
	User        User      `json:"user"`
	Body        string    `json:"body"`
	State       string    `json:"state"`
	Path        string    `json:"path"`
	Line        int       `json:"line"`
	Original    int       `json:"original_line"`
	Position    int       `json:"position"` // the line, at Forgejo
	Hunk        string    `json:"diff_hunk"`
	CreatedAt   time.Time `json:"created_at"`
	SubmittedAt time.Time `json:"submitted_at"`
}

// Pending says that a review is not sent.
func (c Remark) Pending() bool { return strings.EqualFold(c.State, "PENDING") }

// Where says which line a comment is about, with that line as it was: a newer
// commit can have moved it.
func (c Remark) Where(line int) string {
	about := c.Path
	if line > 0 {
		about = fmt.Sprintf("%s:%d", about, line)
	}
	hunk := strings.Split(strings.TrimRight(c.Hunk, "\n"), "\n")
	if line := strings.TrimSpace(strings.TrimLeft(hunk[len(hunk)-1], "+- ")); line != "" {
		about += ", at the line: " + line
	}
	return producthost.Short(about, 900)
}

// Neutral returns the remarks that say something. Line gives the line of a comment
// on one.
func Neutral(kind string, from []Remark, line func(Remark) int, byProgram func(producthost.User) bool) []producthost.Remark {
	var all []producthost.Remark
	for _, c := range from {
		if strings.TrimSpace(c.Body) == "" || c.Pending() {
			continue
		}
		author := c.User.neutral()
		r := producthost.Remark{Kind: kind, ID: fmt.Sprint(c.ID), Author: author, ByProgram: byProgram(author), Text: c.Body, At: c.CreatedAt}
		if r.At.IsZero() {
			r.At = c.SubmittedAt
		}
		if kind == producthost.KindLine {
			r.About = c.Where(line(c))
		}
		all = append(all, r)
	}
	return all
}

// Comments returns the comments on a pull request as a whole.
func (a API) Comments(ctx context.Context, repository string, number int32) ([]Remark, error) {
	return Pages(func(page string, answer *[]Remark) error {
		return a.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/issues/%d/comments%s", number, page), nil, answer)
	})
}

// Reviews only reads. It is the one place in tada that has this address, and
// promotion.TestNothingMerges knows its line: with POST, it would approve.
func (a API) Reviews(ctx context.Context, repository string, number int32, rest string, answer any) error {
	return a.Call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d/reviews%s", number, rest), nil, answer)
}

// Write writes a comment, unless a program has written one with this mark.
func (a API) Write(ctx context.Context, repository string, number int32, mark, text string, byProgram func(producthost.User) bool) error {
	comments, err := a.Comments(ctx, repository, number)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(comments, func(c Remark) bool { return byProgram(c.User.neutral()) && strings.HasPrefix(c.Body, mark) }) {
		return nil
	}
	return a.Call(ctx, repository, http.MethodPost, fmt.Sprintf("/issues/%d/comments", number), map[string]any{"body": mark + "\n" + text}, nil)
}

// Statuses returns the results that parts of CI wrote on a commit.
func (a API) Statuses(ctx context.Context, repository, commit string) ([]producthost.Check, error) {
	var status struct {
		Statuses []struct {
			Context     string    `json:"context"`
			State       string    `json:"state"`
			Status      string    `json:"status"` // the state, at Forgejo
			Description string    `json:"description"`
			UpdatedAt   time.Time `json:"updated_at"`
		} `json:"statuses"`
	}
	if err := a.Call(ctx, repository, http.MethodGet, "/commits/"+commit+"/status?per_page=100", nil, &status); err != nil {
		return nil, err
	}
	var all []producthost.Check
	for _, s := range status.Statuses {
		state := cmp.Or(s.State, s.Status)
		all = append(all, producthost.Check{Name: s.Context, Ended: state != "pending", Failed: state == "failure" || state == "error", At: s.UpdatedAt, Text: s.Description})
	}
	return all, nil
}
