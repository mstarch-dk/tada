//go:build sandbox

// Run these tests with make sandbox-test. They need Docker, and use containers
// and networks of their own, with stand-ins for the permitted services.
package docker_test

import (
	"cmp"
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/dockerproxy"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
	"tada/internal/sandbox/sandboxtest"
)

const (
	testImage = "alpine:3.24@sha256:f59abe656b692d901e184be3445e084786602108599d2a51d229c0f5a48c71bf"
	hostPort  = "47113" // on the machine of the daemon, while the test runs
)

// world is the machine of the Docker daemon, which can be a remote one
// (SANDBOX_HOST), with everything that the test puts there.
type world struct {
	name   string // of the network and the namespace
	config docker.Config
	// direct is the daemon, when the sandboxes are made through docker-proxy.
	direct string
}

func (w world) docker(t *testing.T, args ...string) string {
	t.Helper()
	out, err := w.try(args...)
	require.NoError(t, err, "docker %s: %s", strings.Join(args, " "), out)
	return out
}

func (w world) try(args ...string) (string, error) {
	cmd := exec.Command("docker", args...)
	if host := cmp.Or(w.direct, w.config.Host); host != "" {
		cmd.Env = append(os.Environ(), "DOCKER_HOST="+host)
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// outside runs a command in a normal container, which reaches everything.
func (w world) outside(args ...string) (string, error) {
	return w.try(append([]string{"run", "--rm", "--network", w.name, testImage}, args...)...)
}

func newWorld(t *testing.T) world {
	// The copy of the test that plays a crashing worker uses the same world.
	const variable = "SANDBOX_TEST_WORLD"
	name, existing := os.LookupEnv(variable)
	if !existing {
		name = "t" + strings.ToLower(rand.Text())[:8]
		t.Setenv(variable, name)
	}
	runtime := cmp.Or(os.Getenv("SANDBOX_RUNTIME"), "runc")
	w := world{name: name, config: docker.Config{
		Host: os.Getenv("SANDBOX_HOST"), Namespace: name, Runtime: runtime, RequireGVisor: runtime != "runc",
		Image: os.Getenv("SANDBOX_IMAGE"), Network: name,
		Services: map[string]docker.Service{
			"model-gateway":       {Port: 8081, Target: name + "-model-gateway:8080"},
			"forgejo":             {Port: 3000, Target: name + "-forgejo:8080"},
			sandbox.PackageMirror: {Port: 8080, Target: name + "-package-mirror:8080"},
		},
	}}
	require.NotEmpty(t, w.config.Image, "SANDBOX_IMAGE is not set; use make sandbox-test")
	if existing {
		w.config.Host = cmp.Or(os.Getenv("SANDBOX_TEST_PROXY"), w.config.Host)
		return w
	}

	w.docker(t, "network", "create", name)
	t.Cleanup(func() { w.docker(t, "network", "rm", name) })
	run := func(part string, args ...string) {
		w.docker(t, append([]string{"run", "--detach", "--name", name + "-" + part}, args...)...)
		t.Cleanup(func() { w.docker(t, "rm", "--force", name+"-"+part) })
	}
	for service := range w.config.Services {
		run(service, "--network", name, testImage, "nc", "-lk", "-p", "8080", "-e", "echo", service)
	}
	// A service on every address of the host.
	run("host", "--network", "host", testImage, "nc", "-lk", "-p", hostPort, "-e", "echo", "host")
	if os.Getenv("SANDBOX_PROXY") != "" {
		w.throughProxy(t)
	}
	return w
}

// throughProxy puts docker-proxy between the provider and the daemon, as in the
// local stack. Everything must work the same.
func (w *world) throughProxy(t *testing.T) {
	const socket = "/var/run/docker.sock"
	proxy, err := dockerproxy.New(w.config, socket)
	require.NoError(t, err)
	dir, err := os.MkdirTemp("", "proxy") // shorter than t.TempDir, for the limit on the name of a socket
	require.NoError(t, err)
	listener, err := net.Listen("unix", dir+"/docker.sock")
	require.NoError(t, err)
	server := &http.Server{Handler: proxy, ReadHeaderTimeout: time.Minute}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close(); _ = os.RemoveAll(dir) })
	w.direct, w.config.Host = "unix://"+socket, "unix://"+dir+"/docker.sock"
	t.Setenv("SANDBOX_TEST_PROXY", w.config.Host)
}

// TestProxy asks docker-proxy for what it must refuse, with the real command
// and the real daemon. internal/dockerproxy has the test of each setting.
func TestProxy(t *testing.T) {
	if os.Getenv("SANDBOX_PROXY") == "" {
		t.Skip("only with SANDBOX_PROXY=1")
	}
	w := newWorld(t)
	p := w.new(t)
	require.NoError(t, p.Create(t.Context(), "own", small(testImage, "sleep", "600")))
	t.Cleanup(func() { assert.NoError(t, p.Remove(context.Background(), "own")) })
	own := "tada." + w.name + ".own.sandbox"
	label := "tada.sandbox.namespace=" + w.name
	for _, args := range [][]string{
		{"run", "--rm", "--label", label, "--privileged", testImage, "true"},
		{"run", "--rm", "--label", label, "--volume", "/:/host", testImage, "true"},
		{"run", "--rm", "--label", label, "--network", "host", testImage, "true"},
		{"run", "--rm", testImage, "true"},
		{"exec", "--privileged", own, "true"},
		{"exec", "--user", "0", own, "true"},
		{"exec", w.name + "-host", "true"},
		{"rm", w.name + "-host"},
		{"inspect", w.name + "-host"},
		{"logs", own},
		{"cp", own + ":/etc/passwd", "-"},
		{"ps", "--all"},
		{"pull", testImage},
		{"volume", "create"},
		{"network", "connect", w.name, own},
		{"network", "create", "--label", label, "open"},
		{"network", "rm", w.name},
	} {
		cmd := exec.Command("docker", args...)
		cmd.Env = append(os.Environ(), "DOCKER_HOST="+w.config.Host)
		out, err := cmd.CombinedOutput()
		assert.Error(t, err, "docker %s", strings.Join(args, " "))
		assert.Regexp(t, "docker-proxy:|No such|not found", string(out), "docker %s", strings.Join(args, " "))
	}
	w.docker(t, "inspect", w.name+"-host") // it is still there
}

func (w world) new(t *testing.T) sandbox.Provider {
	p, err := docker.New(t.Context(), w.config)
	require.NoError(t, err)
	return p
}

func TestContract(t *testing.T) {
	w := newWorld(t)
	target := sandboxtest.Target{New: w.new, Image: testImage, Reachable: map[string]string{}, Blocked: map[string]string{}}
	target.Lose = func(t *testing.T, id string) { w.docker(t, "rm", "--force", "tada."+w.name+"."+id+".sandbox") }
	for name, service := range w.config.Services {
		target.Reachable[name] = fmt.Sprintf(`[ "$(nc -w 3 %s %d </dev/null)" = %s ]`, name, service.Port, name)
	}
	if os.Getenv("SANDBOXTEST_CRASHING") == "" {
		// Every address of the host and of the services themselves, if it
		// answers from a normal container. On a server whose firewall already
		// stops normal containers, as that of the pilot, SANDBOX_HOST_CLOSED=1
		// tries the addresses all the same; deploy/pilot/proof.sh is the proof
		// that the firewall is not the only thing that stops them.
		closed := os.Getenv("SANDBOX_HOST_CLOSED") != ""
		addresses := w.docker(t, "exec", w.name+"-host", "ip", "-4", "-o", "addr")
		for line := range strings.Lines(addresses) {
			address, _, _ := strings.Cut(strings.Fields(line)[3], "/")
			if strings.HasPrefix(address, "127.") {
				continue
			}
			if out, _ := w.outside("nc", "-w", "3", address, hostPort); out == "host" || closed {
				target.Blocked["host at "+address] = "nc -z -w 3 " + address + " " + hostPort
			}
		}
		require.NotEmpty(t, target.Blocked, "the service on the host answers nowhere, so the test proves nothing")
		for name := range w.config.Services {
			address := w.docker(t, "inspect", "--format", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", w.name+"-"+name)
			_, err := w.outside("nc", "-z", "-w", "3", address, "8080")
			require.NoError(t, err)
			target.Blocked[name+" without the forwarder"] = "nc -z -w 3 " + address + " 8080"
		}
		// The lookup in the contract proves something only if it works outside.
		if !closed {
			_, err := w.outside("nslookup", "example.com")
			require.NoError(t, err, "this machine cannot look up names")
		}
		t.Logf("must not answer: %v", target.Blocked)
	}
	sandboxtest.Run(t, target)
}

func small(image string, command ...string) sandbox.Spec {
	return sandbox.Spec{Lifetime: 10 * time.Minute, Container: sandbox.Container{
		Image: image, Command: command, User: 70, Limits: sandbox.Limits{CPU: 1, Memory: 256 << 20, Processes: 200},
	}}
}

// TestHostInItsNetwork looks for the host where a sandbox is closest to it: in
// the bridge of its own network, also with IPv6.
func TestHostInItsNetwork(t *testing.T) {
	w := newWorld(t)
	p := w.new(t)
	require.NoError(t, p.Create(t.Context(), "bridge", small(testImage, "sleep", "600")))
	t.Cleanup(func() { assert.NoError(t, p.Remove(context.Background(), "bridge")) })
	network := w.docker(t, "network", "inspect", "--format", "{{.Id}}", "tada."+w.name+".bridge.net")
	bridge := w.docker(t, "exec", w.name+"-host", "ip", "-o", "addr", "show", "dev", "br-"+network[:12])
	t.Logf("addresses of the host in the network of the run: %q", bridge)
	require.NotContains(t, bridge, "inet ")
	for field := range strings.FieldsSeq(bridge) {
		if address, _, ok := strings.Cut(field, "/"); ok && strings.HasPrefix(address, "fe80:") {
			code, err := p.Exec(t.Context(), "bridge", sandbox.Command{Args: []string{"nc", "-z", "-w", "3", address + "%eth0", hostPort}})
			require.NoError(t, err)
			assert.NotZero(t, code, "the host answers at %s", address)
		}
	}
}

func TestRuntime(t *testing.T) {
	w := newWorld(t)
	p := w.new(t)
	require.NoError(t, p.Create(t.Context(), "runtime", small(testImage, "sleep", "600")))
	t.Cleanup(func() { assert.NoError(t, p.Remove(context.Background(), "runtime")) })
	require.Equal(t, w.config.Runtime, w.docker(t, "inspect", "--format", "{{.HostConfig.Runtime}}", "tada."+w.name+".runtime.sandbox"))
	var out strings.Builder
	_, err := p.Exec(t.Context(), "runtime", sandbox.Command{Args: []string{"cat", "/proc/version"}, Stdout: &out})
	require.NoError(t, err)
	require.Equal(t, w.config.RequireGVisor, strings.Contains(out.String(), "gvisor"), out.String())

	missing := w.config
	missing.Runtime = "no-such-runtime"
	_, err = docker.New(t.Context(), missing)
	require.ErrorContains(t, err, `no runtime "no-such-runtime"`)

	other := w.config
	other.Runtime, other.RequireGVisor = "runc", true
	_, err = docker.New(t.Context(), other)
	require.ErrorContains(t, err, "gVisor is required")
}

// TestPostgres runs a real database as a sidecar. Its image declares a volume,
// which would be a directory on the host without a limit.
func TestPostgres(t *testing.T) {
	const image = "postgres:18-alpine@sha256:8b91ad9fee480dd9c050dd82285299bd6922db2a7cf19afb00fdb936ec561ce5"
	w := newWorld(t)
	p := w.new(t)
	require.ErrorContains(t, p.Create(t.Context(), "volume", small(image)), "declares volumes")

	spec := small(image, "sleep", "600")
	spec.Writable = []sandbox.Dir{{Path: "/var/lib/postgresql", Size: 1 << 20}}
	database := small(image).Container
	database.Env = map[string]string{"POSTGRES_PASSWORD": "test"}
	database.Writable = []sandbox.Dir{{Path: "/var/lib/postgresql", Size: 200 << 20}, {Path: "/var/run/postgresql", Size: 1 << 20}}
	spec.Sidecars = []sandbox.Sidecar{{Name: "database", Container: database}}
	require.NoError(t, p.Create(t.Context(), "postgres", spec))
	t.Cleanup(func() { assert.NoError(t, p.Remove(context.Background(), "postgres")) })
	require.Eventually(t, func() bool {
		var out strings.Builder
		_, err := p.Exec(t.Context(), "postgres", sandbox.Command{
			Args: []string{"psql", "postgres://postgres:test@database/postgres", "-Atc", "SELECT 6 * 7"}, Stdout: &out,
		})
		require.NoError(t, err)
		return out.String() == "42\n"
	}, time.Minute, 500*time.Millisecond)
}

// TestDelay measures what a worker waits for, mostly to compare a daemon here
// with one over SSH.
func TestDelay(t *testing.T) {
	w := newWorld(t)
	p := w.new(t)
	spec := small(testImage, "sleep", "600")
	spec.Services = []string{"forgejo"}
	started := time.Now()
	require.NoError(t, p.Create(t.Context(), "delay", spec))
	t.Cleanup(func() { assert.NoError(t, p.Remove(context.Background(), "delay")) })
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
}
