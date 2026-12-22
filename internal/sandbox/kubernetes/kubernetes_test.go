//go:build kubernetes

// Run these tests with make kind-sandbox-test. They need the kind cluster, and
// use namespaces of their own, with stand-ins for the permitted services.
package kubernetes_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
	"tada/internal/sandbox/kubernetes"
	"tada/internal/sandbox/sandboxtest"
)

const testImage = "alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf"

// world is what dev/kind/sandbox-test.sh made.
type world struct {
	services string // the namespace of the stand-ins
	config   kubernetes.Config
}

// try runs kubectl as the administrator, unless the arguments say otherwise.
func try(stdin string, args ...string) (string, error) {
	command := append(strings.Fields(os.Getenv("KUBECTL_COMMAND")), args...)
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func kubectl(t *testing.T, args ...string) string {
	t.Helper()
	out, err := try("", args...)
	require.NoError(t, err, "kubectl %s: %s", strings.Join(args, " "), out)
	return out
}

func newWorld(t *testing.T) world {
	services := os.Getenv("SANDBOX_TEST_NAMESPACE")
	require.NotEmpty(t, services, "use make kind-sandbox-test")
	w := world{services: services, config: kubernetes.Config{
		URL: os.Getenv("KUBERNETES_URL"), CAFile: os.Getenv("KUBERNETES_CA"), TokenFile: os.Getenv("KUBERNETES_TOKEN"),
		Namespace: services + "-sandboxes", RuntimeClass: services + "-sandboxes", Image: os.Getenv("SANDBOX_IMAGE"),
		// Under runc, the provider must allow another kernel, as the values of kind do.
		RequireGVisor: os.Getenv("SANDBOX_TEST_HANDLER") == "runsc", Services: map[string]kubernetes.Service{},
	}}
	// By address: the names of the cluster mean nothing on this machine.
	for _, name := range []string{"model-gateway", "forgejo", sandbox.PackageMirror} {
		w.config.Services[name] = kubernetes.Service{Port: 8080, Host: w.address(t, name)}
	}
	return w
}

func (w world) address(t *testing.T, service string) string {
	return kubectl(t, "--namespace", w.services, "get", "service", service, "--output", "jsonpath={.spec.clusterIP}")
}

func (w world) podAddress(t *testing.T, pod string) string {
	return kubectl(t, "--namespace", w.services, "get", "pod", pod, "--output", "jsonpath={.status.podIP}")
}

func (w world) new(t *testing.T) sandbox.Provider {
	p, err := kubernetes.New(t.Context(), w.config)
	require.NoError(t, err)
	return p
}

// outside runs a command in a pod on the same node that no policy holds back.
func (w world) outside(command string) (string, error) {
	return try("", "--namespace", w.services, "exec", "outsider", "--", "sh", "-c", command)
}

func TestContract(t *testing.T) {
	w := newWorld(t)
	target := sandboxtest.Target{New: w.new, Image: testImage, Reachable: map[string]string{}, Blocked: map[string]string{}}
	target.Lose = func(t *testing.T, id string) { kubectl(t, "--namespace", w.config.Namespace, "delete", "pod", id) }
	for name := range w.config.Services {
		target.Reachable[name] = fmt.Sprintf(`[ "$(nc -w 3 %s 8080 </dev/null)" = %s ]`, name, name)
	}
	if os.Getenv("SANDBOXTEST_CRASHING") == "" {
		addresses := map[string]string{
			"another service":            w.address(t, "postgres") + " 8080",
			"pod of another service":     w.podAddress(t, "postgres") + " 8080",
			"other port of a service":    w.podAddress(t, "model-gateway") + " 9090",
			"Kubernetes API":             kubectl(t, "--namespace", "default", "get", "service", "kubernetes", "--output", "jsonpath={.spec.clusterIP}") + " 443",
			"name server of the cluster": kubectl(t, "--namespace", "kube-system", "get", "service", "kube-dns", "--output", "jsonpath={.spec.clusterIP}") + " 53",
		}
		nodes := kubectl(t, "get", "nodes", "--output", `jsonpath={range .items[*]}{.metadata.name} {.status.addresses[?(@.type=="InternalIP")].address}{"\n"}{end}`)
		for line := range strings.Lines(nodes) {
			name, address, _ := strings.Cut(strings.TrimSpace(line), " ")
			addresses["kubelet of "+name] = address + " 10250"
			if strings.Contains(name, "control-plane") {
				addresses["API on "+name] = address + " 6443"
			}
		}
		for name, address := range addresses {
			// First from outside, or the failure in a sandbox would prove nothing.
			out, err := w.outside("nc -z -w 3 " + address)
			require.NoError(t, err, "%s does not answer outside a sandbox: %s", name, out)
			target.Blocked[name] = "nc -z -w 3 " + address
		}
		out, err := w.outside("nslookup example.com && nc -z -w 3 1.1.1.1 443")
		require.NoError(t, err, "no internet, so the test proves nothing: %s", out)
		t.Logf("must not answer: %v", target.Blocked)
	}
	sandboxtest.Run(t, target)
}

func small(image string, command ...string) sandbox.Spec {
	return sandbox.Spec{Lifetime: 10 * time.Minute, Container: sandbox.Container{
		Image: image, Command: command, User: 70, Limits: sandbox.Limits{CPU: 1, Memory: 256 << 20, Processes: 200},
	}}
}

func remove(t *testing.T, p sandbox.Provider, id string) {
	t.Cleanup(func() { assert.NoError(t, p.Remove(context.Background(), id)) })
}

func run(t *testing.T, p sandbox.Provider, id, script string) (string, int) {
	t.Helper()
	var out strings.Builder
	code, err := p.Exec(t.Context(), id, sandbox.Command{Args: []string{"sh", "-c", script}, Stdout: &out, Stderr: &out})
	require.NoError(t, err)
	return strings.TrimSpace(out.String()), code
}

// TestByAddress: a sandbox that did not ask for a service does not know its
// name. The policy must hold also when it knows the address.
func TestByAddress(t *testing.T) {
	w := newWorld(t)
	p := w.new(t)
	asked := small(testImage, "sleep", "600")
	asked.Services = []string{"forgejo"}
	require.NoError(t, p.Create(t.Context(), "asked", asked))
	remove(t, p, "asked")
	require.NoError(t, p.Create(t.Context(), "closed", small(testImage, "sleep", "600")))
	remove(t, p, "closed")
	for name, service := range w.config.Services {
		_, code := run(t, p, "asked", "nc -z -w 3 "+service.Host+" 8080")
		assert.Equal(t, name == "forgejo", code == 0, "%s from a sandbox that asked for forgejo", name)
		_, code = run(t, p, "closed", "nc -z -w 3 "+service.Host+" 8080")
		assert.NotZero(t, code, "%s from a sandbox that asked for nothing", name)
	}
}

// TestRights tries what the worker must not be able to do, with its token.
func TestRights(t *testing.T) {
	w := newWorld(t)
	can := func(namespace, verb, resource string) bool {
		// After a slash, kubectl would read the name of an object.
		resource, subresource, _ := strings.Cut(resource, "/")
		out, err := try("", "auth", "can-i", verb, resource, "--subresource", subresource, "--namespace", namespace,
			"--as", "system:serviceaccount:"+w.services+":orchestrator-worker")
		lines := strings.Split(out, "\n") // a warning can come first
		answer := lines[len(lines)-1]
		require.Contains(t, []string{"yes", "no"}, answer, "%v", err)
		return answer == "yes"
	}
	for _, verb := range []string{"create", "get", "list", "delete"} {
		assert.True(t, can(w.config.Namespace, verb, "pods"), verb)
		for _, namespace := range []string{w.services, "tada", "kube-system", "default"} {
			assert.False(t, can(namespace, verb, "pods"), "%s pods in %s", verb, namespace)
			assert.False(t, can(namespace, verb, "secrets"), "%s secrets in %s", verb, namespace)
		}
	}
	assert.True(t, can(w.config.Namespace, "create", "pods/exec"))
	for _, right := range []string{
		"update pods", "patch pods", "watch pods", "deletecollection pods", "get pods/log", "create pods/portforward", "create pods/attach", "update pods/ephemeralcontainers",
		"get secrets", "create secrets", "get configmaps", "create networkpolicies.networking.k8s.io", "delete networkpolicies.networking.k8s.io",
		"create rolebindings.rbac.authorization.k8s.io", "create serviceaccounts/token", "create deployments.apps", "create jobs.batch",
	} {
		verb, resource, _ := strings.Cut(right, " ")
		assert.False(t, can(w.config.Namespace, verb, resource), right)
	}
	for _, right := range []string{"get nodes", "get namespaces", "create namespaces", "get nodes/proxy"} {
		verb, resource, _ := strings.Cut(right, " ")
		assert.False(t, can(w.config.Namespace, verb, resource), right)
	}
}

// TestAdmission asks for pods that the provider never would. First it shows
// that the API accepts the one that they are made from.
func TestAdmission(t *testing.T) {
	w := newWorld(t)
	p := w.new(t)
	spec := small(testImage, "sleep", "600")
	spec.Writable = []sandbox.Dir{{Path: "/work", Size: 1 << 20}}
	require.NoError(t, p.Create(t.Context(), "model", spec))
	remove(t, p, "model")
	stored := kubectl(t, "--namespace", w.config.Namespace, "get", "pod", "model", "--output", "json")

	type object = map[string]any
	ask := func(change func(pod, container object)) (string, error) {
		var pod object
		require.NoError(t, json.Unmarshal([]byte(stored), &pod))
		pod["metadata"] = object{"name": "other", "namespace": w.config.Namespace}
		delete(pod, "status")
		inner := pod["spec"].(object)
		for _, key := range []string{"nodeName", "nodeSelector", "tolerations", "priority"} { // set by the API
			delete(inner, key)
		}
		change(inner, inner["containers"].([]any)[0].(object))
		data, err := json.Marshal(pod)
		require.NoError(t, err)
		return try(string(data), "create", "--dry-run=server", "--filename", "-",
			"--as", "system:serviceaccount:"+w.services+":orchestrator-worker")
	}
	out, err := ask(func(_, _ object) {})
	require.NoError(t, err, out)

	volume := func(source object) func(pod, container object) {
		return func(pod, _ object) {
			source["name"] = "more"
			pod["volumes"] = append(pod["volumes"].([]any), source)
		}
	}
	security := func(key string, value any) func(pod, container object) {
		return func(_, container object) { container["securityContext"].(object)[key] = value }
	}
	for name, change := range map[string]func(pod, container object){
		"no runtime class":      func(pod, _ object) { delete(pod, "runtimeClassName") },
		"users of the node":     func(pod, _ object) { pod["hostUsers"] = true },
		"network of the node":   func(pod, _ object) { pod["hostNetwork"] = true },
		"processes of the node": func(pod, _ object) { pod["hostPID"] = true },
		"token":                 func(pod, _ object) { pod["automountServiceAccountToken"] = true },
		"no lifetime":           func(pod, _ object) { delete(pod, "activeDeadlineSeconds") },
		"starts again":          func(pod, _ object) { pod["restartPolicy"] = "Always" },
		"no seccomp":            func(pod, _ object) { delete(pod["securityContext"].(object), "seccompProfile") },
		"no limits":             func(_, container object) { delete(container, "resources") },
		"privileged": func(_, container object) {
			context := container["securityContext"].(object)
			context["privileged"] = true
			delete(context, "allowPrivilegeEscalation") // the API finds the two together invalid
		},
		"root":                  security("runAsUser", 0),
		"perhaps root":          security("runAsNonRoot", false),
		"new privileges":        security("allowPrivilegeEscalation", true),
		"writable image":        security("readOnlyRootFilesystem", false),
		"capabilities":          security("capabilities", object{"add": []string{"NET_ADMIN"}}),
		"disk of the node":      volume(object{"hostPath": object{"path": "/"}}),
		"directory on the disk": volume(object{"emptyDir": object{"sizeLimit": "1Mi"}}),
		"directory, no limit":   volume(object{"emptyDir": object{"medium": "Memory"}}),
		"secret":                volume(object{"secret": object{"secretName": "x"}}),
		"secret in a variable": func(_, container object) {
			container["env"] = []any{object{"name": "X", "valueFrom": object{"secretKeyRef": object{"name": "x", "key": "y"}}}}
		},
		"secret as variables": func(_, container object) {
			container["envFrom"] = []any{object{"secretRef": object{"name": "x"}}}
		},
		"projected token": volume(object{"projected": object{"sources": []any{object{"serviceAccountToken": object{"path": "token"}}}}}),
	} {
		if name == "users of the node" && w.config.RequireGVisor {
			continue // gVisor keeps the users apart, so the pod has hostUsers
		}
		out, err := ask(change)
		assert.Error(t, err, name)
		assert.Regexp(t, "denied request|violates PodSecurity|when `hostUsers` is false", out, name)
	}
}

// TestPostgres runs a real database with the command of its image, which the
// provider does not know. The image declares a volume, which would be a
// directory on the node without a limit.
func TestPostgres(t *testing.T) {
	const image = "postgres:18-alpine@sha256:8b91ad9fee480dd9c050dd82285299bd6922db2a7cf19afb00fdb936ec561ce5"
	w := newWorld(t)
	p := w.new(t)
	for name, command := range map[string][]string{"own": nil, "other": {"sleep", "600"}} {
		spec := small(image, command...)
		spec.Env = map[string]string{"POSTGRES_PASSWORD": "test"}
		require.ErrorContains(t, p.Create(t.Context(), "volume", spec), "declares volumes", name)
	}

	spec := small(image, "sleep", "600")
	spec.Writable = []sandbox.Dir{{Path: "/var/lib/postgresql", Size: 1 << 20}}
	database := small(image).Container
	database.Env = map[string]string{"POSTGRES_PASSWORD": "test"}
	database.Writable = []sandbox.Dir{{Path: "/var/lib/postgresql", Size: 200 << 20}, {Path: "/var/run/postgresql", Size: 1 << 20}}
	spec.Sidecars = []sandbox.Sidecar{{Name: "database", Container: database}}
	require.NoError(t, p.Create(t.Context(), "postgres", spec))
	remove(t, p, "postgres")
	require.Eventually(t, func() bool {
		out, _ := run(t, p, "postgres", `psql postgres://postgres:test@database/postgres -Atc "SELECT 6 * 7"`)
		return out == "42"
	}, time.Minute, 500*time.Millisecond)
	limits := kubectl(t, "--namespace", w.config.Namespace, "exec", "postgres", "--container", "sidecar-database", "--", "sh", "-c", "cat /proc/[0-9]*/limits | grep 'Max processes'")
	// The last lines are of this command, which did not come through tada.
	t.Logf("%s", limits)
	require.GreaterOrEqual(t, strings.Count(limits, " 200 "), 4, "processes of the database without a limit")
}

// TestNodeDisk: the only file on the disk of the node that a sandbox can write
// has a limit.
func TestNodeDisk(t *testing.T) {
	w := newWorld(t)
	p := w.new(t)
	require.NoError(t, p.Create(t.Context(), "disk", small(testImage, "sleep", "600")))
	remove(t, p, "disk")
	out, code := run(t, p, "disk", "dd if=/dev/zero of=/dev/termination-log bs=1M count=100; ls -l /dev/termination-log")
	t.Logf("%d: %s", code, out)
	size, _ := run(t, p, "disk", "stat -c %s /dev/termination-log")
	require.Equal(t, fmt.Sprint(65<<20), size)
}

// TestLongInput sends and receives more than a message holds.
func TestLongInput(t *testing.T) {
	w := newWorld(t)
	p := w.new(t)
	spec := small(testImage, "sleep", "600")
	require.NoError(t, p.Create(t.Context(), "input", spec))
	remove(t, p, "input")
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	input := strings.Repeat("0123456789abcde\n", 1<<18) // 4 MB
	var out strings.Builder
	code, err := p.Exec(ctx, "input", sandbox.Command{Args: []string{"cat"}, Stdin: strings.NewReader(input), Stdout: &out})
	require.NoError(t, err)
	require.Zero(t, code)
	require.True(t, input == out.String(), "got %d of %d bytes", out.Len(), len(input))

	// A command that does not read its input to the end.
	code, err = p.Exec(ctx, "input", sandbox.Command{Args: []string{"true"}, Stdin: strings.NewReader(input)})
	require.NoError(t, err)
	require.Zero(t, code)
	code, err = p.Exec(ctx, "input", sandbox.Command{Args: []string{"sh", "-c", "kill -9 $$"}})
	require.NoError(t, err)
	require.Equal(t, 137, code, "only the command was killed, not the sandbox")
	code, err = p.Exec(ctx, "input", sandbox.Command{Args: []string{"no-such-command"}})
	require.NoError(t, err)
	require.Equal(t, 127, code)
}

// TestDelay measures what a worker waits for.
func TestDelay(t *testing.T) {
	w := newWorld(t)
	p := w.new(t)
	started := time.Now()
	require.NoError(t, p.Create(t.Context(), "delay", small(testImage, "sleep", "600")))
	t.Logf("create: %s", time.Since(started).Round(time.Millisecond))
	var calls []time.Duration
	for range 30 {
		started := time.Now()
		code, err := p.Exec(t.Context(), "delay", sandbox.Command{Args: []string{"true"}})
		require.NoError(t, err)
		require.Zero(t, code)
		calls = append(calls, time.Since(started))
	}
	slices.Sort(calls)
	t.Logf("exec: median %s, longest %s", calls[15].Round(time.Millisecond), calls[29].Round(time.Millisecond))
	started = time.Now()
	require.NoError(t, p.Remove(t.Context(), "delay"))
	t.Logf("remove: %s", time.Since(started).Round(time.Millisecond))
}

// TestWithoutGVisor: a node whose handler runsc is in truth runc gets the same
// pod as the node with gVisor. sandbox-launcher refuses it before the command
// of the sandbox starts. dev/kind/gvisor.sh makes that node; only this pod
// tolerates its taint.
func TestWithoutGVisor(t *testing.T) {
	if os.Getenv("SANDBOX_TEST_HANDLER") != "runsc" {
		t.Skip("needs the cluster of dev/kind/gvisor.sh")
	}
	w := newWorld(t)
	p := w.new(t)
	spec := small(testImage, "sh", "-c", "echo started; sleep 600")
	require.NoError(t, p.Create(t.Context(), "model", spec))
	remove(t, p, "model")
	require.Contains(t, kubectl(t, "--namespace", w.config.Namespace, "exec", "model", "--", "cat", "/proc/version"), "gvisor")
	stored := kubectl(t, "--namespace", w.config.Namespace, "get", "pod", "model", "--output", "json")

	type object = map[string]any
	var pod object
	require.NoError(t, json.Unmarshal([]byte(stored), &pod))
	metadata := pod["metadata"].(object)
	labels := metadata["labels"].(object)
	labels["tada.sandbox/id"] = "without"
	pod["metadata"] = object{"name": "without", "namespace": w.config.Namespace, "labels": labels, "annotations": metadata["annotations"]}
	delete(pod, "status")
	inner := pod["spec"].(object)
	delete(inner, "nodeName")
	delete(inner, "priority")
	inner["nodeSelector"] = object{"tada/test": "without-gvisor"}
	inner["tolerations"] = []any{object{"key": "tada/test", "operator": "Equal", "value": "without-gvisor", "effect": "NoSchedule"}}
	data, err := json.Marshal(pod)
	require.NoError(t, err)
	// As the worker, so that the admission policy sees the pod too.
	out, err := try(string(data), "create", "--filename", "-", "--as", "system:serviceaccount:"+w.services+":orchestrator-worker")
	require.NoError(t, err, out)
	remove(t, p, "without")

	var status struct {
		Spec   struct{ NodeName string }
		Status struct {
			Phase                 string
			InitContainerStatuses []containerStatus
			ContainerStatuses     []containerStatus
		}
	}
	require.Eventually(t, func() bool {
		require.NoError(t, json.Unmarshal([]byte(kubectl(t, "--namespace", w.config.Namespace, "get", "pod", "without", "--output", "json")), &status))
		return status.Status.Phase == "Failed"
	}, 2*time.Minute, time.Second, "the pod does not fail")
	t.Logf("on %s: %+v", status.Spec.NodeName, status.Status)
	require.Contains(t, status.Spec.NodeName, "worker2")
	refused := status.Status.InitContainerStatuses[0].State.Terminated
	require.NotNil(t, refused)
	require.NotZero(t, refused.ExitCode)
	require.Contains(t, refused.Message, "gVisor is required, but this is another kernel")
	for _, c := range status.Status.ContainerStatuses {
		require.Nil(t, c.State.Running, c.Name)
		if ended := c.State.Terminated; ended != nil {
			require.NotEqual(t, "Completed", ended.Reason, c.Name)
		}
	}
	logs, _ := try("", "--namespace", w.config.Namespace, "logs", "without", "--container", "sandbox")
	require.NotContains(t, logs, "started", "the command of the sandbox ran")

	state, err := p.State(t.Context(), "without")
	require.NoError(t, err)
	require.False(t, state.Running)
	_, err = p.Exec(t.Context(), "without", sandbox.Command{Args: []string{"true"}})
	require.Error(t, err)
}

// TestGVisorTmp: gVisor makes /tmp itself, in the memory of the sandbox, when
// the image has nothing there. Filling it ends only that sandbox.
func TestGVisorTmp(t *testing.T) {
	w := newWorld(t)
	if !w.config.RequireGVisor {
		t.Skip("only under gVisor")
	}
	p := w.new(t)
	require.NoError(t, p.Create(t.Context(), "tmp", small(testImage, "sleep", "600")))
	remove(t, p, "tmp")
	require.NoError(t, p.Create(t.Context(), "neighbour", small(testImage, "sleep", "600")))
	remove(t, p, "neighbour")
	out, _ := run(t, p, "tmp", "grep ' /tmp ' /proc/self/mountinfo")
	require.Contains(t, out, "tmpfs none rw,mode=01777")

	// In files of 50 MB: one file has a limit of 65 MB.
	out, code := run(t, p, "tmp", "i=0; while [ $i -lt 8 ]; do dd if=/dev/zero of=/tmp/f$i bs=1M count=50 2>/dev/null || { echo full; break; }; i=$((i+1)); done; du -sm /tmp")
	t.Logf("filling /tmp with 400 MB, in a limit of 256: %d: %s", code, out)
	require.Contains(t, out, "full", "400 MB fit in /tmp with a limit of 256 MB")
	used, err := strconv.Atoi(strings.Fields(out)[1])
	require.NoError(t, err, out)
	require.Less(t, used, 256, "more in /tmp than the memory of the pod")
	// It is full, and the sandbox goes on.
	_, code = run(t, p, "tmp", "rm /tmp/f* && echo ok >/tmp/x")
	require.Zero(t, code)
	out, code = run(t, p, "neighbour", "echo ok")
	require.Equal(t, "ok", out)
	require.Zero(t, code)
}

type containerStatus struct {
	Name  string
	State struct {
		Running    *struct{}
		Terminated *struct {
			Reason, Message string
			ExitCode        int
		}
	}
}
