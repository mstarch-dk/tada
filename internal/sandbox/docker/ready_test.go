package docker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
)

// TestReady: only the answer of docker-proxy counts as a missing proof. Another
// problem can pass by itself.
func TestReady(t *testing.T) {
	dir := t.TempDir()
	p := &Provider{config: Config{Namespace: "ns"}, env: []string{"PATH=" + os.Getenv("PATH")}}
	t.Setenv("PATH", dir)
	answer := func(script string) error {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\n"+script), 0o700)) //nolint:gosec // a test
		return p.Ready(t.Context())
	}
	require.NoError(t, answer("exit 0"))
	refused := "echo 'Error response from daemon: docker-proxy: " + Unproven + ": there is no record of it' >&2; exit 1"
	require.ErrorIs(t, answer(refused), sandbox.ErrUnproven)
	other := answer("echo 'ssh: connection refused' >&2; exit 1")
	require.ErrorContains(t, other, "connection refused")
	require.NotErrorIs(t, other, sandbox.ErrUnproven)
}
