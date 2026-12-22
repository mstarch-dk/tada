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

// Browse implements Method: a page with a button for each user.
func (dev) Browse(mux *http.ServeMux, b *Browser) {
	mux.HandleFunc("GET /auth/login", func(w http.ResponseWriter, r *http.Request) {
		show(w, http.StatusOK, pageData{
			Title: "Development login", Text: "Who are you? Nobody asks for a password here.", Back: local(r.URL.Query().Get("back")), Users: roles,
		})
	})
	mux.HandleFunc("POST /auth/login", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
		who, err := devUser(r.PostFormValue("user"))
		if err != nil {
			refusePage(w, err)
			return
		}
		b.finish(w, r, who, local(r.PostFormValue("back")))
	})
}

func devUser(name string) (identity, error) {
	role := Role(name)
	if !slices.Contains(roles, role) {
		return identity{}, connect.NewError(connect.CodeInvalidArgument, errors.New("user must be one of: "+join(roles)))
	}
	return identity{subject: name, login: "dev-" + name, role: role}, nil
}

type devAPI struct{ sessions *Sessions }

// DevLogin starts a session for a fixed user.
func (a devAPI) DevLogin(ctx context.Context, req *connect.Request[tadav1.DevLoginRequest]) (*connect.Response[tadav1.DevLoginResponse], error) {
	who, err := devUser(req.Msg.User)
	if err != nil {
		return nil, err
	}
	token, err := a.sessions.begin(ctx, who)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&tadav1.DevLoginResponse{SessionToken: token}), nil
}
