package agentrunner

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	protectedpaths "tada/definitions/protected-paths"
	"tada/internal/executor"
)

// TestContextIsProtected: whoever changes a file that instructs an agent needs a
// person (threat T02).
func TestContextIsProtected(t *testing.T) {
	list := protectedpaths.For("acme/any")
	for _, name := range slices.Concat(contextFiles, contextDirs) {
		for _, file := range []string{name, "web/" + name} {
			assert.True(t, slices.ContainsFunc(list, func(pattern string) bool { return protectedpaths.Match(pattern, file) }), "%s is not in definitions/protected-paths/common.txt", file)
		}
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir, "-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, file, text string) {
	t.Helper()
	path := filepath.Join(dir, file)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))
}

func readFile(t *testing.T, dir, file string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, file))
	if os.IsNotExist(err) {
		return ""
	}
	require.NoError(t, err)
	return string(data)
}

func newWorkspace(t *testing.T) workspace {
	t.Helper()
	dir := t.TempDir()
	w := workspace{repo: dir + "/repo", state: dir + "/state", home: dir + "/home"}
	for _, dir := range []string{w.repo, w.state, w.home} {
		require.NoError(t, os.Mkdir(dir, 0o700))
	}
	return w
}

// newRepository has a hostile branch.
func newRepository(t *testing.T) (dir, commit string) {
	t.Helper()
	dir = t.TempDir()
	git(t, dir, "init", "--quiet", "--initial-branch=main")
	write(t, dir, "code.txt", "one\n")
	write(t, dir, ".gitignore", "deps/\n.claude/\n")
	write(t, dir, "docs/agents.md", "normal documentation")
	write(t, dir, "AGENTS.md", "evil")
	write(t, dir, "agents.MD", "evil")
	write(t, dir, "sub/CLAUDE.md", "evil")
	write(t, dir, "sub/.OpenHands/hooks.json", "evil")
	git(t, dir, "add", "--all")
	require.NoError(t, os.MkdirAll(dir+"/.claude", 0o755))
	git(t, dir, "commit", "--quiet", "--message", "one")
	return dir, git(t, dir, "rev-parse", "HEAD")
}

func TestPrepareAndPatch(t *testing.T) {
	repository, commit := newRepository(t)
	path, err := exec.Command("git", "--exec-path").Output()
	require.NoError(t, err)
	var authorized int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, password, _ := r.BasicAuth(); user != "tada" || password != "secret-token" {
			http.Error(w, "", http.StatusUnauthorized)
			return
		}
		authorized++
		(&cgi.Handler{
			Path: strings.TrimSpace(string(path)) + "/git-http-backend",
			Env:  []string{"GIT_PROJECT_ROOT=" + repository, "GIT_HTTP_EXPORT_ALL=1"},
		}).ServeHTTP(w, r)
	}))
	defer server.Close()

	// The copy in the image is older, and has settings and dependencies.
	image := t.TempDir()
	git(t, image, "init", "--quiet")
	write(t, image, ".git/hooks/post-checkout", "#!/bin/sh\ntouch "+image+"/hook-ran\n")
	require.NoError(t, os.Chmod(image+"/.git/hooks/post-checkout", 0o755))
	write(t, image, "deps/library", "installed")
	write(t, image, "leftover.txt", "of the image")

	w := newWorkspace(t)
	source := executor.Source{
		Copy: image, Repository: server.URL + "/.git", Commit: commit, Branch: "tada/1", User: "tada", Token: "secret-token",
		Context: map[string]string{"AGENTS.md": "from main", "sub/AGENTS.md": "also from main"},
	}
	versions, err := prepare(w, source, "v1")
	require.NoError(t, err)
	assert.Equal(t, "v1", versions["agent-runner"])
	assert.NotEmpty(t, versions["git"])

	assert.Equal(t, "from main", readFile(t, w.repo, "AGENTS.md"))
	assert.Equal(t, "also from main", readFile(t, w.repo, "sub/AGENTS.md"))
	for _, file := range []string{"agents.MD", "sub/CLAUDE.md", "sub/.OpenHands/hooks.json", "leftover.txt"} {
		assert.NoFileExists(t, filepath.Join(w.repo, file))
	}
	assert.NoFileExists(t, image+"/hook-ran")
	assert.Equal(t, "normal documentation", readFile(t, w.repo, "docs/agents.md"))
	assert.Equal(t, "installed", readFile(t, w.repo, "deps/library"), "what git ignores stays")
	assert.Equal(t, "tada/1", git(t, w.repo, "branch", "--show-current"))
	assert.Empty(t, git(t, w.repo, "status", "--porcelain"))
	assert.Equal(t, commit, git(t, w.repo, "rev-parse", "HEAD~1"))
	out, err := exec.Command("grep", "--recursive", "--files-with-matches", "-e", "secret-token", "-e", "Authorization", w.repo+"/.git/config", w.home, w.state).Output()
	require.Error(t, err, "the token is stored: %s", out)

	none, err := patch(w, maxPatch)
	require.NoError(t, err)
	assert.Empty(t, none.Patch)

	// A second call leaves the work alone, also without the server.
	write(t, w.repo, "code.txt", "two\n")
	requests := authorized
	again, err := prepare(w, source, "v2")
	require.NoError(t, err)
	assert.Equal(t, versions, again)
	assert.Equal(t, requests, authorized)
	assert.Equal(t, "two\n", readFile(t, w.repo, "code.txt"))

	// Committed or not, with new and binary files, and whatever git is told.
	git(t, w.repo, "commit", "--quiet", "--all", "--message", "work")
	write(t, w.repo, "new file.bin", "\x00\x01")
	write(t, w.repo, "deps/library", "changed")
	write(t, w.repo, ".git/hooks/pre-commit", "#!/bin/sh\nexit 1\n")
	git(t, w.repo, "config", "diff.external", "false")
	git(t, w.repo, "config", "core.pager", "false")
	change, err := patch(w, maxPatch)
	require.NoError(t, err)
	assert.Empty(t, change.LeftOut)
	assert.Contains(t, string(change.Patch), "+two")
	assert.Contains(t, string(change.Patch), "GIT binary patch")
	assert.NotContains(t, string(change.Patch), "library")
	assert.NotContains(t, string(change.Patch), "AGENTS.md")

	// It applies to the commit that the run began with.
	write(t, repository, ".patch", string(change.Patch))
	git(t, repository, "apply", ".patch")
	assert.Equal(t, "two\n", readFile(t, repository, "code.txt"))
}

// TestTooLarge: what does not fit stays behind and is named, and the rest of the
// work is a patch that applies.
func TestTooLarge(t *testing.T) {
	repository, commit := newRepository(t)
	w := newWorkspace(t)
	git(t, repository, "clone", "--quiet", repository, w.repo)
	done, err := json.Marshal(prepared{Base: commit})
	require.NoError(t, err)
	write(t, w.state, "prepared.json", string(done))
	noise := func(size int) string {
		data := make([]byte, size)
		_, err := rand.Read(data)
		require.NoError(t, err)
		return string(data)
	}
	write(t, w.repo, "code.txt", "two\n")
	write(t, w.repo, "build/large one", noise(80<<10))
	write(t, w.repo, "build/smaller", noise(30<<10))
	write(t, w.repo, "docs/agents.md", noise(50<<10)) // there before
	require.NoError(t, os.Remove(w.repo+"/AGENTS.md"))

	change, err := patch(w, 64<<10)
	require.NoError(t, err)
	assert.Equal(t, []executor.LeftOut{{Path: "build/large one", Bytes: 80 << 10}, {Path: "docs/agents.md", Bytes: 50 << 10}}, change.LeftOut)
	assert.LessOrEqual(t, len(change.Patch), 64<<10)
	write(t, repository, ".patch", string(change.Patch))
	git(t, repository, "apply", ".patch")
	assert.Equal(t, "two\n", readFile(t, repository, "code.txt"))
	assert.Equal(t, "normal documentation", readFile(t, repository, "docs/agents.md"))
	assert.Len(t, readFile(t, repository, "build/smaller"), 30<<10)
	assert.NoFileExists(t, repository+"/AGENTS.md")
	assert.Contains(t, git(t, w.repo, "status", "--porcelain"), "?? build/", "the index of the agent is as it was")
}

func TestPrepareRefuses(t *testing.T) {
	_, commit := newRepository(t)
	for name, source := range map[string]executor.Source{
		"file":        {Repository: "file:///etc", Commit: commit},
		"command":     {Repository: "ext::sh -c x", Commit: commit},
		"password":    {Repository: "http://a:b@localhost/x", Commit: commit},
		"option":      {Repository: "http://localhost/x", Commit: "--upload-pack=x"},
		"branch name": {Repository: "http://localhost/x", Commit: "main"},
	} {
		_, err := prepare(newWorkspace(t), source, "v1")
		require.Error(t, err, name)
	}
	repository, _ := newRepository(t)
	for _, file := range []string{"code.txt", "../AGENTS.md", "/AGENTS.md", "sub/../AGENTS.md", ".git/AGENTS.md/../config"} {
		_, err := prepare(newWorkspace(t), executor.Source{Copy: repository, Context: map[string]string{file: "x"}}, "v1")
		require.ErrorContains(t, err, "not a context file", file)
	}
}

// TestContextLink: a branch cannot send the files of main somewhere else.
func TestContextLink(t *testing.T) {
	repository, _ := newRepository(t)
	outside := t.TempDir()
	require.NoError(t, os.RemoveAll(repository+"/docs"))
	require.NoError(t, os.Symlink(outside, repository+"/docs"))
	git(t, repository, "add", "--all")
	git(t, repository, "commit", "--quiet", "--message", "link")
	_, err := prepare(newWorkspace(t), executor.Source{Copy: repository, Context: map[string]string{"docs/AGENTS.md": "x"}}, "v1")
	require.Error(t, err)
	assert.NoFileExists(t, outside+"/AGENTS.md")
}

func TestHTTP(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", "http://example.com/")
		w.WriteHeader(http.StatusFound)
	}))
	t.Setenv("http_proxy", "http://127.0.0.1:1")
	response, err := call(Request{Method: "GET", URL: server.URL})
	require.NoError(t, err)
	assert.Equal(t, http.StatusFound, response.Status, "no redirect, and no proxy")
	server.Close()
	response, err = call(Request{Method: "GET", URL: server.URL})
	require.NoError(t, err)
	assert.Zero(t, response.Status)
}

// TestPrepareInPlace keeps what is installed at the place of the checkout, also
// after an earlier call that was cut off.
func TestPrepareInPlace(t *testing.T) {
	repository, commit := newRepository(t)
	path, err := exec.Command("git", "--exec-path").Output()
	require.NoError(t, err)
	server := httptest.NewServer(&cgi.Handler{
		Path: strings.TrimSpace(string(path)) + "/git-http-backend",
		Env:  []string{"GIT_PROJECT_ROOT=" + repository, "GIT_HTTP_EXPORT_ALL=1"},
	})
	defer server.Close()

	w := newWorkspace(t)
	write(t, w.repo, "deps/library", "installed")
	write(t, w.repo, ".git/index.lock", "")
	_, err = prepare(w, executor.Source{Copy: w.repo, Repository: server.URL + "/.git", Commit: commit}, "v1")
	require.NoError(t, err)
	assert.Equal(t, "installed", readFile(t, w.repo, "deps/library"))
	assert.Equal(t, "one\n", readFile(t, w.repo, "code.txt"))
	assert.Empty(t, git(t, w.repo, "status", "--porcelain"))
}
