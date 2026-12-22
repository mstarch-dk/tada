package environment

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func replaceOnce(text string, change [2]string) string {
	return strings.Replace(text, change[0], change[1], 1)
}

// repository makes a repository with one commit on main, and returns a function
// that runs git there.
func repository(t *testing.T, files map[string]string) (string, func(args ...string) string) {
	t.Helper()
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = dir
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_COMMITTER_DATE=2026-01-02T12:00:00Z"}
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	git("init", "--quiet", "--initial-branch=main")
	for name, content := range files {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644))
	}
	git("add", "--all")
	git("commit", "--quiet", "--message=first")
	return dir, git
}

func fetch(t *testing.T, address string) *Source {
	t.Helper()
	source, err := Fetch(t.Context(), t.TempDir(), Specification{Repository: "fixture:x"}, address)
	require.NoError(t, err)
	return source
}

func TestSourceKnowsOnlyTheDefaultBranch(t *testing.T) {
	dir, git := repository(t, map[string]string{"a": "1"})
	first := git("rev-parse", "HEAD")
	git("checkout", "--quiet", "-b", "scratch")
	git("commit", "--quiet", "--allow-empty", "--message=scratch")
	scratch := git("rev-parse", "HEAD")
	git("checkout", "--quiet", "main")
	git("commit", "--quiet", "--allow-empty", "--message=second")
	tip := git("rev-parse", "HEAD")

	source := fetch(t, dir)
	commit, err := source.Commit(t.Context(), "")
	require.NoError(t, err)
	require.Equal(t, tip, commit)
	commit, err = source.Commit(t.Context(), first)
	require.NoError(t, err)
	require.Equal(t, first, commit)
	day, err := source.day(t.Context(), first)
	require.NoError(t, err)
	require.Equal(t, "2026-01-02", day)
	for _, refused := range []string{scratch, "scratch", "--all", first[:12]} {
		_, err := source.Commit(t.Context(), refused)
		require.Error(t, err, refused)
	}
}

// A file that the repository leaves out of archives would be one that no gate
// sees.
func TestArchiveHasEveryFile(t *testing.T) {
	dir, git := repository(t, map[string]string{
		".gitattributes": "hidden export-ignore\nid export-subst\n", "hidden": "x", "id": "$Format:%H$",
	})
	var out bytes.Buffer
	require.NoError(t, fetch(t, dir).Archive(t.Context(), git("rev-parse", "HEAD"), &out))
	files := map[string]string{}
	for archive := tar.NewReader(&out); ; {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		content, err := io.ReadAll(archive)
		require.NoError(t, err)
		files[header.Name] = string(content)
	}
	require.Equal(t, "x", files["hidden"])
	require.Equal(t, "$Format:%H$", files["id"])
}

func TestRefusedAddresses(t *testing.T) {
	_, err := Fetch(t.Context(), t.TempDir(), Specification{Repository: "https://example.com/x"}, "/somewhere/else")
	require.ErrorContains(t, err, "only a fixture")
	_, err = Fetch(t.Context(), t.TempDir(), Specification{Repository: "fixture:x"}, "ext::sh -c id")
	require.ErrorContains(t, err, "full path")
}

// A fixture on a git host, as a cluster has it, gets the token; others none.
func TestSourceFromAGitHost(t *testing.T) {
	dir, git := repository(t, map[string]string{"a": "1"})
	tip := git("rev-parse", "HEAD")
	gitPath, err := exec.LookPath("git")
	require.NoError(t, err)
	var seen []string
	backend := &cgi.Handler{
		Path: gitPath, Args: []string{"http-backend"},
		Env: []string{"GIT_PROJECT_ROOT=" + filepath.Dir(dir), "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, token, _ := r.BasicAuth()
		seen = append(seen, token)
		if token != "the-token" {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	defer server.Close()
	spec := Specification{Repository: "fixture:x"}
	address := server.URL + "/" + filepath.Base(dir) + "/.git"

	source, err := FetchWithToken(t.Context(), t.TempDir(), spec, address, "the-token")
	require.NoError(t, err)
	commit, err := source.Commit(t.Context(), "")
	require.NoError(t, err)
	require.Equal(t, tip, commit)
	require.Contains(t, seen, "the-token")

	_, err = FetchWithToken(t.Context(), t.TempDir(), spec, address, "")
	require.Error(t, err, "without the token")
	_, err = FetchWithToken(t.Context(), t.TempDir(), Specification{Repository: "https://github.com/example/x"}, "", "the-token")
	require.ErrorContains(t, err, "only a fixture")
	_, err = FetchWithToken(t.Context(), t.TempDir(), spec, dir, "the-token")
	require.ErrorContains(t, err, "only for a fixture on a git host")
}
