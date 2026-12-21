package dockerproxy

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/sandbox/docker"
)

// probe is the container with which the worker looks at the kernel.
var probe = object{
	"Image": "tada:1", "Entrypoint": []string{"forwarder"}, "Cmd": []string{"-kernel"}, "Env": nil, "Labels": object{docker.LabelNamespace: "test"},
	"HostConfig.NetworkMode": "none", "HostConfig.Tmpfs": nil, "HostConfig.ExtraHosts": nil,
}

// TestProbe: it may start before the proof, so it can be nothing else.
func TestProbe(t *testing.T) {
	_, send := newProxy(t)
	code, answer := send("POST", "/containers/create", change(t, sandboxBody, probe))
	require.Equal(t, http.StatusOK, code, answer)
	for _, bad := range []object{
		{"Image": "other"},
		{"Entrypoint": []string{"sh"}},
		{"Cmd": []string{"-lifetime", "1h"}},
		{"Env": []string{"A=b"}},
		{"HostConfig.Tmpfs": object{"/tmp": "rw,nosuid,nodev,size=5"}},
		{"HostConfig.Runtime": "runc"},
	} {
		all := maps.Clone(probe)
		maps.Copy(all, bad)
		code, _ := send("POST", "/containers/create", change(t, sandboxBody, all))
		assert.Equal(t, http.StatusForbidden, code, "%v", bad)
	}
}

func TestProof(t *testing.T) {
	dir := t.TempDir()
	proof := &Proof{Record: dir + "/proof", Kernel: dir + "/kernel", Files: []string{dir + "/firewall", dir + "/images"}}
	write := func(file, content string) { require.NoError(t, os.WriteFile(file, []byte(content), 0o600)) }
	record := func() string {
		all := "passed 2026-12-21T19:00:00Z\nkernel 6.12\n"
		for _, file := range proof.Files {
			all += fmt.Sprintf("%x  %s\n", sha256.Sum256([]byte("good")), file)
		}
		return all
	}
	restore := func() {
		write(proof.Kernel, "6.12\n")
		write(proof.Files[0], "good")
		write(proof.Files[1], "good")
		write(proof.Record, record())
	}
	d, send := newProxyWith(t, proof)
	own := `{"label":{"tada.sandbox.namespace=test":true}}`
	ask := "/networks?" + url.Values{"filters": {`{"label":{"tada.sandbox.namespace=test":true},"name":{"` + docker.AskProof + `":true}}`}}.Encode()
	needs := []struct{ method, path, body string }{
		{"POST", "/networks/create", networkBody},
		{"POST", "/containers/create?name=tada.test.r1.sandbox", sandboxBody},
		{"GET", ask, ""},
	}

	for name, spoil := range map[string]func(){
		"there is no record":          func() { require.NoError(t, os.Remove(proof.Record)) },
		"does not say that it passed": func() { write(proof.Record, "") },
		"/images has changed":         func() { write(proof.Files[1], "good ") },
		"/firewall has changed":       func() { write(proof.Record, "passed x\nkernel 6.12\n") },
		"another kernel":              func() { write(proof.Kernel, "6.13\n") },
		"no such file or directory":   func() { require.NoError(t, os.Remove(proof.Files[0])) },
	} {
		// The same proxy goes on, so it must read everything at each request.
		restore()
		for _, r := range needs {
			code, answer := send(r.method, r.path, r.body)
			require.Equal(t, http.StatusOK, code, answer)
		}
		spoil()
		for _, r := range needs {
			code, answer := send(r.method, r.path, r.body)
			assert.Equal(t, http.StatusForbidden, code, "%s: %s", name, r.path)
			assert.Contains(t, answer, docker.Unproven)
			assert.Contains(t, answer, name)
			assert.Empty(t, d.path)
		}
	}

	// The worker can still start, look, and clean up.
	for _, r := range []struct{ method, path, body string }{
		{"GET", "/info", ""},
		{"POST", "/containers/create", change(t, sandboxBody, probe)},
		{"GET", "/containers/json?" + url.Values{"filters": {own}}.Encode(), ""},
		{"GET", "/networks?" + url.Values{"filters": {own}}.Encode(), ""},
		{"DELETE", "/containers/mine?force=1", ""},
		{"DELETE", "/networks/mine", ""},
	} {
		code, answer := send(r.method, r.path, r.body)
		assert.Equal(t, http.StatusOK, code, "%s: %s", r.path, answer)
	}
}
