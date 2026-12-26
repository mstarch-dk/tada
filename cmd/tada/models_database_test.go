//go:build postgres

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestModels: an administrator sets the models once, and an operator then starts
// without naming one, or names another.
func TestModels(t *testing.T) {
	c := newCLI(t)
	file := filepath.Join(t.TempDir(), "bug.md")
	require.NoError(t, os.WriteFile(file, []byte("A bug\n\nIt is wrong.\n"), 0o600))
	start := func(args ...string) (string, error) {
		item := strings.Fields(c.do("item", c.repository, file))[2]
		return c.as("operator", append(append([]string{"start", "--pipeline", "bugfix", "--detach", "--mode", "fake", "--script", "s"}, args...), item)...)
	}
	_, err := c.as("operator", "models", "set", "implementer", "mistral-5-flash", c.repository)
	require.ErrorContains(t, err, "you need the role admin")
	out, err := c.as("admin", "models", "set", "implementer", "mistral-5-flash", c.repository)
	require.NoError(t, err)
	require.Regexp(t, `implementer +mistral-5-flash +`+c.repository+`: set by admin on 20`, out)
	require.Contains(t, out, "Runs that exist keep their models")

	out, err = start()
	require.NoError(t, err, out)
	require.Contains(t, out, "model of the implementer: mistral-5-flash")
	out, err = start("--model", "claude-sonnet-5-5")
	require.NoError(t, err, out)
	require.Contains(t, out, "model of the implementer: claude-sonnet-5-5")
	out, err = start("--model", "implementer=zai-org/GLM-5.3")
	require.NoError(t, err, out)
	require.Contains(t, out, "model of the implementer: zai-org/GLM-5.3")
	_, err = start("--model", "reviewer=claude-sonnet-5-5")
	require.ErrorContains(t, err, `has no agent with the role "reviewer"`)

	_, err = c.as("admin", "models", "unset", "implementer", c.repository)
	require.NoError(t, err)
	_, err = c.as("admin", "models", "unset", "implementer", c.repository)
	require.ErrorContains(t, err, "no model is set there")
	require.NotContains(t, c.do("models"), c.repository)
	require.Regexp(t, `deepseek/deepseek-v4.1-flash +from openscale, family deepseek, not approved yet`, c.do("models"))
}
