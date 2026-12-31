// Package pilot_test checks the set-up of the pilot's servers without starting
// anything. `make pilot-test` rehearses it with two containers.
package pilot_test

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"tada/internal/dockerproxy"
)

type service struct {
	Image       string            `yaml:"image"`
	Networks    []string          `yaml:"networks"`
	NetworkMode string            `yaml:"network_mode"`
	Privileged  bool              `yaml:"privileged"`
	Init        bool              `yaml:"init"`
	Ports       []string          `yaml:"ports"`
	Volumes     []string          `yaml:"volumes"`
	Environment map[string]string `yaml:"environment"`
}

type compose struct {
	Services map[string]service `yaml:"services"`
	Networks map[string]struct {
		Internal bool              `yaml:"internal"`
		Options  map[string]string `yaml:"driver_opts"`
	} `yaml:"networks"`
}

func read(t *testing.T, file string) string {
	t.Helper()
	content, err := os.ReadFile(file)
	require.NoError(t, err)
	return string(content)
}

func load(t *testing.T, file string) compose {
	t.Helper()
	var c compose
	require.NoError(t, yaml.Unmarshal([]byte(read(t, file)), &c))
	require.NotEmpty(t, c.Services)
	return c
}

// onlyHere are connections that the charts do not have: telemetry, the set-up
// jobs, and Dex, which the values for staging add.
var onlyHere = []string{
	"api dex", "dex postgres",
	"migrations postgres", "temporal-schema postgres",
	"prometheus alertmanager", "grafana prometheus", "grafana loki", "alloy loki",
	"protection forgejo", // a timer on the pilot runs it
}

// notHere are connections of the charts that the pilot does not need.
var notHere = []string{
	"model-gateway minio",         // only for recordings
	"postgres-databases postgres", // through a socket
	"github-standin postgres",     // GitHub itself
	"integrations github-standin", // GitHub itself
	"env-builder github-standin",  // the fixtures in kind
}

// TestConnections: two services share a network only if one may call the other.
func TestConnections(t *testing.T) {
	var values struct {
		Network struct {
			Connections map[string]map[string]int `yaml:"connections"`
		} `yaml:"network"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(read(t, "../helm/tada-deps/values.yaml")), &values))
	want := slices.Clone(onlyHere)
	for client, servers := range values.Network.Connections {
		for server := range servers {
			if connection := client + " " + server; !slices.Contains(notHere, connection) {
				want = append(want, connection)
			}
		}
	}

	c := load(t, "platform/compose.yaml")
	members := map[string][]string{}
	for name, s := range c.Services {
		require.True(t, s.NetworkMode == "none" || len(s.Networks) > 0, "%s is in the default network", name)
		for _, network := range s.Networks {
			members[network] = append(members[network], name)
		}
	}
	var got []string
	for network, names := range members {
		if len(names) == 1 {
			continue
		}
		require.Len(t, names, 2, "more than one connection in the network %s", network)
		require.True(t, c.Networks[network].Internal, "%s is not internal", network)
		if slices.Contains(want, names[1]+" "+names[0]) {
			slices.Reverse(names)
		}
		got = append(got, names[0]+" "+names[1])
	}
	require.ElementsMatch(t, want, got)
}

// TestNetworksAreKnownToTheFirewall: a network that is not internal has a name
// that firewall.nft can recognise.
func TestNetworksAreKnownToTheFirewall(t *testing.T) {
	firewall := read(t, "platform/firewall.nft")
	for name, network := range load(t, "platform/compose.yaml").Networks {
		if network.Internal {
			continue
		}
		bridge := network.Options["com.docker.network.bridge.name"]
		require.Equal(t, "t-"+name, bridge)
		require.LessOrEqual(t, len(bridge), 15, "Linux has no longer names")
		if !strings.HasPrefix(name, "in-") {
			require.Contains(t, firewall, `"`+bridge+`"`)
		}
	}
}

// TestPorts: nothing is published on every address, the sandbox server gets
// exactly the four services that a sandbox needs, and api shares its address with nobody,
// because a browser sends its cookie to every port there (ADR-0035).
func TestPorts(t *testing.T) {
	var private, pages []string
	for name, s := range load(t, "platform/compose.yaml").Services {
		for _, port := range s.Ports {
			if rest, ok := strings.CutPrefix(port, "10.79.0.2:"); ok {
				public, _, _ := strings.Cut(rest, ":")
				private = append(private, name+" "+public)
				continue
			}
			if strings.HasPrefix(port, "10.78.0.254:") {
				pages = append(pages, name+" "+port)
				continue
			}
			require.True(t, strings.HasPrefix(port, "10.78.0.1:"), "%s publishes %s", name, port)
		}
	}
	require.ElementsMatch(t, []string{"model-gateway 8080", "forgejo 3000", "package-mirror 8082", "agentgateway 8083"}, private)
	require.Equal(t, []string{"api 10.78.0.254:80:8080"}, pages)
	require.Contains(t, read(t, "common/addresses.env"), "\nPAGES_IP=10.78.0.254\n")
}

// TestLoginOfThePages: Dex sends a browser back only to an address that it knows.
func TestLoginOfThePages(t *testing.T) {
	api := load(t, "platform/compose.yaml").Services["api"].Environment
	require.Equal(t, "http://10.78.0.254", api["WEB_URL"])
	var dex struct {
		Issuer  string `yaml:"issuer"`
		Clients []struct {
			Addresses []string `yaml:"redirectURIs"`
		} `yaml:"staticClients"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(read(t, "platform/config/dex.yaml")), &dex))
	require.Equal(t, api["OIDC_ISSUER"], dex.Issuer)
	require.Len(t, dex.Clients, 1)
	require.ElementsMatch(t, []string{"/dex/device/callback", api["WEB_URL"] + "/auth/callback"}, dex.Clients[0].Addresses)
}

// TestNoContainerOwnsTheServer (T06)
func TestNoContainerOwnsTheServer(t *testing.T) {
	for _, file := range []string{"platform/compose.yaml", "sandbox/compose.yaml"} {
		for name, s := range load(t, file).Services {
			require.False(t, s.Privileged, name)
			require.NotEqual(t, "host", s.NetworkMode, name)
			if name != "docker-proxy" {
				require.NotContains(t, fmt.Sprint(s.Volumes), "docker.sock", name)
			}
		}
	}
}

// TestServicesWithGitHaveAnInit: git leaves processes behind when it fails, and
// without an init process they stay until the container has no room for more.
func TestServicesWithGitHaveAnInit(t *testing.T) {
	withGit := 0
	for name, s := range load(t, "platform/compose.yaml").Services {
		if strings.Contains(s.Image, "WORKER_IMAGE") {
			withGit++
			require.True(t, s.Init, name)
		}
	}
	require.Equal(t, 2, withGit)
}

// TestOnlyIntegrationsHasTheKeyOfTheApp (T08): whoever has it can write to the
// products. The rest of its rule is in firewall.nft: its way out ends at GitHub.
func TestOnlyIntegrationsHasTheKeyOfTheApp(t *testing.T) {
	const key = "/run/tada/secrets/github-app"
	for name, s := range load(t, "platform/compose.yaml").Services {
		for _, volume := range s.Volumes {
			from, _, _ := strings.Cut(volume, ":")
			require.Equal(t, name == "integrations" && from == key, strings.HasPrefix(key+"/", from+"/"), "%s: %s", name, volume)
		}
		require.Equal(t, name == "integrations", slices.Contains(s.Networks, "out-github"), name)
	}
	require.Empty(t, load(t, "platform/compose.yaml").Services["integrations"].Ports)
	for line := range strings.Lines(read(t, "platform/firewall.nft")) {
		if strings.Contains(line, `"t-out-github"`) && strings.Contains(line, "443") {
			require.Contains(t, line, "ip daddr $github ")
		}
	}
	for line := range strings.Lines(read(t, "platform/github-addresses.txt")) {
		if !strings.HasPrefix(line, "#") {
			network, err := netip.ParsePrefix(strings.TrimSpace(line))
			require.NoError(t, err)
			require.GreaterOrEqual(t, network.Bits(), 20, "too wide for one company")
		}
	}
}

// TestKeysOfTheTools (T08): backlog-tools believes who has its key, and
// mcp-gateway who has that of the hook. agentgateway, which reads what a sandbox
// sends, reaches no database and nothing outside.
func TestKeysOfTheTools(t *testing.T) {
	services := load(t, "platform/compose.yaml").Services
	for name, s := range services {
		volumes := fmt.Sprint(s.Volumes)
		require.Equal(t, name == "agentgateway" || name == "mcp-gateway", strings.Contains(volumes, "/secrets/mcp-keys"), name)
		require.Equal(t, name == "backlog-tools", strings.Contains(volumes, "/secrets/backlog-tools"), name)
	}
	require.ElementsMatch(t, []string{"tools-policy", "tools-backlog", "in-tools"}, services["agentgateway"].Networks)
	require.Equal(t, services["agentgateway"].Environment["MCP_TARGETS"], services["mcp-gateway"].Environment["MCP_TARGETS"])
	for _, name := range []string{"mcp-gateway", "backlog-tools"} {
		require.Empty(t, services[name].Ports, name)
	}
}

// TestPortsForSandboxes: what agentgateway and the others publish for sandboxes
// is what both firewalls let through, and what the proof expects.
func TestPortsForSandboxes(t *testing.T) {
	const ports = "{ 3000, 8080, 8082, 8083 }"
	require.Contains(t, read(t, "platform/firewall.nft"), "proto-dst "+ports+" accept")
	require.Contains(t, read(t, "sandbox/firewall.nft"), "tcp dport "+ports+" accept")
	require.Contains(t, read(t, "proof.sh"), `"3000 8080 8082 8083 "`)
}

// TestBothSidesOfDockerProxyAgree: the worker and the proxy repeat the same
// configuration, and the proxy refuses what differs.
func TestBothSidesOfDockerProxyAgree(t *testing.T) {
	worker := load(t, "platform/compose.yaml").Services["orchestrator-worker"].Environment
	proxy := load(t, "sandbox/compose.yaml").Services["docker-proxy"].Environment
	for name, value := range proxy {
		if name != "DOCKER_PROXY_PROOF" && name != "DOCKER_PROXY_MEMORY_LOG" { // only the proxy can read them
			require.Equal(t, value, worker[name], name)
		}
	}
	require.Equal(t, "runsc", proxy["SANDBOX_RUNTIME"])
	require.NotContains(t, worker, "SANDBOX_ALLOW_WITHOUT_GVISOR")
	require.NotContains(t, proxy, "SANDBOX_ALLOW_WITHOUT_GVISOR")
}

// TestProofIsRequired: docker-proxy looks for the record that proof.sh writes,
// about the same files, and sees all of them.
func TestProofIsRequired(t *testing.T) {
	proxy := load(t, "sandbox/compose.yaml").Services["docker-proxy"]
	proof := dockerproxy.NewProof(proxy.Environment["DOCKER_PROXY_PROOF"])
	script := read(t, "proof.sh")
	require.Contains(t, script, " mv /etc/tada/proof.new "+proof.Record+" ")
	require.Contains(t, script, "sha256sum "+strings.Join(proof.Files, " ")+")")
	for _, file := range append(proof.Files, proof.Record) {
		require.Contains(t, proxy.Volumes, filepath.Dir(file)+":"+filepath.Dir(file)+":ro")
	}
}

// TestRepeatedValues: addresses and versions that stand in two places.
func TestRepeatedValues(t *testing.T) {
	addresses := read(t, "common/addresses.env")
	terraform := read(t, "terraform/main.tf")
	for variable, local := range map[string]string{"PLATFORM_PRIVATE_IP": "platform_ip", "SANDBOX_PRIVATE_IP": "sandbox_ip"} {
		here := regexp.MustCompile(variable + `=(\S+)`).FindStringSubmatch(addresses)
		there := regexp.MustCompile(local + `\s*= "([^"]+)"`).FindStringSubmatch(terraform)
		require.Len(t, here, 2)
		require.Len(t, there, 2)
		require.Equal(t, here[1], there[1])
	}
	sops := regexp.MustCompile(`SOPS_VERSION=(\S+)`).FindStringSubmatch(read(t, "common/versions.env"))
	require.Len(t, sops, 2)
	require.Regexp(t, `(?m)^SOPS_VERSION\s*:= v`+regexp.QuoteMeta(sops[1])+`$`, read(t, "../../tools.mk"))
}
