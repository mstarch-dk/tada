package main

import (
	"bytes"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

const takenRunID = "0190f1b2-0000-7000-8000-000000000001"

type gitDir struct {
	*testing.T
	repo
}

func (g gitDir) do(args ...string) string {
	g.Helper()
	out, err := g.git(g.Context(), append([]string{"-c", "user.name=Mona", "-c", "user.email=mona@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
	require.NoError(g, err)
	return out
}

func (g gitDir) write(name, text string) {
	g.Helper()
	require.NoError(g, os.MkdirAll(filepath.Dir(filepath.Join(g.dir, name)), 0o700))
	require.NoError(g, os.WriteFile(filepath.Join(g.dir, name), []byte(text), 0o600))
}

func (g gitDir) commitAll() string {
	g.Helper()
	g.do("add", "-A")
	g.do("commit", "--quiet", "-m", "x")
	return g.do("rev-parse", "HEAD")
}

func newGit(t *testing.T) gitDir {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	g := gitDir{t, repo{t.TempDir()}}
	g.do("init", "--quiet", "-b", "main")
	return g
}

// agentWork is what the server sends: the change of an agent on the first commit.
func agentWork(t *testing.T) (product gitDir, taken *tadav1.GetTakeoverResponse) {
	product = newGit(t)
	product.write("page.go", "package page\n")
	product.write("old.txt", "old\n")
	base := product.commitAll()
	product.write("page.go", "package page\n\n// Count  \n")
	product.write("data.bin", "\x00\x01\xff")
	require.NoError(t, os.Remove(filepath.Join(product.dir, "old.txt")))
	product.do("add", "-A")
	tree := product.do("write-tree")
	patch, err := exec.CommandContext(t.Context(), "git", "-C", product.dir, "diff", "--cached", "--binary", "--full-index").Output() //nolint:gosec // a test
	require.NoError(t, err)
	product.do("reset", "--quiet", "--hard")
	var packed bytes.Buffer
	w := gzip.NewWriter(&packed)
	_, err = w.Write(patch)
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return product, &tadav1.GetTakeoverResponse{Ready: true, Repository: "acme/market-radar", Item: "MR-1.2", Title: "The export", BaseCommit: base, Tree: tree, Change: packed.Bytes()}
}

// TestTakeoverBranch: the person gets a branch with the work of the run, and
// nothing in their folder changes.
func TestTakeoverBranch(t *testing.T) {
	product, taken := agentWork(t)
	mine := gitDir{t, repo{filepath.Join(t.TempDir(), "mine")}}
	gitDir{t, repo{"."}}.do("clone", "--quiet", product.dir, mine.dir)
	mine.write("page.go", "package mine // not committed\n")
	mine.do("add", "page.go")
	mine.write("notes.txt", "mine")
	before := mine.do("status", "--porcelain")

	branch, start, err := mine.branchFor(t.Context(), takenRunID, taken)
	require.NoError(t, err)
	require.Equal(t, "tada/MR-1.2", branch)
	require.Equal(t, taken.Tree, mine.do("rev-parse", branch+"^{tree}"))
	require.Equal(t, taken.BaseCommit, mine.do("rev-parse", branch+"^"))
	require.Equal(t, "tada", mine.do("log", "-1", "--format=%an", branch))
	require.Equal(t, before, mine.do("status", "--porcelain"))
	require.Equal(t, "main", mine.do("symbolic-ref", "--short", "HEAD"))

	again, same, err := mine.branchFor(t.Context(), takenRunID, taken)
	require.NoError(t, err)
	require.Equal(t, []string{branch, start}, []string{again, same}, "a second call finds the branch")
	other, _, err := mine.branchFor(t.Context(), "0190f1b2-0000-7000-8000-000000000002", taken)
	require.NoError(t, err)
	require.Equal(t, "tada/MR-1.2-2", other, "a branch of another run stays")

	// Without a change yet, the branch begins at the product.
	none := &tadav1.GetTakeoverResponse{Item: "MR-3", BaseCommit: taken.BaseCommit, Tree: mine.do("rev-parse", taken.BaseCommit+"^{tree}"), Change: packed(t, "")}
	_, start, err = mine.branchFor(t.Context(), takenRunID, none)
	require.NoError(t, err)
	require.Equal(t, taken.BaseCommit, start)
}

func packed(t *testing.T, text string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write([]byte(text))
	require.NoError(t, err)
	require.NoError(t, w.Close())
	return b.Bytes()
}

// TestTakeoverFromTheServer: what the server sends cannot become an option of
// git, a branch of another name, or other files than it says.
func TestTakeoverFromTheServer(t *testing.T) {
	product, taken := agentWork(t)
	good := func() *tadav1.GetTakeoverResponse {
		return &tadav1.GetTakeoverResponse{Item: taken.Item, BaseCommit: taken.BaseCommit, Tree: taken.Tree, Change: taken.Change}
	}
	for name, change := range map[string]func(*tadav1.GetTakeoverResponse){
		"a commit that is an option": func(r *tadav1.GetTakeoverResponse) { r.BaseCommit = "--upload-pack=x" },
		"an item with a path":        func(r *tadav1.GetTakeoverResponse) { r.Item = "../../heads/main" },
		"another tree":               func(r *tadav1.GetTakeoverResponse) { r.Tree = strings.Repeat("a", 40) },
		"no patch":                   func(r *tadav1.GetTakeoverResponse) { r.Change = []byte("x") },
		"a file outside": func(r *tadav1.GetTakeoverResponse) {
			r.Change = packed(t, "diff --git a/../evil b/../evil\nnew file mode 100644\n--- /dev/null\n+++ b/../evil\n@@ -0,0 +1 @@\n+evil\n")
		},
		"an unknown commit": func(r *tadav1.GetTakeoverResponse) { r.BaseCommit = strings.Repeat("b", 40) },
	} {
		t.Run(name, func(t *testing.T) {
			r := good()
			change(r)
			_, _, err := product.branchFor(t.Context(), takenRunID, r)
			require.Error(t, err)
			require.Equal(t, "refs/heads/main", product.do("for-each-ref", "--format=%(refname)", "refs/heads"))
			require.NoFileExists(t, filepath.Join(filepath.Dir(product.dir), "evil"))
		})
	}
}

// TestHandBackChange: only the commits of the person after the work of the run,
// whatever their git is set to.
func TestHandBackChange(t *testing.T) {
	mine, taken := agentWork(t)
	branch, start, err := mine.branchFor(t.Context(), takenRunID, taken)
	require.NoError(t, err)
	_, err = mine.change(t.Context(), takenRunID)
	require.ErrorContains(t, err, "not the one of this run")
	mine.do("switch", "--quiet", branch)

	req, err := mine.change(t.Context(), takenRunID)
	require.NoError(t, err)
	require.Equal(t, []string{taken.Tree, taken.Tree}, []string{req.TakenTree, req.Tree}, "nothing changed yet")
	patch, err := gunzip(req.Change)
	require.NoError(t, err)
	require.Empty(t, patch)

	for _, setting := range [][2]string{{"diff.noprefix", "true"}, {"diff.external", "false"}, {"color.ui", "always"}, {"diff.renames", "copies"}, {"core.quotepath", "false"}, {"diff.context", "0"}} {
		mine.do("config", setting[0], setting[1])
	}
	mine.write("page.go", "package page\n\n// Count rounds up  \n")
	_, err = mine.change(t.Context(), takenRunID)
	require.ErrorContains(t, err, "not committed")
	mine.do("mv", "data.bin", "smørrebrød.bin")
	first := mine.commitAll()
	mine.write("more/a.go", "package more\n")
	mine.commitAll()
	mine.write("untracked.txt", "x")
	req, err = mine.change(t.Context(), takenRunID)
	require.NoError(t, err)
	require.Equal(t, mine.do("rev-parse", "HEAD^{tree}"), req.Tree)
	patch, err = gunzip(req.Change)
	require.NoError(t, err)
	require.NotContains(t, string(patch), "untracked")
	// It gives the same files elsewhere.
	index := []string{"GIT_INDEX_FILE=" + filepath.Join(t.TempDir(), "index")}
	_, err = mine.gitWith(t.Context(), index, nil, "read-tree", start)
	require.NoError(t, err)
	_, err = mine.gitWith(t.Context(), index, bytes.NewReader(patch), "apply", "--cached", "-")
	require.NoError(t, err)
	tree, err := mine.gitWith(t.Context(), index, nil, "write-tree")
	require.NoError(t, err)
	require.Equal(t, req.Tree, tree)

	mine.do("switch", "--quiet", "-c", "side", first)
	mine.write("side.go", "package side\n")
	mine.commitAll()
	mine.do("switch", "--quiet", branch)
	mine.do("merge", "--quiet", "side")
	_, err = mine.change(t.Context(), takenRunID)
	require.ErrorContains(t, err, "has a merge")
	mine.do("reset", "--quiet", "--hard", taken.BaseCommit)
	_, err = mine.change(t.Context(), takenRunID)
	require.ErrorContains(t, err, "was rebased")
	mine.do("switch", "--quiet", "--detach")
	_, err = mine.change(t.Context(), takenRunID)
	require.ErrorContains(t, err, "no branch")
}
