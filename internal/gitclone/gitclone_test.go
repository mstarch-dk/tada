package gitclone

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/changelimits"
)

// host is a repository in which somebody hostile can do everything that git
// can, because checks are off.
type host struct {
	t   *testing.T
	dir string
}

func newHost(t *testing.T) host {
	t.Helper()
	h := host{t, t.TempDir()}
	h.git("", "init", "--quiet", "--bare", "--initial-branch=main")
	h.git("", "config", "maintenance.auto", "false") // a push would start it in the background
	h.branch("main", h.commit(h.tree(entry{modeFile, "README.md", "hello\n"}, entry{modeFile, "page.go", "one\ntwo\nthree\n"})))
	return h
}

func (h host) git(stdin string, args ...string) string {
	h.t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Stdin = h.dir, strings.NewReader(stdin)
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@example.com", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@example.com",
		"GIT_AUTHOR_DATE=2026-01-01T12:00:00Z", "GIT_COMMITTER_DATE=2026-01-01T12:00:00Z",
	}
	out, err := cmd.CombinedOutput()
	require.NoError(h.t, err, "git %v: %s", args, out)
	return strings.TrimSpace(string(out))
}

type entry struct{ mode, name, content string }

// tree makes a tree without the checks of git, which mktree does not have.
func (h host) tree(entries ...entry) string {
	h.t.Helper()
	var raw bytes.Buffer
	for _, e := range entries {
		kind, object := "blob", e.content
		switch e.mode {
		case "40000":
			kind = "tree"
		case modeSubmodule:
			kind = "commit"
		default:
			object = h.git(e.content, "hash-object", "-w", "--stdin")
		}
		raw.WriteString(e.mode + " " + kind + " " + object + "\t" + e.name + "\x00")
	}
	return h.git(raw.String(), "mktree", "-z", "--missing")
}

func (h host) commit(tree string, parents ...string) string {
	h.t.Helper()
	args := []string{"commit-tree", tree, "-m", "work"}
	for _, parent := range parents {
		args = append(args, "-p", parent)
	}
	return h.git("", args...)
}

func (h host) branch(name, commit string) {
	h.t.Helper()
	h.git("", "update-ref", "refs/heads/"+name, commit)
}

func (h host) remote(branch string) Remote { return Remote{URL: h.dir, Branch: branch} }

func open(t *testing.T) *Clone {
	t.Helper()
	c, err := Open(t.Context(), filepath.Join(t.TempDir(), "clone"))
	require.NoError(t, err)
	return c
}

// TestHostile has the fixtures of threat T19. Each is refused, by git when it
// arrives or by Check.
func TestHostile(t *testing.T) {
	passwd := entry{modeLink, "passwd", "/etc/passwd"}
	for name, entries := range map[string]func(h host) []entry{
		"path traversal":               func(h host) []entry { return []entry{{"40000", "..", h.tree(entry{modeFile, "x", "x"})}} },
		"a directory .git":             func(h host) []entry { return []entry{{"40000", ".git", h.tree(entry{modeProgram, "hooks", "x"})}} },
		"a directory .GIT":             func(h host) []entry { return []entry{{"40000", ".GIT", h.tree(entry{modeProgram, "config", "x"})}} },
		"a link to /etc/passwd":        func(host) []entry { return []entry{passwd} },
		"a link out of the repository": func(host) []entry { return []entry{{modeLink, "out", "../../secret"}} },
		"a link through another link":  func(host) []entry { return []entry{{modeLink, "a", "."}, {modeLink, "b", "a/../secret"}} },
		"a link into .git":             func(host) []entry { return []entry{{modeLink, "config", ".git/config"}} },
		"a submodule":                  func(host) []entry { return []entry{{modeSubmodule, "sub", strings.Repeat("a", 40)}} },
		"a submodule with ext::": func(host) []entry {
			return []entry{{modeFile, ".gitmodules", "[submodule \"x\"]\n\tpath = x\n\turl = ext::sh -c id\n"}}
		},
		"a submodule like an option": func(host) []entry {
			return []entry{{modeFile, ".gitmodules", "[submodule \"x\"]\n\tpath = x\n\turl = -u./payload\n"}}
		},
		"a name with a control character": func(host) []entry { return []entry{{modeFile, "a\x1b[2Jb", "x"}} },
		"a name with a direction mark":    func(host) []entry { return []entry{{modeFile, "a\u202egnp.go", "x"}} },
		"a name with a backslash":         func(host) []entry { return []entry{{modeFile, `..\x`, "x"}} },
		"a name that is not text":         func(host) []entry { return []entry{{modeFile, "\xff", "x"}} },
		"a file that is too large":        func(host) []entry { return []entry{{modeFile, "big", strings.Repeat("a", changelimits.MaxFile+1)}} },
	} {
		t.Run(name, func(t *testing.T) {
			h, c := newHost(t), open(t)
			h.branch("run/1", h.commit(h.tree(entries(h)...), "main"))
			base, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/base")
			require.NoError(t, err)
			head, err := c.Fetch(t.Context(), h.remote("run/1"), "refs/test/head")
			if err == nil {
				err = c.Check(t.Context(), base, head)
			}
			require.ErrorIs(t, err, ErrRefused)
			var large *TooLargeError
			require.Equal(t, name == "a file that is too large", errors.As(err, &large), "only this one can the agent repair")
			t.Log(err)
		})
	}
}

// TestHostileBranch: names that git could take for an option or another ref.
func TestHostileBranch(t *testing.T) {
	h, c := newHost(t), open(t)
	// The names exist, so that a refusal does not come from a missing branch.
	h.branch("--upload-pack=x", "main")
	for _, name := range []string{
		"--upload-pack=x", "-x", "", "a b", "a..b", "a:b", "a^", "a~1", "/a", "a/", "a//b", "a/.b", "a.lock", "a/b.lock/c", "a\nb", "+a", "@{u}", "refs/heads/*",
	} {
		_, err := c.Fetch(t.Context(), h.remote(name), "refs/test/x")
		require.ErrorIs(t, err, ErrRefused, "%q", name)
		require.ErrorIs(t, c.Push(t.Context(), h.remote(name), strings.Repeat("a", 40)), ErrRefused, "%q", name)
	}
	for _, name := range []string{"main", "staging/main", "run/0198f2f0-0000-7000-8000-000000000000", "feature/v1.2_x"} {
		require.NoError(t, CheckBranch(name))
	}
	require.ErrorIs(t, c.Archive(t.Context(), "--output=/tmp/x", io.Discard), ErrRefused)
}

// TestNothingRuns: hooks, filters, configuration and submodules of a
// repository start no program in the clone.
func TestNothingRuns(t *testing.T) {
	h, c := newHost(t), open(t)
	ran := filepath.Join(t.TempDir(), "ran")
	for _, dir := range []string{h.dir, c.dir} { // also if somebody got a hook into the clone
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "hooks"), 0o755))
		for _, hook := range []string{"reference-transaction", "post-checkout", "post-merge", "pre-push", "pre-commit", "post-rewrite"} {
			if dir == c.dir {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "hooks", hook), []byte("#!/bin/sh\ntouch "+ran+"\n"), 0o755))
			}
		}
	}
	h.branch("run/1", h.commit(h.tree(
		entry{modeFile, ".gitattributes", "* filter=evil diff=evil merge=evil export-ignore\n"},
		entry{modeFile, ".gitconfig", "[filter \"evil\"]\n\tsmudge = touch " + ran + "\n"},
		entry{modeFile, ".lfsconfig", "[lfs]\n\turl = http://127.0.0.1:1\n"},
		entry{modeFile, "page.go", "one\n2\nthree\n"},
	), "main"))
	base, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/base")
	require.NoError(t, err)
	head, err := c.Fetch(t.Context(), h.remote("run/1"), "refs/test/head")
	require.NoError(t, err)
	require.NoError(t, c.Check(t.Context(), base, head))
	_, _, err = c.Merge(t.Context(), base, base, head)
	require.NoError(t, err)
	var archive bytes.Buffer
	require.NoError(t, c.Archive(t.Context(), head, &archive))
	require.NoError(t, c.Push(t.Context(), h.remote("run/2"), head))
	require.NoFileExists(t, ran)

	// export-ignore hides nothing.
	var names []string
	for files := tar.NewReader(&archive); ; {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		names = append(names, header.Name)
	}
	assert.Contains(t, names, "page.go")
	assert.Contains(t, names, ".gitattributes")
}

// slowReader is a reader of an archive that starts late, such as a sandbox on a
// busy machine. The buffer is not embedded: io.Copy would use its ReadFrom.
type slowReader struct {
	kept bytes.Buffer
	wait time.Duration
}

func (s *slowReader) Write(data []byte) (int, error) {
	time.Sleep(s.wait)
	s.wait = 0
	return s.kept.Write(data)
}

func TestArchiveWaitsForASlowReader(t *testing.T) {
	h, c := newHost(t), open(t)
	// More than one read, and less than the pipe holds: git ends before the
	// second read.
	content := strings.Repeat("0123456789abcde\n", 40<<10/16)
	h.branch("main", h.commit(h.tree(entry{modeFile, "page.go", content})))
	head, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/head")
	require.NoError(t, err)

	c.waitDelay = 10 * time.Millisecond
	archive := slowReader{wait: time.Second}
	require.NoError(t, c.Archive(t.Context(), head, &archive))
	files := tar.NewReader(&archive.kept)
	for {
		header, err := files.Next()
		require.NoError(t, err)
		if header.Name == "page.go" {
			break
		}
	}
	got, err := io.ReadAll(files)
	require.NoError(t, err)
	require.Equal(t, content, string(got))
}

func TestArchiveEndsWithItsContext(t *testing.T) {
	h, c := newHost(t), open(t)
	// More than the pipe holds, so git waits for the reader.
	h.branch("main", h.commit(h.tree(entry{modeFile, "page.go", strings.Repeat("0123456789abcde\n", 4<<20/16)})))
	head, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/head")
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }()
	ended := make(chan error, 1)
	go func() {
		err := c.Archive(ctx, head, writer)
		writer.CloseWithError(err)
		ended <- err
	}()
	_, err = io.ReadFull(reader, make([]byte, 512)) // git runs
	require.NoError(t, err)
	cancel()
	rest, err := io.Copy(io.Discard, reader)
	require.ErrorIs(t, err, context.Canceled, "a reader must not take the start for the whole")
	require.Less(t, rest, int64(4<<20))
	require.ErrorIs(t, <-ended, context.Canceled)
}

func TestFetchHasALimit(t *testing.T) {
	h, c := newHost(t), open(t)
	c.maxPack = 1 << 20
	noise := make([]byte, 3<<20) // cannot be compressed
	_, _ = rand.Read(noise)
	h.branch("run/1", h.commit(h.tree(entry{modeFile, "noise", string(noise)}), "main"))
	_, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/base")
	require.NoError(t, err)
	_, err = c.Fetch(t.Context(), h.remote("run/1"), "refs/test/head")
	require.ErrorIs(t, err, ErrRefused)
	t.Log(err)
}

func TestApply(t *testing.T) {
	h, c := newHost(t), open(t)
	base, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/base")
	require.NoError(t, err)

	patch := "diff --git a/page.go b/page.go\n--- a/page.go\n+++ b/page.go\n@@ -1,3 +1,3 @@\n one\n-two\n+2\n three\n" +
		"diff --git a/new.go b/new.go\nnew file mode 100644\n--- /dev/null\n+++ b/new.go\n@@ -0,0 +1 @@\n+new\n"
	tree, err := c.Apply(t.Context(), base, []byte(patch))
	require.NoError(t, err)
	again, err := c.Apply(t.Context(), base, []byte(patch))
	require.NoError(t, err)
	assert.Equal(t, tree, again)
	files, err := c.Changed(t.Context(), base, tree)
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.True(t, files[0].Added())
	text, err := c.Content(t.Context(), files[1], 100)
	require.NoError(t, err)
	assert.Equal(t, "one\n2\nthree\n", text)
	_, err = c.Content(t.Context(), files[1], 3)
	require.ErrorIs(t, err, ErrRefused)
	require.NoError(t, c.Check(t.Context(), base, tree))

	// An absolute path loses its first part, so it stays in the repository.
	tree, err = c.Apply(t.Context(), base, []byte("--- /dev/null\n+++ /etc/cron.d/x\n@@ -0,0 +1 @@\n+x\n"))
	require.NoError(t, err)
	files, err = c.Changed(t.Context(), base, tree)
	require.NoError(t, err)
	require.Equal(t, "etc/cron.d/x", files[0].Path)

	added := func(name, mode, content string) string {
		return "diff --git a/" + name + " b/" + name + "\nnew file mode " + mode + "\n--- /dev/null\n+++ b/" + name + "\n@@ -0,0 +1 @@\n+" + content + "\n\\ No newline at end of file\n"
	}
	for name, patch := range map[string]string{
		"path traversal":  added("../../outside", "100644", "x"),
		"a hook":          added(".git/hooks/pre-push", "100755", "x"),
		"through a link":  added("link", "120000", "/tmp") + added("link/x", "100644", "x"),
		"a link":          added("link", "120000", "/etc/passwd"),
		"does not fit":    "--- a/page.go\n+++ b/page.go\n@@ -1 +1 @@\n-never\n+x\n",
		"is not a patch":  "hello",
		"an empty change": "",
	} {
		tree, err := c.Apply(t.Context(), base, []byte(patch))
		if err == nil {
			err = c.Check(t.Context(), base, tree)
		}
		require.ErrorIs(t, err, ErrRefused, name)
	}
}

func TestPush(t *testing.T) {
	h, c := newHost(t), open(t)
	base, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/base")
	require.NoError(t, err)
	tree, err := c.Resolve(t.Context(), base+"^{tree}")
	require.NoError(t, err)
	write := func(message string) string {
		hash, err := c.Write(t.Context(), tree, message, "2026-01-02T12:00:00Z", "2026-01-02T12:00:00Z", base)
		require.NoError(t, err)
		return hash
	}
	require.Equal(t, write("one"), write("one"), "the same input gives the same commit")
	require.NoError(t, c.Push(t.Context(), h.remote("run/1"), write("one")))
	require.NoError(t, c.Push(t.Context(), h.remote("run/1"), write("one")), "pushing again")
	require.ErrorIs(t, c.Push(t.Context(), h.remote("run/1"), write("two")), ErrMoved)
	_, err = c.Fetch(t.Context(), h.remote("run/9"), "refs/test/x")
	require.ErrorIs(t, err, ErrNoBranch)
}

func TestLinks(t *testing.T) {
	for target, ok := range map[string]bool{
		"b": true, "./b": false, "../b": true, "..": true, "../../b": false, "x/../b": false, "/b": false, "": false, "../.git/x": false, "../x/y": true,
	} {
		assert.Equal(t, ok, localLink("dir/a", target), target)
	}
}

func TestReplace(t *testing.T) {
	h, c := newHost(t), open(t)
	base, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/base")
	require.NoError(t, err)
	tree, err := c.Resolve(t.Context(), base+"^{tree}")
	require.NoError(t, err)
	other, err := c.Write(t.Context(), tree, "no history in common", "2026-01-02T12:00:00Z", "2026-01-02T12:00:00Z")
	require.NoError(t, err)

	branch := h.remote("tada/1")
	require.NoError(t, c.Replace(t.Context(), branch, ""), "a branch that is not there")
	for _, commit := range []string{base, other} {
		require.NoError(t, c.Replace(t.Context(), branch, commit))
		require.Equal(t, commit, h.git("", "rev-parse", "refs/heads/tada/1"))
	}
	require.NoError(t, c.Replace(t.Context(), branch, ""))
	_, err = c.Fetch(t.Context(), branch, "refs/test/gone")
	require.ErrorIs(t, err, ErrNoBranch)
	require.Error(t, c.Replace(t.Context(), h.remote("--mirror"), base))
	require.Error(t, c.Replace(t.Context(), branch, "main"))
}

// TestDiff shows that the author of a change cannot hide a part of it from the
// person who decides.
func TestDiff(t *testing.T) {
	h, c := newHost(t), open(t)
	base, err := c.Fetch(t.Context(), h.remote("main"), "refs/test/base")
	require.NoError(t, err)
	h.branch("change", h.commit(h.tree(
		entry{modeFile, ".gitattributes", "*.go -diff linguist-generated\n*.md binary\n"},
		entry{modeFile, "README.md", "hello\nhidden\xff\xfe\n"},
		entry{modeFile, "moved.go", "one\ntwo\nthree\n"},
		entry{modeFile, "picture", "a\x00b"},
	), base))
	head, err := c.Fetch(t.Context(), h.remote("change"), "refs/test/head")
	require.NoError(t, err)

	diff, cut, err := c.Diff(t.Context(), base, head, 1<<20)
	require.NoError(t, err)
	require.False(t, cut)
	for _, line := range []string{"+*.go -diff linguist-generated", "+hidden<0xFF><0xFE>", "-two", "+two", "Binary files /dev/null and b/picture differ"} {
		require.Contains(t, diff, line)
	}
	short, cut, err := c.Diff(t.Context(), base, head, 100)
	require.NoError(t, err)
	require.True(t, cut)
	require.LessOrEqual(t, len(short), 100)

	patch, err := c.Patch(t.Context(), base, head)
	require.NoError(t, err)
	about, err := c.Read(t.Context(), head)
	require.NoError(t, err)
	tree, err := c.Apply(t.Context(), base, patch)
	require.NoError(t, err)
	require.Equal(t, about.Tree, tree, "the patch has everything, also what is not text")

	lines, err := c.CountLines(t.Context(), base, head)
	require.NoError(t, err)
	require.Equal(t, map[string]Lines{
		".gitattributes": {Added: 2}, "README.md": {Added: 1}, "page.go": {Removed: 3}, "moved.go": {Added: 3}, "picture": {Binary: true},
	}, lines)
	none, err := c.CountLines(t.Context(), base, base)
	require.NoError(t, err)
	require.Empty(t, none)
}

// TestSilentHost: nothing goes on waiting for a host after the context has ended.
func TestSilentHost(t *testing.T) {
	asked, left := make(chan struct{}, 1), make(chan struct{}, 1)
	silent := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		asked <- struct{}{}
		<-r.Context().Done()
		left <- struct{}{}
	}))
	remote := Remote{URL: silent.URL + "/a/b.git", Branch: "main"}
	clone, err := Open(t.Context(), t.TempDir(), remote)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		<-asked
		cancel()
	}()
	_, err = clone.Fetch(ctx, remote, "refs/test/main")
	require.ErrorIs(t, err, context.Canceled)
	select {
	case <-left:
		silent.Close()
	case <-time.After(10 * time.Second):
		silent.CloseClientConnections()
		t.Fatal("a process of git still waits for the host")
	}
}
