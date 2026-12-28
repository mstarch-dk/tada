package promotion

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
)

// clashing is a clone with main and the end of a pull request. A file without
// content is deleted there.
func clashing(t *testing.T, before, onMain, onPull map[string]string) (c *gitclone.Clone, main, head string) {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", out)
		return strings.TrimSpace(string(out))
	}
	commit := func(files map[string]string) string {
		for name, content := range files {
			path := filepath.Join(dir, name)
			if content == "" {
				require.NoError(t, os.Remove(path))
				continue
			}
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
			require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		}
		run("add", "--all")
		run("commit", "--quiet", "--allow-empty", "--message", "x")
		return run("rev-parse", "HEAD")
	}
	run("init", "--quiet", "--initial-branch=main")
	base := commit(before)
	main = commit(onMain)
	run("checkout", "--quiet", "-b", "pull", base)
	head = commit(onPull)
	c, err := gitclone.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	for _, branch := range []string{"main", "pull"} {
		_, err = c.Fetch(t.Context(), gitclone.Remote{URL: "file://" + dir, Branch: branch}, "refs/test/"+branch)
		require.NoError(t, err)
	}
	return c, main, head
}

func TestMeet(t *testing.T) {
	t.Parallel()
	type files = map[string]string
	for name, test := range map[string]struct {
		before, main, pull files
		clash              []string
		hopeless           string
	}{
		"fits":               {files{"a.go": "1\n2\n3\n4\n5\n"}, files{"a.go": "one\n2\n3\n4\n5\n"}, files{"a.go": "1\n2\n3\n4\nfive\n"}, nil, ""},
		"both changed":       {files{"a b.go": "1\n", "ü.go": "1\n"}, files{"a b.go": "2\n", "ü.go": "2\n"}, files{"a b.go": "3\n", "ü.go": "3\n"}, []string{"a b.go", "ü.go"}, ""},
		"both added":         {files{"x": "x\n"}, files{"new.go": "2\n"}, files{"new.go": "3\n"}, []string{"new.go"}, ""},
		"protected":          {files{"AGENTS.md": "1\n"}, files{"AGENTS.md": "2\n"}, files{"AGENTS.md": "3\n"}, []string{"AGENTS.md"}, "no agent may change `AGENTS.md`"},
		"deleted on main":    {files{"a.go": "1\n"}, files{"a.go": ""}, files{"a.go": "3\n"}, []string{"a.go"}, "one side deleted"},
		"deleted here":       {files{"a.go": "1\n"}, files{"a.go": "2\n"}, files{"a.go": ""}, []string{"a.go"}, "one side deleted"},
		"not text":           {files{"a.png": "\x00a"}, files{"a.png": "\x00b"}, files{"a.png": "\x00c"}, []string{"a.png"}, "it is not text"},
		"one is hopeless":    {files{"a.go": "1\n", "b.go": "1\n"}, files{"a.go": "2\n", "b.go": ""}, files{"a.go": "3\n", "b.go": "3\n"}, []string{"a.go", "b.go"}, "`b.go`"},
		"attributes hide it": {files{"a.go": "1\n"}, files{"a.go": "2\n", ".gitattributes": "* binary\n"}, files{"a.go": "3\n"}, []string{"a.go"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, main, head := clashing(t, test.before, test.main, test.pull)
			clash, err := Meet(t.Context(), c, "acme/shop", main, head)
			require.NoError(t, err)
			assert.Equal(t, test.clash, clash.Files)
			if test.hopeless == "" {
				assert.Empty(t, clash.Hopeless)
			} else {
				assert.Contains(t, clash.Hopeless, test.hopeless)
			}
		})
	}
}

func TestMarked(t *testing.T) {
	t.Parallel()
	c, main, head := clashing(t, map[string]string{"a.go": "1\n", "title.md": "Title\n=======\n1\n"},
		map[string]string{"a.go": "2\n", "title.md": "Title\n=======\n2\n"}, map[string]string{"a.go": "3\n", "title.md": "Title\n=======\n3\n"})
	clash, err := Meet(t.Context(), c, "acme/shop", main, head)
	require.NoError(t, err)
	require.Empty(t, clash.Hopeless)
	repaired := func(goFile, title string) []string {
		t.Helper()
		blob := func(content string) string {
			hash, err := c.RunWith(t.Context(), nil, content, "hash-object", "-w", "--stdin")
			require.NoError(t, err)
			return strings.TrimSpace(hash)
		}
		tree, err := c.RunWith(t.Context(), nil, "100644 blob "+blob(goFile)+"\ta.go\n100644 blob "+blob(title)+"\ttitle.md\n", "mktree")
		require.NoError(t, err)
		left, err := Marked(t.Context(), c, strings.TrimSpace(tree), main, head, clash.Files)
		require.NoError(t, err)
		return left
	}
	const title = "Title\n=======\n2 and 3\n"
	left, err := Marked(t.Context(), c, clash.Tree, main, head, clash.Files)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go", "title.md"}, left)
	assert.Empty(t, repaired("2 and 3\n", title), "a line under a heading is no mark")
	assert.Equal(t, []string{"a.go"}, repaired("2\n>>>>>>> "+head+"\n", title))
	assert.Equal(t, []string{"a.go"}, repaired("2\n=======\n3\n", title))
	assert.Equal(t, []string{"a.go"}, repaired("2\r\n=======\r\n3\r\n", title))
}

func TestQuoted(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "`app/[id]/page.tsx`", quoted("app/[id]/page.tsx"))
	assert.Equal(t, "`a' @admin ![x](y)`", quoted("a`\n@admin ![x](y)"))
}
