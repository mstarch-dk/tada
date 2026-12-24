package pilot_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/environment"
)

// fake puts a command in front of the others.
func fake(t *testing.T, name, script string) {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/bash\n"+script), 0o700)) //nolint:gosec // a test
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

// TestMemoryLog: the first line is from a real kernel (6.6), and the second is
// what the same function of the kernel (mem_cgroup_print_oom_context) writes when
// the whole server has no memory left. The third is a limit above the container.
func TestMemoryLog(t *testing.T) {
	a, b, c := strings.Repeat("a1", 32), strings.Repeat("b2", 32), strings.Repeat("c3", 32)
	scope := func(id string) string { return "/system.slice/docker-" + id + ".scope" }
	file := filepath.Join(t.TempDir(), "memory-log")
	fake(t, "journalctl", `cat <<'END'
oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=docker-`+a+`.scope,mems_allowed=0,oom_memcg=`+scope(a)+`,task_memcg=`+scope(a)+`,task=page.test,pid=1475006,uid=10001
Memory cgroup out of memory: Killed process 1475006 (page.test) total-vm:1kB
oom-kill:constraint=CONSTRAINT_NONE,nodemask=(null),cpuset=docker-`+b+`.scope,mems_allowed=0,global_oom,task_memcg=`+scope(b)+`,task=exe,pid=7,uid=10001
oom-kill:constraint=CONSTRAINT_MEMCG,nodemask=(null),cpuset=/,mems_allowed=0,oom_memcg=/system.slice,task_memcg=`+scope(c)+`,task=exe,pid=8,uid=10001
oom-kill:constraint=CONSTRAINT_NONE,nodemask=(null),cpuset=/,mems_allowed=0,global_oom,task_memcg=/system.slice/ssh.service,task=sshd,pid=9,uid=0
END
`)
	out, err := exec.CommandContext(t.Context(), "sandbox/memory-log.sh", file).CombinedOutput()
	require.NoError(t, err, string(out))
	require.Equal(t, "own "+a+"\nserver "+b+"\nserver "+c+"\n", read(t, file))
}

// TestTwoSandboxesFit: two agents on market-radar fit on the sandbox server at
// the same time (ADR-0026), also with the forwarders of their sandboxes. A
// server with 16 GB has a little less for its system, and tada keeps 1 GiB.
func TestTwoSandboxesFit(t *testing.T) {
	const gib = 1 << 30
	spec, err := environment.Load("market-radar")
	require.NoError(t, err)
	// /tmp and the home directory of an agent (internal/agentrun) and the forwarder.
	one := (spec.Limits.MemoryMB+spec.Limits.DiskMB+128)<<20 + 2*gib
	require.LessOrEqual(t, 2*one, int64(15*gib-gib))
}
