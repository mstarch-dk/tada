package docker

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
)

// TestContainerArgs keeps the settings of ADR-0005 in the tests that run
// without Docker. What they do is shown by make sandbox-test.
func TestContainerArgs(t *testing.T) {
	p := &Provider{config: Config{Namespace: "ns", Runtime: "runsc", Image: "tada", Network: "platform", Services: map[string]Service{"forgejo": {3000, "10.0.0.2:3000"}}}}
	args := strings.Join(p.containerArgs("run", sandbox.Container{
		Image: "agent", Command: []string{"serve", "--all"}, User: 1000, Env: map[string]string{"TOKEN": "canary"},
		Writable: []sandbox.Dir{{Path: "/work", Size: 1000}, {Path: "/tmp", Size: 500}},
		Limits:   sandbox.Limits{CPU: 1.5, Memory: 2000, Processes: 30},
	}, []string{"forgejo:172.20.0.2"}), " ") + " "
	for _, want := range []string{
		"--runtime runsc", "--user 1000:1000", "--cap-drop ALL", "--security-opt no-new-privileges", "--read-only", "--restart no",
		"--cpus 1.50", "--memory 3500", "--memory-swap 3500", "--pids-limit 30", "--log-opt max-size=1m",
		"--network tada.ns.run.net", "--dns 0.0.0.0", "--add-host forgejo:172.20.0.2",
		"/work:rw,exec,nosuid,nodev,size=1000,mode=0700,uid=1000,gid=1000", "--entrypoint serve agent --all",
	} {
		require.Contains(t, args, want+" ")
	}
	for _, never := range []string{"canary", "platform", "--volume", "--mount", "--privileged", "--publish", "docker.sock"} {
		require.NotContains(t, args, never)
	}
	require.Contains(t, strings.Join(p.forwarderArgs("run", time.Hour, []string{"forgejo"}), " "), "tada -lifetime 1h0m0s 3000=10.0.0.2:3000")
}

func TestConfig(t *testing.T) {
	valid := func() Config {
		return Config{Namespace: "ns", Runtime: "runsc", Image: "tada", Network: "platform", Services: map[string]Service{"forgejo": {3000, "10.0.0.2:3000"}}}
	}
	require.NoError(t, valid().check())
	for name, change := range map[string]func(*Config){
		"no runtime":      func(c *Config) { c.Runtime = "" },
		"no namespace":    func(c *Config) { c.Namespace = "" },
		"same port twice": func(c *Config) { c.Services["model-gateway"] = Service{3000, "10.0.0.2:8080"} },
		"no port":         func(c *Config) { c.Services["model-gateway"] = Service{8080, "10.0.0.2"} },
	} {
		c := valid()
		change(&c)
		require.Error(t, c.check(), name)
	}
}
