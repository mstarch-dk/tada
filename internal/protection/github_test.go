package protection

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	protectedpaths "tada/definitions/protected-paths"
)

// standin keeps rulesets as GitHub does: with a number, and with settings that
// nobody asked for. Without a login it hides the exceptions.
type standin struct {
	t          *testing.T
	sets       []object
	codeowners string
	writes     int
}

func (s *standin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const path = "/repos/mstarch-dk/market-radar"
	answer := func(v any) { require.NoError(s.t, json.NewEncoder(w).Encode(v)) }
	var body object
	if r.Method != http.MethodGet {
		require.Equal(s.t, "token owner", r.Header.Get("Authorization"))
		require.NoError(s.t, json.NewDecoder(r.Body).Decode(&body))
		s.writes++
		for _, r := range body["rules"].([]any) {
			if p, ok := r.(object)["parameters"].(object); ok {
				p["something_new"] = true
			}
		}
		body["updated_at"] = "2026-12-21T20:00:00.5+01:00"
	}
	var number int
	_, _ = fmt.Sscanf(r.URL.Path, path+"/rulesets/%d", &number)
	switch {
	case r.URL.Path == path+"/contents/.github/CODEOWNERS" && s.codeowners != "":
		answer(object{"content": base64.StdEncoding.EncodeToString([]byte(s.codeowners)) + "\n"})
	case r.URL.Path == path+"/rulesets" && r.Method == http.MethodPost:
		s.sets = append(s.sets, body)
		body["id"] = len(s.sets)
	case r.URL.Path == path+"/rulesets":
		short := []object{}
		for _, set := range s.sets {
			short = append(short, object{"id": set["id"], "name": set["name"]})
		}
		answer(short)
	case number > 0 && r.Method == http.MethodPut:
		body["id"] = number
		s.sets[number-1] = body
	case number > 0:
		shown := object{}
		for name, value := range s.sets[number-1] {
			if name != "bypass_actors" || r.Header.Get("Authorization") != "" {
				shown[name] = value
			}
		}
		answer(shown)
	default:
		http.NotFound(w, r)
	}
}

func TestGitHub(t *testing.T) {
	products, err := Products()
	require.NoError(t, err)
	i := slices.IndexFunc(products, func(p Product) bool { return p.Name == "market-radar" })
	require.GreaterOrEqual(t, i, 0)
	p := products[i]
	s := &standin{t: t}
	server := httptest.NewServer(s)
	defer server.Close()
	owner, anybody := GitHub{server.URL, "owner"}, GitHub{server.URL, ""}
	check := func(g GitHub) State {
		t.Helper()
		state, err := g.Check(t.Context(), p)
		require.NoError(t, err)
		return state
	}

	require.Len(t, check(anybody).Differences, 5, "four rulesets and CODEOWNERS are missing")
	require.Error(t, anybody.Apply(t.Context(), p))
	require.NoError(t, owner.Apply(t.Context(), p))
	require.Equal(t, 4, s.writes)
	require.NoError(t, owner.Apply(t.Context(), p))
	require.Equal(t, 4, s.writes, "nothing to change")
	s.codeowners = protectedpaths.Codeowners(p.Name, p.Owner)
	require.Empty(t, check(owner).Differences)
	require.False(t, check(owner).Hidden)
	require.Empty(t, check(anybody).Differences)
	require.True(t, check(anybody).Hidden)
	require.Len(t, check(anybody).Changed, 4)

	rule := func(set int, kind string) object {
		for _, r := range s.sets[set]["rules"].([]any) {
			if r.(object)["type"] == kind {
				return r.(object)
			}
		}
		t.Fatalf("no rule %s", kind)
		return nil
	}
	for _, test := range []struct {
		want   string
		change func()
		hidden bool // from somebody without a login
	}{
		{"it is disabled", func() { s.sets[1]["enforcement"] = "disabled" }, false},
		{"other branches", func() { s.sets[1]["conditions"].(object)["ref_name"].(object)["exclude"] = []any{"refs/heads/main"} }, false},
		{"the rule update is missing", func() { s.sets[1]["rules"] = []any{} }, false},
		{"required_approving_review_count is 0, want 1", func() {
			rule(2, "pull_request")["parameters"].(object)["required_approving_review_count"] = 0
		}, false},
		{`the check "web"`, func() {
			p := rule(0, "required_status_checks")["parameters"].(object)
			p["required_status_checks"] = p["required_status_checks"].([]any)[:4]
		}, false},
		{"the ruleset \"tada: pull requests\" is missing", func() { s.sets[2]["name"] = "other" }, false},
		{"the ruleset \"tada: only people push tags\" is missing", func() { s.sets[3]["name"] = "other" }, false},
		{"it is active for a branch, want active for a tag", func() { s.sets[3]["target"] = "branch" }, false},
		{"it is not for all tags", func() { s.sets[3]["conditions"].(object)["ref_name"].(object)["include"] = []any{"refs/tags/v*"} }, false},
		{"the rule creation is missing", func() { s.sets[3]["rules"] = s.sets[3]["rules"].([]any)[1:] }, false},
		{"Integration 7 has an exception (always)", func() {
			s.sets[1]["bypass_actors"] = append(s.sets[1]["bypass_actors"].([]any), object{"actor_id": 7, "actor_type": "Integration", "bypass_mode": "always"})
		}, true},
		{"CODEOWNERS on main is not made from the list", func() { s.codeowners += "/.github @somebody\n" }, false},
	} {
		before, err := json.Marshal(s.sets)
		require.NoError(t, err)
		owners := s.codeowners
		test.change()
		found := check(owner).Differences
		require.Len(t, found, 1, test.want)
		require.Contains(t, found[0].String(), test.want)
		require.Equal(t, test.hidden, len(check(anybody).Differences) == 0, test.want)
		s.sets, s.codeowners = nil, owners
		require.NoError(t, json.Unmarshal(before, &s.sets))
		require.Empty(t, check(owner).Differences)
	}

	s.sets[2]["enforcement"] = "disabled"
	require.NoError(t, owner.Apply(t.Context(), p))
	require.Empty(t, check(owner).Differences)
}

// TestRulesets keeps what ADR-0025 demands: nobody else than the owner has an
// exception, and on a branch only for pull requests, except in tada itself.
func TestRulesets(t *testing.T) {
	products, err := Products()
	require.NoError(t, err)
	for _, p := range products {
		require.Equal(t, p.Name == "tada", p.OwnerPushes, p.Name)
		for _, r := range p.rulesets() {
			mode := "pull_request"
			if r.Target == "tag" || p.Name == "tada" {
				mode = "always"
			}
			require.Equal(t, []exception{{5, "RepositoryRole", mode}}, *r.Exceptions)
		}
	}
}

// TestProtectTags leaves the other rules alone.
func TestProtectTags(t *testing.T) {
	s := &standin{t: t, sets: []object{{"id": 1, "name": "by hand"}}}
	server := httptest.NewServer(s)
	defer server.Close()
	for range 2 {
		require.NoError(t, GitHub{server.URL, "owner"}.ProtectTags(t.Context(), "mstarch-dk/market-radar"))
	}
	require.Equal(t, 1, s.writes)
	require.Equal(t, "by hand", s.sets[0]["name"])
	require.Equal(t, "tag", s.sets[1]["target"])
}
