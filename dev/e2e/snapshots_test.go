//go:build e2e

package e2e

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/environment"
	"tada/internal/sandbox"
	"tada/internal/sandbox/kubernetes"
)

// TestSnapshotLogin follows the login that may read snapshots, in kind: the
// registry gives nothing without it, a node pulls with it, and a sandbox made
// from the snapshot can neither find the login nor reach the registry.
//
// Not parallel: it removes the image from the nodes, so that they must pull.
func TestSnapshotLogin(t *testing.T) {
	if os.Getenv("KUBERNETES_URL") == "" {
		t.Skip("compose has its snapshots in Docker, without a registry")
	}
	out, err := kubectl("", "get", "secret", "snapshot-reader", "--output", `jsonpath={.data.\.dockerconfigjson}`)
	require.NoError(t, err, out)
	login, err := base64.StdEncoding.DecodeString(out)
	require.NoError(t, err)
	var config struct {
		Auths map[string]struct{ Username, Password string }
	}
	require.NoError(t, json.Unmarshal(login, &config))
	registry := environment.Registry{URL: env(t, "SNAPSHOT_REGISTRY"), Repository: env(t, "SNAPSHOT_REPOSITORY"), LoginFile: filepath.Join(t.TempDir(), "login")}
	host, _, _ := strings.Cut(registry.Repository, "/")
	user, password := config.Auths[host].Username, config.Auths[host].Password
	require.NotEmpty(t, password, "the Secret has no login for %s", host)
	wrong := strings.ReplaceAll(string(login), password, "expired")

	// As the worker reads: a refused login is not a missing snapshot.
	const name = "go-stockroom"
	_, err = environment.Registry{URL: registry.URL, Repository: registry.Repository}.Latest(t.Context(), name)
	require.ErrorContains(t, err, "asks for a login")
	require.NoError(t, os.WriteFile(registry.LoginFile, []byte(wrong), 0o600))
	_, err = registry.Latest(t.Context(), name)
	require.ErrorContains(t, err, "is wrong or has expired")
	require.NotErrorIs(t, err, environment.ErrNoSnapshot)
	require.NoError(t, os.WriteFile(registry.LoginFile, login, 0o600))
	snapshot, err := registry.Latest(t.Context(), name)
	require.NoError(t, err)

	// As a node pulls. The nodes must not have the image from an earlier run.
	namespace := env(t, "SANDBOX_TEST_NAMESPACE")
	nodes, err := kubectl("", "get", "nodes", "--selector", "tada/pool=sandbox", "--output", "jsonpath={.items[*].metadata.name}")
	require.NoError(t, err, nodes)
	require.NotEmpty(t, nodes)
	has := func(node string) bool {
		return exec.Command("docker", "exec", node, "crictl", "inspecti", snapshot.Image).Run() == nil
	}
	for node := range strings.FieldsSeq(nodes) {
		if has(node) {
			// It gives up after two seconds by itself, and an image has several hundred MB.
			out, err := exec.Command("docker", "exec", node, "crictl", "--timeout", "60s", "rmi", snapshot.Image).CombinedOutput()
			require.NoError(t, err, string(out))
		}
		require.False(t, has(node), "%s still has the snapshot", node)
	}
	try := func(secret, content string) (sandbox.Provider, string, error) {
		if content != "" {
			manifest, err := json.Marshal(map[string]any{
				"apiVersion": "v1", "kind": "Secret", "type": "kubernetes.io/dockerconfigjson",
				"metadata": map[string]string{"name": secret, "namespace": namespace}, "stringData": map[string]string{".dockerconfigjson": content},
			})
			require.NoError(t, err)
			out, err := kubectl(string(manifest), "--namespace", namespace, "apply", "--filename", "-")
			require.NoError(t, err, out)
		}
		out, err := kubectl("", "get", "service", "forgejo", "--output", "jsonpath={.spec.clusterIP}")
		require.NoError(t, err, out)
		provider, err := kubernetes.New(t.Context(), kubernetes.Config{
			URL: env(t, "KUBERNETES_URL"), CAFile: env(t, "KUBERNETES_CA"), TokenFile: env(t, "KUBERNETES_TOKEN"),
			Namespace: namespace, RuntimeClass: namespace, Image: env(t, "SANDBOX_IMAGE"), PullSecret: secret,
			Services: map[string]kubernetes.Service{"forgejo": {Port: 3000, Host: out}},
		})
		require.NoError(t, err)
		id, spec := uuid.NewString(), snapshot.Sandbox(10*time.Minute, false)
		spec.Services = []string{"forgejo"}
		t.Cleanup(func() { _, _ = kubectl("", "--namespace", namespace, "delete", "pod", id, "--ignore-not-found") })
		return provider, id, provider.Create(t.Context(), id, spec)
	}
	for secret, content := range map[string]string{"reader": wrong, "missing": ""} {
		_, _, err := try(secret, content)
		require.ErrorContains(t, err, "the registry refuses the login: the Secret "+secret, secret)
		t.Logf("%s: %v", secret, err)
	}
	// The same Secret with another login: nothing else has to change.
	provider, id, err := try("reader", string(login))
	require.NoError(t, err)

	run := func(script, stdin string) (string, int) {
		var out strings.Builder
		code, err := provider.Exec(t.Context(), id, sandbox.Command{
			Args: []string{"bash", "-c", script}, Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &out,
		})
		require.NoError(t, err)
		return strings.TrimSpace(out.String()), code
	}
	// The file with what to look for shows that the search finds something. It
	// comes on stdin, so that it is in no command line.
	found, _ := run(`cat >/tmp/wanted
		grep -rslF --exclude-dir=proc --exclude-dir=sys -f /tmp/wanted /
		grep -slaF -f /tmp/wanted /proc/[0-9]*/environ /proc/[0-9]*/cmdline /proc/[0-9]*/mountinfo`,
		password+"\n"+base64.StdEncoding.EncodeToString([]byte(user+":"+password))+"\n")
	require.Equal(t, "/tmp/wanted", found, "the login is in the sandbox")

	connect := func(address string) int {
		_, code := run("timeout 5 bash -c '</dev/tcp/"+address+"'", "")
		return code
	}
	require.Zero(t, connect("forgejo/3000"), "nothing answers, so the test proves nothing")
	require.NotZero(t, connect(env(t, "SNAPSHOT_ADDRESS")+"/5000"), "the registry answers in a sandbox")
	require.NotZero(t, connect("tada-snapshots/5000"), "the registry answers in a sandbox")
}
