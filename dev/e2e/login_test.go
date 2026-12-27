//go:build e2e

package e2e

import (
	"bufio"
	"context"
	"html"
	"io"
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
	conn, err := pgx.Connect(t.Context(), env(t, "ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	_, err = conn.Exec(t.Context(), "DELETE FROM role_bindings USING people WHERE id = person_id AND issuer = $1", dex)
	require.NoError(t, err)

	const address = "localhost:8087" // Dex sends a browser only to addresses that it knows
	api := exec.Command(filepath.Join(bin, "api"))
	api.Env = []string{
		"LISTEN=" + address, "DATABASE_URL=" + env(t, "API_DATABASE_URL"), "TEMPORAL_ADDRESS=127.0.0.1:1", "TEMPORAL_TLS=" + filepath.Join(env(t, "TEMPORAL_CERTIFICATES"), "api"),
		"S3_ENDPOINT=" + env(t, "S3_ENDPOINT"), "S3_ACCESS_KEY=api", "S3_SECRET_KEY=api-minio",
		"AUTH=oidc", "OIDC_ISSUER=" + dex, "OIDC_URL=" + dex, "OIDC_CLIENT_ID=tada", "OIDC_CLIENT_SECRET=tada-dev", "FIRST_ADMIN=local:admin",
		"WEB_DIR=../../web/dist", "WEB_URL=http://" + address,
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

	// The same people in a browser, which gets its session as a cookie.
	admin := newBrowser(t)
	require.Contains(t, admin.login("http://"+address+"/auth/login?back=/work-items", "admin"), `<div id="root">`)
	require.Equal(t, "http://"+address+"/work-items", admin.at.String())
	who, err := tadav1connect.NewSessionServiceClient(admin.client, "http://"+address).GetCaller(t.Context(), connect.NewRequest(&tadav1.GetCallerRequest{}))
	require.NoError(t, err)
	require.Equal(t, "admin", who.Msg.Person.Login)
	stranger := newBrowser(t)
	stranger.allowed = http.StatusForbidden
	require.Contains(t, stranger.login("http://"+address+"/auth/login", "stranger"), "stranger has no role in tada")
	_, err = tadav1connect.NewSessionServiceClient(stranger.client, "http://"+address).GetCaller(t.Context(), connect.NewRequest(&tadav1.GetCallerRequest{}))
	require.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))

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
	b := newBrowser(t)
	b.open(page)
	b.submit(url.Values{})
	b.password(person)
	require.Contains(t, b.body, "Login Successful", "at %s", b.at)
}

// browser is a person with the pages of Dex, without scripts.
type browser struct {
	t       *testing.T
	client  *http.Client
	body    string
	at      *url.URL
	allowed int // another status than 200 that is no surprise
}

func newBrowser(t *testing.T) *browser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	return &browser{t: t, client: &http.Client{Jar: jar, Timeout: 30 * time.Second}}
}

// login starts at a page of tada that leads to Dex, and returns where it ends.
func (b *browser) login(page, person string) string {
	b.t.Helper()
	b.open(page)
	b.password(person)
	return b.body
}

func (b *browser) password(person string) {
	b.t.Helper()
	b.submit(url.Values{"login": {person + "@tada.example"}, "password": {"tada"}})
	b.submit(url.Values{})
}

func (b *browser) open(page string) { b.t.Helper(); b.read(b.client.Get(page)) }

func (b *browser) read(resp *http.Response, err error) {
	b.t.Helper()
	require.NoError(b.t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(b.t, err)
	require.Contains(b.t, []int{http.StatusOK, b.allowed}, resp.StatusCode, string(body))
	b.body, b.at = string(body), resp.Request.URL
}

// submit sends the first form of the page, with its own values and those given.
func (b *browser) submit(values url.Values) {
	b.t.Helper()
	form, _, _ := strings.Cut(b.body, "</form>")
	_, form, found := strings.Cut(form, "<form")
	require.True(b.t, found, b.body)
	to := b.at
	if action := regexp.MustCompile(`action="([^"]*)"`).FindStringSubmatch(form); action != nil {
		var err error
		to, err = b.at.Parse(html.UnescapeString(action[1]))
		require.NoError(b.t, err)
	}
	for _, input := range regexp.MustCompile(`name="([^"]*)"[^>]*value="([^"]*)"`).FindAllStringSubmatch(form, -1) {
		if !values.Has(input[1]) {
			values.Set(input[1], html.UnescapeString(input[2]))
		}
	}
	b.read(b.client.PostForm(to.String(), values))
}
