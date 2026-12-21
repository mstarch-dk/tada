package main

import (
	"net/http"
	"net/http/httptest"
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
	mux := newMux(login, nil, nil, nil)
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
}
