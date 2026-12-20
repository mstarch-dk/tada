//go:build e2e

package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
	"tada/internal/sandbox/sandboxtest"
)

const sandboxImage = "alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf"

// TestSandboxNetwork shows that the permitted services of the compose stack
// answer in a sandbox, and that its other services do not. It only reads.
func TestSandboxNetwork(t *testing.T) {
	t.Parallel()
	network := os.Getenv("SANDBOX_NETWORK")
	if network == "" {
		t.Skip("no Docker sandboxes here") // the cluster follows with TASK-12.6
	}
	run := func(args ...string) (string, error) {
		out, err := exec.Command("docker", args...).CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
	config := docker.Config{
		Namespace: fmt.Sprintf("e2e-%d", os.Getpid()), Runtime: "runc", Image: env(t, "SANDBOX_IMAGE"), Network: network,
		Services: map[string]docker.Service{
			"model-gateway":       {Port: 8081, Target: "model-gateway:8080"},
			"forgejo":             {Port: 3000, Target: "forgejo:3000"},
			sandbox.PackageMirror: {Port: 8080, Target: "package-mirror:8080"},
		},
	}
	target := sandboxtest.Target{
		New: func(t *testing.T) sandbox.Provider {
			p, err := docker.New(t.Context(), config)
			require.NoError(t, err)
			return p
		},
		Image: sandboxImage,
		Reachable: map[string]string{
			"model-gateway":       "wget -q -T 5 -O /dev/null http://model-gateway:8081/healthz",
			"forgejo":             "wget -q -T 5 -O /dev/null http://forgejo:3000/api/healthz",
			sandbox.PackageMirror: "wget -q -T 5 -O /dev/null http://package-mirror:8080/healthz",
		},
		Blocked: map[string]string{},
	}
	for service, port := range map[string]string{
		"postgres": "5432", "temporal": "7233", "minio": "9000", "github-standin": "3000", "api": "8080",
		"forgejo": "3000", "model-gateway": "8080",
	} {
		// By address, because a sandbox does not know the name. First from a
		// normal container, or the failure in the sandbox would prove nothing.
		out, err := run("run", "--rm", "--network", network, sandboxImage, "sh", "-c", "getent hosts "+service+" && nc -z -w 5 "+service+" "+port)
		require.NoError(t, err, "%s does not answer outside a sandbox: %s", service, out)
		target.Blocked[service+" without the forwarder"] = "nc -z -w 3 " + strings.Fields(out)[0] + " " + port
	}
	sandboxtest.Network(t, target)
}

// TestSweep shows that the worker reaches the Docker daemon through
// docker-proxy, and removes what a crash left behind.
func TestSweep(t *testing.T) {
	t.Parallel()
	network := os.Getenv("SANDBOX_NETWORK")
	if network == "" {
		t.Skip("no Docker sandboxes here")
	}
	namespace, id := strings.TrimSuffix(network, "_default"), uuid.NewString()
	name := "tada." + namespace + "." + id + ".net"
	out, err := exec.Command("docker", "network", "create", "--internal", "--label", docker.LabelNamespace+"="+namespace, "--label", docker.LabelID+"="+id, name).CombinedOutput()
	require.NoError(t, err, string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "network", "rm", "--force", name).Run() })
	require.Eventually(t, func() bool {
		out, err := exec.Command("docker", "network", "ls", "--quiet", "--filter", "label="+docker.LabelID+"="+id).Output()
		return err == nil && len(out) == 0
	}, 2*time.Minute, time.Second, "the worker does not remove it; see `make dev-logs SERVICE=orchestrator-worker`")
}
