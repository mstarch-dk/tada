package protection

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"slices"
)

// DefinitionsRepository is the name of the repository with the definitions
// (ADR-0016, ADR-0036). It has other rules than the repositories of products:
// tada's services only read it.
const DefinitionsRepository = "platform-config"

func hasDefinitions(repository string) bool { return path.Base(repository) == DefinitionsRepository }

// mainRule is what the rule of main adds to a branchRule.
type mainRule struct {
	branchRule
	Approvals      int      `json:"required_approvals"`
	ApproverList   bool     `json:"enable_approvals_whitelist"`
	Approvers      []string `json:"approvals_whitelist_username"`
	ApproverTeams  []string `json:"approvals_whitelist_teams"`
	BlockRejected  bool     `json:"block_on_rejected_reviews"`
	DismissStale   bool     `json:"dismiss_stale_approvals"`
	SignedCommits  bool     `json:"require_signed_commits"`
	IgnoreOutdated bool     `json:"ignore_stale_approvals"`
}

// checkDefinitions is Check for the repository with the definitions.
func (f Forgejo) checkDefinitions(ctx context.Context, repository string) ([]Difference, error) {
	var found []Difference
	differs := func(format string, args ...any) {
		found = append(found, Difference{"forgejo", repository, fmt.Sprintf(format, args...)})
	}
	if f.Owner == "" {
		differs("FORGEJO_OWNER is not set, so nobody knows who may approve definitions")
		return found, nil
	}
	// only says who else than the owner is on a list.
	only := func(what string, users, teams []string) {
		for _, user := range users {
			if user != f.Owner {
				differs("%s %s", user, what)
			}
		}
		for _, team := range teams {
			differs("the team %s %s", team, what)
		}
	}
	var rules []mainRule
	if err := f.host().call(ctx, http.MethodGet, "/repos/"+repository+"/branch_protections", nil, &rules); err != nil {
		return nil, err
	}
	all, main := false, false
	for _, r := range rules {
		switch r.Name {
		case everything:
			all = true
			if r.Push && !r.PushList || !r.MergeList || r.PushKeys {
				differs("the rule %s does not limit who pushes and merges", r.Name)
			}
			only("can push to every branch", r.Pushers, r.PushTeams)
			only("can merge into every branch", r.Mergers, r.MergeTeams)
		case "main":
			main = true
			if r.Push {
				differs("somebody can push to main without a pull request")
			}
			if !r.MergeList {
				differs("the rule main does not limit who merges")
			}
			only("can merge into main", r.Mergers, r.MergeTeams)
			if r.Approvals < 1 || !r.ApproverList || !r.BlockRejected || !r.DismissStale || r.IgnoreOutdated {
				differs("main does not need an approval of the last state")
			}
			only("can approve", r.Approvers, r.ApproverTeams)
			if !r.SignedCommits {
				differs("main accepts commits without a signature")
			}
			if r.NeverProtected != "" {
				differs("the rule main has files that everybody may push")
			}
		default:
			differs("there is a rule for %s, which wins over %s", r.Name, everything)
		}
	}
	if !all {
		differs("the rule %s for all branches is missing", everything)
	}
	if !main {
		differs("the rule main is missing")
	}
	var tags []tagRule
	if err := f.host().call(ctx, http.MethodGet, "/repos/"+repository+"/tag_protections", nil, &tags); err != nil {
		return nil, err
	}
	for _, t := range tags {
		only("can push the tags "+t.Pattern, t.Users, t.Teams)
	}
	if !slices.ContainsFunc(tags, func(t tagRule) bool { return t.Pattern == "*" }) {
		differs("the rule for all tags is missing")
	}
	var bot struct{ Permission string }
	if err := f.host().call(ctx, http.MethodGet, "/repos/"+repository+"/collaborators/"+Bot+"/permission", nil, &bot); err != nil {
		return nil, err
	}
	if bot.Permission != "read" && bot.Permission != "none" {
		differs("%s has the right %q, and needs only to read", Bot, bot.Permission)
	}
	return found, nil
}

// applyDefinitions is Apply for the repository with the definitions, and lets
// tada-bot read it.
func (f Forgejo) applyDefinitions(ctx context.Context, repository string) error {
	if f.Owner == "" {
		return fmt.Errorf("FORGEJO_OWNER is not set")
	}
	owner, nobody := []string{f.Owner}, []string{}
	for _, rule := range []object{
		{
			"rule_name": everything, "enable_push": true, "enable_push_whitelist": true, "push_whitelist_usernames": owner,
			"push_whitelist_teams": nobody, "push_whitelist_deploy_keys": false,
			"enable_merge_whitelist": true, "merge_whitelist_usernames": owner, "merge_whitelist_teams": nobody,
		},
		{
			"rule_name": "main", "enable_push": false,
			"enable_merge_whitelist": true, "merge_whitelist_usernames": owner, "merge_whitelist_teams": nobody,
			"required_approvals": 1, "enable_approvals_whitelist": true, "approvals_whitelist_username": owner, "approvals_whitelist_teams": nobody,
			"block_on_rejected_reviews": true, "dismiss_stale_approvals": true, "ignore_stale_approvals": false,
			"require_signed_commits": true, "unprotected_file_patterns": "",
		},
	} {
		if err := f.setBranchRule(ctx, repository, rule); err != nil {
			return err
		}
	}
	if err := f.setTagRule(ctx, repository, owner); err != nil {
		return err
	}
	return f.host().call(ctx, http.MethodPut, "/repos/"+repository+"/collaborators/"+Bot, object{"permission": "read"}, nil)
}
