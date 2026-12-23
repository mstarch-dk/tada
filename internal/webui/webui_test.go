package webui

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHandler(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.txt")
	require.NoError(t, os.WriteFile(outside, []byte("secret"), 0o600))
	dir := t.TempDir()
	_, err := Handler(dir)
	require.ErrorContains(t, err, "has no built app")
	require.NoError(t, os.Mkdir(filepath.Join(dir, "assets"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("first page"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "assets", "app-1.js"), []byte("script"), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "link.txt")))
	handler, err := Handler(dir)
	require.NoError(t, err)

	for path, want := range map[string]struct {
		code        int
		body, cache string
	}{
		"/":                        {200, "first page", "no-cache"},
		"/index.html":              {404, "", ""},
		"/runs/abc":                {200, "first page", "no-cache"},
		"/backlog/acme/a.b/MR-1.2": {200, "first page", "no-cache"},
		"/assets/app-1.js":         {200, "script", "public, max-age=31536000, immutable"},
		"/assets/app-0.js":         {404, "", ""},
		"/assets":                  {200, "first page", "no-cache"}, // no list of the files
		"/link.txt":                {404, "", ""},
		"/../../etc/passwd":        {200, "first page", "no-cache"},
		"/..%2f..%2fsome.txt":      {404, "", ""},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, want.code, w.Code, path)
		if want.body != "" {
			require.Equal(t, want.body, w.Body.String(), path)
		}
		require.Equal(t, want.cache, w.Header().Get("Cache-Control"), path)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", nil))
	require.Equal(t, http.StatusNotFound, w.Code)
}

func TestProtect(t *testing.T) {
	handler := Protect(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	for name, test := range map[string]struct {
		method string
		header map[string]string
		want   int
	}{
		"the command line":                  {http.MethodPost, nil, 200},
		"our page":                          {http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-origin"}, 200},
		"our page without https":            {http.MethodPost, map[string]string{"Origin": "http://tada.example:8080"}, 200},
		"another site":                      {http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site"}, 403},
		"another port of the same host":     {http.MethodPost, map[string]string{"Sec-Fetch-Site": "same-site"}, 403},
		"another port, without https":       {http.MethodPost, map[string]string{"Origin": "http://tada.example:3000"}, 403},
		"a page without an address":         {http.MethodPost, map[string]string{"Origin": "null"}, 403},
		"a link, such as back from the Dex": {http.MethodGet, map[string]string{"Sec-Fetch-Site": "cross-site"}, 200},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(test.method, "http://tada.example:8080/tada.v1.ChangeService/ApproveChange", nil)
			for name, value := range test.header {
				r.Header.Set(name, value)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			require.Equal(t, test.want, w.Code)
			for _, part := range []string{"default-src 'none'", "script-src 'self';", "img-src 'self';", "connect-src 'self';", "form-action 'self'", "frame-ancestors 'none'"} {
				require.Contains(t, w.Header().Get("Content-Security-Policy"), part)
			}
			require.NotContains(t, w.Header().Get("Content-Security-Policy"), "unsafe")
		})
	}
}
