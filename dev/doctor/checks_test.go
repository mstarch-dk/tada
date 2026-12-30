package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

const wsl2 = "6.6.87.2-microsoft-standard-WSL2\n"

// machine describes a fake system; healthy() is one that passes every check.
type machine struct {
	osRelease string
	outputs   map[string]string // by command name, or "docker <subcommand>"
	busy      map[int]error
	disk      map[string]uint64
	timer     string
}

func healthy() machine {
	return machine{
		osRelease: "6.12.0-generic\n",
		outputs: map[string]string{
			"docker info":    dockerInfoOutput(16*gb, 8),
			"docker compose": "5.6.1\n",
			"docker ps":      "",
			"kubectl":        "Client Version: v1.36.4\nKustomize Version: v5.8.1\n",
			"kind":           "kind v0.30.0 go1.24.6 linux/amd64\n",
			"helm":           "v3.19.0+g3d8990f\n",
		},
		disk: map[string]uint64{"/var/lib/docker": 500 * gb, "/mnt/c": 300 * gb},
	}
}

func dockerInfoOutput(memory uint64, cpus int) string {
	return fmt.Sprintf("29.9.2|%d|%d|/var/lib/docker\n", memory, cpus)
}

func (m machine) system() system {
	return system{
		osRelease: m.osRelease,
		run: func(name string, args ...string) (string, error) {
			if name == "docker" {
				name += " " + args[0]
			}
			out, found := m.outputs[name]
			if !found {
				return "", fmt.Errorf("%s is not installed (%w)", name, exec.ErrNotFound)
			}
			return out, nil
		},
		bind: func(p int) error { return m.busy[p] },
		diskFree: func(path string) (uint64, error) {
			free, found := m.disk[path]
			if !found {
				return 0, syscall.ENOENT
			}
			return free, nil
		},
		timer: func() string { return m.timer },
	}
}

func TestDiagnose(t *testing.T) {
	inUse := &os.SyscallError{Syscall: "bind", Err: syscall.EADDRINUSE}
	tests := []struct {
		name   string
		change func(*machine)
		passes bool
		want   []string // in the report
		absent []string
	}{
		{"healthy", func(*machine) {}, true, []string{"0 failed, 0 warnings"}, []string{"WSL2", ".wslconfig"}},
		{"docker down", func(m *machine) { delete(m.outputs, "docker info") }, false,
			[]string{"FAIL  Docker daemon", "start Docker", "unknown while Docker is unreachable"}, nil},
		{"docker info without server", func(m *machine) { m.outputs["docker info"] = "|0|0|\n" }, false,
			[]string{"FAIL  Docker daemon"}, nil},
		{"compose v1", func(m *machine) { m.outputs["docker compose"] = "1.29.2\n" }, false,
			[]string{"FAIL  Docker Compose", "1.29 is too old"}, nil},
		{"compose without post_start", func(m *machine) { m.outputs["docker compose"] = "2.29.7\n" }, false,
			[]string{"FAIL  Docker Compose", "2.29 is too old"}, nil},
		{"compose missing", func(m *machine) { delete(m.outputs, "docker compose") }, false,
			[]string{"FAIL  Docker Compose"}, nil},
		{"kind missing", func(m *machine) { delete(m.outputs, "kind") }, true,
			[]string{"ok    kind", "make uses its own copy", "0 failed, 0 warnings"}, nil},
		{"kubectl too old", func(m *machine) { m.outputs["kubectl"] = "Client Version: v1.30.2\n" }, true,
			[]string{"WARN  kubectl", "1.30 is too old", "kind profile"}, nil},
		{"helm too old", func(m *machine) { m.outputs["helm"] = "v3.2.1+gfe51cd1\n" }, true,
			[]string{"WARN  helm", "3.2 is too old"}, nil},
		{"memory below core", func(m *machine) { m.outputs["docker info"] = dockerInfoOutput(7*gb, 8) }, false,
			[]string{"FAIL  memory for Docker", "core profile needs 8 GB"}, []string{".wslconfig"}},
		{"memory for core only", func(m *machine) { m.outputs["docker info"] = dockerInfoOutput(10*gb, 8) }, true,
			[]string{"WARN  memory for Docker", "obs and kind profiles need 12 GB"}, nil},
		{"low memory on WSL2", func(m *machine) {
			m.osRelease = wsl2
			m.outputs["docker info"] = dockerInfoOutput(10*gb, 8)
		}, true, []string{"Environment: WSL2", ".wslconfig", "memory=16GB", "processors=8"}, nil},
		{"low CPUs on WSL2", func(m *machine) {
			m.osRelease = wsl2
			m.outputs["docker info"] = dockerInfoOutput(16*gb, 1)
		}, false, []string{"FAIL  CPUs for Docker", ".wslconfig", "processors=8"}, nil},
		{"enough on WSL2", func(m *machine) { m.osRelease = wsl2 }, true,
			[]string{"Environment: WSL2", "free disk on Windows"}, []string{".wslconfig"}},
		{"Windows drive full", func(m *machine) {
			m.osRelease = wsl2
			m.disk["/mnt/c"] = 5 * gb
		}, false, []string{"FAIL  free disk on Windows"}, nil},
		{"no clean-up on WSL2", func(m *machine) { m.osRelease, m.timer = wsl2, "not installed or stopped" }, true,
			[]string{"WARN  disk clean-up", "make disk-timer"}, nil},
		{"no clean-up elsewhere", func(m *machine) { m.timer = "not installed or stopped" }, true, nil, []string{"disk clean-up"}},
		{"docker root not visible", func(m *machine) { m.disk = map[string]uint64{".": 30 * gb} }, true,
			[]string{"WARN  free disk", "30 GB (.)"}, nil},
		{"core port in use", func(m *machine) { m.busy = map[int]error{5432: inUse} }, false,
			[]string{"FAIL  port 5432", "Postgres (core profile)", "sport = :5432"}, nil},
		{"obs port in use", func(m *machine) { m.busy = map[int]error{9090: inUse} }, true,
			[]string{"WARN  port 9090", "Prometheus (obs profile)"}, nil},
		{"own containers hold ports", func(m *machine) {
			m.busy = map[int]error{5432: inUse, 9000: inUse, 9001: inUse}
			m.outputs["docker ps"] = "127.0.0.1:5432->5432/tcp\n127.0.0.1:9000-9001->9000-9001/tcp\n"
		}, true, []string{"all 30 available"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := healthy()
			tt.change(&m)
			s := m.system()
			results, advice := diagnose(s)
			var b strings.Builder
			if passes := report(&b, s, results, advice); passes != tt.passes {
				t.Errorf("passes = %v, want %v", passes, tt.passes)
			}
			for _, want := range tt.want {
				if !strings.Contains(b.String(), want) {
					t.Errorf("report does not contain %q", want)
				}
			}
			for _, absent := range tt.absent {
				if strings.Contains(b.String(), absent) {
					t.Errorf("report contains %q", absent)
				}
			}
			if t.Failed() {
				t.Log("\n" + b.String())
			}
		})
	}
}

func TestMemoryLimits(t *testing.T) {
	const gib = 1 << 30
	tests := []struct {
		bytes uint64
		want  level
	}{
		{coreMemory - 1, fail},
		{coreMemory, warn},
		{77 * gib / 10, warn}, // about what a WSL2 VM with memory=8GB reports
		{fullMemory - 1, warn},
		{fullMemory, ok},
		{117 * gib / 10, ok}, // memory=12GB
	}
	for _, tt := range tests {
		if got := checkMemory(tt.bytes).level; got != tt.want {
			t.Errorf("checkMemory(%d) = %v, want %v", tt.bytes, got, tt.want)
		}
	}
}

func TestIsWSL2(t *testing.T) {
	for release, want := range map[string]bool{
		wsl2:                    true,
		"4.4.0-19041-Microsoft": false, // WSL1
		"6.12.0-generic":        false,
		"":                      false,
	} {
		if got := (system{osRelease: release}).isWSL2(); got != want {
			t.Errorf("isWSL2(%q) = %v, want %v", release, got, want)
		}
	}
}

// Keeps the port table complete as services are added to the compose stack.
func TestComposePortsAreListed(t *testing.T) {
	compose, err := os.ReadFile("../compose/compose.yaml")
	if err != nil {
		t.Fatal(err)
	}
	listed := map[int]bool{}
	for _, p := range ports {
		if listed[p.number] {
			t.Errorf("port %d is listed twice", p.number)
		}
		listed[p.number] = true
	}
	published := regexp.MustCompile(`(?m)^\s*- "?(?:[\d.]+:)?(\d+):\d+"?\s*(?:#.*)?$`).FindAllStringSubmatch(string(compose), -1)
	if len(published) == 0 {
		t.Fatal("found no published ports in compose.yaml")
	}
	for _, m := range published {
		if n, _ := strconv.Atoi(m[1]); !listed[n] {
			t.Errorf("compose.yaml publishes port %d, which is missing from ports.go", n)
		}
	}
}
