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
	"tada/internal/sandbox/kubernetes"
	"tada/internal/sandbox/sandboxtest"
)

const sandboxImage = "alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf"

// TestSandboxNetwork shows that the permitted services of the stack answer in a
// sandbox, and that its other services do not. It only reads.
func TestSandboxNetwork(t *testing.T) {
	t.Parallel()
	config, target := composeSandboxes, sandboxtest.Target{}
	if os.Getenv("KUBERNETES_URL") != "" {
		config = kindSandboxes
	}
	ports := map[string]string{
		"postgres": "5432", "temporal": "7233", "minio": "9000", "github-standin": "3000", "api": "8080",
		"mcp-gateway": "8080", "mcp-fixture": "8080", "backlog-tools": "8080", // only agentgateway may ask them
	}
	var reach map[string]int
	var outside func(service, port string) (address string, err error)
	target.New, reach, outside = config(t)
	target.Image, target.Blocked = sandboxImage, map[string]string{}
	target.Reachable = map[string]string{
		// Without a token it refuses, which is an answer too.
		"agentgateway":        fmt.Sprintf("wget -T 5 -O /dev/null http://agentgateway:%d/mcp 2>&1 | grep -q 401", reach["agentgateway"]),
		"model-gateway":       fmt.Sprintf("wget -q -T 5 -O /dev/null http://model-gateway:%d/healthz", reach["model-gateway"]),
		"forgejo":             fmt.Sprintf("wget -q -T 5 -O /dev/null http://forgejo:%d/api/healthz", reach["forgejo"]),
		sandbox.PackageMirror: fmt.Sprintf("wget -q -T 5 -O /dev/null http://package-mirror:%d/healthz", reach[sandbox.PackageMirror]),
	}
	if os.Getenv("KUBERNETES_URL") == "" {
		ports["forgejo"], ports["model-gateway"], ports["agentgateway"] = "3000", "8080", "8080" // without the forwarder
	}
	for service, port := range ports {
		// By address, because a sandbox does not know the name. First from a
		// place that may reach it, or the failure in the sandbox would prove nothing.
		address, err := outside(service, port)
		require.NoError(t, err, "%s does not answer outside a sandbox: %s", service, address)
		target.Blocked[service+" by address"] = "nc -z -w 3 " + address + " " + port
	}
	sandboxtest.Network(t, target)
}

type connectSandboxes = func(t *testing.T) (
	provider func(t *testing.T) sandbox.Provider, ports map[string]int, outside func(service, port string) (string, error))

var composeSandboxes connectSandboxes = func(t *testing.T) (func(t *testing.T) sandbox.Provider, map[string]int, func(service, port string) (string, error)) {
	network := env(t, "SANDBOX_NETWORK")
	config := docker.Config{
		Namespace: fmt.Sprintf("e2e-%d", os.Getpid()), Runtime: "runc", Image: env(t, "SANDBOX_IMAGE"), Network: network,
		Services: map[string]docker.Service{
			"model-gateway":       {Port: 8081, Target: "model-gateway:8080"},
			"forgejo":             {Port: 3000, Target: "forgejo:3000"},
			sandbox.PackageMirror: {Port: 8080, Target: "package-mirror:8080"},
			"agentgateway":        {Port: 8082, Target: "agentgateway:8080"},
		},
	}
	provider := func(t *testing.T) sandbox.Provider {
		p, err := docker.New(t.Context(), config)
		require.NoError(t, err)
		return p
	}
	outside := func(service, port string) (string, error) {
		out, err := exec.Command("docker", "run", "--rm", "--network", network, sandboxImage,
			"sh", "-c", "getent hosts "+service+" && nc -z -w 5 "+service+" "+port).CombinedOutput()
		address, _, _ := strings.Cut(string(out), " ")
		return address, err
	}
	return provider, map[string]int{"model-gateway": 8081, "forgejo": 3000, sandbox.PackageMirror: 8080, "agentgateway": 8082}, outside
}

// kindSandboxes uses a namespace that dev/kind/e2e.sh made with the chart
// tada-sandboxes. In that of the worker, it would remove the sandboxes.
var kindSandboxes connectSandboxes = func(t *testing.T) (func(t *testing.T) sandbox.Provider, map[string]int, func(service, port string) (string, error)) {
	address := func(service string) string {
		out, err := kubectl("", "get", "service", service, "--output", "jsonpath={.spec.clusterIP}")
		require.NoError(t, err, out)
		return out
	}
	ports := map[string]int{"model-gateway": 8080, "forgejo": 3000, sandbox.PackageMirror: 8080, "agentgateway": 8080}
	config := kubernetes.Config{
		URL: env(t, "KUBERNETES_URL"), CAFile: env(t, "KUBERNETES_CA"), TokenFile: env(t, "KUBERNETES_TOKEN"),
		Namespace: env(t, "SANDBOX_TEST_NAMESPACE"), RuntimeClass: env(t, "SANDBOX_TEST_NAMESPACE"), Image: env(t, "SANDBOX_IMAGE"),
		Services: map[string]kubernetes.Service{},
	}
	for name, port := range ports {
		config.Services[name] = kubernetes.Service{Port: port, Host: address(name)}
	}
	provider := func(t *testing.T) sandbox.Provider {
		p, err := kubernetes.New(t.Context(), config)
		require.NoError(t, err)
		return p
	}
	// The network policies let no pod reach all of these. A pod that is ready
	// answers its own service; dev/kind/policies-test.sh reaches each of them.
	outside := func(service, port string) (string, error) {
		ip := address(service)
		out, err := kubectl("", "get", "endpointslices", "--selector", "kubernetes.io/service-name="+service,
			"--output", "jsonpath={.items[*].endpoints[?(@.conditions.ready==true)].addresses[0]}")
		if err == nil && out == "" {
			err = fmt.Errorf("%s has no pod that is ready", service)
		}
		return ip, err
	}
	return provider, ports, outside
}

// kubectl works in the namespace of tada's services in kind.
func kubectl(stdin string, args ...string) (string, error) {
	command := append(strings.Fields(os.Getenv("KUBECTL_COMMAND")), args...)
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// TestSweep shows that the worker reaches the Docker daemon through
// docker-proxy, or the Kubernetes API with its own rights, and removes what a
// crash left behind.
func TestSweep(t *testing.T) {
	t.Parallel()
	if os.Getenv("KUBERNETES_URL") != "" {
		sweepInKind(t)
		return
	}
	network := env(t, "SANDBOX_NETWORK")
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

func sweepInKind(t *testing.T) {
	namespace, id := env(t, "SANDBOX_NAMESPACE"), uuid.NewString()
	// Only what the admission policy asks for. Its image does not exist, so it
	// stays as a sandbox whose start was interrupted.
	const pod = `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"ID","labels":{"tada.sandbox/id":"ID"}},"spec":{
		"runtimeClassName":"CLASS","hostUsers":false,"restartPolicy":"Never","activeDeadlineSeconds":600,"automountServiceAccountToken":false,
		"securityContext":{"seccompProfile":{"type":"RuntimeDefault"}},
		"containers":[{"name":"sandbox","image":"localhost/tada-no-such-image",
			"securityContext":{"runAsNonRoot":true,"runAsUser":1000,"readOnlyRootFilesystem":true,"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}},
			"resources":{"limits":{"cpu":"10m","memory":"16Mi","ephemeral-storage":"1Mi"}}}]}}`
	out, err := kubectl(strings.NewReplacer("ID", id, "CLASS", namespace).Replace(pod), "--namespace", namespace, "create", "--filename", "-")
	require.NoError(t, err, out)
	t.Cleanup(func() { _, _ = kubectl("", "--namespace", namespace, "delete", "pod", id, "--ignore-not-found") })
	require.Eventually(t, func() bool {
		out, err := kubectl("", "--namespace", namespace, "get", "pod", id, "--ignore-not-found", "--output", "name")
		return err == nil && out == ""
	}, 2*time.Minute, time.Second, "the worker does not remove it; see the log of orchestrator-worker")
}
