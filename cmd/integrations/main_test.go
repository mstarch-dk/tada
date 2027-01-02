package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/producthost"
	"tada/internal/producthost/forgejo"
	"tada/internal/producthost/github"
)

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
			app := &github.App{API: server.URL, ID: "client", Installation: "7", Key: func() ([]byte, error) { return []byte(test.key), nil }}
			err := usable(t.Context(), github.New(server.URL, server.URL, app), []string{"acme/one"})
			if test.want == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, test.want)
			require.NotContains(t, err.Error(), "PRIVATE KEY")
		})
	}
}

// TestUsableAll: a host that does not answer, and a repository whose host nobody has
// set up, are named, and the others are looked at all the same.
func TestUsableAll(t *testing.T) {
	asked := make(chan string, 10)
	good := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { asked <- r.URL.Path }))
	defer good.Close()
	silent := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer silent.Close()
	hosts := map[string]producthost.Host{"good.example": forgejo.New(good.URL, good.URL, "t"), "silent.example": forgejo.New(silent.URL, silent.URL, "t")}
	on := func(host, name string) db.ListRepositoriesRow {
		return db.ListRepositoriesRow{StagingName: name, ProductHost: host, ProductName: name}
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err := usableAll(ctx, hosts, []db.ListRepositoriesRow{on("silent.example", "acme/two"), on("good.example", "acme/one"), on("gone.example", "acme/three")})
	require.ErrorContains(t, err, "the product host silent.example: acme/two")
	require.ErrorContains(t, err, "acme/three is on the product host gone.example, which the configuration does not have")
	require.NotContains(t, err.Error(), "acme/one")
	require.Equal(t, "/acme/one.git/info/refs", <-asked)
	require.NoError(t, usableAll(t.Context(), map[string]producthost.Host{"good.example": hosts["good.example"]}, []db.ListRepositoriesRow{on("good.example", "acme/one")}))
}
