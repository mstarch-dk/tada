package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// deviceLogin logs in on the command line, with a Dex that always answers so.
// There is no database, so a login that is accepted fails the test.
func deviceLogin(t *testing.T, status int, answer string) loginAPI {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("client_id") != "tada" || r.PostFormValue("client_secret") != "x" {
			t.Errorf("%s without the client", r.URL.Path)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	method, err := NewMethod(settings(map[string]string{"OIDC_URL": server.URL}))
	require.NoError(t, err)
	return loginAPI{dex: method.(*dex)}
}

func TestStartLogin(t *testing.T) {
	a := deviceLogin(t, http.StatusOK, `{"device_code":"d","user_code":"ABCD","verification_uri_complete":"https://login.example/device?user_code=ABCD","expires_in":300}`)
	got, err := a.StartLogin(t.Context(), connect.NewRequest(&tadav1.StartLoginRequest{}))
	require.NoError(t, err)
	require.Equal(t, "d", got.Msg.DeviceCode)
	require.Equal(t, "ABCD", got.Msg.UserCode)
	require.EqualValues(t, 300, got.Msg.ExpiresInSeconds)
	require.EqualValues(t, 1, got.Msg.IntervalSeconds, "never without a pause between two questions")

	for name, a := range map[string]loginAPI{
		"an error of Dex": deviceLogin(t, http.StatusInternalServerError, `{"error":"server_error"}`),
		"a refusal":       deviceLogin(t, http.StatusBadRequest, `{"error":"invalid_client"}`),
		"no JSON":         deviceLogin(t, http.StatusOK, `<html>`),
		"no code":         deviceLogin(t, http.StatusOK, `{"verification_uri_complete":"https://login.example"}`),
		"no address":      deviceLogin(t, http.StatusOK, `{"device_code":"d"}`),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := a.StartLogin(t.Context(), connect.NewRequest(&tadav1.StartLoginRequest{}))
			require.Equal(t, connect.CodeUnavailable, connect.CodeOf(err))
		})
	}
}

func TestFinishLogin(t *testing.T) {
	for name, test := range map[string]struct {
		status  int
		answer  string
		pending bool
		code    connect.Code
	}{
		"not yet":                 {http.StatusBadRequest, `{"error":"authorization_pending"}`, true, 0},
		"asked too often":         {http.StatusBadRequest, `{"error":"slow_down"}`, true, 0},
		"too late":                {http.StatusBadRequest, `{"error":"expired_token"}`, false, connect.CodeUnauthenticated},
		"refused by the person":   {http.StatusUnauthorized, `{"error":"access_denied"}`, false, connect.CodeUnauthenticated},
		"a token of nobody":       {http.StatusOK, `{"id_token":"x"}`, false, connect.CodeUnauthenticated},
		"no token":                {http.StatusOK, `{}`, false, connect.CodeUnauthenticated},
		"Dex is broken":           {http.StatusBadGateway, `{"error":"authorization_pending"}`, false, connect.CodeUnavailable},
		"an error without a name": {http.StatusBadRequest, `nginx`, false, connect.CodeUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := deviceLogin(t, test.status, test.answer).FinishLogin(t.Context(), connect.NewRequest(&tadav1.FinishLoginRequest{DeviceCode: "d"}))
			if test.pending {
				require.NoError(t, err)
				require.True(t, got.Msg.Pending)
				require.Empty(t, got.Msg.SessionToken)
				return
			}
			require.Equal(t, test.code, connect.CodeOf(err))
		})
	}
	_, err := loginAPI{}.FinishLogin(t.Context(), connect.NewRequest(&tadav1.FinishLoginRequest{}))
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}
