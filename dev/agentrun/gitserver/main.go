// Command gitserver stands in for Forgejo: git over HTTP, only with a password.
// Usage: gitserver <directory> <user> <password>
package main

import (
	"log"
	"net/http"
	"net/http/cgi" //nolint:gosec // a test double without internet
	"os"
)

func main() {
	dir, user, password := os.Args[1], os.Args[2], os.Args[3]
	git := &cgi.Handler{
		Path: "/usr/lib/git-core/git-http-backend",
		Env: []string{
			"GIT_PROJECT_ROOT=" + dir, "GIT_HTTP_EXPORT_ALL=1",
			"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.directory", "GIT_CONFIG_VALUE_0=*",
		},
	}
	log.Fatal(http.ListenAndServe(":3000", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { //nolint:gosec
		if u, p, _ := r.BasicAuth(); u != user || p != password {
			w.Header().Set("WWW-Authenticate", "Basic")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		git.ServeHTTP(w, r)
	})))
}
