package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
)

// TestRoles has, for each role, everything that ADR-0019 and ADR-0015 allow it. What is not
// listed must be refused.
func TestRoles(t *testing.T) {
	viewer := []Action{See, ManageAssistants}
	operator := append([]Action{ReadTranscript, StartRun, SteerRun, TakeOverRun, StopRun, ChangeBacklog, ReleaseItem, ApprovePlan, AnswerRequest, ExportBacklog, ClassifyFailure}, viewer...)
	approver := append([]Action{Approve, AnswerGate, MarkPublic}, operator...)
	admin := append([]Action{ChangePeople, ChangeBudgets, ChangeRepositories, ChangeModels, WidenRights, DeleteItem, ImportBacklog, ApproveTool, BlockTool, AllowUnattended, PullPackages}, approver...)
	require.Len(t, needs, len(admin), "an action is missing here")

	for name, test := range map[string]struct {
		roles []Role
		may   []Action
	}{
		"viewer":              {[]Role{Viewer}, viewer},
		"operator":            {[]Role{Operator}, operator},
		"approver":            {[]Role{Approver}, approver},
		"admin":               {[]Role{Admin}, admin},
		"viewer and approver": {[]Role{Viewer, Approver}, approver},
		"nobody":              {nil, nil},
		"unknown role":        {[]Role{"owner"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			caller := Caller{Roles: test.roles, Fresh: true}
			for action := range needs {
				err := caller.May(action)
				if slices.Contains(test.may, action) {
					require.NoError(t, err, action)
				} else {
					require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), action)
				}
			}
		})
	}
	require.Error(t, Caller{Roles: []Role{Admin}, Fresh: true}.May("launch"), "an action without a role")
}

func TestOnlyAnApprovalNeedsAFreshLogin(t *testing.T) {
	for action := range needs {
		err := Caller{Roles: []Role{Admin}}.May(action)
		if action == Approve || action == ApproveTool || action == AllowUnattended {
			require.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
		} else {
			require.NoError(t, err, action)
		}
	}
}

// TestRulesAreComplete finds an RPC without a rule, and a rule without an RPC.
func TestRulesAreComplete(t *testing.T) {
	found := map[string]bool{}
	protoregistry.GlobalFiles.RangeFilesByPackage("tada.v1", func(file protoreflect.FileDescriptor) bool {
		for i := range file.Services().Len() {
			service := file.Services().Get(i)
			for j := range service.Methods().Len() {
				found["/"+string(service.FullName())+"/"+string(service.Methods().Get(j).Name())] = true
			}
		}
		return true
	})
	delete(found, "/tada.v1.PingService/Ping") // nothing serves it
	for procedure := range found {
		require.Contains(t, rules, procedure, "add it to rules")
	}
	for procedure, action := range rules {
		require.Contains(t, found, procedure)
		if action != everybody {
			require.Contains(t, needs, action)
		}
	}
}

func TestRPCWithoutRuleIsRefused(t *testing.T) {
	_, err := check{&Sessions{}}.authorize(t.Context(), "/tada.v1.New/Thing", http.Header{})
	require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}

func TestPrintable(t *testing.T) {
	require.Equal(t, "a[31mb", printable("a\x1b[31mb\u202e\n"))
	require.Equal(t, "unnamed", printable("\x07"))
	require.Len(t, printable(strings.Repeat("x", 1000)), 100)
}

func settings(change map[string]string) func(string) string {
	all := map[string]string{
		"AUTH": "oidc", "OIDC_ISSUER": "https://login.example", "OIDC_URL": "http://dex:5556",
		"OIDC_CLIENT_ID": "tada", "OIDC_CLIENT_SECRET": "x", "FIRST_ADMIN": "github:1234",
	}
	for name, value := range change {
		all[name] = value
	}
	return func(name string) string { return all[name] }
}

func TestSettings(t *testing.T) {
	_, err := NewMethod(settings(nil))
	require.NoError(t, err)
	for _, name := range []string{"AUTH", "OIDC_ISSUER", "OIDC_URL", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "FIRST_ADMIN"} {
		_, err := NewMethod(settings(map[string]string{name: ""}))
		require.ErrorContains(t, err, name+" is not set")
	}
	for name, value := range map[string]string{"AUTH": "none", "FIRST_ADMIN": "mstarch-dk"} {
		_, err := NewMethod(settings(map[string]string{name: value}))
		require.ErrorContains(t, err, name)
	}
}

// TestIdentityToken gives api tokens from a stand-in for Dex.
func TestIdentityToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer server.Close()
	method, err := NewMethod(settings(map[string]string{"OIDC_URL": server.URL}))
	require.NoError(t, err)

	sign := func(method jwt.SigningMethod, key any, change jwt.MapClaims) string {
		claims := jwt.MapClaims{
			"iss": "https://login.example", "aud": "tada", "sub": "abc", "exp": time.Now().Add(time.Hour).Unix(),
			"preferred_username": "octocat", "name": "Mona",
			"federated_claims": map[string]string{"connector_id": "github", "user_id": "99"},
		}
		for name, value := range change {
			claims[name] = value
		}
		token := jwt.NewWithClaims(method, claims)
		token.Header["kid"] = "1"
		signed, err := token.SignedString(key)
		require.NoError(t, err)
		return signed
	}
	from := func(connector, id string) jwt.MapClaims {
		return jwt.MapClaims{"federated_claims": map[string]string{"connector_id": connector, "user_id": id}}
	}
	for name, test := range map[string]struct {
		claims jwt.MapClaims
		want   identity
	}{
		"somebody":                        {nil, identity{subject: "abc", login: "octocat"}},
		"the first administrator":         {from("github", "1234"), identity{subject: "abc", login: "octocat", role: Admin}},
		"the same id at another provider": {from("local", "1234"), identity{subject: "abc", login: "octocat"}},
		"a name like the administrator's": {jwt.MapClaims{"preferred_username": "github:1234"}, identity{subject: "abc", login: "github:1234"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := method.(*dex).identify(context.Background(), sign(jwt.SigningMethodRS256, key, test.claims), "")
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
	for name, token := range map[string]string{
		"for another client":   sign(jwt.SigningMethodRS256, key, jwt.MapClaims{"aud": "other"}),
		"from another issuer":  sign(jwt.SigningMethodRS256, key, jwt.MapClaims{"iss": "https://evil.example"}),
		"expired":              sign(jwt.SigningMethodRS256, key, jwt.MapClaims{"exp": time.Now().Add(-time.Minute).Unix()}),
		"signed by another":    sign(jwt.SigningMethodRS256, other, nil),
		"without a signature":  sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, nil),
		"signed with a secret": sign(jwt.SigningMethodHS256, []byte("x"), nil),
		"without a subject":    sign(jwt.SigningMethodRS256, key, jwt.MapClaims{"sub": ""}),
		"of a browser":         sign(jwt.SigningMethodRS256, key, jwt.MapClaims{"nonce": "x"}),
		"empty":                "",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := method.(*dex).identify(context.Background(), token, "")
			require.Error(t, err)
		})
	}
}
