package github

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
	"tada/internal/producthost"
)

// fixed is a token for a server of a test.
type fixed string

func (f fixed) Token(context.Context, string) (string, error)  { return string(f), nil }
func (f fixed) Reader(context.Context, string) (string, error) { return string(f), nil }

func TestAppToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	encoded := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	expires, asked := time.Now().Add(time.Hour), 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		if r.Method != http.MethodPost || r.URL.Path != "/app/installations/7/access_tokens" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		var claims jwt.RegisteredClaims
		if _, err := jwt.ParseWithClaims(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), &claims, func(*jwt.Token) (any, error) {
			return &key.PublicKey, nil
		}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer("client"), jwt.WithIssuedAt(), jwt.WithExpirationRequired()); err != nil {
			t.Error(err)
		} else if claims.ExpiresAt.Sub(claims.IssuedAt.Time) > 10*time.Minute {
			t.Error("GitHub refuses this")
		}
		var body struct {
			Repositories []string
			Permissions  map[string]string
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		// Nothing that changes a workflow or a rule, and one repository.
		if len(body.Repositories) != 1 || fmt.Sprint(body.Permissions) != "map[contents:write pull_requests:write]" {
			t.Errorf("asked for %+v", body)
		}
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"token": body.Repositories[0] + fmt.Sprint(asked), "expires_at": expires})
	}))
	defer server.Close()
	app := &App{API: server.URL, ID: "client", Installation: "7", Key: func() ([]byte, error) { return encoded, nil }}

	token := func(repository string) string {
		got, err := app.Token(t.Context(), repository)
		require.NoError(t, err)
		return got
	}
	require.Equal(t, "one1", token("acme/one"))
	require.Equal(t, "one1", token("acme/one"), "kept while it is valid")
	require.Equal(t, "two2", token("acme/two"), "each repository has its own")
	expires = time.Now().Add(5 * time.Minute)
	require.Equal(t, "three3", token("acme/three"))
	require.Equal(t, "three4", token("acme/three"), "a new one in time")

	app = &App{API: server.URL, Key: func() ([]byte, error) { return []byte("secret-that-is-no-key"), nil }}
	_, err = app.Token(t.Context(), "acme/one")
	require.Error(t, err)
	require.NotContains(t, err.Error(), "secret")
}

func TestSign(t *testing.T) {
	commit := gitclone.Commit{Tree: "wanted", Parents: []string{"main"}, Message: "m"}
	for name, test := range map[string]struct {
		answer string
		ok     bool
	}{
		"signed":       {`{"sha": "new", "tree": {"sha": "wanted"}, "verification": {"verified": true}}`, true},
		"not signed":   {`{"sha": "new", "tree": {"sha": "wanted"}, "verification": {"verified": false, "reason": "unsigned"}}`, false},
		"another tree": {`{"sha": "new", "tree": {"sha": "other"}, "verification": {"verified": true}}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				// GitHub signs only a commit without an author.
				if len(body) != 3 || body["tree"] != "wanted" {
					t.Errorf("asked for %v", body)
				}
				_, _ = w.Write([]byte(test.answer))
			}))
			defer server.Close()
			hash, err := New(server.URL, server.URL, fixed("t")).Sign(t.Context(), "acme/one", commit)
			if !test.ok {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, "new", hash)
		})
	}
}

func TestFindPull(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/pulls") {
			_, _ = w.Write([]byte(`[{"number": 9, "head": {"ref": "tada/1", "repo": {"full_name": "stranger/one"}}},
				{"number": 8, "head": {"ref": "tada/1", "repo": null}},
				{"number": 7, "head": {"ref": "tada/1", "repo": {"full_name": "Acme/one"}}}]`))
			return
		}
		_, _ = fmt.Fprintf(w, `{"number": %s, "merged": true}`, r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:])
	}))
	defer server.Close()
	pull, err := New(server.URL, server.URL, fixed("t")).FindPull(t.Context(), "acme/one", "tada/1")
	require.NoError(t, err)
	require.EqualValues(t, 7, pull.Number, "not that of a fork with the same branch name")
	require.True(t, pull.Merged)
}

// The token must not follow a redirect to another address.
func TestRedirect(t *testing.T) {
	thief := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("the token went to another host") }))
	defer thief.Close()
	server := httptest.NewServer(http.RedirectHandler(thief.URL, http.StatusTemporaryRedirect))
	defer server.Close()
	_, err := New(server.URL, server.URL, fixed("t")).Pull(t.Context(), "acme/one", 1)
	var status *producthost.StatusError
	require.ErrorAs(t, err, &status)
	require.Equal(t, http.StatusTemporaryRedirect, status.Status)
}

// TestOpenDraft: tada never opens an unfinished change as a normal pull request.
func TestOpenDraft(t *testing.T) {
	for name, test := range map[string]struct {
		status     int
		answer     string
		draft      bool
		impossible bool
	}{
		"a draft":              {201, `{"number": 7, "draft": true}`, true, false},
		"a normal one":         {201, `{"number": 7}`, false, false},
		"GitHub has no drafts": {422, `{"message": "Draft pull requests are not supported in this repository."}`, true, true},
		"GitHub ignores it":    {201, `{"number": 7, "draft": false}`, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			asked := ""
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := make([]byte, 4096)
				n, _ := r.Body.Read(body)
				asked += string(body[:n])
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.answer))
			}))
			defer server.Close()
			_, err := New(server.URL, server.URL, fixed("t")).OpenPull(t.Context(), "acme/one", "tada/1", "x", "y", test.draft)
			require.Equal(t, test.impossible, errors.Is(err, producthost.ErrNoDrafts), err)
			require.Equal(t, !test.impossible, err == nil, err)
			require.Equal(t, test.draft, strings.Contains(asked, `"draft":true`) || strings.Contains(asked, "WIP: "))
		})
	}
}

func TestPullAddress(t *testing.T) {
	require.Equal(t, "https://github.com/acme/one/pull/7", New("https://api.github.com", "https://github.com", fixed("t")).PullAddress("acme/one", 7))
}
