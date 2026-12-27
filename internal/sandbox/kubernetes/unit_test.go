package kubernetes

import (
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
)

func TestFromEnv(t *testing.T) {
	env := map[string]string{
		"KUBERNETES_SERVICE_HOST": "10.96.0.1", "KUBERNETES_SERVICE_PORT": "443",
		"SANDBOX_NAMESPACE": "tada-sandboxes", "SANDBOX_RUNTIME": "tada-sandboxes", "SANDBOX_LAUNCHER_IMAGE": "tada@sha256:1",
		"SANDBOX_SERVICES": "model-gateway:8080=model-gateway, forgejo:3000=forgejo",
	}
	get := func(name string) string { return env[name] }
	config, err := FromEnv(get)
	require.NoError(t, err)
	require.Equal(t, "https://10.96.0.1:443", config.URL)
	require.True(t, config.RequireGVisor, "nobody wrote that it may be something else")
	require.Equal(t, map[string]Service{"model-gateway": {8080, "model-gateway"}, "forgejo": {3000, "forgejo"}}, config.Services)

	env["SANDBOX_ALLOW_WITHOUT_GVISOR"] = "true"
	config, err = FromEnv(get)
	require.NoError(t, err)
	require.False(t, config.RequireGVisor)
	require.Empty(t, config.PullSecret)
	env["SANDBOX_PULL_SECRET"] = "snapshot-reader"
	config, err = FromEnv(get)
	require.NoError(t, err)
	require.Equal(t, "snapshot-reader", config.PullSecret)

	for name, value := range map[string]string{
		"SANDBOX_PULL_SECRET": "Not/a name", "SANDBOX_SERVICES": "forgejo=forgejo", "SANDBOX_RUNTIME": "", "SANDBOX_LAUNCHER_IMAGE": "", "SANDBOX_NAMESPACE": "", "KUBERNETES_SERVICE_HOST": "",
	} {
		old := env[name]
		env[name] = value
		_, err := FromEnv(get)
		require.Error(t, err, name)
		env[name] = old
	}
}

func TestPod(t *testing.T) {
	p := &Provider{config: Config{RuntimeClass: "class", Image: "tada"}}
	spec := sandbox.Spec{
		Image: "image", Command: []string{"echo", "$(HOME) $$"}, Env: map[string]string{"A": "$(B)"}, User: 1000,
		Writable: []sandbox.Dir{{Path: "/work", Size: 100 << 20}}, Limits: sandbox.Limits{CPU: 0.25, Memory: 100 << 20, Processes: 50},
		Sidecars: []sandbox.Sidecar{{Name: "postgres", Image: "postgres", User: 70, Limits: sandbox.Limits{CPU: 1, Memory: 1 << 20, Processes: 5}}},
		Lifetime: time.Minute,
	}
	data, err := json.Marshal(p.pod("id", spec, []string{"forgejo"}, nil))
	require.NoError(t, err)
	pod := string(data)
	for _, part := range []string{
		`"hostUsers":false`, `"service.tada.sandbox/forgejo":"true"`, `"cpu":"250m"`, `"memory":"209715200"`, // with the directory
		// Kubernetes turns these back into what the caller wrote.
		`"echo","$$(HOME) $$$$"`, `"value":"$$(B)"`,
		`{"hostnames":["postgres"],"ip":"127.0.0.1"}`, `"prepare","-install"`,
	} {
		require.Contains(t, pod, part)
	}
	require.Less(t, strings.Index(pod, `"name":"sidecar-postgres"`), strings.Index(pod, `"name":"sandbox"`), "sidecars start first")
	// The init container of the sandbox asks for no more CPU than the sandbox,
	// because under gVisor only the limits of the pod hold.
	require.Equal(t, 2, strings.Count(pod, `"cpu":"250m"`))

	var status podStatus
	require.NoError(t, json.Unmarshal(data, &status))
	require.Equal(t, []string{"-processes", "50", "-file-size", "105906176"}, status.limits())

	require.Contains(t, pod, `"imagePullSecrets":[]`)
	p.config.PullSecret = "snapshot-reader"
	data, err = json.Marshal(p.pod("id", spec, nil, nil))
	require.NoError(t, err)
	require.Contains(t, string(data), `"imagePullSecrets":[{"name":"snapshot-reader"}]`)
	require.Equal(t, 1, strings.Count(string(data), "snapshot-reader"), "no container gets it")

	p.config.RequireGVisor = true
	data, err = json.Marshal(p.pod("id", spec, nil, nil))
	require.NoError(t, err)
	require.Equal(t, 2, strings.Count(string(data), `"prepare","-gvisor"`))
	// run and adopt accept the /tmp of gVisor; Exec still finds the limits.
	require.Contains(t, string(data), `"run","-processes","50","-file-size","105906176","-mounts","/tada-launcher,/work","-gvisor","--"`)
	require.Equal(t, 2, strings.Count(string(data), `"-gvisor"]`), "adopt, for the sidecar and the sandbox")
	require.NoError(t, json.Unmarshal(data, &status))
	require.Equal(t, []string{"-processes", "50", "-file-size", "105906176"}, status.limits())
}

func parse(t *testing.T, text string) *podStatus {
	t.Helper()
	s := &podStatus{}
	require.NoError(t, json.Unmarshal([]byte(text), s))
	return s
}

func TestStates(t *testing.T) {
	for _, test := range []struct {
		pod  string
		want sandbox.State
	}{
		{`{"status":{"phase":"Running","containerStatuses":[{"name":"sandbox","state":{"running":{}}}]}}`, sandbox.State{Running: true}},
		{`{"status":{"containerStatuses":[{"name":"sandbox","state":{"terminated":{"exitCode":7,"reason":"Error"}}}]}}`, sandbox.State{ExitCode: 7, Reason: sandbox.Exited}},
		{`{"status":{"containerStatuses":[{"name":"sandbox","state":{"terminated":{"exitCode":137,"reason":"OOMKilled"}}}]}}`, sandbox.State{ExitCode: 137, Reason: sandbox.OutOfMemory}},
		{`{"status":{"phase":"Failed","reason":"Evicted"}}`, sandbox.State{ExitCode: 137, Reason: sandbox.Exited}},
		{`{"status":{"phase":"Failed","reason":"Evicted","message":"The node was low on resource: memory. Threshold quantity: 100Mi"}}`, sandbox.State{ExitCode: 137, Reason: sandbox.ServerMemory}},
		{`{"status":{"phase":"Failed","containerStatuses":[{"name":"sandbox","state":{"running":{}}}]}}`, sandbox.State{ExitCode: 137, Reason: sandbox.Exited}},
	} {
		require.Equal(t, test.want, parse(t, test.pod).state(), test.pod)
	}
}

func TestNeverStarts(t *testing.T) {
	for _, test := range []struct{ pod, want string }{
		{`{"status":{"initContainerStatuses":[{"name":"prepare-sandbox","state":{"terminated":{"exitCode":125,"message":"tada: gVisor is required"}}}]}}`, "gVisor is required"},
		{`{"status":{"containerStatuses":[{"name":"sandbox","state":{"waiting":{"reason":"ErrImagePull","message":"not found"}}}]}}`, "ErrImagePull: not found"},
		{`{"spec":{"imagePullSecrets":[{"name":"reader"}]},"status":{"containerStatuses":[{"name":"sandbox","state":{"waiting":{"reason":"ErrImagePull","message":"HEAD x: 401 Unauthorized"}}}]}}`, "401 Unauthorized; the registry refuses the login: the Secret reader"},
		{`{"status":{"containerStatuses":[{"name":"sandbox","state":{"waiting":{"reason":"ImagePullBackOff","message":"pull access denied"}}}]}}`, "no pull secret is configured"},
		{`{"status":{"containerStatuses":[{"name":"sandbox","state":{"terminated":{"exitCode":137,"message":"tada: volumes"}}}]}}`, "volumes"},
		{`{"status":{"containerStatuses":[{"name":"sidecar-x","state":{"terminated":{"exitCode":1}}}]}}`, "ended when it started"},
		{`{"status":{"phase":"Failed","reason":"Evicted"}}`, "Evicted"},
	} {
		started, err := parse(t, test.pod).started()
		require.False(t, started)
		require.ErrorContains(t, err, test.want)
	}
}

// client of a server that plays the Kubernetes API.
func client(t *testing.T, server *httptest.Server) *Provider {
	t.Helper()
	dir := t.TempDir()
	ca, token := filepath.Join(dir, "ca"), filepath.Join(dir, "token")
	require.NoError(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0o600))
	require.NoError(t, os.WriteFile(token, []byte("secret\n"), 0o600))
	p, err := New(t.Context(), Config{URL: server.URL, CAFile: ca, TokenFile: token, Namespace: "n", RuntimeClass: "c", Image: "i"})
	require.NoError(t, err)
	return p
}

// TestAPI plays the Kubernetes API when it fails, which a real one seldom does.
// What it does otherwise is tested in kind.
func TestAPI(t *testing.T) {
	const running = `{"metadata":{"name":"x","uid":"1"},
		"spec":{"containers":[{"name":"sandbox","lifecycle":{"postStart":{"exec":{"command":["l","adopt","-processes","1","-file-size","2"]}}}}]},
		"status":{"phase":"Running","containerStatuses":[{"name":"sandbox","state":{"running":{}}}]}}`
	failures, posts, gone := 0, 0, false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("Authorization") != "Bearer secret":
			w.WriteHeader(http.StatusUnauthorized)
		case gone:
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(r.URL.Path, "/exec"):
			conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"v5.channel.k8s.io"}})
			if err != nil {
				return
			}
			_ = conn.Write(r.Context(), websocket.MessageBinary, []byte("\x01part"))
			gone = true
			_ = conn.CloseNow() // without a result
		case r.Method == http.MethodPost:
			posts++
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"denied","reason":"Forbidden"}`))
		case failures > 0:
			failures--
			w.WriteHeader(http.StatusServiceUnavailable)
		case strings.HasSuffix(r.URL.Path, "/pods"):
			_, _ = w.Write([]byte(`{"items":[]}`))
		default:
			_, _ = w.Write([]byte(running))
		}
	}))
	defer server.Close()
	p := client(t, server)

	failures = 2
	state, err := p.State(t.Context(), "x")
	require.NoError(t, err, "a short failure is tried again")
	require.True(t, state.Running)

	spec := sandbox.Spec{Lifetime: time.Minute,
		Image: "i", User: 1, Limits: sandbox.Limits{CPU: 1, Memory: 16 << 20, Processes: 1}}
	require.ErrorContains(t, p.Create(t.Context(), "y", spec), "denied")
	require.Equal(t, 1, posts, "a pod is asked for once, or the second answer would say that it exists")

	// The connection breaks off and the pod is gone: no exit code is invented.
	var out strings.Builder
	_, err = p.Exec(t.Context(), "x", sandbox.Command{Args: []string{"true"}, Stdout: &out})
	require.ErrorIs(t, err, sandbox.ErrNotFound)
	require.Equal(t, "part", out.String())
}

// TestExecEnds: what Exec says when the connection breaks off or a process was
// killed. A step that lost its sandbox must not look like a command that failed,
// and the pod of another try must not answer for this one.
func TestExecEnds(t *testing.T) {
	const killed = `{"status":"Failure","reason":"NonZeroExitCode","details":{"causes":[{"reason":"ExitCode","message":"137"}]}}`
	pod := func(uid, state string) string {
		return `{"metadata":{"name":"x","uid":"` + uid + `"},
			"spec":{"containers":[{"name":"sandbox","lifecycle":{"postStart":{"exec":{"command":["l","adopt","-processes","1","-file-size","2"]}}}}]},
			"status":{"phase":"Running","containerStatuses":[{"name":"sandbox","state":` + state + `}]}}`
	}
	running := pod("1", `{"running":{}}`)
	for name, test := range map[string]struct {
		before, after string // the pod
		messages      []string
		alive         bool
		code          int
		is            error
		text          string
	}{
		"only the command was killed": {before: running, after: running, messages: []string{"\x03" + killed}, alive: true, code: 137},
		"the sandbox was killed":      {before: running, after: pod("1", `{"terminated":{"exitCode":137,"reason":"OOMKilled"}}`), messages: []string{"\x03" + killed}, is: sandbox.ErrStopped, text: "out of memory"},
		"another pod with the name":   {before: running, after: pod("2", `{"running":{}}`), messages: []string{"\x01part"}, is: sandbox.ErrNotFound},
		"only the connection broke":   {before: running, after: running, messages: []string{"\x01part"}, alive: true, is: errConnection},
		"an empty message":            {before: running, after: running, messages: []string{"", "\x03" + `{"status":"Success"}`}, alive: true},
		"no result that can be read":  {before: running, after: running, messages: []string{"\x03<html>"}, alive: true, text: "the result of exec"},
		"ended before":                {before: pod("1", `{"terminated":{"exitCode":3}}`), is: sandbox.ErrStopped, text: "exit code 3"},
		"not started":                 {before: pod("1", `{"waiting":{"reason":"ContainerCreating"}}`), is: sandbox.ErrNotFound},
		"a pod of somebody else":      {before: `{"metadata":{"name":"x"},"status":{"phase":"Running","containerStatuses":[{"name":"sandbox","state":{"running":{}}}]}}`, text: "not a sandbox of tada"},
	} {
		t.Run(name, func(t *testing.T) {
			var ran atomic.Bool
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/pods"):
					_, _ = w.Write([]byte(`{"items":[]}`))
				case !strings.HasSuffix(r.URL.Path, "/exec"):
					_, _ = w.Write([]byte(map[bool]string{false: test.before, true: test.after}[ran.Load()]))
				default:
					conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"v5.channel.k8s.io"}})
					if err != nil {
						return
					}
					messages := test.messages
					if ran.Swap(true) { // the question whether the container is alive
						if messages = nil; test.alive {
							messages = []string{"\x03" + `{"status":"Success"}`}
						}
					}
					for _, m := range messages {
						_ = conn.Write(r.Context(), websocket.MessageBinary, []byte(m))
					}
					_ = conn.Close(websocket.StatusNormalClosure, "")
				}
			}))
			defer server.Close()
			code, err := client(t, server).Exec(t.Context(), "x", sandbox.Command{Args: []string{"true"}})
			require.Equal(t, test.code, code)
			if test.is == nil && test.text == "" {
				require.NoError(t, err)
				return
			}
			require.ErrorContains(t, err, test.text)
			if test.is != nil {
				require.ErrorIs(t, err, test.is)
			}
		})
	}
}
