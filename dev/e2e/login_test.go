//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// devLogin puts the session of a fixed user on a request, through the
// development login of the running api.
func devLogin[T any](t *testing.T, user string, req *connect.Request[T]) *connect.Request[T] {
	t.Helper()
	resp, err := tadav1connect.NewDevLoginServiceClient(http.DefaultClient, env(t, "API_URL")).
		DevLogin(t.Context(), connect.NewRequest(&tadav1.DevLoginRequest{User: user}))
	require.NoError(t, err)
	req.Header().Set("Authorization", "Bearer "+resp.Msg.SessionToken)
	return req
}

// TestLogin logs people in through the Dex of the profile auth, with the
// command line and the api as they are in a release.
func TestLogin(t *testing.T) {
	t.Parallel()
	dex := os.Getenv("DEX_URL")
	if dex == "" {
		t.Skip("no Dex here") // kind has the development login
	}
	bin := t.TempDir()
	out, err := exec.Command(env(t, "GO"), "build", "-o", bin+"/", "tada/cmd/api", "tada/cmd/tada").CombinedOutput()
	require.NoError(t, err, string(out))

	// Nobody has a role from an earlier test.
	conn, err := pgx.Connect(t.Context(), env(t, "DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	_, err = conn.Exec(t.Context(), "DELETE FROM role_bindings USING people WHERE id = person_id AND issuer = $1", dex)
	require.NoError(t, err)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())
	api := exec.Command(filepath.Join(bin, "api"))
	api.Env = []string{
		"LISTEN=" + address, "DATABASE_URL=" + env(t, "DATABASE_URL"), "TEMPORAL_ADDRESS=127.0.0.1:1", "TEMPORAL_TLS=" + filepath.Join(env(t, "TEMPORAL_CERTIFICATES"), "api"),
		"S3_ENDPOINT=" + env(t, "S3_ENDPOINT"), "S3_ACCESS_KEY=api", "S3_SECRET_KEY=api-minio",
		"AUTH=oidc", "OIDC_ISSUER=" + dex, "OIDC_URL=" + dex, "OIDC_CLIENT_ID=tada", "OIDC_CLIENT_SECRET=tada-dev", "FIRST_ADMIN=local:admin",
	}
	api.Stderr = t.Output()
	require.NoError(t, api.Start())
	defer func() { _ = api.Process.Kill(); _ = api.Wait() }()
	for _, url := range []string{"http://" + address + "/healthz", dex + "/healthz"} {
		require.Eventually(t, func() bool {
			resp, err := http.Get(url)
			if err != nil {
				return false
			}
			_ = resp.Body.Close()
			return resp.StatusCode == http.StatusOK
		}, 30*time.Second, 100*time.Millisecond, url)
	}

	homes := t.TempDir()
	// tada runs the command line as one person, who has a home of their own.
	tada := func(person string, args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), filepath.Join(bin, "tada"), args...)
		cmd.Env = []string{"TADA_API=http://" + address, "XDG_CONFIG_HOME=" + filepath.Join(homes, person)}
		if len(args) == 0 || args[0] != "login" {
			out, err := cmd.CombinedOutput()
			return string(out), err
		}
		stdout, err := cmd.StdoutPipe()
		require.NoError(t, err)
		var stderr strings.Builder
		cmd.Stderr = &stderr
		require.NoError(t, cmd.Start())
		var said strings.Builder
		lines := bufio.NewScanner(stdout)
		for lines.Scan() {
			said.WriteString(lines.Text() + "\n")
			if page := strings.TrimSpace(lines.Text()); strings.HasPrefix(page, "http") {
				browse(t, page, person)
			}
		}
		err = cmd.Wait()
		return said.String() + stderr.String(), err
	}

	said, err := tada("admin", "whoami")
	require.Error(t, err)
	require.Contains(t, said, "you are not logged in")
	said, err = tada("admin", "login")
	require.NoError(t, err, said)
	require.Contains(t, said, "admin, with the roles: admin")

	// Dex lets a stranger in, tada does not.
	said, err = tada("stranger", "login")
	require.Error(t, err)
	require.Contains(t, said, "stranger has no role in tada")
	_, err = os.Stat(filepath.Join(homes, "stranger"))
	require.ErrorIs(t, err, os.ErrNotExist, "a refused person has a session")
	id := regexp.MustCompile(`[0-9a-f-]{36}`).FindString(said)
	said, err = tada("admin", "people")
	require.NoError(t, err, said)
	require.Regexp(t, id+` +stranger +no role`, said)

	// With a role they can log in, and without it the next request fails.
	said, err = tada("admin", "role", "grant", id, "viewer")
	require.NoError(t, err, said)
	said, err = tada("stranger", "login")
	require.NoError(t, err, said)
	require.Contains(t, said, "stranger, with the roles: viewer")
	said, err = tada("stranger", "people")
	require.Error(t, err)
	require.Contains(t, said, "you need the role admin")
	said, err = tada("admin", "role", "revoke", id, "viewer")
	require.NoError(t, err, said)
	said, err = tada("stranger", "whoami")
	require.Error(t, err)
	require.Contains(t, said, "you have no role in tada")

	said, err = tada("admin", "login", "--dev", "admin")
	require.Error(t, err)
	require.Contains(t, said, "no development login")
	file, err := os.Stat(filepath.Join(homes, "admin", "tada", "sessions.json"))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), file.Mode())
	said, err = tada("admin", "logout")
	require.NoError(t, err, said)
	_, err = tada("admin", "whoami")
	require.Error(t, err)
}

// browse does what a person does on the pages of Dex: confirm the code, give
// the name and password, and allow the access.
func browse(t *testing.T, page, person string) {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	browser := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	read := func(resp *http.Response, err error) (string, *url.URL) {
		t.Helper()
		require.NoError(t, err)
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(body))
		return string(body), resp.Request.URL
	}
	// submit sends the first form of a page, with its own values and those given.
	submit := func(body string, at *url.URL, values url.Values) (string, *url.URL) {
		t.Helper()
		form, _, _ := strings.Cut(body, "</form>")
		_, form, found := strings.Cut(form, "<form")
		require.True(t, found, body)
		if action := regexp.MustCompile(`action="([^"]*)"`).FindStringSubmatch(form); action != nil {
			at, err = at.Parse(html.UnescapeString(action[1]))
			require.NoError(t, err)
		}
		for _, input := range regexp.MustCompile(`name="([^"]*)"[^>]*value="([^"]*)"`).FindAllStringSubmatch(form, -1) {
			if !values.Has(input[1]) {
				values.Set(input[1], html.UnescapeString(input[2]))
			}
		}
		return read(browser.PostForm(at.String(), values))
	}
	body, at := read(browser.Get(page))
	body, at = submit(body, at, url.Values{})
	body, at = submit(body, at, url.Values{"login": {person + "@tada.example"}, "password": {"tada"}})
	body, _ = submit(body, at, url.Values{})
	require.Contains(t, body, "Login Successful", fmt.Sprintf("at %s", at))
}
