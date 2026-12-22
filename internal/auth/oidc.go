package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/coreos/go-oidc/v3/oidc"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// dex logs people in through Dex: the command line with the device flow (RFC
// 8628), a browser with the code flow in browser.go. api talks to
// Dex itself, so its client secret and the identity token stay on the server.
type dex struct {
	issuer   string // what the tokens say, and where browsers find Dex
	url      string // where api finds Dex
	client   string
	secret   string
	admin    string // <connector>:<id there>, such as github:1234
	http     *http.Client
	verifier *oidc.IDTokenVerifier
}

func newOIDC(getenv func(string) string) (Method, error) {
	env := map[string]string{}
	for _, name := range []string{"OIDC_ISSUER", "OIDC_URL", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "FIRST_ADMIN"} {
		if env[name] = getenv(name); env[name] == "" {
			return nil, fmt.Errorf("%s is not set", name)
		}
	}
	if connector, id, ok := strings.Cut(env["FIRST_ADMIN"], ":"); !ok || connector == "" || id == "" {
		return nil, errors.New("FIRST_ADMIN must be <connector>:<id>, such as github:1234")
	}
	d := &dex{
		issuer: env["OIDC_ISSUER"], url: strings.TrimSuffix(env["OIDC_URL"], "/"),
		client: env["OIDC_CLIENT_ID"], secret: env["OIDC_CLIENT_SECRET"], admin: env["FIRST_ADMIN"],
		http: &http.Client{Timeout: 10 * time.Second},
	}
	// Without a request to Dex, so that api also starts while Dex is down. The
	// keys are fetched with the first login, and again when a token has a new one.
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), d.http), d.url+"/keys")
	d.verifier = oidc.NewVerifier(d.issuer, keys, &oidc.Config{ClientID: d.client})
	return d, nil
}

func (d *dex) Issuer() string { return d.issuer }

func (d *dex) Handler(s *Sessions, options ...connect.HandlerOption) (string, http.Handler) {
	return tadav1connect.NewLoginServiceHandler(loginAPI{d, s}, options...)
}

type loginAPI struct {
	dex      *dex
	sessions *Sessions
}

// scopes: federated:id adds the id at GitHub, which names the first administrator.
const scopes = "openid profile federated:id"

// StartLogin implements tada.v1.LoginService.
func (a loginAPI) StartLogin(ctx context.Context, _ *connect.Request[tadav1.StartLoginRequest]) (*connect.Response[tadav1.StartLoginResponse], error) {
	var answer struct {
		DeviceCode string `json:"device_code"`
		UserCode   string `json:"user_code"`
		URL        string `json:"verification_uri_complete"`
		ExpiresIn  int32  `json:"expires_in"`
		Interval   int32  `json:"interval"`
	}
	problem, err := a.dex.post(ctx, "/device/code", url.Values{"scope": {scopes}}, &answer)
	if err == nil && (problem != "" || answer.DeviceCode == "" || answer.URL == "") {
		err = fmt.Errorf("unexpected answer, error %q", problem)
	}
	if err != nil {
		return nil, unavailable(err)
	}
	return connect.NewResponse(&tadav1.StartLoginResponse{
		DeviceCode: answer.DeviceCode, UserCode: answer.UserCode, VerificationUrl: answer.URL,
		IntervalSeconds: max(answer.Interval, 1), ExpiresInSeconds: answer.ExpiresIn,
	}), nil
}

// FinishLogin implements tada.v1.LoginService.
func (a loginAPI) FinishLogin(ctx context.Context, req *connect.Request[tadav1.FinishLoginRequest]) (*connect.Response[tadav1.FinishLoginResponse], error) {
	if req.Msg.DeviceCode == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("device_code is required"))
	}
	var answer struct {
		IDToken string `json:"id_token"`
	}
	problem, err := a.dex.post(ctx, "/token", url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {req.Msg.DeviceCode},
	}, &answer)
	switch {
	case err != nil:
		return nil, unavailable(err)
	case problem == "authorization_pending" || problem == "slow_down":
		return connect.NewResponse(&tadav1.FinishLoginResponse{Pending: true}), nil
	case problem != "":
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("this login has ended: start again"))
	}
	who, err := a.dex.identify(ctx, answer.IDToken, "")
	if err != nil {
		log.Printf("auth: Dex gave an identity token that does not count: %v", err)
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("the login was not accepted"))
	}
	token, err := a.sessions.begin(ctx, who)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&tadav1.FinishLoginResponse{SessionToken: token}), nil
}

// identify checks an identity token and returns who it is about. nonce ties it
// to the login of one browser; it is empty for the device login.
func (d *dex) identify(ctx context.Context, raw, nonce string) (identity, error) {
	token, err := d.verifier.Verify(ctx, raw)
	if err != nil {
		return identity{}, err
	}
	if token.Nonce != nonce {
		return identity{}, errors.New("it belongs to another login")
	}
	var claims struct {
		Login     string `json:"preferred_username"` // the name at GitHub
		Name      string `json:"name"`
		Federated struct {
			Connector string `json:"connector_id"`
			ID        string `json:"user_id"`
		} `json:"federated_claims"`
	}
	if err := token.Claims(&claims); err != nil {
		return identity{}, err
	}
	if token.Subject == "" {
		return identity{}, errors.New("no subject")
	}
	who := identity{subject: token.Subject, login: claims.Login}
	if who.login == "" {
		who.login = claims.Name
	}
	if claims.Federated.Connector+":"+claims.Federated.ID == d.admin {
		who.role = Admin
	}
	return who, nil
}

// post sends a form to Dex as the client tada. problem is the error code of
// OAuth, if Dex answered with one.
func (d *dex) post(ctx context.Context, path string, form url.Values, answer any) (problem string, err error) {
	form.Set("client_id", d.client)
	form.Set("client_secret", d.secret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.url+path, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := d.http.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode == http.StatusOK {
		return "", json.Unmarshal(body, answer)
	}
	var failure struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(body, &failure) != nil || failure.Error == "" || resp.StatusCode >= 500 {
		return "", fmt.Errorf("%s answered %s", path, resp.Status)
	}
	return failure.Error, nil
}

func unavailable(err error) error {
	log.Printf("auth: Dex: %v", err)
	return connect.NewError(connect.CodeUnavailable, errors.New("nobody can log in now, because the login service does not work; runs go on"))
}
