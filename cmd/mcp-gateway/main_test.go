package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestWrongLimit: a limit for the arguments that cannot be is no reason to go on
// with another one.
func TestWrongLimit(t *testing.T) {
	for _, name := range []string{"DATABASE_URL", "RUN_TOKEN_KEYS", "HOOK_KEY"} {
		t.Setenv(name, "x")
	}
	t.Setenv("MCP_TARGETS", `[{"name":"backlog","mcp":{"host":"http://backlog-tools:8080/mcp"}}]`)
	for _, wrong := range []string{"256KiB", "0", "-1", "8388609", " "} {
		t.Setenv("MAX_ARGUMENT_BYTES", wrong)
		require.ErrorContains(t, run(), "MAX_ARGUMENT_BYTES: ", wrong)
	}
}
