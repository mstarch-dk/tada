// Package webui serves the pages of web/ to a browser, next to the API and from
// the same origin (ADR-0035). The pages show text that agents wrote, so what a
// page may do is limited here as well as in web/ (threat T12).
package webui

import (
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"
)

// policy lets a page run only the scripts of this site and talk only to this
// site. An image, a frame or a form of another address does not work, whatever
// text ends up in the page. No string becomes a script or HTML: React does not
// need that.
const policy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; " +
	"form-action 'self'; base-uri 'none'; frame-ancestors 'none'; require-trusted-types-for 'script'; trusted-types 'none'"

// Handler serves the built app in the directory. Every address without a file
// gets the first page, because the app has addresses of its own.
func Handler(dir string) (http.Handler, error) {
	root, err := os.OpenRoot(dir) // no link leads out of it
	if err != nil {
		return nil, err
	}
	files := root.FS()
	if _, err := root.Stat("index.html"); err != nil {
		return nil, fmt.Errorf("%s has no built app: %w", dir, err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.NotFound(w, r)
			return
		}
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if info, err := root.Stat(name); name != "" && err == nil && info.Mode().IsRegular() && name != "index.html" {
			if strings.HasPrefix(name, "assets/") { // Vite puts a hash in these names
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
			http.ServeFileFS(w, r, files, name)
			return
		}
		// Not for a missing file, or an old page would take HTML for its script.
		// The number of an item can have a dot, and so can a repository.
		if path.Ext(name) != "" && !strings.HasPrefix(name, "backlog/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page, err := root.ReadFile("index.html")
		if err != nil {
			http.Error(w, "the app is not there", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(page)
	}), nil
}

// Protect is for everything that a browser reaches, the API too: it sets the
// limits of a page, and refuses what the page of another site sends. A cookie
// goes along with a request from another port of this host, so it alone does
// not show that one of our pages sent it.
func Protect(next http.Handler) http.Handler {
	next = http.NewCrossOriginProtection().Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name, value := range map[string]string{
			"Content-Security-Policy": policy, "X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY",
			"Referrer-Policy": "same-origin", "Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin",
		} {
			w.Header().Set(name, value)
		}
		next.ServeHTTP(w, r)
	})
}
