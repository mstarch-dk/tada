package docker

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
)

// machine is a docker command that only keeps networks: a file for each, with
// its id and its memory.
func machine(t *testing.T, capacity int64) (p *Provider, networks string) {
	t.Helper()
	dir := t.TempDir()
	networks = filepath.Join(dir, "networks")
	require.NoError(t, os.Mkdir(networks, 0o700))
	script := `#!/bin/bash
cd ` + networks + ` || exit 1
if [[ $2 == ls ]]; then cat ./* 2>/dev/null; exit 0; fi
for a; do case $a in tada.sandbox.id=*) id=${a#*=} ;; tada.sandbox.memory=*) memory=${a#*=} ;; esac; done
[[ ! -e $id ]] || { echo "network exists" >&2; exit 1; }
sleep 0.05 # two at once would both see an empty machine
echo "$id $memory" >"$id"
`
	require.NoError(t, os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o700)) //nolint:gosec // a test
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return &Provider{
		config: Config{Namespace: "ns"}, env: []string{"PATH=" + os.Getenv("PATH")},
		capacity: capacity, wait: 10 * time.Second, poll: 20 * time.Millisecond,
	}, networks
}

func labels(id string) []string { return []string{"--label", LabelID + "=" + id} }

// TestRoom: what all sandboxes may use together never exceeds the server.
func TestRoom(t *testing.T) {
	p, networks := machine(t, 1000)
	take := func(ctx context.Context, id string, memory int64) error {
		return p.reserve(ctx, id, memory, labels(id))
	}

	err := take(t.Context(), "huge", 1001)
	require.ErrorIs(t, err, sandbox.ErrTooLarge)
	require.NoError(t, take(t.Context(), "a", 600))
	require.NoError(t, take(t.Context(), "b", 400), "exactly full")
	require.ErrorContains(t, take(t.Context(), "a", 600), "network exists", "no wait for itself")

	p.wait = 50 * time.Millisecond
	require.ErrorIs(t, take(t.Context(), "c", 1), sandbox.ErrNoRoom)
	p.wait = 10 * time.Second
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, take(ctx, "c", 1), context.DeadlineExceeded, "a run that is stopped does not wait")

	// Two wait for the place of one. Only one of them gets it.
	done := make(chan error, 2)
	for _, id := range []string{"d", "e"} {
		go func() { done <- take(t.Context(), id, 500) }()
	}
	select {
	case err := <-done:
		t.Fatalf("it did not wait: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	require.NoError(t, os.Remove(filepath.Join(networks, "a")))
	require.NoError(t, <-done)
	select {
	case err := <-done:
		t.Fatalf("both got the place: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	require.NoError(t, os.Remove(filepath.Join(networks, "b")))
	require.NoError(t, <-done)
}

func TestMemoryOf(t *testing.T) {
	spec := sandbox.Spec{
		Container: sandbox.Container{Limits: sandbox.Limits{Memory: 100}, Writable: []sandbox.Dir{{Path: "/a", Size: 20}, {Path: "/b", Size: 3}}},
		Sidecars:  []sandbox.Sidecar{{Container: sandbox.Container{Limits: sandbox.Limits{Memory: 1000}, Writable: []sandbox.Dir{{Path: "/c", Size: 5000}}}}},
	}
	require.EqualValues(t, 6123, memoryOf(spec, false))
	require.EqualValues(t, 6123+128<<20, memoryOf(spec, true))
}

// TestMemoryReason: Docker says the same for both causes. Only the answer of
// docker-proxy tells them apart.
func TestMemoryReason(t *testing.T) {
	dir := t.TempDir()
	p := &Provider{config: Config{Namespace: "ns"}, env: []string{"PATH=" + dir + ":" + os.Getenv("PATH")}}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	for answer, want := range map[string]sandbox.Reason{
		"exit 0": sandbox.OutOfMemory,
		"echo 'docker-proxy: " + OwnLimit + "' >&2; exit 1":   sandbox.OwnMemory,
		"echo 'docker-proxy: " + ServerFull + "' >&2; exit 1": sandbox.ServerMemory,
	} {
		script := `#!/bin/sh
case "$*" in
ps*) echo c1 ;;
inspect*) echo '{"Status":"exited","OOMKilled":true,"ExitCode":137}' ;;
*name=` + AskMemory + `c1*) ` + answer + ` ;;
*) exit 9 ;;
esac
`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "docker"), []byte(script), 0o700)) //nolint:gosec // a test
		state, err := p.State(t.Context(), "run")
		require.NoError(t, err)
		assert.Equal(t, want, state.Reason, strings.TrimSpace(answer))
	}
}
