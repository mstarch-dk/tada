//go:build protection

// The rules on a real Forgejo, with the seed of the local stack. Run it with
// `make protection-test`, which starts a throwaway one.
package protection

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	protectedpaths "tada/definitions/protected-paths"
)

func TestForgejo(t *testing.T) {
	const repository, path = "acme/go-stockroom", "/repos/acme/go-stockroom"
	ctx := t.Context()
	for _, name := range []string{"FORGEJO_URL", "FORGEJO_ADMIN_TOKEN", "FORGEJO_RUN_ADMIN_TOKEN", "FORGEJO_BOT_TOKEN"} {
		require.NotEmpty(t, os.Getenv(name), "%s; run this with `make protection-test`", name)
	}
	f := Forgejo{URL: os.Getenv("FORGEJO_URL"), Token: os.Getenv("FORGEJO_RUN_ADMIN_TOKEN")}
	admin := host{f.URL + "/api/v1", os.Getenv("FORGEJO_ADMIN_TOKEN")}
	do := func(method, path string, body any) {
		t.Helper()
		require.NoError(t, admin.call(ctx, method, path, body, nil))
	}
	differs := func(want ...string) {
		t.Helper()
		found, err := f.Check(ctx, repository)
		require.NoError(t, err)
		require.Len(t, found, len(want), "%v", found)
		for i := range want {
			require.Contains(t, found[i].What, want[i])
		}
	}
	rules, all := path+"/branch_protections", path+"/branch_protections/"+url.PathEscape(everything)

	differs() // the seed
	// The seed's repositories are private, and belong to organisations.
	repositories, err := f.Repositories(ctx)
	require.NoError(t, err)
	require.Contains(t, repositories, repository)
	require.NoError(t, f.Apply(ctx, repository))
	differs()

	// Somebody lifts the rule for a moment and forgets it.
	do(http.MethodDelete, all, nil)
	differs("the rule ** for all branches is missing")
	require.NoError(t, f.Apply(ctx, repository))
	differs()

	do(http.MethodPatch, all, object{"push_whitelist_usernames": []string{Bot, "tada-agent"}})
	differs("tada-agent can push to every branch")
	do(http.MethodPatch, all, object{"enable_push": true, "enable_push_whitelist": false})
	found, err := f.Check(ctx, repository)
	require.NoError(t, err)
	require.NotEmpty(t, found)
	require.Contains(t, found[0].What, "does not limit who pushes")
	require.NoError(t, f.Apply(ctx, repository))
	differs()

	do(http.MethodPost, rules, object{"rule_name": "main", "enable_push": true})
	differs("there is a rule for main")
	do(http.MethodDelete, rules+"/main", nil)

	// The branch of a run. The rule needs a user, which a run would have.
	id := uuid.New()
	user, branch := "run-"+strings.ReplaceAll(id.String(), "-", "")+"-1", "run/"+id.String()
	do(http.MethodPost, "/admin/users", object{"username": user, "email": user + "@runs.invalid", "password": uuid.NewString()})
	do(http.MethodPut, path+"/collaborators/"+user, object{"permission": "write"})
	bot := host{f.URL + "/api/v1", os.Getenv("FORGEJO_BOT_TOKEN")}
	require.NoError(t, bot.call(ctx, http.MethodPost, path+"/branches", object{"new_branch_name": branch, "old_ref_name": "main"}, nil))
	do(http.MethodPost, rules, object{
		"rule_name": branch, "enable_push": true, "enable_push_whitelist": true, "push_whitelist_usernames": []string{user},
		"enable_merge_whitelist": true, "protected_file_patterns": protectedpaths.Forgejo("go-stockroom"),
	})
	differs()
	own := rules + "/" + url.PathEscape(branch)
	do(http.MethodPatch, own, object{"protected_file_patterns": ".github/**"})
	differs("the protected files of " + branch)
	do(http.MethodPatch, own, object{"protected_file_patterns": protectedpaths.Forgejo("go-stockroom"), "push_whitelist_usernames": []string{user, "tada-agent"}})
	differs("others than a run can write to " + branch)
	do(http.MethodDelete, own, nil)

	var tags []struct{ ID int64 }
	require.NoError(t, admin.call(ctx, http.MethodGet, path+"/tag_protections", nil, &tags))
	require.Len(t, tags, 1)
	do(http.MethodDelete, fmt.Sprintf("%s/tag_protections/%d", path, tags[0].ID), nil)
	differs("the rule for all tags is missing")
	require.NoError(t, f.Apply(ctx, repository))
	differs()

	do(http.MethodPut, path+"/collaborators/"+Bot, object{"permission": "admin"})
	differs(`tada-bot has the right "admin"`)
	do(http.MethodDelete, path+"/collaborators/"+Bot, nil)

	_, err = Forgejo{URL: f.URL, Token: os.Getenv("FORGEJO_BOT_TOKEN")}.Check(ctx, repository)
	require.Error(t, err, "a token that cannot see the rules must not look like a match")
}
