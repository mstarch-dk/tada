package runcreds

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"

	protectedpaths "tada/definitions/protected-paths"
)

// Forgejo is the staging layer, for the owner of the token.
type Forgejo struct {
	URL, Token string
}

var client = &http.Client{
	Timeout: 30 * time.Second,
	// A redirect would send the token to another address.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// apiError is an answer of Forgejo that is not a success.
type apiError struct {
	status int
	text   string
}

func (e apiError) Error() string { return e.text }

func isNotFound(err error) bool {
	var e apiError
	return errors.As(err, &e) && e.status == http.StatusNotFound
}

type object = map[string]any

// call uses the token, or the login if there is one.
func (f Forgejo) call(ctx context.Context, login *url.Userinfo, method, path string, body, answer any) error {
	var content bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&content).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, f.URL+"/api/v1"+path, &content)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if login != nil {
		password, _ := login.Password()
		req.SetBasicAuth(login.Username(), password)
	} else {
		req.Header.Set("Authorization", "token "+f.Token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	text, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		return apiError{resp.StatusCode, fmt.Sprintf("forgejo: %s %s: status %d: %.500s", method, path, resp.StatusCode, text)}
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(text, answer)
}

// user is the Forgejo user of a run. A run that waited for a person gets
// another one, with the next number: a token cannot be deleted without the
// password of its user, so the old one would work again in an unblocked user.
type user struct {
	run     uuid.UUID
	number  int
	blocked bool
}

// name has 40 characters at most, the limit of Forgejo, so the run id has no
// dashes and a run has at most 999 users.
func (u user) name() string { return fmt.Sprintf("run-%x-%d", u.run[:], u.number) }

var userName = regexp.MustCompile(`^run-([0-9a-f]{32})-([1-9][0-9]{0,2})$`)

// parseUser returns false for a name that this package did not make.
func parseUser(name string) (user, bool) {
	parts := userName.FindStringSubmatch(name)
	if parts == nil {
		return user{}, false
	}
	run, err := uuid.Parse(parts[1])
	if err != nil {
		return user{}, false
	}
	number, err := strconv.Atoi(parts[2])
	return user{run: run, number: number}, err == nil
}

// users returns the users of all runs, also the blocked ones.
func (f Forgejo) users(ctx context.Context) ([]user, error) {
	const limit = 50 // the most that Forgejo gives
	var found []user
	for page := 1; ; page++ {
		var answer []struct {
			Login         string
			ProhibitLogin bool `json:"prohibit_login"`
		}
		// The oldest first, so that a new user does not move the others.
		path := fmt.Sprintf("/admin/users?sort=oldest&limit=%d&page=%d", limit, page)
		if err := f.call(ctx, nil, http.MethodGet, path, nil, &answer); err != nil {
			return nil, err
		}
		for _, a := range answer {
			if u, ok := parseUser(a.Login); ok {
				u.blocked = a.ProhibitLogin
				found = append(found, u)
			}
		}
		if len(answer) < limit {
			return found, nil
		}
	}
}

// create makes the user and returns a token for one repository. Without push,
// both the user and the token can only read: a user who may read can still open a
// pull request with a push to refs/for/, and only the token refuses that.
func (f Forgejo) create(ctx context.Context, u user, repository string, push bool) (string, error) {
	right := "read"
	if push {
		right = "write"
	}
	// Used once, for the token, and then forgotten.
	login := url.UserPassword(u.name(), rand.Text())
	password, _ := login.Password()
	if err := f.call(ctx, nil, http.MethodPost, "/admin/users", object{
		"username": u.name(), "email": u.name() + "@runs.invalid", "password": password, "must_change_password": false,
		"restricted": true, "visibility": "private", // sees only what it is a collaborator of
	}, nil); err != nil {
		return "", err
	}
	if err := f.call(ctx, nil, http.MethodPatch, "/admin/users/"+u.name(), object{
		"max_repo_creation": 0, "allow_create_organization": false,
	}, nil); err != nil {
		return "", err
	}
	if err := f.call(ctx, nil, http.MethodPut, collaborator(u, repository), object{"permission": right}, nil); err != nil {
		return "", err
	}
	owner, name, err := split(repository)
	if err != nil {
		return "", err
	}
	var token struct{ SHA1 string }
	err = f.call(ctx, login, http.MethodPost, "/users/"+u.name()+"/tokens", object{
		"name": "run", "scopes": []string{right + ":repository"}, "repositories": []object{{"owner": owner, "name": name}},
	}, &token)
	if err == nil && token.SHA1 == "" {
		err = errors.New("forgejo: the answer has no token")
	}
	return token.SHA1, err
}

// branch makes a branch, unless it exists.
func (f Forgejo) branch(ctx context.Context, repository, branch, base string) error {
	path := "/repos/" + repository + "/branches"
	err := f.call(ctx, nil, http.MethodGet, path+"/"+url.PathEscape(branch), nil, nil)
	if isNotFound(err) {
		err = f.call(ctx, nil, http.MethodPost, path, object{"new_branch_name": branch, "old_ref_name": base}, nil)
	}
	return err
}

// open lets only this user push to the branch, and not change protected files.
// The branch must exist: Forgejo compares a new branch with nothing, so with
// the rule every protected file that exists would count as a change.
func (f Forgejo) open(ctx context.Context, u user, repository, branch string) error {
	_, name, err := split(repository)
	if err != nil {
		return err
	}
	path := "/repos/" + repository + "/branch_protections"
	rule := object{
		"rule_name": branch, "enable_push": true, "enable_push_whitelist": true, "push_whitelist_usernames": []string{u.name()},
		"enable_merge_whitelist": true, "protected_file_patterns": protectedpaths.Forgejo(name),
	}
	err = f.call(ctx, nil, http.MethodPatch, path+"/"+url.PathEscape(branch), rule, nil)
	if isNotFound(err) {
		err = f.call(ctx, nil, http.MethodPost, path, rule, nil)
	}
	return err
}

// close takes away the rule that open made.
func (f Forgejo) close(ctx context.Context, repository, branch string) error {
	err := f.call(ctx, nil, http.MethodDelete, "/repos/"+repository+"/branch_protections/"+url.PathEscape(branch), nil, nil)
	if isNotFound(err) {
		return nil
	}
	return err
}

// end takes everything from the user. It can be repeated. The access goes
// first, because blocking alone does not end a push that is under way, and
// because a user that is not blocked is what the clean-up looks for.
func (f Forgejo) end(ctx context.Context, u user, repository string) error {
	var access error
	if repository != "" {
		access = f.call(ctx, nil, http.MethodDelete, collaborator(u, repository), nil, nil)
		if isNotFound(access) {
			access = nil // the repository is gone
		}
	}
	return errors.Join(access, f.call(ctx, nil, http.MethodPatch, "/admin/users/"+u.name(), object{"prohibit_login": true}, nil))
}

// remove deletes the user with everything that belongs to it, such as a fork.
func (f Forgejo) remove(ctx context.Context, u user) error {
	err := f.call(ctx, nil, http.MethodDelete, "/admin/users/"+u.name()+"?purge=true", nil, nil)
	if isNotFound(err) {
		return nil
	}
	return err
}

func collaborator(u user, repository string) string {
	return "/repos/" + repository + "/collaborators/" + u.name()
}
