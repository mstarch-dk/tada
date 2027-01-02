package github

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/producthost"
	"tada/internal/producthost/rest"
)

// answers is GitHub as a list of answers by path. Where is what it was asked.
type answers struct {
	by    map[string]string
	asked []*http.Request
}

func (a *answers) RoundTrip(r *http.Request) (*http.Response, error) {
	a.asked = append(a.asked, r)
	resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: r}
	answer, ok := a.by[r.URL.Host+r.URL.Path]
	switch to, moved := strings.CutPrefix(answer, "-> "); {
	case !ok:
		resp.StatusCode = http.StatusNotFound
	case moved:
		resp.StatusCode = http.StatusFound
		resp.Header.Set("Location", to)
		answer = ""
	}
	resp.Body = io.NopCloser(strings.NewReader(answer))
	return resp, nil
}

func onGitHub(t *testing.T, by map[string]string) (*Host, *answers) {
	t.Helper()
	a, before := &answers{by: by}, rest.Client.Transport
	rest.Client.Transport = a
	t.Cleanup(func() { rest.Client.Transport = before })
	return New("https://api.github.com", "https://github.com", fixed("ours")), a
}

// TestReadsGitHub: the answers of GitHub itself differ from those of the stand-in
// that promotion-test uses.
func TestReadsGitHub(t *testing.T) {
	const at = "api.github.com/repos/acme/one"
	g, _ := onGitHub(t, map[string]string{
		at + "/issues/7/comments": `[{"id": 1, "user": {"login": "dev", "type": "User"}, "body": "Why?", "created_at": "2026-12-28T10:00:00Z"}, {"id": 2, "body": " "}]`,
		at + "/pulls/7/reviews":   `[{"id": 3, "user": {"login": "dev"}, "body": "Not yet", "state": "CHANGES_REQUESTED", "submitted_at": "2026-12-28T11:00:00Z"}, {"id": 4, "body": "not sent", "state": "PENDING"}]`,
		at + "/pulls/7/comments":  `[{"id": 5, "user": {"login": "dev"}, "body": "Name it", "path": "a.go", "line": null, "original_line": 9, "position": 2, "diff_hunk": "@@ -1 +1 @@\n a\n+\tx := 1"}]`,
	})
	all, err := g.Remarks(t.Context(), "acme/one", producthost.Pull{Number: 7, Author: producthost.User{Login: "dev"}})
	require.NoError(t, err)
	require.Len(t, all, 3)
	require.Equal(t, []string{producthost.KindComment, "1", "Why?"}, []string{all[0].Kind, all[0].ID, all[0].Text})
	require.Equal(t, []string{producthost.KindReview, "3"}, []string{all[1].Kind, all[1].ID})
	require.Equal(t, 11, all[1].At.Hour())
	require.Equal(t, "a.go:9, at the line: x := 1", all[2].About)

	require.False(t, all[0].ByProgram, "only Forgejo cannot tell, and takes who opened the pull request")

	for _, user := range []string{`{"login": "x[bot]"}`, `{"login": "x", "type": "Bot"}`} {
		g, _ := onGitHub(t, map[string]string{at + "/issues/7/comments": `[{"id": 1, "user": ` + user + `, "body": "Hi"}]`, at + "/pulls/7/reviews": "[]", at + "/pulls/7/comments": "[]"})
		all, err := g.Remarks(t.Context(), "acme/one", producthost.Pull{Number: 7})
		require.NoError(t, err)
		require.True(t, all[0].ByProgram, user)
	}
}

func TestChecksOfGitHub(t *testing.T) {
	const at, logs = "api.github.com/repos/acme/one", "x.blob.core.windows.net"
	g, a := onGitHub(t, map[string]string{
		at + "/commits/abc/status": `{"statuses": [{"context": "old", "state": "error", "description": "broken"}, {"context": "waits", "state": "pending"}]}`,
		at + "/commits/abc/check-runs": `{"check_runs": [
			{"id": 1, "name": "test", "status": "completed", "conclusion": "failure", "app": {"slug": "github-actions"}, "output": {"title": "One failed", "summary": null}},
			{"id": 2, "name": "scan", "status": "completed", "conclusion": "timed_out", "app": {"slug": "other"}},
			{"id": 3, "name": "off", "status": "completed", "conclusion": "cancelled"},
			{"id": 4, "name": "works", "status": "in_progress", "conclusion": null}]}`,
		at + "/check-runs/1/annotations": `[{"path": "a_test.go", "start_line": 4, "annotation_level": "failure", "message": "want 3"}, {"path": "b", "annotation_level": "warning", "message": "old Node"}]`,
		at + "/actions/jobs/1":           `{"steps": [{"name": "Set up", "conclusion": "success"}, {"name": "go test", "conclusion": "failure"}]}`,
		at + "/actions/jobs/1/logs":      "-> https://" + logs + "/log?sig=theirs",
		logs + "/log":                    "start\n\x1b[31mFAIL\x1b[0m TestCount",
	})
	all, err := g.Checks(t.Context(), "acme/one", "abc")
	require.NoError(t, err)
	var got []string
	for _, c := range all {
		got = append(got, c.Name+map[bool]string{true: " ended"}[c.Ended]+map[bool]string{true: " failed"}[c.Failed])
	}
	require.Equal(t, []string{"old ended failed", "waits", "test ended failed", "scan ended failed", "off ended", "works"}, got)

	require.Equal(t, "One failed\na_test.go:4: want 3\nThe step that failed: go test\nThe end of its log:\nstart\nFAIL TestCount", g.Why(t.Context(), "acme/one", all[2]))
	last := a.asked[len(a.asked)-1]
	require.Equal(t, logs, last.URL.Host)
	require.Empty(t, last.Header.Get("Authorization"), "our token does not leave GitHub")
	require.Equal(t, "broken", g.Why(t.Context(), "acme/one", all[0]))
}

// TestLogElsewhere: tada asks no other host for a log, whatever the answer says.
func TestLogElsewhere(t *testing.T) {
	for _, to := range []string{
		"http://x.blob.core.windows.net/log", "https://169.254.169.254/latest", "https://x.blob.core.windows.net.example.com/log",
		"https://postgres/log", "https://x.blob.core.windows.net:8443/log", "https://x.blob.core.windows.net@example.com/log", "",
	} {
		_, a := onGitHub(t, map[string]string{"api.github.com/log": "-> " + to})
		_, err := jobLog(t.Context(), "ours", "https://api.github.com/log")
		require.Error(t, err, to)
		require.Len(t, a.asked, 1, to)
	}
}

func TestTail(t *testing.T) {
	require.Equal(t, "short", tail(" short\n", 10))
	require.Equal(t, "third", tail("first\nsecond\nthird", 9))
	require.Equal(t, "xxxx", tail("xxxxxxxx", 4))
}

// TestReader: the app may not have the new rights yet. Then promotions go on, and
// tada does not ask GitHub in each round.
func TestReader(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	encoded := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	asked, status := 0, http.StatusUnprocessableEntity
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"checks":"read"`) {
			_, _ = w.Write([]byte(`{"token": "writes", "expires_at": "2099-01-01T00:00:00Z"}`))
			return
		}
		if strings.Contains(string(body), "write") {
			t.Errorf("the reader asks for %s", body)
		}
		asked++
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"token": "reads", "expires_at": "2099-01-01T00:00:00Z"}`))
	}))
	defer server.Close()
	app := &App{API: server.URL, ID: "client", Installation: "7", Key: func() ([]byte, error) { return encoded, nil }}
	for range 2 {
		_, err = app.Reader(t.Context(), "acme/one")
		require.ErrorIs(t, err, producthost.ErrNoChecks)
	}
	require.Equal(t, 1, asked)
	token, err := app.Token(t.Context(), "acme/one")
	require.NoError(t, err)
	require.Equal(t, "writes", token)

	status = http.StatusInternalServerError
	_, err = app.Reader(t.Context(), "acme/two")
	require.Error(t, err)
	require.NotErrorIs(t, err, producthost.ErrNoChecks, "GitHub is down")
	status = http.StatusCreated
	token, err = app.Reader(t.Context(), "acme/two")
	require.NoError(t, err)
	require.Equal(t, "reads", token)
}
