package protection

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	protectedpaths "tada/definitions/protected-paths"
)

// Bot is the user of tada's services on Forgejo.
const Bot = "tada-bot"

// Forgejo is staging, for the token of an administrator. Nobody else may read
// the rules.
type Forgejo struct {
	URL, Token string
	// Owner approves and merges definitions; see definitions.go.
	Owner string
}

func (f Forgejo) host() host { return host{f.URL + "/api/v1", f.Token} }

type branchRule struct {
	Name           string   `json:"rule_name"`
	Push           bool     `json:"enable_push"`
	PushList       bool     `json:"enable_push_whitelist"`
	Pushers        []string `json:"push_whitelist_usernames"`
	PushTeams      []string `json:"push_whitelist_teams"`
	PushKeys       bool     `json:"push_whitelist_deploy_keys"`
	MergeList      bool     `json:"enable_merge_whitelist"`
	Mergers        []string `json:"merge_whitelist_usernames"`
	MergeTeams     []string `json:"merge_whitelist_teams"`
	Protected      string   `json:"protected_file_patterns"`
	NeverProtected string   `json:"unprotected_file_patterns"`
}

type tagRule struct {
	Pattern string   `json:"name_pattern"`
	Users   []string `json:"whitelist_usernames"`
	Teams   []string `json:"whitelist_teams"`
}

const everything = "**" // the rule for all branches without one of their own

var (
	runBranch = regexp.MustCompile(`^run/[0-9a-f-]{36}$`)             // runcreds.Branch
	runUser   = regexp.MustCompile(`^run-[0-9a-f]{32}-[1-9]\d{0,2}$`) // runcreds
)

// Check compares the rules of a repository with ADR-0016 and with the list. It
// cannot see Forgejo's setting diff.renames, which no API shows: only
// dev/seed/protected-paths-test.sh does.
func (f Forgejo) Check(ctx context.Context, repository string) ([]Difference, error) {
	if hasDefinitions(repository) {
		return f.checkDefinitions(ctx, repository)
	}
	_, name, _ := strings.Cut(repository, "/")
	var found []Difference
	differs := func(format string, args ...any) {
		found = append(found, Difference{"forgejo", repository, fmt.Sprintf(format, args...)})
	}
	admins, err := f.admins(ctx)
	if err != nil {
		return nil, err
	}
	var rules []branchRule
	if err := f.host().call(ctx, http.MethodGet, "/repos/"+repository+"/branch_protections", nil, &rules); err != nil {
		return nil, err
	}
	// services says who else than tada-bot and administrators is on a list.
	services := func(what string, users, teams []string) {
		for _, user := range users {
			if user != Bot && !slices.Contains(admins, user) {
				differs("%s %s", user, what)
			}
		}
		for _, team := range teams {
			differs("the team %s %s", team, what)
		}
		if !slices.Contains(users, Bot) {
			differs("%s is not on the list of who %s", Bot, what)
		}
	}
	all := false
	for _, r := range rules {
		switch {
		case r.Name == everything:
			all = true
			if !r.Push || !r.PushList || !r.MergeList || r.PushKeys {
				differs("the rule %s does not limit who pushes and merges", r.Name)
			}
			services("can push to every branch", r.Pushers, r.PushTeams)
			services("can merge into every branch", r.Mergers, r.MergeTeams)
		case !runBranch.MatchString(r.Name):
			differs("there is a rule for %s, which wins over %s", r.Name, everything)
		case r.Push && !r.PushList || !r.MergeList || r.PushKeys || len(r.PushTeams)+len(r.MergeTeams)+len(r.Mergers) > 0 ||
			slices.ContainsFunc(r.Pushers, func(user string) bool { return !runUser.MatchString(user) }):
			differs("others than a run can write to %s", r.Name)
		case len(r.Pushers) > 0 && (r.Protected != protectedpaths.Forgejo(name) || r.NeverProtected != ""):
			// After a run, its user is gone from the rule, and nobody can push.
			differs("the protected files of %s are not those of the list", r.Name)
		}
	}
	if !all {
		differs("the rule %s for all branches is missing", everything)
	}

	var tags []tagRule
	if err := f.host().call(ctx, http.MethodGet, "/repos/"+repository+"/tag_protections", nil, &tags); err != nil {
		return nil, err
	}
	all = false
	for _, t := range tags {
		all = all || t.Pattern == "*"
		services("can push the tags "+t.Pattern, t.Users, t.Teams)
	}
	if !all {
		differs("the rule for all tags is missing")
	}

	var bot struct{ Permission string }
	if err := f.host().call(ctx, http.MethodGet, "/repos/"+repository+"/collaborators/"+Bot+"/permission", nil, &bot); err != nil {
		return nil, err
	}
	// Rights through a team count as read here, also when the team can write.
	if bot.Permission == "admin" || bot.Permission == "owner" {
		differs("%s has the right %q, so it can change these rules", Bot, bot.Permission)
	}
	return found, nil
}

// Repositories returns every repository on this Forgejo, of users and of
// organisations. Each needs the rules, also one that somebody made by hand.
func (f Forgejo) Repositories(ctx context.Context) ([]string, error) {
	const limit = 50
	var all []string
	for page := 1; ; page++ {
		var found struct {
			Data []struct {
				Name string `json:"full_name"`
			}
		}
		if err := f.host().call(ctx, http.MethodGet, fmt.Sprintf("/repos/search?private=true&limit=%d&page=%d", limit, page), nil, &found); err != nil {
			return nil, err
		}
		for _, r := range found.Data {
			all = append(all, r.Name)
		}
		if len(found.Data) < limit {
			return all, nil
		}
	}
}

// admins are the administrators of this Forgejo, whom no rule binds for long.
func (f Forgejo) admins(ctx context.Context) ([]string, error) {
	const limit = 50 // the most that Forgejo gives
	var admins []string
	for page := 1; ; page++ {
		var users []struct {
			Login string
			Admin bool `json:"is_admin"`
		}
		if err := f.host().call(ctx, http.MethodGet, fmt.Sprintf("/admin/users?sort=oldest&limit=%d&page=%d", limit, page), nil, &users); err != nil {
			return nil, err
		}
		for _, user := range users {
			if user.Admin {
				admins = append(admins, user.Login)
			}
		}
		if len(users) < limit {
			return admins, nil
		}
	}
}

// Apply makes the rule for all branches and the one for all tags. Rules of runs
// belong to internal/runcreds. A rule that should not be there stays, because
// only a person can say why it is there.
func (f Forgejo) Apply(ctx context.Context, repository string) error {
	if hasDefinitions(repository) {
		return f.applyDefinitions(ctx, repository)
	}
	branches := object{
		"rule_name": everything, "enable_push": true, "enable_push_whitelist": true, "push_whitelist_usernames": []string{Bot},
		"push_whitelist_teams": []string{}, "push_whitelist_deploy_keys": false,
		"enable_merge_whitelist": true, "merge_whitelist_usernames": []string{Bot}, "merge_whitelist_teams": []string{},
	}
	if err := f.setBranchRule(ctx, repository, branches); err != nil {
		return err
	}
	return f.setTagRule(ctx, repository, []string{Bot})
}

func (f Forgejo) setBranchRule(ctx context.Context, repository string, rule object) error {
	path := "/repos/" + repository + "/branch_protections"
	err := f.host().call(ctx, http.MethodPatch, path+"/"+url.PathEscape(rule["rule_name"].(string)), rule, nil)
	if isNotFound(err) {
		err = f.host().call(ctx, http.MethodPost, path, rule, nil)
	}
	return err
}

// setTagRule makes the rule for all tags.
func (f Forgejo) setTagRule(ctx context.Context, repository string, users []string) error {
	path := "/repos/" + repository + "/tag_protections"
	var tags []struct {
		tagRule
		ID int64 `json:"id"`
	}
	if err := f.host().call(ctx, http.MethodGet, path, nil, &tags); err != nil {
		return err
	}
	rule := object{"name_pattern": "*", "whitelist_usernames": users, "whitelist_teams": []string{}}
	for _, t := range tags {
		if strings.TrimSpace(t.Pattern) == "*" {
			return f.host().call(ctx, http.MethodPatch, fmt.Sprintf("%s/%d", path, t.ID), rule, nil)
		}
	}
	return f.host().call(ctx, http.MethodPost, path, rule, nil)
}
