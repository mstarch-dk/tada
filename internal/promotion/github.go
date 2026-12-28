package promotion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"tada/internal/gitclone"
)

// GitHub is the host of the products, or the Forgejo that stands in for it.
// Forgejo answers the same paths for pull requests.
type GitHub struct {
	// API is https://api.github.com, or <address>/api/v1 of a Forgejo. Git is
	// what comes before the name of a repository in an address for git.
	API, Git string
	Tokens   Tokens
}

// Tokens gives the credential for one repository.
type Tokens interface {
	Token(ctx context.Context, repository string) (string, error)
	// Signs says that GitHub signs commits that are made with this credential
	// through its API. The rules of ADR-0025 demand signed commits on main.
	Signs() bool
	// Reader gives a credential that can read what CI says about a commit, and do
	// nothing else. ErrNoChecks: it was never given that right.
	Reader(ctx context.Context, repository string) (string, error)
}

// Fixed is a token that somebody made by hand. Only for the stand-in.
type Fixed string

// Token implements Tokens.
func (f Fixed) Token(context.Context, string) (string, error) { return string(f), nil }

// Signs implements Tokens.
func (Fixed) Signs() bool { return false }

// Reader implements Tokens.
func (f Fixed) Reader(context.Context, string) (string, error) { return string(f), nil }

// App is a GitHub App (ADR-0025). Its key makes tokens that end after an hour,
// each for one repository and with only the rights that a promotion needs.
type App struct {
	API          string
	ID           string // the client id, or the number of the app
	Installation string // number
	// Key returns the private key in PEM. It is called for each token, so a new
	// key needs no restart.
	Key func() ([]byte, error)

	mu     sync.Mutex
	tokens map[string]appToken
	// refused says when GitHub last refused a token for CI, by repository.
	refused map[string]time.Time
}

type appToken struct {
	Token   string    `json:"token"`
	Expires time.Time `json:"expires_at"`
}

// permissions of a token. Not workflows and not administration, also if the app
// has more by mistake.
var permissions = map[string]string{"contents": "write", "pull_requests": "write"}

// readChecks are the permissions of the token that reads CI. It is another one, so
// that promotions go on where nobody has given the app these rights yet: GitHub
// refuses a token as a whole if one of its permissions is missing.
var readChecks = map[string]string{"checks": "read", "actions": "read", "statuses": "read"}

// ErrNoChecks: the app may not read what CI says, so tada answers only comments.
var ErrNoChecks = errors.New("the GitHub App may not read checks: it needs Checks, Actions and Commit statuses, each to read")

// Signs implements Tokens.
func (a *App) Signs() bool { return true }

// Token implements Tokens.
func (a *App) Token(ctx context.Context, repository string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.token(ctx, repository, repository, permissions)
}

// Reader implements Tokens. After a refusal, it asks again in ten minutes.
func (a *App) Reader(ctx context.Context, repository string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Since(a.refused[repository]) < 10*time.Minute {
		return "", ErrNoChecks
	}
	token, err := a.token(ctx, repository, "checks of "+repository, readChecks)
	var status *StatusError
	if errors.As(err, &status) && (status.Status == http.StatusUnprocessableEntity || status.Status == http.StatusForbidden) {
		if a.refused == nil {
			a.refused = map[string]time.Time{}
		}
		a.refused[repository] = time.Now()
		return "", ErrNoChecks
	}
	return token, err
}

// token returns the one that is known by this key, or a new one.
func (a *App) token(ctx context.Context, repository, key string, permissions map[string]string) (string, error) {
	if known := a.tokens[key]; time.Until(known.Expires) > 10*time.Minute {
		return known.Token, nil
	}
	signed, err := a.sign()
	if err != nil {
		return "", err
	}
	_, name, _ := strings.Cut(repository, "/")
	var answer appToken
	if err := call(ctx, "Bearer "+signed, http.MethodPost, a.API+"/app/installations/"+a.Installation+"/access_tokens",
		map[string]any{"repositories": []string{name}, "permissions": permissions}, &answer); err != nil {
		return "", err
	}
	if answer.Token == "" {
		return "", errors.New("GitHub gave no token")
	}
	if a.tokens == nil {
		a.tokens = map[string]appToken{}
	}
	a.tokens[key] = answer
	return answer.Token, nil
}

// sign makes the short proof that the app is the owner of its key.
func (a *App) sign() (string, error) {
	pem, err := a.Key()
	if err != nil {
		return "", err
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	if err != nil {
		return "", errors.New("the key of the GitHub App cannot be read") // without a part of it
	}
	now := time.Now()
	return jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer: a.ID, IssuedAt: jwt.NewNumericDate(now.Add(-time.Minute)), ExpiresAt: jwt.NewNumericDate(now.Add(9 * time.Minute)),
	}).SignedString(key)
}

// Check says why the app cannot work now: GitHub does not answer, refuses the
// key, or the installation is suspended.
func (a *App) Check(ctx context.Context) error {
	signed, err := a.sign()
	if err != nil {
		return err
	}
	var installation struct {
		SuspendedAt *time.Time `json:"suspended_at"`
	}
	if err := call(ctx, "Bearer "+signed, http.MethodGet, a.API+"/app/installations/"+a.Installation, nil, &installation); err != nil {
		return err
	}
	if installation.SuspendedAt != nil {
		return fmt.Errorf("the installation of the app is suspended since %s", installation.SuspendedAt.Format(time.RFC3339))
	}
	return nil
}

// Check says why tada cannot work on this repository now: it gets no token for
// it, or git does not answer. It changes nothing.
func (g GitHub) Check(ctx context.Context, repository string) error {
	remote, err := g.Remote(ctx, repository, "main")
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
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &StatusError{resp.StatusCode, fmt.Sprintf("git at %s: status %d", remote.URL, resp.StatusCode)}
	}
	return nil
}

// Remote is a branch of a product, with the credential in it.
func (g GitHub) Remote(ctx context.Context, repository, branch string) (gitclone.Remote, error) {
	token, err := g.Tokens.Token(ctx, repository)
	return gitclone.Remote{URL: g.Git + "/" + repository + ".git", Branch: branch, User: "x-access-token", Token: token}, err
}

// About is what the settings of a repository say to everybody who can read it.
type About struct {
	Private bool `json:"private"`
	// Visibility is public, private, or internal: for everybody in an enterprise.
	Visibility    string `json:"visibility"`
	DefaultBranch string `json:"default_branch"`
}

// About returns what GitHub says about a repository.
func (g GitHub) About(ctx context.Context, repository string) (About, error) {
	var about About
	err := g.call(ctx, repository, http.MethodGet, "", nil, &about)
	return about, err
}

// User is who wrote something.
type User struct {
	Login string `json:"login"`
	Type  string `json:"type"` // User or Bot, and empty at the stand-in
}

// Pull is a pull request.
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

// Pull returns one pull request.
func (g GitHub) Pull(ctx context.Context, repository string, number int32) (Pull, error) {
	var pull Pull
	err := g.call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d", number), nil, &pull)
	return pull, err
}

// FindPull returns the newest pull request from a branch, or nil. It is for a
// service that stopped before it stored the number, so the pull request is
// among the newest.
func (g GitHub) FindPull(ctx context.Context, repository, branch string) (*Pull, error) {
	var pulls []Pull
	// GitHub reads per_page, and Forgejo limit.
	if err := g.call(ctx, repository, http.MethodGet, "/pulls?state=all&per_page=50&limit=50", nil, &pulls); err != nil {
		return nil, err
	}
	for _, pull := range pulls {
		// A fork can have a branch with the same name.
		if pull.Head.Ref == branch && strings.EqualFold(pull.Head.Repo.Name, repository) {
			// The list does not say whether it was merged.
			full, err := g.Pull(ctx, repository, pull.Number)
			return &full, err
		}
	}
	return nil, nil
}

// errNoDrafts means that GitHub has no drafts in this repository, such as in a
// private one of an account without a paid plan.
var errNoDrafts = errors.New("GitHub does not allow drafts in this repository")

// OpenPull opens a pull request to main, or a draft of one. If there can be no
// draft, it opens nothing.
func (g GitHub) OpenPull(ctx context.Context, repository, branch, title, body string, draft bool) (Pull, error) {
	about := map[string]any{"title": title, "body": body, "head": branch, "base": "main"}
	if draft {
		if about["draft"] = true; g.standIn() { // which knows a draft by its title
			about["title"] = "WIP: " + title
		}
	}
	var pull Pull
	err := g.call(ctx, repository, http.MethodPost, "/pulls", about, &pull)
	var status *StatusError
	if draft && errors.As(err, &status) && status.Status == http.StatusUnprocessableEntity && strings.Contains(strings.ToLower(status.text), "draft pull request") {
		return pull, errNoDrafts
	}
	if err == nil && draft && !pull.Draft {
		// It must not look finished. Whoever called withdraws the change, and that
		// closes it.
		return pull, fmt.Errorf("%w: it opened pull request %d as a normal one", errNoDrafts, pull.Number)
	}
	return pull, err
}

// ClosePull closes a pull request and says why in its text.
func (g GitHub) ClosePull(ctx context.Context, repository string, pull Pull, why string) error {
	body := pull.Body
	if note := "**tada closed this pull request:** " + why; !strings.Contains(body, note) {
		body = strings.TrimSpace(body) + "\n\n" + note + "\n"
	}
	return g.call(ctx, repository, http.MethodPatch, fmt.Sprintf("/pulls/%d", pull.Number), map[string]any{"state": "closed", "body": body}, nil)
}

// standIn says that the API is that of a Forgejo, which sorts by other words.
func (g GitHub) standIn() bool { return strings.HasSuffix(g.API, "/api/v1") }

// PullAddress is where a person sees a pull request.
func (g GitHub) PullAddress(repository string, number int32) string {
	kind := "pull"
	if g.standIn() {
		kind = "pulls"
	}
	return fmt.Sprintf("%s/%s/%s/%d", g.Git, repository, kind, number)
}

// MergedPulls returns the pull requests to main that were merged and changed
// after since, newest first. It reads at most pages of 50.
func (g GitHub) MergedPulls(ctx context.Context, repository string, since time.Time, pages int) ([]Pull, error) {
	sort := "sort=updated&direction=desc"
	if g.standIn() {
		sort = "sort=recentupdate"
	}
	var merged []Pull
	for page := 1; page <= pages; page++ {
		var pulls []Pull
		if err := g.call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls?state=closed&%s&per_page=50&limit=50&page=%d", sort, page), nil, &pulls); err != nil {
			return nil, err
		}
		for _, pull := range pulls {
			if pull.UpdatedAt.Before(since) {
				return merged, nil
			}
			// The list of GitHub has no field merged, only the time.
			if pull.MergedAt != nil && pull.MergeCommit != "" && pull.Base.Ref == "main" {
				pull.Merged = true
				merged = append(merged, pull)
			}
		}
		if len(pulls) < 50 {
			return merged, nil
		}
	}
	return merged, fmt.Errorf("more than %d pull requests changed since %s", pages*50, since.Format(time.RFC3339))
}

// PullCommit is a commit of a pull request, as it was before the merge.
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

// PullCommits returns the commits of a pull request, the oldest first. GitHub
// gives at most 250.
func (g GitHub) PullCommits(ctx context.Context, repository string, number int32) ([]PullCommit, error) {
	var all []PullCommit
	for page := 1; page <= 5; page++ {
		var commits []PullCommit
		if err := g.call(ctx, repository, http.MethodGet, fmt.Sprintf("/pulls/%d/commits?per_page=50&limit=50&page=%d", number, page), nil, &commits); err != nil {
			return nil, err
		}
		all = append(all, commits...)
		if len(commits) < 50 {
			break
		}
	}
	return all, nil
}

// CanWrite says whether a person may push to the repository now.
func (g GitHub) CanWrite(ctx context.Context, repository, login string) (bool, error) {
	if !validLogin.MatchString(login) {
		return false, nil
	}
	var answer struct {
		Permission string `json:"permission"`
	}
	err := g.call(ctx, repository, http.MethodGet, "/collaborators/"+login+"/permission", nil, &answer)
	var status *StatusError
	if errors.As(err, &status) && status.Status == http.StatusNotFound {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// GitHub says admin, write, read or none; Forgejo also owner.
	return answer.Permission == "admin" || answer.Permission == "write" || answer.Permission == "owner", nil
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

// Sign lets GitHub make a commit like this one, which it signs. The tree must be
// at GitHub already.
func (g GitHub) Sign(ctx context.Context, repository string, commit gitclone.Commit) (string, error) {
	var made apiCommit
	// Without an author: only then does GitHub sign it.
	if err := g.call(ctx, repository, http.MethodPost, "/git/commits",
		map[string]any{"message": commit.Message, "tree": commit.Tree, "parents": commit.Parents}, &made); err != nil {
		return "", err
	}
	if made.Tree.SHA != commit.Tree || !made.Verification.Verified {
		return "", fmt.Errorf("GitHub made a commit with the tree %s, verified %t (%s)", made.Tree.SHA, made.Verification.Verified, made.Verification.Reason)
	}
	return made.SHA, nil
}

// SetBranch makes a branch point to a commit that GitHub has, whatever it had
// before. Only before the pull request is open: afterwards, people push there too.
func (g GitHub) SetBranch(ctx context.Context, repository, branch, commit string) error {
	return g.call(ctx, repository, http.MethodPatch, "/git/refs/heads/"+branch, map[string]any{"sha": commit, "force": true}, nil)
}

// MoveBranch puts a commit that GitHub has on top of a branch. It never forces: if
// somebody pushed meanwhile, the error is gitclone.ErrMoved.
func (g GitHub) MoveBranch(ctx context.Context, repository, branch, commit string) error {
	err := g.call(ctx, repository, http.MethodPatch, "/git/refs/heads/"+branch, map[string]any{"sha": commit, "force": false}, nil)
	var status *StatusError
	if errors.As(err, &status) && status.Status == http.StatusUnprocessableEntity && strings.Contains(status.text, "fast forward") {
		return fmt.Errorf("%w: %s", gitclone.ErrMoved, branch)
	}
	return err
}

func (g GitHub) call(ctx context.Context, repository, method, path string, body, answer any) error {
	token, err := g.Tokens.Token(ctx, repository)
	if err != nil {
		return err
	}
	return call(ctx, "token "+token, method, g.API+"/repos/"+repository+path, body, answer)
}

var client = &http.Client{
	Timeout: 30 * time.Second,
	// A redirect would send the token to another address.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// StatusError is an answer that is not a success.
type StatusError struct {
	Status int
	text   string
}

func (e *StatusError) Error() string { return e.text }

func call(ctx context.Context, authorization, method, address string, body, answer any) error {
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
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	text, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return &StatusError{resp.StatusCode, fmt.Sprintf("%s %s: status %d: %.500s", method, req.URL.Path, resp.StatusCode, text)}
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(text, answer)
}
