package auth

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect"
)

// Method is a way to log in.
type Method interface {
	// Issuer is the first half of what identifies a person. Sessions of people
	// of another issuer do not count.
	Issuer() string
	// Handler serves the RPCs of the login.
	Handler(*Sessions, ...connect.HandlerOption) (path string, handler http.Handler)
	// Browse serves the pages of the login for a browser, below /auth/.
	Browse(*http.ServeMux, *Browser)
}

// methods has what this build knows. The development login adds itself in
// builds with the tag devauth.
var methods = map[string]func(getenv func(string) string) (Method, error){"oidc": newOIDC}

// NewMethod reads AUTH and what belongs to it. There is no default, so that a
// forgotten setting cannot open anything.
func NewMethod(getenv func(string) string) (Method, error) {
	name := getenv("AUTH")
	known := strings.Join(slices.Sorted(maps.Keys(methods)), " or ")
	if name == "" {
		return nil, fmt.Errorf("AUTH is not set; it must be %s", known)
	}
	method, found := methods[name]
	if !found {
		return nil, fmt.Errorf("AUTH is %q, which this build does not know; it must be %s", name, known)
	}
	return method(getenv)
}
