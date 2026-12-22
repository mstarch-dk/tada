//go:build protection

package protection

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDefinitions is about platform-config: the seed protects it, the check
// notices each change, and tada-bot can change nothing.
func TestDefinitions(t *testing.T) {
	const repository, path = "tada/platform-config", "/repos/tada/platform-config"
	ctx := t.Context()
	f := Forgejo{URL: os.Getenv("FORGEJO_URL"), Token: os.Getenv("FORGEJO_RUN_ADMIN_TOKEN"), Owner: "tada-admin"}
	admin := host{f.URL + "/api/v1", os.Getenv("FORGEJO_ADMIN_TOKEN")}
	bot := host{f.URL + "/api/v1", os.Getenv("FORGEJO_BOT_TOKEN")}
	do := func(method, path string, body any) {
		t.Helper()
		require.NoError(t, admin.call(ctx, method, path, body, nil))
	}
	differs := func(want string) {
		t.Helper()
		found, err := f.Check(ctx, repository)
		require.NoError(t, err)
		if want == "" {
			require.Empty(t, found)
			return
		}
		require.Contains(t, fmt.Sprint(found), want)
	}
	rules := path + "/branch_protections"

	differs("") // the seed
	require.NoError(t, f.Apply(ctx, repository))
	differs("")

	all := rules + "/" + url.PathEscape(everything)
	for _, change := range []struct {
		rule string
		body object
		want string
	}{
		{"/main", object{"enable_push": true}, "can push to main without a pull request"},
		{"/main", object{"merge_whitelist_usernames": []string{"tada-admin", Bot}}, "tada-bot can merge into main"},
		{"/main", object{"enable_merge_whitelist": false}, "the rule main does not limit who merges"},
		{"/main", object{"required_approvals": 0}, "main does not need an approval"},
		{"/main", object{"approvals_whitelist_username": []string{"tada-admin", Bot}}, "tada-bot can approve"},
		{"/main", object{"dismiss_stale_approvals": false}, "main does not need an approval of the last state"},
		{"/main", object{"require_signed_commits": false}, "main accepts commits without a signature"},
		{"", object{"push_whitelist_usernames": []string{"tada-admin", Bot}}, "tada-bot can push to every branch"},
	} {
		at := all
		if change.rule != "" {
			at = rules + change.rule
		}
		// Forgejo leaves out of a list whoever cannot write.
		do(http.MethodPut, path+"/collaborators/"+Bot, object{"permission": "write"})
		do(http.MethodPatch, at, change.body)
		differs(change.want)
		require.NoError(t, f.Apply(ctx, repository))
		differs("")
	}
	do(http.MethodDelete, rules+"/main", nil)
	differs("the rule main is missing")
	require.NoError(t, f.Apply(ctx, repository))
	do(http.MethodPut, path+"/collaborators/"+Bot, object{"permission": "write"})
	differs(`tada-bot has the right "write"`)

	// Even with that right, the rules stop tada-bot.
	content := object{"content": "eA==", "message": "x"}
	change := func(h host, name string, more object) error {
		body := object{}
		for _, part := range []object{content, more} {
			for key, value := range part {
				body[key] = value
			}
		}
		return h.call(ctx, http.MethodPost, path+"/contents/"+name, body, nil)
	}
	require.Error(t, change(bot, "a", object{"branch": "main"}))
	require.Error(t, change(bot, "a", object{"branch": "main", "new_branch": "bot"}))
	require.Error(t, bot.call(ctx, http.MethodPost, path+"/tags", object{"tag_name": "v1", "target": "main"}, nil))
	require.Error(t, change(admin, "a", object{"branch": "main"}), "also the owner needs a pull request")

	// A proposal: tada-bot can neither approve nor merge it.
	require.NoError(t, change(admin, "a", object{"branch": "main", "new_branch": "proposal"}))
	var pull struct{ Number int64 }
	require.NoError(t, admin.call(ctx, http.MethodPost, path+"/pulls", object{"head": "proposal", "base": "main", "title": "x"}, &pull))
	at := fmt.Sprintf("%s/pulls/%d", path, pull.Number)
	_ = bot.call(ctx, http.MethodPost, at+"/reviews", object{"event": "APPROVED"}, nil) // it does not count
	require.Error(t, bot.call(ctx, http.MethodPost, at+"/merge", object{"Do": "merge"}, nil))
	require.Error(t, admin.call(ctx, http.MethodPost, at+"/merge", object{"Do": "merge"}, nil), "without an approval")
	do(http.MethodPatch, at, object{"state": "closed"})

	require.NoError(t, f.Apply(ctx, repository))
	differs("")

	f.Owner = ""
	differs("FORGEJO_OWNER is not set")
	require.Error(t, f.Apply(ctx, repository))
}
