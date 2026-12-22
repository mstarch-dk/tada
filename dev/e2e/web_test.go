//go:build e2e

package e2e

import (
	"net/http"
	"net/url"
	"regexp"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// TestPages gets the built app from the running api, logs in as a browser does,
// and reads the lists with nothing but the cookie.
func TestPages(t *testing.T) {
	t.Parallel()
	api := env(t, "API_URL")
	b := newBrowser(t)
	b.open(api + "/runs/1")
	script := regexp.MustCompile(`src="(/assets/[^"]+\.js)"`).FindStringSubmatch(b.body)
	require.NotNil(t, script, b.body)
	resp, err := b.client.Get(api + script[1])
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Contains(t, resp.Header.Get("Content-Type"), "javascript")
	require.Contains(t, resp.Header.Get("Content-Security-Policy"), "script-src 'self'")

	overview := tadav1connect.NewOverviewServiceClient(b.client, api)
	_, err = overview.ListRuns(t.Context(), connect.NewRequest(&tadav1.ListRunsRequest{}))
	require.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	b.open(api + "/auth/login")
	b.submit(url.Values{"user": {"viewer"}})
	_, err = overview.ListRuns(t.Context(), connect.NewRequest(&tadav1.ListRunsRequest{}))
	require.NoError(t, err)

	// The page of another site has the cookie too, but not the origin.
	req := connect.NewRequest(&tadav1.ListRunsRequest{})
	req.Header().Set("Origin", "http://evil.example")
	_, err = overview.ListRuns(t.Context(), req)
	require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}
