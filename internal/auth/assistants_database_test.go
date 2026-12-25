//go:build postgres && devauth

package auth

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func (w *world) assistants() tadav1connect.AssistantServiceClient {
	return tadav1connect.NewAssistantServiceClient(http.DefaultClient, w.url)
}

// assistant makes one with the session of a person.
func (w *world) assistant(session, name string) *tadav1.CreateAssistantTokenResponse {
	w.t.Helper()
	made, err := w.assistants().CreateAssistantToken(w.t.Context(), as(session, &tadav1.CreateAssistantTokenRequest{Name: name}))
	require.NoError(w.t, err)
	return made.Msg
}

func TestAssistantToken(t *testing.T) {
	w := newWorld(t)
	session := w.login(Operator)
	made := w.assistant(session, " claude-laptop ")
	require.True(t, strings.HasPrefix(made.Token, AssistantPrefix))

	// It names the person and itself, and has the roles of the person.
	who, err := tadav1connect.NewSessionServiceClient(http.DefaultClient, w.url).GetCaller(t.Context(), as(made.Token, &tadav1.GetCallerRequest{}))
	require.NoError(t, err)
	require.Equal(t, []string{"dev-operator", "claude-laptop"}, []string{who.Msg.Person.Login, who.Msg.Assistant})
	require.Equal(t, []string{"operator"}, who.Msg.Person.Roles)
	mine, err := w.whoami(session)
	require.NoError(t, err)
	require.Equal(t, mine.Id, who.Msg.Person.Id)
	require.Equal(t, 1, w.events("assistant.token_created"))
	var stored int
	require.NoError(t, w.pool.QueryRow(t.Context(), "SELECT count(*) FROM assistant_tokens t WHERE t::text LIKE '%' || $1 || '%'", strings.TrimPrefix(made.Token, AssistantPrefix)).Scan(&stored))
	require.Zero(t, stored, "only the hash")

	// An assistant makes, sees and ends no tokens, and cannot change roles.
	_, err = w.assistants().CreateAssistantToken(t.Context(), as(made.Token, &tadav1.CreateAssistantTokenRequest{Name: "another"}))
	requireCode(t, connect.CodePermissionDenied, err)
	_, err = w.assistants().ListAssistantTokens(t.Context(), as(made.Token, &tadav1.ListAssistantTokensRequest{}))
	requireCode(t, connect.CodePermissionDenied, err)
	_, err = w.assistants().EndAssistantToken(t.Context(), as(made.Token, &tadav1.EndAssistantTokenRequest{Id: made.Assistant.Id}))
	requireCode(t, connect.CodePermissionDenied, err)
	ofAdmin := w.assistant(w.login(Admin), "claude").Token
	_, err = tadav1connect.NewPeopleServiceClient(http.DefaultClient, w.url).ListPeople(t.Context(), as(ofAdmin, &tadav1.ListPeopleRequest{}))
	requireCode(t, connect.CodePermissionDenied, err)

	// Names.
	for _, name := range []string{"", "  ", "a\u202eb", "a\nb", strings.Repeat("x", 61)} {
		_, err := w.assistants().CreateAssistantToken(t.Context(), as(session, &tadav1.CreateAssistantTokenRequest{Name: name}))
		requireCode(t, connect.CodeInvalidArgument, err)
	}
	_, err = w.assistants().CreateAssistantToken(t.Context(), as(session, &tadav1.CreateAssistantTokenRequest{Name: "claude-laptop"}))
	requireCode(t, connect.CodeAlreadyExists, err)

	// Only the person ends it, at once.
	_, err = w.assistants().EndAssistantToken(t.Context(), as(w.login(Admin), &tadav1.EndAssistantTokenRequest{Id: made.Assistant.Id}))
	requireCode(t, connect.CodeNotFound, err)
	list, err := w.assistants().ListAssistantTokens(t.Context(), as(session, &tadav1.ListAssistantTokensRequest{}))
	require.NoError(t, err)
	require.Len(t, list.Msg.Assistants, 1)
	require.Equal(t, made.Assistant.Id, list.Msg.Assistants[0].Id)
	_, err = w.assistants().EndAssistantToken(t.Context(), as(session, &tadav1.EndAssistantTokenRequest{Id: made.Assistant.Id}))
	require.NoError(t, err)
	_, err = w.whoami(made.Token)
	requireCode(t, connect.CodeUnauthenticated, err)
	require.Equal(t, 1, w.events("assistant.token_ended"))
	_, err = w.whoami(session)
	require.NoError(t, err)
}

// TestAssistantTokenEnds: later than a session, and not with the login that made it.
func TestAssistantTokenEnds(t *testing.T) {
	w := newWorld(t)
	alive := func(token string) bool { _, err := w.whoami(token); return err == nil }
	for name, test := range map[string]struct {
		change string
		alive  bool
	}{
		"almost 30 days old, in use": {"created_at = now() - interval '719:59', last_used_at = now()", true},
		"30 days old, in use":        {"created_at = now() - interval '720:00', last_used_at = now()", false},
		"almost 7 days without use":  {"last_used_at = now() - interval '167:59'", true},
		"7 days without use":         {"last_used_at = now() - interval '168:00'", false},
	} {
		t.Run(name, func(t *testing.T) {
			w.exec("DELETE FROM assistant_tokens")
			session := w.login(Viewer)
			token := w.assistant(session, "claude").Token
			require.True(t, alive(token))
			w.exec("UPDATE assistant_tokens SET " + test.change)
			require.Equal(t, test.alive, alive(token))
			require.Equal(t, test.alive, alive(token), "a request does not bring it back")
			list, err := w.assistants().ListAssistantTokens(t.Context(), as(session, &tadav1.ListAssistantTokensRequest{}))
			require.NoError(t, err)
			require.Equal(t, test.alive, len(list.Msg.Assistants) == 1)
			if !test.alive {
				w.assistant(session, "claude") // its name is free again
			}
		})
	}
	t.Run("the session that made it ends before it, and makes no other", func(t *testing.T) {
		session := w.login(Viewer)
		token := w.assistant(session, "late").Token
		w.exec("UPDATE sessions SET logged_in_at = now() - interval '12 hours'")
		require.Equal(t, []bool{false, true}, []bool{alive(session), alive(token)})
		_, err := w.assistants().CreateAssistantToken(t.Context(), as(session, &tadav1.CreateAssistantTokenRequest{Name: "later"}))
		requireCode(t, connect.CodeUnauthenticated, err)
	})
	t.Run("its person sees when it ends", func(t *testing.T) {
		session := w.login(Viewer)
		w.exec("DELETE FROM assistant_tokens")
		made := w.assistant(session, "claude").Assistant
		require.Equal(t, 30*24*time.Hour, made.EndsAt.AsTime().Sub(made.CreatedAt.AsTime()))
		require.Equal(t, 7*24*time.Hour, made.EndsUnusedAt.AsTime().Sub(made.LastUsedAt.AsTime()))
		w.exec("UPDATE assistant_tokens SET created_at = now() - interval '25 days'")
		list, err := w.assistants().ListAssistantTokens(t.Context(), as(session, &tadav1.ListAssistantTokensRequest{}))
		require.NoError(t, err)
		require.Equal(t, list.Msg.Assistants[0].EndsAt.AsTime(), list.Msg.Assistants[0].EndsUnusedAt.AsTime(), "use does not make it last longer")
	})
	t.Run("the roles of the person count at each request", func(t *testing.T) {
		token := w.assistant(w.login(Operator), "claude").Token
		require.True(t, alive(token))
		w.exec("DELETE FROM role_bindings WHERE role = 'operator'")
		_, err := w.whoami(token)
		requireCode(t, connect.CodePermissionDenied, err)
	})
	t.Run("the assistant can end its own, and only that", func(t *testing.T) {
		session := w.login(Viewer)
		token, other := w.assistant(session, "one").Token, w.assistant(session, "two").Token
		_, err := tadav1connect.NewSessionServiceClient(http.DefaultClient, w.url).Logout(t.Context(), as(token, &tadav1.LogoutRequest{}))
		require.NoError(t, err)
		require.Equal(t, []bool{false, true, true}, []bool{alive(token), alive(other), alive(session)})
	})
	t.Run("another issuer", func(t *testing.T) {
		token := w.assistant(w.login(Admin), "claude").Token
		_, err := (&Sessions{Pool: w.pool, Issuer: "https://login.example"}).caller(t.Context(), http.Header{"Authorization": {"Bearer " + token}})
		requireCode(t, connect.CodeUnauthenticated, err)
	})
	t.Run("not a token", func(t *testing.T) {
		session := w.login(Admin)
		for _, token := range []string{AssistantPrefix, AssistantPrefix + "x", AssistantPrefix + session} {
			_, err := w.whoami(token)
			requireCode(t, connect.CodeUnauthenticated, err)
		}
	})
}

// TestAssistantCannotApprove: also where Decide is called without the check in
// front of the API, and with the token in the cookie of a browser.
func TestAssistantCannotApprove(t *testing.T) {
	w := newWorld(t)
	token := w.assistant(w.login(Admin), "claude").Token
	err := pgx.BeginFunc(t.Context(), w.pool, func(tx pgx.Tx) error {
		_, _, err := Decide(t.Context(), tx, w.caller(token), Decision{RunID: uuid.New(), TreeHash: strings.Repeat("b", 40), Approved: true, InSpiteOf: []string{"lint"}, Reason: "why"})
		return err
	})
	requireCode(t, connect.CodePermissionDenied, err)

	browser, err := NewBrowser(w.sessions, "http://tada.example")
	require.NoError(t, err)
	require.NotNil(t, browser)
	header := http.Header{"Cookie": {"tada_session=" + token}}
	for _, procedure := range []string{tadav1connect.ChangeServiceApproveChangeProcedure, tadav1connect.RunServiceStartRunProcedure, tadav1connect.PeopleServiceGrantRoleProcedure} {
		_, err := check{w.sessions}.authorize(t.Context(), procedure, header)
		requireCode(t, connect.CodePermissionDenied, err)
	}
	_, err = check{w.sessions}.authorize(t.Context(), tadav1connect.BacklogServiceEditItemsProcedure, header)
	require.NoError(t, err)
}
