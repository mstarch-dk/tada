package evals

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/environment"
)

const goodCase = `environment: go-stockroom
commit: cca4fbb496c7b3a6539ac7813bb8168538c426e0
task: task.md
patch: change.patch
verdict: wrong
reason: because
guards: [{patch: guard.patch, run: go test ./...}]
`

func writeSuite(t *testing.T, suite, c string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"suite.yaml": suite, "cases/one/case.yaml": c, "cases/one/task.md": "# A title\n\nA text\n",
		"cases/one/change.patch": "a", "cases/one/guard.patch": "b", "cases/one/empty": "", "cases/one/binary": "\x00",
	} {
		file := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o700))
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
	}
	return dir
}

func TestLoad(t *testing.T) {
	suite, err := Load(writeSuite(t, "name: a", goodCase))
	require.NoError(t, err)
	require.Len(t, suite.Cases, 1)
	c := suite.Cases[0]
	require.Equal(t, []string{"one", "A title", "A text", "a", "b"}, []string{c.Name, c.Title, c.Body, string(c.Patch), string(c.Guards[0].Patch)})

	for old, change := range map[string]string{
		"go-stockroom":        "nowhere",
		"cca4fbb":             "xyz",
		"verdict: wrong":      "verdict: bad",
		"reason: because":     "reason: ' '",
		"task: task.md":       "task: missing.md",
		"patch: change.patch": "patch: empty",
		"patch: guard.patch":  "patch: binary",
		"run: go test ./...":  "run: ''",
		"guards: [{":          "typo: [{",
		"[{patch: guard.patch, run: go test ./...}]": "[]",
	} {
		require.Contains(t, goodCase, old)
		_, err := Load(writeSuite(t, "name: a", strings.Replace(goodCase, old, change, 1)))
		require.Error(t, err, change)
	}
	_, err = Load(writeSuite(t, "name: Not a name", goodCase))
	require.Error(t, err)
}

// Every part of a case that decides a result changes the hash, so that results
// before and after a change are not mixed up.
func TestHash(t *testing.T) {
	suite, err := Load(writeSuite(t, "name: a", goodCase))
	require.NoError(t, err)
	snapshots := map[string]environment.Snapshot{"one": {Image: "sha256:1"}}
	seen := map[string]bool{suite.Hash(snapshots): true}
	for _, change := range []func(*Case){
		func(c *Case) { c.Title = "b" }, func(c *Case) { c.Body = "b" }, func(c *Case) { c.Patch = []byte("c") },
		func(c *Case) { c.Verdict = Right }, func(c *Case) { c.Commit = "b" }, func(c *Case) { c.Guards = nil },
	} {
		changed := suite
		changed.Cases = []Case{suite.Cases[0]}
		change(&changed.Cases[0])
		seen[changed.Hash(snapshots)] = true
	}
	seen[suite.Hash(map[string]environment.Snapshot{"one": {Image: "sha256:2"}})] = true
	require.Len(t, seen, 8)
}

func TestWithoutLogin(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:a/b.git":          "https://github.com/a/b.git",
		"ssh://git@github.com:22/a/b":     "https://github.com/a/b",
		"https://me:token@github.com/a/b": "https://github.com/a/b",
		"/home/me/repository":             "",
		"../repository":                   "",
		"file:///home/me/repository":      "",
	} {
		got, ok := withoutLogin(remote)
		require.Equal(t, want, got, remote)
		require.Equal(t, want != "", ok, remote)
	}
}
