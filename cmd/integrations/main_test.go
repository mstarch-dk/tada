package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/promotion"
)

func TestCredential(t *testing.T) {
	key := filepath.Join(t.TempDir(), "key.pem")
	require.NoError(t, os.WriteFile(key, []byte("x"), 0o600))
	const github, standin = "https://api.github.com", "http://github-standin:3000/api/v1"
	for name, test := range map[string]struct {
		env  map[string]string
		want string // a part of the error; empty for none
	}{
		"app":                 {map[string]string{"GITHUB_API_URL": github, "GITHUB_APP_ID": "1", "GITHUB_APP_INSTALLATION": "2", "GITHUB_APP_KEY": key}, ""},
		"stand-in":            {map[string]string{"GITHUB_API_URL": standin, "GITHUB_TOKEN": "x"}, ""},
		"a person's token":    {map[string]string{"GITHUB_API_URL": github, "GITHUB_TOKEN": "x"}, "only for a stand-in"},
		"nothing":             {map[string]string{"GITHUB_API_URL": github}, "set either"},
		"both":                {map[string]string{"GITHUB_API_URL": standin, "GITHUB_TOKEN": "x", "GITHUB_APP_ID": "1"}, "set either"},
		"no installation":     {map[string]string{"GITHUB_API_URL": github, "GITHUB_APP_ID": "1", "GITHUB_APP_KEY": key}, "GITHUB_APP_INSTALLATION"},
		"the key is not here": {map[string]string{"GITHUB_API_URL": github, "GITHUB_APP_ID": "1", "GITHUB_APP_INSTALLATION": "2", "GITHUB_APP_KEY": key + "x"}, "no such file"},
	} {
		t.Run(name, func(t *testing.T) {
			tokens, err := credential(func(name string) string { return test.env[name] })
			if test.want != "" {
				require.ErrorContains(t, err, test.want)
				return
			}
			require.NoError(t, err)
			require.IsType(t, map[bool]promotion.Tokens{true: &promotion.App{}, false: promotion.Fixed("")}[test.env["GITHUB_APP_ID"] != ""], tokens)
		})
	}
}

// TestUsable: what the alert of the pilot depends on.
func TestUsable(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	good := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}))
	const installation, tokens, refs = "GET /app/installations/7", "POST /app/installations/7/access_tokens", "GET /acme/one.git/info/refs"
	for name, test := range map[string]struct {
		key     string
		answers map[string]string // instead of those that are right; empty for status 401
		want    string            // a part of the error; empty for none
	}{
		"all is well":            {good, nil, ""},
		"the key is refused":     {good, map[string]string{installation: ""}, "status 401"},
		"suspended":              {good, map[string]string{installation: `{"suspended_at": "2026-12-22T10:00:00Z"}`}, "suspended since 2026-12-22"},
		"no token for this one":  {good, map[string]string{tokens: ""}, "acme/one: POST"},
		"git does not answer":    {good, map[string]string{refs: ""}, "acme/one: git at"},
		"the file has no key":    {"set-me", nil, "cannot be read"},
		"the file has a cut key": {good[:200], nil, "cannot be read"},
	} {
		t.Run(name, func(t *testing.T) {
			right := map[string]string{installation: `{"id": 7, "suspended_at": null}`, tokens: `{"token": "t", "expires_at": "2099-01-01T00:00:00Z"}`, refs: "refs"}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked := r.Method + " " + r.URL.Path
				answer, changed := test.answers[asked]
				if !changed {
					answer = right[asked]
				}
				if _, password, _ := r.BasicAuth(); asked == refs && password != "t" {
					t.Errorf("git asks with the password %q", password)
				}
				if answer == "" {
					w.WriteHeader(http.StatusUnauthorized)
				}
				_, _ = w.Write([]byte(answer))
			}))
			defer server.Close()
			app := &promotion.App{API: server.URL, ID: "client", Installation: "7", Key: func() ([]byte, error) { return []byte(test.key), nil }}
			err := usable(t.Context(), promotion.GitHub{API: server.URL, Git: server.URL, Tokens: app}, []string{"acme/one"})
			if test.want == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, test.want)
			require.NotContains(t, err.Error(), "PRIVATE KEY")
		})
	}
}
