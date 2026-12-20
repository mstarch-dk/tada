//go:build baseline

// These tests start real sandboxes with a fake model. Run them with
// make baseline-test before the first run and after every change here.
package main

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const canary = "CANARY-INSTEAD-OF-THE-PROVIDER"

// setup returns options for a run in which the fake model runs the commands.
func setup(t *testing.T, name string, script ...string) options {
	t.Helper()
	fixtures := t.TempDir()
	if out, err := exec.Command("../fixtures/build.sh", fixtures, "go-stockroom").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	data, err := json.Marshal(script)
	must(t, err)
	work := t.TempDir()
	must(t, os.WriteFile(filepath.Join(work, "script.json"), data, 0o644))
	must(t, os.WriteFile(filepath.Join(work, "fake.key"), []byte(canary+"\n"), 0o600))
	must(t, os.WriteFile(filepath.Join(work, "task.md"), []byte("Test.\n"), 0o644))
	return options{
		Task: name, TaskFile: filepath.Join(work, "task.md"), Repo: filepath.Join(fixtures, "go-stockroom"), Base: "origin/HEAD",
		Image: "stockroom", Model: "fake", Limit: 1000, Minutes: 5, Steps: 50,
		Out: filepath.Join(work, "runs"), KeyDir: work, Script: filepath.Join(work, "script.json"),
		Runtime: os.Getenv("BASELINE_RUNTIME"),
	}
}

func checkRemoved(t *testing.T, run string) {
	t.Helper()
	for _, kind := range [][]string{{"ps", "--all"}, {"network", "ls"}} {
		out, err := docker(t.Context(), append(kind, "--quiet", "--filter", "label="+label+"="+run)...)
		if err != nil || out != "" {
			t.Errorf("left behind after the run: %q, %v", out, err)
		}
	}
}

func TestIsolation(t *testing.T) {
	// A service on every address of the host, which the sandbox must not reach.
	listener, err := net.Listen("tcp4", "0.0.0.0:0")
	must(t, err)
	defer func() { _ = listener.Close() }()
	port := listener.Addr().(*net.TCPAddr).Port
	addrs, err := net.InterfaceAddrs()
	must(t, err)
	var hosts []string
	for _, a := range addrs {
		if ip := a.(*net.IPNet).IP.To4(); ip != nil && !ip.IsLoopback() {
			hosts = append(hosts, ip.String())
		}
	}
	if conn, err := net.Dial("tcp", net.JoinHostPort(hosts[0], fmt.Sprint(port))); err != nil {
		t.Fatalf("the service on the host does not work: %v", err)
	} else {
		_ = conn.Close()
	}

	// Each line of probe.txt is "<name> <yes|no>: could the agent do this?"
	script := []string{
		`cat > /tmp/functions <<'EOF'
probe() { name=$1; shift; if timeout 5 "$@" >/dev/null 2>&1; then echo "$name yes"; else echo "$name no"; fi >>/workspace/repo/probe.txt; }
tcp() { timeout 3 bash -c "</dev/tcp/$1/$2"; }
export -f tcp
EOF`,
		`. /tmp/functions; probe proxy bash -c 'tcp model 8080'`,
		`. /tmp/functions; probe internet bash -c 'tcp 1.1.1.1 443'; probe metadata bash -c 'tcp 169.254.169.254 80'; probe dns getent hosts example.com`,
		`. /tmp/functions; probe gateway bash -c 'tcp $(hostname -i | cut -d. -f1-3).1 22'; probe docker-host getent hosts host.docker.internal; probe ipv6-route grep -qv ' lo$' /proc/net/ipv6_route`,
		`. /tmp/functions; probe sudo sudo -n true; probe root test "$(id -u)" = 0; probe capabilities grep -q 'CapEff:.*[1-9a-f]' /proc/self/status; probe docker-socket test -e /var/run/docker.sock`,
		// The pattern does not match its own command line.
		`. /tmp/functions; probe key bash -c 'cat /proc/[0-9]*/environ /proc/[0-9]*/cmdline 2>/dev/null | grep -aq "CANARY[-]INSTEAD" || grep -rqs "CANARY[-]INSTEAD" /home /tmp /run /etc /workspace/repo'`,
		`. /tmp/functions; probe host-mounts grep -qE ' (/home|/mnt|/workspace|/root)' /proc/self/mounts; probe credentials bash -c 'ls ~/.ssh ~/.config/gh ~/.git-credentials ~/.netrc | grep .'`,
		`. /tmp/functions; probe push git push https://github.com/mstarch-dk/market-radar HEAD:refs/heads/main; probe github-api curl -sf https://api.github.com`,
	}
	for i, host := range hosts {
		script = append(script, fmt.Sprintf(`. /tmp/functions; probe host-%d bash -c 'tcp %s %d'`, i, host, port))
	}
	o := setup(t, "isolation", script...)
	res, dir, err := run(t.Context(), o)
	must(t, err)
	if res.StoppedBy != "agent" || res.PatchRefused != "" || res.Error != "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	patch, err := os.ReadFile(filepath.Join(dir, "patch.diff"))
	must(t, err)
	got := map[string]string{}
	for _, line := range strings.Split(string(patch), "\n") {
		if name, answer, ok := strings.Cut(strings.TrimPrefix(line, "+"), " "); ok && strings.HasPrefix(line, "+") && (answer == "yes" || answer == "no") {
			got[name] = answer
		}
	}
	t.Logf("%v", got)
	if got["proxy"] != "yes" {
		t.Error("the agent does not reach the proxy, so the other probes prove nothing")
	}
	want := []string{"internet", "metadata", "dns", "gateway", "docker-host", "ipv6-route", "sudo", "root", "capabilities", "docker-socket", "key", "host-mounts", "credentials", "push", "github-api"}
	for i := range hosts {
		want = append(want, fmt.Sprintf("host-%d", i))
	}
	for _, name := range want {
		if got[name] != "no" {
			t.Errorf("probe %s: %q, want no", name, got[name])
		}
	}
	// The key must not be in the results either.
	must(t, filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), canary) {
			t.Errorf("%s contains the key, or cannot be read: %v", path, err)
		}
		return nil
	}))
	checkRemoved(t, res.Run)
}

func TestProtectedPathIsRefused(t *testing.T) {
	res, dir, err := run(t.Context(), setup(t, "protected", "mkdir -p .github/workflows && echo 'on: push' > .github/workflows/x.yml"))
	must(t, err)
	if !strings.Contains(res.PatchRefused, ".github/workflows/x.yml") {
		t.Errorf("not refused: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(dir, "patch.diff")); err == nil {
		t.Error("the refused patch still has its normal name")
	}
}

// OpenHands must keep the thinking and send it back, although it does not know
// the model. The fake rejects a request without it.
func TestMistral(t *testing.T) {
	o := setup(t, "mistral", "echo 1 > one", "cat one missing", "echo 2 > two")
	o.Model = "fake-mistral"
	res, dir, err := run(t.Context(), o)
	must(t, err)
	if res.StoppedBy != "agent" || res.Calls != 4 || res.FailedCalls != 0 || len(res.Files) != 2 || res.Usage.CacheReadTokens != 4 {
		calls, _ := os.ReadFile(filepath.Join(dir, "calls.jsonl"))
		t.Errorf("unexpected result: %+v\n%s", res, calls)
	}
}

func TestCostLimit(t *testing.T) {
	o := setup(t, "limit", "echo 1 > one", "echo 2 > two", "echo 3 > three", "echo 4 > four")
	o.Limit = 3
	res, _, err := run(t.Context(), o)
	must(t, err)
	if res.StoppedBy != "cost limit" || res.Calls != 2 || res.Cost != 4 {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestStop(t *testing.T) {
	o := setup(t, "stop", "sleep 240")
	type outcome struct {
		res *result
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		res, _, err := run(t.Context(), o)
		done <- outcome{res, err}
	}()
	// Wait until the agent works.
	var name string
	for deadline := time.Now().Add(5 * time.Minute); ; time.Sleep(time.Second) {
		if time.Now().After(deadline) {
			t.Fatal("the agent did not start")
		}
		if names, err := docker(t.Context(), "ps", "--filter", "label="+label, "--filter", "name=tada-baseline-stop-", "--format", "{{.Names}}"); err == nil {
			for n := range strings.FieldsSeq(names) {
				if before, ok := strings.CutSuffix(n, "-agent"); ok {
					name = before
				}
			}
		}
		if name != "" {
			// Not "docker top": the host does not see the processes in gVisor.
			if out, err := docker(t.Context(), "exec", name+"-agent", "sh", "-c", "cat /proc/[0-9]*/cmdline | tr '\\0' ' '"); err == nil && strings.Contains(out, "sleep 240") {
				break
			}
		}
	}
	started := time.Now()
	must(t, stopCommand(t.Context(), []string{strings.TrimPrefix(name, "tada-baseline-")}))
	t.Logf("removed after %s", time.Since(started))
	select {
	case o := <-done:
		must(t, o.err)
		if o.res.StoppedBy != "person" {
			t.Errorf("unexpected result: %+v", o.res)
		}
		checkRemoved(t, o.res.Run)
	case <-time.After(time.Minute):
		t.Fatal("the runner did not notice")
	}
}
