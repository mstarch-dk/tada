package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	"tada/internal/auth"
)

// TestNothingWithoutLogin calls every RPC of tada without a session.
func TestNothingWithoutLogin(t *testing.T) {
	login, err := auth.NewMethod(func(name string) string {
		return map[string]string{
			"AUTH": "oidc", "OIDC_ISSUER": "http://127.0.0.1:1", "OIDC_URL": "http://127.0.0.1:1",
			"OIDC_CLIENT_ID": "tada", "OIDC_CLIENT_SECRET": "x", "FIRST_ADMIN": "github:1",
		}[name]
	})
	require.NoError(t, err)
	// Without a database: nobody may get that far.
	mux, err := newHandler(login, nil, nil, nil, "", "")
	require.NoError(t, err)
	// The answers of what everybody may call. Dex does not exist here.
	open := map[string]int{
		"/tada.v1.LoginService/StartLogin": http.StatusServiceUnavailable, "/tada.v1.LoginService/FinishLogin": http.StatusBadRequest,
		"/tada.v1.SessionService/Logout": http.StatusOK,
		// Not served.
		"/tada.v1.DevLoginService/DevLogin": http.StatusNotFound, "/tada.v1.PingService/Ping": http.StatusNotFound,
	}
	count := 0
	protoregistry.GlobalFiles.RangeFilesByPackage("tada.v1", func(file protoreflect.FileDescriptor) bool {
		for i := range file.Services().Len() {
			service := file.Services().Get(i)
			for j := range service.Methods().Len() {
				path := "/" + string(service.FullName()) + "/" + string(service.Methods().Get(j).Name())
				if service.Methods().Get(j).IsStreamingClient() {
					// A message with its length in front. The error is in the last one of
					// the answer, whose status is always 200.
					req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("\x00\x00\x00\x00\x02{}"))
					req.Header.Set("Content-Type", "application/connect+json")
					resp := httptest.NewRecorder()
					mux.ServeHTTP(resp, req)
					require.Contains(t, resp.Body.String(), `"code":"unauthenticated"`, path)
					count++
					continue
				}
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}"))
				req.Header.Set("Content-Type", "application/json")
				resp := httptest.NewRecorder()
				mux.ServeHTTP(resp, req)
				want, isOpen := open[path]
				if !isOpen {
					want = http.StatusUnauthorized
				}
				require.Equal(t, want, resp.Code, "%s: %s", path, resp.Body)
				count++
			}
		}
		return true
	})
	require.Greater(t, count, len(open))

	// Without the settings there are no pages, and no login for them.
	for _, path := range []string{"/", "/runs/1", "/auth/login"} {
		resp := httptest.NewRecorder()
		mux.ServeHTTP(resp, httptest.NewRequest(http.MethodGet, path, nil))
		require.Equal(t, http.StatusNotFound, resp.Code, path)
	}
	_, err = newHandler(login, nil, nil, nil, t.TempDir(), "")
	require.ErrorContains(t, err, "belong together")
	_, err = newHandler(login, nil, nil, nil, t.TempDir(), "tada.example")
	require.ErrorContains(t, err, "WEB_URL")
}

// TestPages: the pages are there for everybody, and what they show is not.
func TestPages(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("first page"), 0o600))
	login, err := auth.NewMethod(func(name string) string {
		return map[string]string{
			"AUTH": "oidc", "OIDC_ISSUER": "https://login.example/dex", "OIDC_URL": "http://127.0.0.1:1",
			"OIDC_CLIENT_ID": "tada", "OIDC_CLIENT_SECRET": "x", "FIRST_ADMIN": "github:1",
		}[name]
	})
	require.NoError(t, err)
	handler, err := newHandler(login, nil, nil, nil, dir, "https://tada.example")
	require.NoError(t, err)
	get := func(method, path string) *httptest.ResponseRecorder {
		resp := httptest.NewRecorder()
		handler.ServeHTTP(resp, httptest.NewRequest(method, path, nil))
		return resp
	}
	require.Equal(t, "first page", get(http.MethodGet, "/runs/1").Body.String())
	require.Contains(t, get(http.MethodGet, "/").Header().Get("Content-Security-Policy"), "default-src 'none'")
	require.Equal(t, http.StatusUnsupportedMediaType, get(http.MethodPost, "/tada.v1.OverviewService/ListRuns").Code, "the API, and not a page")
	require.Contains(t, get(http.MethodGet, "/auth/login").Header().Get("Location"), "https://login.example/dex/auth?")
}
