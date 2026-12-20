//go:build agentrun

package agentrun

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/agentrun"
	"tada/internal/environment"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
)

// TestEnvironment lets an agent work in the snapshot of a repository: it finds
// the dependencies without package sources, and the manifest of the run has the
// hash of the snapshot. It needs a package mirror: make environment-test.
func TestEnvironment(t *testing.T) {
	if os.Getenv("FIXTURES") == "" {
		t.Skip("part of make environment-test")
	}
	c := newContract(t)
	agent := c.name + ":agent" // a build cannot copy from the ID of an image
	c.docker("tag", c.agent, agent)
	t.Cleanup(func() { _, _ = command(context.Background(), nil, "docker", "image", "rm", agent) })

	mirror, err := docker.New(t.Context(), docker.Config{
		Host: os.Getenv("SANDBOX_HOST"), Namespace: c.namespace + "-build", Runtime: c.runtime, RequireGVisor: c.runtime != "runc",
		Image: c.gateway, Network: os.Getenv("SANDBOX_NETWORK"),
		Services: map[string]docker.Service{sandbox.PackageMirror: {Port: 8080, Target: "package-mirror:8080"}},
	})
	require.NoError(t, err)
	spec, err := environment.Load("go-stockroom")
	require.NoError(t, err)
	source, err := environment.Fetch(t.Context(), t.TempDir(), spec, filepath.Join(os.Getenv("FIXTURES"), "go-stockroom"))
	require.NoError(t, err)
	spec.Name = "test-" + c.name // or it would be the latest of the real one
	snapshot, err := environment.Builder{Provider: mirror, Images: environment.Images{Agent: agent}}.Build(t.Context(), spec, source, "")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := command(context.Background(), nil, "docker", "image", "rm", "--force", snapshot.Image)
		assert.NoError(t, err)
	})

	e, script := c.fakeAgent(t, "work")
	j := c.start(t, e, script, func(j *job) {
		j.attempt.Environment = agentrun.Environment{
			Spec: snapshot.Sandbox(time.Hour, false), Hash: snapshot.SHA256(), Copy: environment.Checkout,
			Prepare: func(ctx context.Context, sandboxes sandbox.Provider, id string) error {
				return environment.Prepare(ctx, sandboxes, id, snapshot)
			},
		}
	})
	j.waitForEvent(t, "tool_call", "until [ -e /tmp/go ]")
	out := j.exec(t, "cd "+environment.Checkout+" && go vet ./... && echo vetted; touch /tmp/go")
	assert.Contains(t, out, "vetted", out)
	outcome := j.wait(t)
	assert.Equal(t, "succeeded", j.status(t), outcome.Detail)

	var hash, image string
	require.NoError(t, c.pool.QueryRow(t.Context(), "SELECT environment_sha256, image_digest FROM run_manifests WHERE step_id = $1", j.attempt.Step).Scan(&hash, &image))
	assert.Equal(t, snapshot.SHA256(), hash)
	assert.Equal(t, snapshot.Image, image)
}
