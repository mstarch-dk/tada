//go:build postgres && devauth

// Tests with a real Postgres and the development login. Run them with
// `make auth-test`, which starts a throwaway one.
package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func TestDevLoginOnlyInDev(t *testing.T) {
	for _, environment := range []string{"", "staging", "prod", "Dev"} {
		_, err := NewMethod(settings(map[string]string{"AUTH": "dev", "ENVIRONMENT": environment}))
		require.ErrorContains(t, err, "ENVIRONMENT")
	}
}

// world is a server with the development login and an empty database.
type world struct {
	t        *testing.T
	pool     *pgxpool.Pool
	sessions *Sessions
	url      string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL")) // prepares what no service may do
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	w := &world{t: t, pool: pool}
	_, err = pool.Exec(t.Context(), "TRUNCATE people CASCADE")
	require.NoError(t, err)

	login, err := NewMethod(settings(map[string]string{"AUTH": "dev", "ENVIRONMENT": "dev"}))
	require.NoError(t, err)
	api, err := pgxpool.New(t.Context(), os.Getenv("API_DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(api.Close)
	w.sessions = &Sessions{Pool: api, Issuer: login.Issuer()}
	check := connect.WithInterceptors(w.sessions.Check())
	mux := http.NewServeMux()
	mux.Handle(login.Handler(w.sessions, check))
	mux.Handle(tadav1connect.NewSessionServiceHandler(SessionAPI{w.sessions}, check))
	mux.Handle(tadav1connect.NewPeopleServiceHandler(PeopleAPI{w.sessions}, check))
	mux.Handle(tadav1connect.NewAssistantServiceHandler(AssistantAPI{w.sessions}, check))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	w.url = server.URL
	return w
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	_, err := w.pool.Exec(w.t.Context(), sql, args...)
	require.NoError(w.t, err, sql)
}

func (w *world) login(user Role) (token string) {
	w.t.Helper()
	resp, err := tadav1connect.NewDevLoginServiceClient(http.DefaultClient, w.url).
		DevLogin(w.t.Context(), connect.NewRequest(&tadav1.DevLoginRequest{User: string(user)}))
	require.NoError(w.t, err)
	return resp.Msg.SessionToken
}

// as puts a token on a request.
func as[T any](token string, message *T) *connect.Request[T] {
	req := connect.NewRequest(message)
	req.Header().Set("Authorization", "Bearer "+token)
	return req
}

func (w *world) whoami(token string) (*tadav1.Person, error) {
	resp, err := tadav1connect.NewSessionServiceClient(http.DefaultClient, w.url).GetCaller(w.t.Context(), as(token, &tadav1.GetCallerRequest{}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.Person, nil
}

func (w *world) caller(token string) Caller {
	w.t.Helper()
	c, err := w.sessions.caller(w.t.Context(), http.Header{"Authorization": {"Bearer " + token}})
	require.NoError(w.t, err)
	return c
}

func (w *world) events(event string) (count int) {
	w.t.Helper()
	require.NoError(w.t, w.pool.QueryRow(w.t.Context(), "SELECT count(*) FROM events WHERE type = $1", event).Scan(&count))
	return count
}

func requireCode(t *testing.T, want connect.Code, err error) {
	t.Helper()
	require.Error(t, err)
	require.Equal(t, want, connect.CodeOf(err), err.Error())
}

func TestWithoutRole(t *testing.T) {
	w := newWorld(t)
	_, err := w.sessions.begin(t.Context(), identity{subject: "1", login: "stranger"})
	requireCode(t, connect.CodePermissionDenied, err)
	var sessions int
	require.NoError(t, w.pool.QueryRow(t.Context(), "SELECT count(*) FROM sessions").Scan(&sessions))
	require.Zero(t, sessions)
	require.Equal(t, 1, w.events("person.login_refused"))

	// An administrator finds them, and gives them a role.
	admin, people := w.login(Admin), tadav1connect.NewPeopleServiceClient(http.DefaultClient, w.url)
	list, err := people.ListPeople(t.Context(), as(admin, &tadav1.ListPeopleRequest{}))
	require.NoError(t, err)
	var id string
	for _, p := range list.Msg.People {
		if p.Login == "stranger" {
			require.Empty(t, p.Roles)
			id = p.Id
		}
	}
	require.Contains(t, err2text(w.sessions.begin(t.Context(), identity{subject: "1", login: "stranger"})), id)
	_, err = people.GrantRole(t.Context(), as(admin, &tadav1.GrantRoleRequest{PersonId: id, Role: "operator"}))
	require.NoError(t, err)
	token, err := w.sessions.begin(t.Context(), identity{subject: "1", login: "renamed"})
	require.NoError(t, err)
	got, err := w.whoami(token)
	require.NoError(t, err)
	require.Equal(t, id, got.Id, "the same person after a change of name")
	require.Equal(t, []string{"operator"}, got.Roles)

	// Removing the role takes effect with the next request of the same session.
	_, err = people.RevokeRole(t.Context(), as(admin, &tadav1.RevokeRoleRequest{PersonId: id, Role: "operator"}))
	require.NoError(t, err)
	_, err = w.whoami(token)
	requireCode(t, connect.CodePermissionDenied, err)
	require.Equal(t, 1, w.events("role.revoked"))

	// Somebody else with the same name is somebody else.
	_, err = w.sessions.begin(t.Context(), identity{subject: "2", login: "dev-admin"})
	requireCode(t, connect.CodePermissionDenied, err)
}

func err2text(_ string, err error) string { return err.Error() }

func TestRolesOverTheAPI(t *testing.T) {
	w := newWorld(t)
	for _, role := range roles {
		token := w.login(role)
		person, err := w.whoami(token)
		require.NoError(t, err)
		require.Equal(t, []string{string(role)}, person.Roles)
		_, err = tadav1connect.NewPeopleServiceClient(http.DefaultClient, w.url).ListPeople(t.Context(), as(token, &tadav1.ListPeopleRequest{}))
		if role == Admin {
			require.NoError(t, err)
		} else {
			requireCode(t, connect.CodePermissionDenied, err)
		}
	}
}

func TestBadRequestsToChangeARole(t *testing.T) {
	w := newWorld(t)
	people := tadav1connect.NewPeopleServiceClient(http.DefaultClient, w.url)
	admin := w.login(Admin)
	for _, test := range []struct {
		person, role string
		want         connect.Code
	}{
		{"dev-admin", "admin", connect.CodeInvalidArgument},
		{uuid.NewString(), "owner", connect.CodeInvalidArgument},
		{uuid.NewString(), "admin", connect.CodeFailedPrecondition},
		{w.caller(admin).ID.String(), "admin", connect.CodeFailedPrecondition}, // has it already
	} {
		_, err := people.GrantRole(t.Context(), as(admin, &tadav1.GrantRoleRequest{PersonId: test.person, Role: test.role}))
		requireCode(t, test.want, err)
	}
}

func TestSessionsEnd(t *testing.T) {
	w := newWorld(t)
	alive := func(token string) bool { _, err := w.whoami(token); return err == nil }
	for _, test := range []struct {
		name, change string
		alive        bool
	}{
		{"almost 30 days after the login, in use", "logged_in_at = now() - interval '719:59', last_used_at = now()", true},
		{"30 days after the login, in use", "logged_in_at = now() - interval '720:00', last_used_at = now()", false},
		{"almost 7 days without use", "last_used_at = now() - interval '167:59'", true},
		{"7 days without use", "last_used_at = now() - interval '168:00'", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			w.exec("DELETE FROM sessions")
			token := w.login(Viewer)
			require.True(t, alive(token))
			w.exec("UPDATE sessions SET " + test.change)
			require.Equal(t, test.alive, alive(token))
			// A request does not bring an ended session back.
			require.Equal(t, test.alive, alive(token))
		})
	}

	t.Run("the next login removes ended sessions", func(t *testing.T) {
		w.exec("UPDATE sessions SET last_used_at = now() - interval '8 days'")
		w.login(Viewer)
		var count int
		require.NoError(t, w.pool.QueryRow(t.Context(), "SELECT count(*) FROM sessions").Scan(&count))
		require.Equal(t, 1, count)
	})
	t.Run("a request counts as use", func(t *testing.T) {
		token := w.login(Viewer)
		for range 3 {
			w.exec("UPDATE sessions SET last_used_at = last_used_at - interval '6 days'")
			require.True(t, alive(token))
		}
	})
	t.Run("a request that a page sends by itself does not", func(t *testing.T) {
		token := w.login(Viewer)
		look := func() error {
			_, err := w.sessions.caller(t.Context(), http.Header{"Authorization": {"Bearer " + token}, "Tada-Unattended": {"1"}})
			return err
		}
		w.exec("UPDATE sessions SET last_used_at = now() - interval '6 days'")
		require.NoError(t, look())
		w.exec("UPDATE sessions SET last_used_at = last_used_at - interval '1 day'")
		requireCode(t, connect.CodeUnauthenticated, look())
	})
	t.Run("logout", func(t *testing.T) {
		token, other := w.login(Viewer), w.login(Viewer)
		_, err := tadav1connect.NewSessionServiceClient(http.DefaultClient, w.url).Logout(t.Context(), as(token, &tadav1.LogoutRequest{}))
		require.NoError(t, err)
		require.False(t, alive(token))
		require.True(t, alive(other))
	})
	t.Run("another issuer", func(t *testing.T) {
		token := w.login(Admin)
		_, err := (&Sessions{Pool: w.pool, Issuer: "https://login.example"}).caller(t.Context(), http.Header{"Authorization": {"Bearer " + token}})
		requireCode(t, connect.CodeUnauthenticated, err)
	})
	t.Run("not a session", func(t *testing.T) {
		// Such as a run token.
		for _, token := range []string{"", "x", "eyJhbGciOiJSUzI1NiJ9.e30.x"} {
			_, err := w.whoami(token)
			requireCode(t, connect.CodeUnauthenticated, err)
		}
	})
}

func TestApprovals(t *testing.T) {
	w := newWorld(t)
	approver, admin, operator := w.caller(w.login(Approver)), w.caller(w.login(Admin)), w.caller(w.login(Operator))
	onlyOneMayApprove := func() { w.exec("DELETE FROM role_bindings WHERE person_id = $1", admin.ID) }

	// run makes a run that somebody started, and steered unless event is empty.
	run := func(started, steered Caller, event string) uuid.UUID {
		id := uuid.New()
		w.exec("INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)", id)
		w.exec("INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 't', 'b', $2)", id, started.ID)
		w.exec(`INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by)
			VALUES ($1, $1, 't', 'b', repeat('a', 40), 0, $2)`, id, started.ID)
		if event != "" {
			w.exec("INSERT INTO events (type, service, person_id, run_id) VALUES ($1, 'api', $2, $3)", event, steered.ID, id)
		}
		return id
	}
	decide := func(c Caller, d Decision) (marked bool, err error) {
		d.TreeHash = strings.Repeat("b", 40)
		err = pgx.BeginFunc(t.Context(), w.pool, func(tx pgx.Tx) error {
			id, exception, err := Decide(t.Context(), tx, c, d)
			if err != nil {
				return err
			}
			if err := tx.QueryRow(t.Context(), "SELECT is_exception FROM approvals WHERE id = $1 AND decided_by = $2", id, c.ID).Scan(&marked); err != nil {
				return err
			}
			require.Equal(t, exception, marked)
			return nil
		})
		return marked, err
	}
	approve := func(c Caller, run uuid.UUID) (bool, error) { return decide(c, Decision{RunID: run, Approved: true}) }

	t.Run("a run of somebody else", func(t *testing.T) {
		marked, err := approve(approver, run(operator, operator, RunSteered))
		require.NoError(t, err)
		require.False(t, marked)
	})
	t.Run("a run that the approver started", func(t *testing.T) {
		marked, err := approve(approver, run(approver, operator, ""))
		require.NoError(t, err)
		require.True(t, marked)
	})
	t.Run("steered, and somebody else could approve", func(t *testing.T) {
		for _, event := range []string{RunSteered, RunTakenOver} {
			id := run(operator, approver, event)
			_, err := approve(approver, id)
			requireCode(t, connect.CodePermissionDenied, err)
			// They may reject it, and somebody else may approve another one.
			marked, err := decide(approver, Decision{RunID: id, Reason: "wrong"})
			require.NoError(t, err)
			require.True(t, marked)
		}
	})
	t.Run("not allowed", func(t *testing.T) {
		id := run(operator, operator, "")
		_, err := approve(operator, id)
		requireCode(t, connect.CodePermissionDenied, err)
		_, err = decide(approver, Decision{RunID: id})
		requireCode(t, connect.CodeInvalidArgument, err)
		_, err = approve(approver, uuid.New())
		requireCode(t, connect.CodeNotFound, err)
	})
	t.Run("in spite of a gate", func(t *testing.T) {
		accept := func(reason string) Decision {
			return Decision{RunID: run(operator, operator, ""), Approved: true, Reason: reason, InSpiteOf: []string{"lint"}}
		}
		_, err := decide(approver, accept(""))
		requireCode(t, connect.CodeInvalidArgument, err)
		_, err = decide(operator, accept("why"))
		requireCode(t, connect.CodePermissionDenied, err)
		d := accept("why")
		_, err = decide(approver, d)
		require.NoError(t, err)
		var gates []string
		require.NoError(t, w.pool.QueryRow(t.Context(), "SELECT in_spite_of FROM approvals WHERE run_id = $1", d.RunID).Scan(&gates))
		require.Equal(t, []string{"lint"}, gates)
	})
	t.Run("the age of the login", func(t *testing.T) {
		token := w.login(Approver)
		// Any login is enough whose session has not ended. TestSessionsEnd says when it has.
		w.exec("UPDATE sessions SET logged_in_at = now() - interval '29 days', last_used_at = now() - interval '6 days'")
		_, err := approve(w.caller(token), run(operator, operator, ""))
		require.NoError(t, err)
	})
	t.Run("steered, and nobody else could approve", func(t *testing.T) {
		onlyOneMayApprove()
		for _, event := range []string{RunSteered, RunTakenOver} {
			marked, err := approve(approver, run(operator, approver, event))
			require.NoError(t, err)
			require.True(t, marked, event)
		}
	})
}

// newBrowser returns the client of a person who follows no redirect to Dex, and
// the server of the pages.
func (w *world) newBrowser(method Method) (*http.Client, string) {
	w.t.Helper()
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	w.t.Cleanup(server.Close)
	browser, err := NewBrowser(w.sessions, server.URL)
	require.NoError(w.t, err)
	method.Browse(mux, browser)
	mux.Handle(tadav1connect.NewSessionServiceHandler(SessionAPI{w.sessions}, connect.WithInterceptors(w.sessions.Check())))
	jar, err := cookiejar.New(nil)
	require.NoError(w.t, err)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, server.URL
}

func (w *world) sessionCount() (count int) {
	w.t.Helper()
	require.NoError(w.t, w.pool.QueryRow(w.t.Context(), "SELECT count(*) FROM sessions").Scan(&count))
	return count
}

func TestBrowserWithDevLogin(t *testing.T) {
	w := newWorld(t)
	client, address := w.newBrowser(dev{})
	sessions := tadav1connect.NewSessionServiceClient(client, address)
	_, err := sessions.GetCaller(t.Context(), connect.NewRequest(&tadav1.GetCallerRequest{}))
	requireCode(t, connect.CodeUnauthenticated, err)

	login := func(user, back string) *http.Response {
		resp, err := client.PostForm(address+"/auth/login", url.Values{"user": {user}, "back": {back}})
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		return resp
	}
	require.Equal(t, http.StatusBadRequest, login("root", "/").StatusCode)
	resp := login("approver", "/runs/1")
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.Equal(t, "/runs/1", resp.Header.Get("Location"))
	require.Contains(t, resp.Header.Get("Set-Cookie"), "HttpOnly")
	require.Contains(t, resp.Header.Get("Set-Cookie"), "SameSite=Strict")
	require.Contains(t, resp.Header.Get("Set-Cookie"), "Max-Age=2592000;", "30 days, as long as a session can last")
	who, err := sessions.GetCaller(t.Context(), connect.NewRequest(&tadav1.GetCallerRequest{}))
	require.NoError(t, err)
	require.Equal(t, "dev-approver", who.Msg.Person.Login)

	// A new login ends the session before it.
	login("viewer", "//evil.example")
	require.Equal(t, 1, w.sessionCount())
	out, err := sessions.Logout(t.Context(), connect.NewRequest(&tadav1.LogoutRequest{}))
	require.NoError(t, err)
	require.Contains(t, out.Header().Get("Set-Cookie"), "Max-Age=0")
	require.Zero(t, w.sessionCount())
	_, err = sessions.GetCaller(t.Context(), connect.NewRequest(&tadav1.GetCallerRequest{}))
	requireCode(t, connect.CodeUnauthenticated, err)
}

// TestBrowserWithDex is the code flow against a stand-in for Dex, which checks
// PKCE as Dex does. dev/e2e/login_test.go does it with Dex itself.
func TestBrowserWithDex(t *testing.T) {
	w := newWorld(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	var asked url.Values // what the browser brought to Dex
	nonce := func() string { return asked.Get("nonce") }
	stand := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/keys" {
			_ = json.NewEncoder(rw).Encode(map[string]any{"keys": []any{map[string]string{
				"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()), "e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
			}}})
			return
		}
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if r.PostFormValue("code") != "good" || r.PostFormValue("client_secret") != "x" || r.PostFormValue("redirect_uri") != asked.Get("redirect_uri") ||
			base64.RawURLEncoding.EncodeToString(sum[:]) != asked.Get("code_challenge") {
			rw.WriteHeader(http.StatusBadRequest)
			_, _ = rw.Write([]byte(`{"error": "invalid_grant"}`))
			return
		}
		token := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
			"iss": "https://login.example", "aud": "tada", "sub": "abc", "exp": time.Now().Add(time.Hour).Unix(), "nonce": nonce(),
			"preferred_username": "octocat", "federated_claims": map[string]string{"connector_id": "github", "user_id": "1234"},
		})
		token.Header["kid"] = "1"
		signed, err := token.SignedString(key)
		if err != nil {
			panic(err)
		}
		_ = json.NewEncoder(rw).Encode(map[string]string{"id_token": signed})
	}))
	defer stand.Close()
	method, err := NewMethod(settings(map[string]string{"OIDC_URL": stand.URL}))
	require.NoError(t, err)
	w.sessions.Issuer = method.Issuer()
	client, address := w.newBrowser(method)
	begin := func() {
		resp, err := client.Get(address + "/auth/login?back=/runs/1")
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		to, err := url.Parse(resp.Header.Get("Location"))
		require.NoError(t, err)
		require.Equal(t, "login.example/auth", to.Host+to.Path)
		asked = to.Query()
		require.Equal(t, "S256", asked.Get("code_challenge_method"))
	}
	callback := func(code, state string) *http.Response {
		resp, err := client.Get(address + "/auth/callback?" + url.Values{"code": {code}, "state": {state}}.Encode())
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		return resp
	}

	begin()
	require.Equal(t, http.StatusForbidden, callback("bad", asked.Get("state")).StatusCode)
	require.Equal(t, http.StatusForbidden, callback("good", asked.Get("state")).StatusCode, "one try for each login")
	begin()
	require.Equal(t, http.StatusForbidden, callback("good", "another").StatusCode)
	begin()
	nonce = func() string { return "of another login" }
	require.Equal(t, http.StatusForbidden, callback("good", asked.Get("state")).StatusCode)
	require.Zero(t, w.sessionCount())

	nonce = func() string { return asked.Get("nonce") }
	begin()
	resp := callback("good", asked.Get("state"))
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	require.Equal(t, "/runs/1", resp.Header.Get("Location"))
	who, err := tadav1connect.NewSessionServiceClient(client, address).GetCaller(t.Context(), connect.NewRequest(&tadav1.GetCallerRequest{}))
	require.NoError(t, err)
	require.Equal(t, []string{"admin"}, who.Msg.Person.Roles)
	require.Equal(t, address, who.Msg.Pages)
}
