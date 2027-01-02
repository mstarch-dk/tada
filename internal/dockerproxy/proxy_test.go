package dockerproxy

import (
	"encoding/json"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/sandbox/docker"
)

var config = docker.Config{
	Namespace: "test", Runtime: "runsc", Image: "tada:1", Network: "services",
	Services: map[string]docker.Service{"forgejo": {Port: 3000, Target: "forgejo:3000"}},
}

var snapshotID = "sha256:" + strings.Repeat("a", 64)

var postgres = "postgres:17@" + snapshotID

func snapshots(label string) string {
	return url.Values{"filters": {`{"label":{"` + label + `":true}}`}}.Encode()
}

// daemon knows one container of this namespace and one of another, and keeps
// the last request that reached it.
type daemon struct {
	path, query string
	body        object
}

func (d *daemon) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	label := func(id, namespace string) {
		_ = json.NewEncoder(w).Encode(object{"Id": id, "Labels": object{docker.LabelNamespace: namespace}, "Config": object{"Labels": object{docker.LabelNamespace: namespace}}})
	}
	if r.Header.Get("User-Agent") == "Go-http-client/1.1" { // a question of the proxy itself
		switch r.URL.Path {
		case "/containers/mine/json", "/networks/mine":
			label("full-id", "test")
			return
		case "/containers/other/json", "/networks/other":
			label("other-id", "production")
			return
		case "/images/" + snapshotID + "/json":
			_ = json.NewEncoder(w).Encode(object{"Config": object{"Labels": object{"tada.environment.snapshot": "{}"}}})
			return
		case "/images/sha256:" + strings.Repeat("b", 64) + "/json":
			_ = json.NewEncoder(w).Encode(object{"Config": object{"Labels": object{}}})
			return
		case "/exec/e1/json":
			_, _ = io.WriteString(w, `{"ContainerID":"mine"}`)
			return
		case "/exec/e2/json":
			_, _ = io.WriteString(w, `{"ContainerID":"other"}`)
			return
		}
		http.NotFound(w, r)
		return
	}
	d.path, d.query, d.body = r.Method+" "+r.URL.Path, r.URL.RawQuery, nil
	_ = json.NewDecoder(r.Body).Decode(&d.body)
	_, _ = io.WriteString(w, "{}")
}

func newProxy(t *testing.T) (*daemon, func(method, path, body string) (int, string)) {
	t.Helper()
	return newProxyWith(t, nil)
}

func newProxyWith(t *testing.T, proof *Proof) (*daemon, func(method, path, body string) (int, string)) {
	t.Helper()
	dir, err := os.MkdirTemp("", "proxy")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	listener, err := net.Listen("unix", dir+"/docker.sock")
	require.NoError(t, err)
	d := &daemon{}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: d}}
	server.Start()
	t.Cleanup(server.Close)
	p, err := New(config, dir+"/docker.sock")
	require.NoError(t, err)
	p.Proof = proof
	return d, func(method, path, body string) (int, string) {
		d.path = ""
		r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		r.Header.Set("User-Agent", "Docker-Client")
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
}

// sandboxBody is what the docker command sends, shortened by some empty fields.
const sandboxBody = `{"Hostname":"sandbox","Domainname":"","User":"1:1","AttachStdin":false,"AttachStdout":true,"AttachStderr":true,
"Env":["A=b"],"Cmd":["b"],"Healthcheck":{"Test":["NONE"]},"Image":"img","Volumes":{},"Entrypoint":["a"],
"Labels":{"tada.sandbox.namespace":"test","tada.sandbox.id":"r1"},
"HostConfig":{"Binds":null,"LogConfig":{"Type":"local","Config":{"max-size":"1m","max-file":"2"}},"NetworkMode":"tada.test.r1.net","PortBindings":{},
"RestartPolicy":{"Name":"no","MaximumRetryCount":0},"AutoRemove":false,"ConsoleSize":[0,0],"CapAdd":null,"CapDrop":["ALL"],"Dns":["0.0.0.0"],"DnsSearch":["."],
"ExtraHosts":["forgejo:172.18.0.2"],"Privileged":false,"ReadonlyRootfs":true,"SecurityOpt":["no-new-privileges"],
"Tmpfs":{"/tmp":"rw,exec,nosuid,nodev,size=5,mode=0700"},"Runtime":"runsc","Memory":100,"NanoCpus":10,"MemorySwap":100,"MemorySwappiness":-1,"PidsLimit":5,
"Devices":[],"MaskedPaths":null,"ReadonlyPaths":null},"NetworkingConfig":{"EndpointsConfig":{}}}`

// change sets a field, such as HostConfig.Privileged, in a body.
func change(t *testing.T, body string, changes object) string {
	t.Helper()
	var all object
	require.NoError(t, json.Unmarshal([]byte(body), &all))
	for path, value := range changes {
		at, name, nested := strings.Cut(path, ".")
		if nested {
			all[at].(object)[name] = value
		} else {
			all[at] = value
		}
	}
	data, err := json.Marshal(all)
	require.NoError(t, err)
	return string(data)
}

func TestCreateContainer(t *testing.T) {
	d, send := newProxy(t)
	const path = "/v1.56/containers/create?platform=x&name=tada.test.r1.sandbox"
	code, answer := send("POST", path, sandboxBody)
	require.Equal(t, http.StatusOK, code, answer)
	assert.Equal(t, "POST /v1.56/containers/create", d.path)
	assert.Equal(t, "name=tada.test.r1.sandbox", d.query)
	assert.Equal(t, []any{"A=b"}, d.body["Env"])
	host := d.body["HostConfig"].(object)
	assert.Equal(t, "runsc", host["Runtime"])
	assert.NotContains(t, host, "Binds", "an unknown setting is not passed on")

	for _, changes := range []object{
		{"HostConfig.Privileged": true},
		{"HostConfig.privileged": true},
		{"hostconfig": object{"Privileged": true}},
		{"HostConfig.Binds": []string{"/:/host"}},
		{"HostConfig.Mounts": []object{{"Type": "bind", "Source": "/", "Target": "/host"}}},
		{"HostConfig.VolumesFrom": []string{"other"}},
		{"Volumes": object{"/data": object{"x": 1}}},
		{"HostConfig.Devices": []object{{"PathOnHost": "/dev/sda"}}},
		{"HostConfig.DeviceRequests": []object{{"Driver": "nvidia"}}},
		{"HostConfig.CapAdd": []string{"SYS_ADMIN"}},
		{"HostConfig.CapDrop": []string{"NET_RAW"}},
		{"HostConfig.CapDrop": nil},
		{"HostConfig.SecurityOpt": []string{"no-new-privileges", "seccomp=unconfined"}},
		{"HostConfig.SecurityOpt": nil},
		{"HostConfig.PidMode": "host"},
		{"HostConfig.IpcMode": "host"},
		{"HostConfig.UTSMode": "host"},
		{"HostConfig.UsernsMode": "host"},
		{"HostConfig.CgroupnsMode": "host"},
		{"HostConfig.CgroupParent": "/"},
		{"HostConfig.Sysctls": object{"kernel.x": "1"}},
		{"HostConfig.Annotations": object{"dev.gvisor.flag.debug": "true"}},
		{"HostConfig.MaskedPaths": []string{}},
		{"HostConfig.ReadonlyPaths": []string{}},
		{"HostConfig.OomKillDisable": true},
		{"HostConfig.PortBindings": object{"80/tcp": []object{{"HostPort": "80"}}}},
		{"HostConfig.ReadonlyRootfs": false},
		{"HostConfig.RestartPolicy": object{"Name": "always"}},
		{"HostConfig.LogConfig": object{"Type": "syslog"}},
		{"HostConfig.Runtime": "runc"},
		{"HostConfig.Runtime": ""},
		{"HostConfig.Memory": 0, "HostConfig.MemorySwap": 0},
		{"HostConfig.MemorySwap": -1},
		{"HostConfig.PidsLimit": 0},
		{"HostConfig.NanoCpus": 0},
		{"HostConfig.Tmpfs": object{"/tmp": "rw,nosuid,nodev"}},
		{"HostConfig.Tmpfs": object{"/tmp": "rw,size=5"}},
		{"HostConfig.ExtraHosts": []string{"x:host-gateway"}},
		{"HostConfig.NetworkMode": "host"},
		{"HostConfig.NetworkMode": "container:other"},
		{"HostConfig.NetworkMode": "services"},
		{"HostConfig.NetworkMode": "tada.test.r2.net"},
		{"HostConfig.NetworkMode": "none"},
		{"HostConfig": []string{}},
		{"NetworkingConfig": object{"EndpointsConfig": object{"services": object{}}}},
		{"NetworkingConfig": object{"EndpointsConfig": object{"tada.test.r1.net": object{"IPAMConfig": object{"IPv4Address": "1.2.3.4"}}}}},
		{"User": "0:0"},
		{"User": ""},
		{"User": "root"},
		{"User": "1:0"},
		{"Healthcheck": object{"Test": []string{"CMD", "x"}}},
		{"Labels": object{docker.LabelNamespace: "production", docker.LabelID: "r1"}},
		{"Labels": object{docker.LabelNamespace: "test"}},
		{"Labels": object{docker.LabelNamespace: "test", docker.LabelID: "r2"}},
	} {
		code, answer := send("POST", path, change(t, sandboxBody, changes))
		assert.Equal(t, http.StatusForbidden, code, "%v: %s", changes, answer)
		assert.Empty(t, d.path, "%v reached the daemon", changes)
	}
	for _, body := range []string{"", "null", "[]", "{"} {
		code, _ := send("POST", path, body)
		assert.Equal(t, http.StatusForbidden, code, body)
	}
}

// TestForwarder: only tada's own program reaches the services.
func TestForwarder(t *testing.T) {
	_, send := newProxy(t)
	good := object{
		"Image": "tada:1", "Entrypoint": []string{"forwarder"}, "Cmd": []string{"-lifetime", "1h0m0s", "3000=forgejo:3000"}, "Env": nil,
		"HostConfig.Runtime": "", "HostConfig.Tmpfs": nil,
		"NetworkingConfig": object{"EndpointsConfig": object{"tada.test.r1.net": object{}, "services": object{}}},
	}
	const path = "/containers/create?name=tada.test.r1.forwarder"
	code, answer := send("POST", path, change(t, sandboxBody, good))
	require.Equal(t, http.StatusOK, code, answer)
	for _, bad := range []object{
		{"Image": "alpine"},
		{"Entrypoint": []string{"sh"}},
		{"Cmd": []string{"-lifetime", "1h", "3000=postgres:5432"}},
		{"Cmd": []string{"-lifetime", "1h"}},
		{"Cmd": []string{"-kernel", "1h", "3000=forgejo:3000"}},
		{"Env": []string{"LD_PRELOAD=/x"}},
		{"HostConfig.Runtime": "runsc"},
		{"NetworkingConfig": object{"EndpointsConfig": object{"services": object{}, "bridge": object{}}}},
	} {
		all := maps.Clone(good)
		maps.Copy(all, bad)
		code, _ := send("POST", path, change(t, sandboxBody, all))
		assert.Equal(t, http.StatusForbidden, code, "%v", bad)
	}
}

const networkBody = `{"Name":"tada.test.r1.net","Driver":"bridge","Scope":"","EnableIPv6":false,"IPAM":{"Driver":"default","Options":{},"Config":[]},"Internal":true,
		"Options":{"com.docker.network.bridge.gateway_mode_ipv4":"isolated","com.docker.network.bridge.gateway_mode_ipv6":"isolated"},
		"Labels":{"tada.sandbox.namespace":"test","tada.sandbox.id":"r1"}}`

func TestCreateNetwork(t *testing.T) {
	_, send := newProxy(t)
	code, answer := send("POST", "/v1.56/networks/create", networkBody)
	require.Equal(t, http.StatusOK, code, answer)
	for _, bad := range []object{
		{"Internal": false},
		{"Driver": "host"},
		{"Driver": "macvlan"},
		{"EnableIPv6": true},
		{"Name": "services"},
		{"Name": "tada.test.r2.net"},
		{"Options": object{}},
		{"Options.com.docker.network.bridge.name": "eth0"},
		{"IPAM": object{"Config": []object{{"Subnet": "10.0.0.0/8"}}}},
		{"ConfigFrom": object{"Network": "x"}},
		{"Labels": object{docker.LabelNamespace: "production", docker.LabelID: "r1"}},
	} {
		code, _ := send("POST", "/networks/create", change(t, networkBody, bad))
		assert.Equal(t, http.StatusForbidden, code, "%v", bad)
	}
}

func TestOtherRequests(t *testing.T) {
	d, send := newProxy(t)
	const exec = `{"User":"","Privileged":false,"AttachStdin":true,"Env":null,"Cmd":["sh"]}`
	own := "filters=" + `%7B%22label%22%3A%7B%22tada.sandbox.namespace%3Dtest%22%3Atrue%7D%7D`
	for _, test := range []struct{ method, path, body, want string }{
		{"HEAD", "/_ping", "", "HEAD /_ping"},
		{"GET", "/v1.56/info", "", "GET /v1.56/info"},
		{"GET", "/v1.56/containers/json?all=1&" + own, "", "GET /v1.56/containers/json"},
		{"GET", "/v1.56/networks?" + own, "", "GET /v1.56/networks"},
		{"GET", "/v1.56/containers/mine/json", "", "GET /v1.56/containers/full-id/json"},
		{"POST", "/v1.56/containers/mine/start", "", "POST /v1.56/containers/full-id/start"},
		{"DELETE", "/v1.56/containers/mine?force=1&v=1", "", "DELETE /v1.56/containers/full-id"},
		{"DELETE", "/v1.56/networks/mine", "", "DELETE /v1.56/networks/full-id"},
		{"POST", "/v1.56/containers/mine/exec", exec, "POST /v1.56/containers/full-id/exec"},
		{"POST", "/v1.56/exec/e1/start", `{"Detach":true}`, "POST /v1.56/exec/e1/start"},

		{"GET", "/v1.56/images/json?" + snapshots("tada.environment.latest=go-stockroom"), "", "GET /v1.56/images/json"},
		{"GET", "/v1.56/images/" + snapshotID + "/json", "", "GET /v1.56/images/" + snapshotID + "/json"},

		{"GET", "/images/json?" + snapshots("other=go-stockroom"), "", ""},
		{"GET", "/images/json?filters=%7B%22reference%22%3A%7B%22postgres%22%3Atrue%7D%7D", "", ""},
		{"GET", "/images/sha256:" + strings.Repeat("b", 64) + "/json", "", ""}, // no snapshot
		{"GET", "/images/postgres/json", "", ""},
		{"GET", "/v1.56/images/" + postgres + "/json?platform=x", "", "GET /v1.56/images/" + postgres + "/json"}, // is the image of a service there?
		{"GET", "/images/ghcr.io/a/b_c:1.2@" + snapshotID + "/json", "", "GET /images/ghcr.io/a/b_c:1.2@" + snapshotID + "/json"},
		{"POST", "/images/" + postgres + "/json", "", ""},
		{"DELETE", "/images/" + postgres, "", ""},
		{"GET", "/images/" + postgres + "/get", "", ""},
		{"GET", "/images/" + postgres + "/history", "", ""},
		{"GET", "/images/a/../../containers/x@" + snapshotID + "/json", "", ""},
		{"GET", "/images/a%2f..%2fx@" + snapshotID + "/json", "", ""},
		{"POST", "/images/create?fromImage=postgres&tag=" + snapshotID, "", ""},
		{"GET", "/images/" + snapshotID + "/get", "", ""},
		{"DELETE", "/images/" + snapshotID, "", ""},
		{"GET", "/containers/json", "", ""},
		{"GET", "/containers/json?filters=%7B%22label%22%3A%7B%22tada.sandbox.namespace%3Dproduction%22%3Atrue%7D%7D", "", ""},
		{"GET", "/containers/json?filters=%7B%22Label%22%3A%7B%22tada.sandbox.namespace%3Dtest%22%3Atrue%7D%7D", "", ""},
		{"GET", "/containers/other/json", "", ""},
		{"DELETE", "/containers/other", "", ""},
		{"DELETE", "/networks/other", "", ""},
		{"POST", "/containers/other/exec", exec, ""},
		{"POST", "/exec/e2/start", "{}", ""},
		{"POST", "/containers/mine/exec", change(t, exec, object{"User": "0"}), ""},
		{"POST", "/containers/mine/exec", change(t, exec, object{"Privileged": true}), ""},
		{"POST", "/containers/mine/update", "{}", ""},
		{"POST", "/containers/mine/restart", "", ""},
		{"GET", "/containers/mine/archive?path=/", "", ""},
		{"PUT", "/containers/mine/archive?path=/", "", ""},
		{"GET", "/containers/mine/logs", "", ""},
		{"POST", "/networks/mine/connect", "{}", ""},
		{"POST", "/images/create?fromImage=x", "", ""},
		{"POST", "/build", "", ""},
		{"POST", "/commit?container=mine", "", ""},
		{"GET", "/images/json", "", ""},
		{"POST", "/volumes/create", "{}", ""},
		{"POST", "/plugins/pull", "", ""},
		{"POST", "/containers/prune", "", ""},
		{"POST", "/session", "", ""},
		{"GET", "/containers/..%2fimages/json", "", ""},
		{"GET", "/containers/mine/../../images/json", "", ""},
		{"GET", "//containers/mine/json", "", ""},
	} {
		code, answer := send(test.method, test.path, test.body)
		assert.Equal(t, test.want, d.path, "%s %s: %d %s", test.method, test.path, code, answer)
		assert.Equal(t, test.want != "", code == http.StatusOK, "%s %s: %d", test.method, test.path, code)
	}
	assert.Empty(t, d.query)
}
