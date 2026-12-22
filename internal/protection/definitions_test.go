//go:build protection

package protection

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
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

	do(http.MethodDelete, path+"/collaborators/"+Bot, nil)
	require.NoError(t, f.Apply(ctx, repository))
	propose(t, admin, bot, path)

	require.NoError(t, f.Apply(ctx, repository))
	differs("")

	f.Owner = ""
	differs("FORGEJO_OWNER is not set")
	require.Error(t, f.Apply(ctx, repository))
}

// propose shows how main changes: a second person proposes a change from a fork,
// and the owner approves and merges it.
func propose(t *testing.T, admin, bot host, path string) {
	ctx := t.Context()
	api := func(h host, path string, body, answer any) {
		t.Helper()
		require.NoError(t, h.call(ctx, http.MethodPost, path, body, answer))
	}
	const second = "second-person"
	password := uuid.NewString()
	api(admin, "/admin/users", object{"username": second, "email": second + "@example.com", "password": password, "must_change_password": false}, nil)
	require.NoError(t, admin.call(ctx, http.MethodPut, path+"/collaborators/"+second, object{"permission": "read"}, nil))
	var token struct{ SHA1 string }
	require.NoError(t, basic(ctx, admin.api, second, password, "/users/"+second+"/tokens", object{"name": "t", "scopes": []string{"write:repository", "write:user"}}, &token))
	person := host{admin.api, token.SHA1}
	api(person, path+"/forks", object{}, nil)
	api(person, "/repos/"+second+"/"+DefinitionsRepository+"/contents/a", object{"content": "eA==", "message": "x", "branch": "main", "new_branch": "proposal"}, nil)
	var pull struct{ Number int64 }
	api(person, path+"/pulls", object{"head": second + ":proposal", "base": "main", "title": "x"}, &pull)
	at := fmt.Sprintf("%s/pulls/%d", path, pull.Number)
	merge := func(h host) error {
		var err error
		for range 20 { // Forgejo looks for conflicts first
			if err = h.call(ctx, http.MethodPost, at+"/merge", object{"Do": "merge"}, nil); err == nil || !strings.Contains(err.Error(), "try again later") {
				return err
			}
			time.Sleep(200 * time.Millisecond)
		}
		return err
	}
	require.Error(t, merge(admin), "without an approval")
	_ = bot.call(ctx, http.MethodPost, at+"/reviews", object{"event": "APPROVED"}, nil)
	require.Error(t, merge(admin), "the approval of tada-bot does not count")
	api(admin, at+"/reviews", object{"event": "APPROVED"}, nil)
	require.Error(t, merge(bot), "tada-bot cannot merge")
	require.NoError(t, merge(admin))
}

// basic is call for a person with a password, who has no token yet.
func basic(ctx context.Context, api, user, password, path string, body, answer any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, api+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(user, password)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(answer)
}
