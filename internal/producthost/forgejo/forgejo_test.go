package forgejo

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPullAddress(t *testing.T) {
	require.Equal(t, "http://forgejo/acme/one/pulls/7", New("http://forgejo/api/v1", "http://forgejo", "t").PullAddress("acme/one", 7))
}

// TestConditions: what the account of tada sees itself on a real Forgejo. Tags are
// not among it, so there is always a refusal until the second credential is there.
func TestConditions(t *testing.T) {
	const fine, held = `{"private": true, "permissions": {"admin": false}}`, `{"user_can_push": false, "user_can_merge": false}`
	for name, test := range map[string]struct {
		about, main string
		want        []string
	}{
		"held back":     {fine, held, []string{"cannot see whether its account could push tags"}},
		"may merge":     {fine, `{"user_can_push": false, "user_can_merge": true}`, []string{"could merge", "push tags"}},
		"may push":      {fine, `{"user_can_push": true, "user_can_merge": false}`, []string{"could push to main", "push tags"}},
		"says nothing":  {fine, `{}`, []string{"cannot see whether its account could merge", "cannot see whether its account could push to main", "push tags"}},
		"no rights":     {`{}`, held, []string{"cannot see whether its account could merge", "cannot see whether its account could push to main", "push tags"}},
		"administrator": {`{"permissions": {"admin": true}}`, held, []string{"is an administrator"}},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				answer := test.about
				if strings.HasSuffix(r.URL.Path, "/branches/main") {
					answer = test.main
				}
				_, _ = w.Write([]byte(answer))
			}))
			defer server.Close()
			found, err := New(server.URL+"/api/v1", server.URL, "t").Conditions(t.Context(), "acme/one", nil)
			require.NoError(t, err)
			refused := found.Judge().Refused
			require.Len(t, refused, len(test.want), "%q", refused)
			for i, want := range test.want {
				require.Contains(t, refused[i], want)
			}
			require.Len(t, found.Judge().Approval, 4, "not checked")
		})
	}
	_, err := New("http://127.0.0.1:1/api/v1", "http://127.0.0.1:1", "t").Conditions(t.Context(), "acme/one", nil)
	require.Error(t, err, "no answer is not a good one")

	standIn, err := StandIn("http://forgejo/api/v1", "http://forgejo", "t").Conditions(t.Context(), "acme/one", nil)
	require.NoError(t, err)
	require.Empty(t, standIn.Judge().Refused)
	require.Contains(t, standIn.Judge().Approval[0], "stand-in")
}
