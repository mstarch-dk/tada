package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLocal(t *testing.T) {
	for back, want := range map[string]string{
		"/runs/1?x=2":            "/runs/1?x=2",
		"":                       "/",
		"runs/1":                 "/",
		"https://evil.example/":  "/",
		"//evil.example/":        "/",
		"/\\evil.example/":       "/",
		"/\t/evil.example/":      "/",
		"/auth/login?back=/runs": "/", // it would go around
		"javascript:alert(1)":    "/",
	} {
		require.Equal(t, want, local(back), back)
	}
}

func TestAddressOfThePages(t *testing.T) {
	for _, address := range []string{"", "tada.example", "ftp://tada.example", "https://tada.example/", "https://tada.example/tada", "https://me@tada.example", "https://"} {
		_, err := NewBrowser(&Sessions{}, address)
		require.Error(t, err, address)
	}
}

// TestCookie: where no browser logs in, a cookie means nothing. Over https, only
// the name counts that no other site can set.
func TestCookie(t *testing.T) {
	header := func(name string) http.Header { return http.Header{"Cookie": {name + "=abc"}} }
	s := &Sessions{}
	_, found := s.token(header("tada_session"))
	require.False(t, found)

	_, err := NewBrowser(s, "http://10.78.0.1:8080")
	require.NoError(t, err)
	token, found := s.token(header("tada_session"))
	require.True(t, found)
	require.Equal(t, "abc", token)
	token, _ = s.token(http.Header{"Cookie": {"tada_session=abc"}, "Authorization": {"Bearer def"}})
	require.Equal(t, "def", token)
	_, found = s.token(header("tada_login"))
	require.False(t, found)

	b, err := NewBrowser(s, "https://tada.example")
	require.NoError(t, err)
	_, found = s.token(header("tada_session"))
	require.False(t, found)
	_, found = s.token(header("__Host-tada_session"))
	require.True(t, found)

	w := httptest.NewRecorder()
	b.set(w, "tada_session", "abc", 60, http.SameSiteStrictMode)
	require.Equal(t, "__Host-tada_session=abc; Path=/; Max-Age=60; HttpOnly; Secure; SameSite=Strict", w.Header().Get("Set-Cookie"))
}

// TestOnlyTheBrowserThatBegan: nobody can finish a login that they did not
// begin, or give another person their own.
func TestOnlyTheBrowserThatBegan(t *testing.T) {
	b, err := NewBrowser(&Sessions{}, "https://tada.example")
	require.NoError(t, err)
	began := httptest.NewRecorder()
	first := b.begin(began, "/runs/1")
	cookie := began.Result().Cookies()[0]
	require.True(t, cookie.HttpOnly)

	resume := func(state string, cookies ...*http.Cookie) (attempt, bool) {
		r := httptest.NewRequest(http.MethodGet, "/auth/callback?code=x&state="+state, nil)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		return b.resume(httptest.NewRecorder(), r)
	}
	got, ok := resume(first.state, cookie)
	require.True(t, ok)
	require.Equal(t, first, got)
	_, ok = resume(first.state)
	require.False(t, ok, "without the cookie")
	_, ok = resume("", cookie)
	require.False(t, ok, "without a state")
	_, ok = resume(b.begin(httptest.NewRecorder(), "/").state, cookie)
	require.False(t, ok, "the state of another login")
	_, ok = resume("", &http.Cookie{Name: cookie.Name, Value: "..."})
	require.False(t, ok, "an empty cookie")
}
