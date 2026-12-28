package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"strings"

	"connectrpc.com/connect"
)

// Browser logs people in who use the pages in web/. A browser gets the token of
// its session only as a cookie that no script can read (ADR-0019, ADR-0035).
type Browser struct {
	sessions *Sessions
	address  string // of the pages, as the browser sees them
	secure   bool   // over https
}

// NewBrowser lets people log in at this address, such as
// https://tada.example. From then on, the cookie of a session counts too.
func NewBrowser(s *Sessions, address string) (*Browser, error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil {
		return nil, fmt.Errorf("%q is not the address of a site, such as https://tada.example", address)
	}
	b := &Browser{sessions: s, address: address, secure: u.Scheme == "https"}
	s.cookie, s.pages = b.name("tada_session"), address
	return b, nil
}

// name has a prefix with which a browser takes the cookie only from this host
// itself, and only over https. Over http there is no such protection.
func (b *Browser) name(cookie string) string {
	if b.secure {
		return "__Host-" + cookie
	}
	return cookie
}

func (b *Browser) set(w http.ResponseWriter, cookie, value string, seconds int, site http.SameSite) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // without https, a secure cookie would never come back
		Name: b.name(cookie), Value: value, Path: "/", MaxAge: seconds, HttpOnly: true, Secure: b.secure, SameSite: site,
	})
}

// forget removes the cookie of a session from the browser, if there can be one.
func (s *Sessions) forget(header http.Header) {
	if s.cookie != "" {
		cookie := http.Cookie{Name: s.cookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: strings.HasPrefix(s.cookie, "__Host-"), SameSite: http.SameSiteStrictMode} //nolint:gosec // as in set
		header.Add("Set-Cookie", cookie.String())
	}
}

// attempt is a login that is under way. It is in a cookie, so that only the
// browser that began a login can finish it.
type attempt struct {
	state, nonce, verifier string
	back                   string // the page to go to afterwards
}

const loginCookie = "tada_login"

func (b *Browser) begin(w http.ResponseWriter, back string) attempt {
	a := attempt{rand.Text(), rand.Text(), rand.Text() + rand.Text(), local(back)}
	value := strings.Join([]string{a.state, a.nonce, a.verifier, base64.RawURLEncoding.EncodeToString([]byte(a.back))}, ".")
	// Lax: the browser comes back from the site of Dex.
	b.set(w, loginCookie, value, 600, http.SameSiteLaxMode)
	return a
}

// resume returns the login that this browser began, and forgets it.
func (b *Browser) resume(w http.ResponseWriter, r *http.Request) (attempt, bool) {
	cookie, err := r.Cookie(b.name(loginCookie))
	if err != nil {
		return attempt{}, false
	}
	b.set(w, loginCookie, "", -1, http.SameSiteLaxMode)
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 4 {
		return attempt{}, false
	}
	back, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil {
		return attempt{}, false
	}
	a := attempt{parts[0], parts[1], parts[2], local(string(back))}
	state := r.URL.Query().Get("state")
	return a, state != "" && subtle.ConstantTimeCompare([]byte(state), []byte(a.state)) == 1
}

func (a attempt) challenge() string {
	sum := sha256.Sum256([]byte(a.verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// local returns a path of this site, or the first page for anything else.
func local(back string) string {
	u, err := url.Parse(back)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(back, "/") || strings.HasPrefix(back, "//") ||
		strings.ContainsAny(back, "\\\r\n\t") || strings.HasPrefix(back, "/auth/") {
		return "/"
	}
	return back
}

// finish gives the browser a new session and ends the one that it had.
func (b *Browser) finish(w http.ResponseWriter, r *http.Request, who identity, back string) {
	token, err := b.sessions.begin(r.Context(), who)
	if err != nil {
		refusePage(w, err)
		return
	}
	if err := b.sessions.end(r.Context(), r.Header); err != nil {
		log.Printf("auth: the session before the new one: %v", err)
	}
	// As long as a session can last. The server decides when it ends.
	b.set(w, "tada_session", token, int(sessionLife.Seconds()), http.SameSiteStrictMode)
	http.Redirect(w, r, back, http.StatusSeeOther) //nolint:gosec // local checked it
}

var page = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="en"><meta charset="utf-8"><title>tada: log in</title>
<h1>{{.Title}}</h1>
<p>{{.Text}}</p>
{{range .Users}}<form method="post"><input type="hidden" name="back" value="{{$.Back}}"><button name="user" value="{{.}}">{{.}}</button></form>
{{end}}{{if .Again}}<p><a href="/auth/login">Log in again</a></p>{{end}}
</html>
`))

type pageData struct {
	Title, Text, Back string
	Users             []Role
	Again             bool
}

func show(w http.ResponseWriter, status int, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := page.Execute(w, data); err != nil {
		log.Printf("auth: page: %v", err)
	}
}

func refusePage(w http.ResponseWriter, err error) {
	status, text := http.StatusInternalServerError, "tada has a problem; its log says more."
	if known, ok := errors.AsType[*connect.Error](err); ok {
		text = known.Message()
		switch known.Code() {
		case connect.CodePermissionDenied, connect.CodeUnauthenticated:
			status = http.StatusForbidden
		case connect.CodeInvalidArgument:
			status = http.StatusBadRequest
		case connect.CodeUnavailable:
			status = http.StatusServiceUnavailable
		}
	}
	show(w, status, pageData{Title: "You are not logged in", Text: text, Again: true})
}

// Browse implements Method: the authorization code flow with PKCE. Dex knows
// the address of /auth/callback, and sends a browser to no other.
func (d *dex) Browse(mux *http.ServeMux, b *Browser) {
	callback := b.address + "/auth/callback"
	mux.HandleFunc("GET /auth/login", func(w http.ResponseWriter, r *http.Request) {
		a := b.begin(w, r.URL.Query().Get("back"))
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, strings.TrimSuffix(d.issuer, "/")+"/auth?"+url.Values{
			"client_id": {d.client}, "redirect_uri": {callback}, "response_type": {"code"}, "scope": {scopes},
			"state": {a.state}, "nonce": {a.nonce}, "code_challenge": {a.challenge()}, "code_challenge_method": {"S256"},
		}.Encode(), http.StatusSeeOther)
	})
	mux.HandleFunc("GET /auth/callback", func(w http.ResponseWriter, r *http.Request) {
		a, ok := b.resume(w, r)
		if !ok {
			refusePage(w, connect.NewError(connect.CodeUnauthenticated, errors.New("this login did not begin in this browser, or it took longer than 10 minutes")))
			return
		}
		who, err := d.redeem(r.Context(), r.URL.Query().Get("code"), callback, a)
		if err != nil {
			refusePage(w, err)
			return
		}
		b.finish(w, r, who, a.back)
	})
}

// redeem exchanges the code that a browser brought for who the person is.
func (d *dex) redeem(ctx context.Context, code, callback string, a attempt) (identity, error) {
	refused := connect.NewError(connect.CodeUnauthenticated, errors.New("the login was not accepted"))
	if code == "" { // Dex says why in its own page or in its log
		return identity{}, refused
	}
	var answer struct {
		IDToken string `json:"id_token"`
	}
	problem, err := d.post(ctx, "/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {callback}, "code_verifier": {a.verifier},
	}, &answer)
	if err != nil {
		return identity{}, unavailable(err)
	}
	if problem != "" {
		log.Printf("auth: Dex does not accept the code of a browser: %q", problem)
		return identity{}, refused
	}
	who, err := d.identify(ctx, answer.IDToken, a.nonce)
	if err != nil {
		log.Printf("auth: Dex gave an identity token that does not count: %v", err)
		return identity{}, refused
	}
	return who, nil
}
