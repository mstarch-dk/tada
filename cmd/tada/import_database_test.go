//go:build postgres

// Import and export through the check of api: `make backlog-test RUN=TestBacklogFiles`.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBacklogFilesOut(t *testing.T) {
	c := newCLI(t)
	number := c.create("../../up", "-d", "---\nstatus: Done\n---")
	parent := t.TempDir()
	dir := filepath.Join(parent, "out")

	// Neither the assistant of an admin, nor a viewer, nor nobody.
	c.assistantOf("admin", "claude")
	c.tokens["nobody"] = "wrong"
	for role, says := range map[string]string{
		"claude": "an assistant may not export the backlog", "viewer": "you need the role operator", "nobody": "log in",
	} {
		_, err := c.as(role, "backlog", "export", dir)
		require.ErrorContains(t, err, says, role)
		require.NoDirExists(t, dir)
	}

	out := c.do("backlog", "export", dir)
	require.Contains(t, out, "Wrote 1 items")
	require.Contains(t, out, "Read it before you put it where others see it")
	content, err := os.ReadFile(filepath.Join(dir, "backlog", "tasks", strings.ToLower(number)+" - up.md"))
	require.NoError(t, err)
	require.Contains(t, string(content), `status: "To Do"`)
	left, err := os.ReadDir(parent)
	require.NoError(t, err)
	require.Len(t, left, 1)

	_, err = c.as("operator", "backlog", "export", dir)
	require.ErrorContains(t, err, "is not empty")
}

func TestBacklogFilesIn(t *testing.T) {
	if _, err := exec.LookPath("backlog"); err != nil {
		t.Skip("Backlog.md is not installed")
	}
	c := newCLI(t)
	project := t.TempDir()
	require.NoError(t, os.CopyFS(project, os.DirFS("../../internal/backlogimport/testdata/project")))
	out, err := c.as("admin", "backlog", "import", "--trial", project)
	require.ErrorContains(t, err, "11 values have no place")
	require.Contains(t, out, "Nothing was written.")
	_, err = c.as("admin", "backlog", "import", project)
	require.ErrorContains(t, err, "add --accept-losses 11")

	c.assistantOf("admin", "claude")
	for role, says := range map[string]string{"claude": "an assistant may not import a backlog", "operator": "you need the role admin"} {
		_, err := c.as(role, "backlog", "import", "--accept-losses", "11", project)
		require.ErrorContains(t, err, says)
	}
	out, err = c.as("admin", "backlog", "import", "--accept-losses", "11", project)
	require.NoError(t, err)
	require.Contains(t, out, "Imported 6 items and 2 milestones")
	for _, i := range c.json("item-list", "item", "list")["items"].([]any) {
		require.Equal(t, false, i.(map[string]any)["released"])
	}
	out, err = c.as("admin", "backlog", "import", "--accept-losses", "11", project)
	require.NoError(t, err)
	require.Contains(t, out, "Nothing was changed.")
	c.do("item", "edit", "FIX-2", "--append-notes", "By hand")
	_, err = c.as("admin", "backlog", "import", "--accept-losses", "11", project)
	require.ErrorContains(t, err, "FIX-2 was changed in tada since: notes, by operator")
}
