//go:build postgres && devauth

// Tests with a real Postgres and the development login. Run them with
// `make auth-test`, which starts a throwaway one.
package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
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
	pool, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	w := &world{t: t, pool: pool}
	admin, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL")) // a service cannot empty the audit log
	require.NoError(t, err)
	defer admin.Close()
	_, err = admin.Exec(t.Context(), "TRUNCATE people CASCADE")
	require.NoError(t, err)

	login, err := NewMethod(settings(map[string]string{"AUTH": "dev", "ENVIRONMENT": "dev"}))
	require.NoError(t, err)
	w.sessions = &Sessions{Pool: pool, Issuer: login.Issuer()}
	check := connect.WithInterceptors(w.sessions.Check())
	mux := http.NewServeMux()
	mux.Handle(login.Handler(w.sessions, check))
	mux.Handle(tadav1connect.NewSessionServiceHandler(SessionAPI{w.sessions}, check))
	mux.Handle(tadav1connect.NewPeopleServiceHandler(PeopleAPI{w.sessions}, check))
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
		{"11:59 after the login, in use", "logged_in_at = now() - interval '11:59', last_used_at = now()", true},
		{"12 hours after the login, in use", "logged_in_at = now() - interval '12:00', last_used_at = now()", false},
		{"59 minutes without use", "last_used_at = now() - interval '59 minutes'", true},
		{"1 hour without use", "last_used_at = now() - interval '1 hour'", false},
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
		w.exec("UPDATE sessions SET last_used_at = now() - interval '2 hours'")
		w.login(Viewer)
		var count int
		require.NoError(t, w.pool.QueryRow(t.Context(), "SELECT count(*) FROM sessions").Scan(&count))
		require.Equal(t, 1, count)
	})
	t.Run("a request counts as use", func(t *testing.T) {
		token := w.login(Viewer)
		for range 3 {
			w.exec("UPDATE sessions SET last_used_at = last_used_at - interval '50 minutes'")
			require.True(t, alive(token))
		}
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
	t.Run("the age of the login", func(t *testing.T) {
		token := w.login(Approver)
		w.exec("UPDATE sessions SET logged_in_at = now() - interval '59 minutes'")
		_, err := approve(w.caller(token), run(operator, operator, ""))
		require.NoError(t, err)
		w.exec("UPDATE sessions SET logged_in_at = now() - interval '1 hour'")
		_, err = approve(w.caller(token), run(operator, operator, ""))
		requireCode(t, connect.CodeUnauthenticated, err)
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

func TestStopAllRuns(t *testing.T) {
	w := newWorld(t)
	owner := w.caller(w.login(Admin)).ID
	ids := map[string]uuid.UUID{}
	for _, status := range []string{"queued", "running", "waiting", "succeeded"} {
		id := uuid.New()
		ids[status] = id
		w.exec("INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)", id)
		w.exec("INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 't', 'b', $2)", id, owner)
		w.exec(`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by, ended_at)
			VALUES ($1, $1, $3::text, 't', 'b', repeat('a', 40), 0, $2, CASE WHEN $3::text = 'succeeded' THEN now() END)`, id, owner, status)
	}
	w.exec("INSERT INTO steps (run_id, name) VALUES ($1, 'implement')", ids["running"])

	before := w.events("run.stopped")
	stopped, err := db.New(w.pool).StopAllRuns(context.Background(), "test")
	require.NoError(t, err)
	require.Len(t, stopped, 3)
	require.Equal(t, before+3, w.events("run.stopped"))
	var active, succeeded int
	require.NoError(t, w.pool.QueryRow(t.Context(),
		`SELECT (SELECT count(*) FROM runs WHERE ended_at IS NULL) + (SELECT count(*) FROM steps WHERE ended_at IS NULL),
		        (SELECT count(*) FROM runs WHERE status = 'succeeded')`).Scan(&active, &succeeded))
	require.Zero(t, active)
	require.Equal(t, 1, succeeded)
	stopped, err = db.New(w.pool).StopAllRuns(context.Background(), "again")
	require.NoError(t, err)
	require.Empty(t, stopped)
}
