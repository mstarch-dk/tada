//go:build devauth

package auth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"slices"

	"connectrpc.com/connect"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

func init() { methods["dev"] = newDev }

// dev logs in one of four fixed users, one for each role, without a password.
// The issuer of these people is "dev".
type dev struct{}

func newDev(getenv func(string) string) (Method, error) {
	if environment := getenv("ENVIRONMENT"); environment != "dev" {
		return nil, fmt.Errorf("AUTH is dev, which needs no password, but ENVIRONMENT is %q and not dev", environment)
	}
	log.Print("DEVELOPMENT LOGIN: everybody who reaches this service can be administrator")
	return dev{}, nil
}

func (dev) Issuer() string { return "dev" }

func (dev) Handler(s *Sessions, options ...connect.HandlerOption) (string, http.Handler) {
	return tadav1connect.NewDevLoginServiceHandler(devAPI{s}, options...)
}

type devAPI struct{ sessions *Sessions }

// DevLogin starts a session for a fixed user.
func (a devAPI) DevLogin(ctx context.Context, req *connect.Request[tadav1.DevLoginRequest]) (*connect.Response[tadav1.DevLoginResponse], error) {
	role := Role(req.Msg.User)
	if !slices.Contains(roles, role) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("user must be one of: "+join(roles)))
	}
	token, err := a.sessions.begin(ctx, identity{subject: req.Msg.User, login: "dev-" + req.Msg.User, role: role})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&tadav1.DevLoginResponse{SessionToken: token}), nil
}
