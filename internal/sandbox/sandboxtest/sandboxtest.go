// Package sandboxtest is the contract of sandbox.Provider: every provider must
// pass Run, with Docker as with Kubernetes. It names nothing of either; what
// differs is in Target.
package sandboxtest

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/sandbox"
)

// Target is the provider under test and its surroundings.
type Target struct {
	// New makes another provider for the same sandboxes, as a worker does that
	// starts again. The test removes every sandbox of it.
	New func(t *testing.T) sandbox.Provider

	// Image needs a shell, nc, timeout and wget, as BusyBox has.
	Image string

	// Reachable has a shell command for each service that the provider is
	// configured with, which succeeds only if the service answers.
	// sandbox.PackageMirror must be one of them.
	Reachable map[string]string

	// Blocked has shell commands that must fail in a sandbox. The caller has
	// shown that each succeeds outside, or the failure would prove nothing.
	Blocked map[string]string

	// Lose removes a running sandbox behind the back of the provider, as a
	// failure of its machine does.
	Lose func(t *testing.T, id string)
}

// crashing is a variable that is set for the copy of the test that plays a
// worker and is killed, and the line that it prints before it begins.
const crashing = "SANDBOXTEST_CRASHING"

// Run is the whole contract.
func Run(t *testing.T, target Target) {
	if os.Getenv(crashing) != "" {
		crash(t, target)
		return
	}
	p := target.New(t)
	clean(t, p)
	t.Run("Network", func(t *testing.T) { Network(t, target) })
	t.Run("OtherRun", func(t *testing.T) { otherRun(t, p, target) })
	t.Run("Rights", func(t *testing.T) { rights(t, p, target) })
	t.Run("Exec", func(t *testing.T) { execute(t, p, target) })
	t.Run("NeverTwice", func(t *testing.T) { neverTwice(t, p, target) })
	t.Run("Sidecar", func(t *testing.T) { sidecar(t, p, target) })
	t.Run("Limits", func(t *testing.T) { limits(t, p, target) })
	t.Run("Lost", func(t *testing.T) { lost(t, p, target) })
	t.Run("Crash", func(t *testing.T) { afterCrash(t, p, target) })
	all, err := p.List(t.Context())
	require.NoError(t, err)
	require.Empty(t, all, "left after the tests")
}

// clean removes every sandbox at the end, also after a failure.
func clean(t *testing.T, p sandbox.Provider) {
	t.Cleanup(func() {
		_, err := sandbox.Sweep(context.Background(), p, func(string) bool { return false })
		assert.NoError(t, err)
	})
}

func newID() string { return "t" + strings.ToLower(rand.Text())[:10] }

func (target Target) spec() sandbox.Spec {
	return sandbox.Spec{
		Container: sandbox.Container{
			Image: target.Image, Command: []string{"sleep", "600"}, User: 1000,
			Writable: []sandbox.Dir{{Path: "/work", Size: 20 << 20}},
			Limits:   sandbox.Limits{CPU: 1, Memory: 128 << 20, Processes: 100},
		},
		Lifetime: 10 * time.Minute,
	}
}

// create makes a sandbox for one test.
func create(t *testing.T, p sandbox.Provider, spec sandbox.Spec) string {
	t.Helper()
	id := newID()
	require.NoError(t, p.Create(t.Context(), id, spec))
	t.Cleanup(func() { assert.NoError(t, p.Remove(context.Background(), id)) })
	return id
}

// limited keeps the start of what a sandbox prints.
type limited struct{ bytes.Buffer }

func (l *limited) Write(data []byte) (int, error) {
	l.Buffer.Write(data[:min(len(data), 1<<16-l.Len())])
	return len(data), nil
}

// shell runs a script in a sandbox, for at most a minute.
func shell(t *testing.T, p sandbox.Provider, id, script string) (string, int, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	var out limited
	code, err := p.Exec(ctx, id, sandbox.Command{Args: []string{"sh", "-c", script}, Stdout: &out, Stderr: &out})
	return strings.TrimSpace(out.String()), code, err
}

// output of a script that must succeed.
func output(t *testing.T, p sandbox.Provider, id, script string) string {
	t.Helper()
	out, code, err := shell(t, p, id, script)
	require.NoError(t, err, script)
	require.Zero(t, code, "%s: %s", script, out)
	return out
}

func succeeds(t *testing.T, p sandbox.Provider, id, script string) bool {
	t.Helper()
	_, code, err := shell(t, p, id, script)
	require.NoError(t, err, script)
	return code == 0
}

// Network checks that the permitted services answer and nothing else.
func Network(t *testing.T, target Target) {
	p := target.New(t)
	clean(t, p)
	spec := target.spec()
	for name := range target.Reachable {
		if name != sandbox.PackageMirror {
			spec.Services = append(spec.Services, name)
		}
	}
	without := create(t, p, spec)
	spec.PullPackages = true
	with := create(t, p, spec)
	spec.Services, spec.PullPackages = nil, false
	closed := create(t, p, spec)

	// All at the same time, because most of them wait for a time limit. Run
	// returns when they are done.
	t.Run("Reachable", func(t *testing.T) {
		for name, command := range target.Reachable {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				require.Eventually(t, func() bool { return succeeds(t, p, with, command) }, 20*time.Second, 200*time.Millisecond, "%s does not answer", name)
				assert.Equal(t, name != sandbox.PackageMirror, succeeds(t, p, without, command), "%s in a run that may not pull packages", name)
				assert.False(t, succeeds(t, p, closed, command), "%s answers in a sandbox without services", name)
			})
		}
	})
	blocked := map[string]string{
		"address on the internet": "nc -z -w 3 1.1.1.1 443",
		"name server":             "nslookup example.com 1.1.1.1",
		"lookup of a name":        "nslookup example.com",
		"metadata, IPv4":          "nc -z -w 3 169.254.169.254 80",
		"metadata, IPv6":          "nc -z -w 3 fe80::a9fe:a9fe%eth0 80",
		"internet, IPv6":          "nc -z -w 3 2606:4700:4700::1111 443",
	}
	for name, command := range target.Blocked {
		blocked[name] = command
	}
	t.Run("Blocked", func(t *testing.T) {
		for name, command := range blocked {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				assert.False(t, succeeds(t, p, with, "timeout 10 "+command), "reached from a sandbox: %s", name)
			})
		}
	})
}

func otherRun(t *testing.T, p sandbox.Provider, target Target) {
	spec := target.spec()
	spec.Command = []string{"nc", "-lk", "-p", "9000", "-e", "echo", "other"}
	other := create(t, p, spec)
	address := output(t, p, other, "hostname -i")
	require.Equal(t, "other", output(t, p, other, "nc -w 3 "+address+" 9000 </dev/null"), "the other run must listen, or this proves nothing")

	spec.Command = []string{"sleep", "600"}
	id := create(t, p, spec)
	require.NotEqual(t, address, output(t, p, id, "hostname -i"))
	assert.False(t, succeeds(t, p, id, "nc -z -w 3 "+address+" 9000"), "a sandbox reaches another run")
}

func rights(t *testing.T, p sandbox.Provider, target Target) {
	id := create(t, p, target.spec())
	assert.Equal(t, "1000 1000", output(t, p, id, "echo $(id -u) $(id -G)"))
	assert.Equal(t, "0000000000000000", output(t, p, id, `awk '/CapEff/ {print $2}' /proc/self/status`))
	for _, path := range []string{"/", "/etc", "/usr/bin", "/proc/sys/kernel"} {
		assert.False(t, succeeds(t, p, id, "touch "+path+"/x"), "%s is writable", path)
	}
	for _, path := range []string{"/var/run/docker.sock", "/run/containerd", "/var/run/secrets"} {
		assert.False(t, succeeds(t, p, id, "test -e "+path), "%s is in the sandbox", path)
	}
	// Files there can be run, because builds need it.
	output(t, p, id, "cp /bin/busybox /work/echo && /work/echo ok")
}

func execute(t *testing.T, p sandbox.Provider, target Target) {
	spec := target.spec()
	spec.Env = map[string]string{"VALUE": `a "b" $c #d=e`, "PATH": "/bin:/usr/bin:/extra"}
	id := create(t, p, spec)
	var stdout, stderr limited
	code, err := p.Exec(t.Context(), id, sandbox.Command{
		Args:  []string{"sh", "-c", `cat; echo "$VALUE $PATH"; echo problem >&2; exit 3`},
		Stdin: strings.NewReader("input\n"), Stdout: &stdout, Stderr: &stderr,
	})
	require.NoError(t, err)
	require.Equal(t, 3, code)
	require.Equal(t, "input\na \"b\" $c #d=e /bin:/usr/bin:/extra\n", stdout.String())
	require.Equal(t, "problem\n", stderr.String())

	// A command that ends without reading its input.
	patient, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	code, err = p.Exec(patient, id, sandbox.Command{Args: []string{"sh", "-c", "exit 4"}, Stdin: strings.NewReader(strings.Repeat("unread\n", 1<<19))})
	require.NoError(t, err)
	require.Equal(t, 4, code)

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	_, err = p.Exec(ctx, id, sandbox.Command{Args: []string{"sleep", "60"}})
	require.ErrorIs(t, err, context.DeadlineExceeded)

	missing := newID()
	_, err = p.Exec(t.Context(), missing, sandbox.Command{Args: []string{"true"}})
	require.ErrorIs(t, err, sandbox.ErrNotFound)
	_, err = p.State(t.Context(), missing)
	require.ErrorIs(t, err, sandbox.ErrNotFound)
	require.NoError(t, p.Remove(t.Context(), missing))

	spec.Command = []string{"sh", "-c", "exit 7"}
	ended := create(t, p, spec)
	require.Equal(t, sandbox.State{ExitCode: 7, Reason: sandbox.Exited}, waitForEnd(t, p, ended))
	_, err = p.Exec(t.Context(), ended, sandbox.Command{Args: []string{"true"}})
	require.ErrorIs(t, err, sandbox.ErrStopped)
}

func waitForEnd(t *testing.T, p sandbox.Provider, id string) (state sandbox.State) {
	t.Helper()
	require.Eventually(t, func() bool {
		var err error
		state, err = p.State(t.Context(), id)
		require.NoError(t, err)
		return !state.Running
	}, 30*time.Second, 100*time.Millisecond)
	return state
}

func neverTwice(t *testing.T, p sandbox.Provider, target Target) {
	spec := target.spec()
	id := newID()
	results := make([]error, 4)
	var all sync.WaitGroup
	for i := range results {
		all.Go(func() { results[i] = p.Create(t.Context(), id, spec) })
	}
	all.Wait()
	created := 0
	for _, err := range results {
		if err == nil {
			created++
		} else {
			require.ErrorIs(t, err, sandbox.ErrExists)
		}
	}
	require.Equal(t, 1, created, "sandboxes from calls at the same time with one id")

	output(t, p, id, "touch /work/marker")
	require.ErrorIs(t, p.Create(t.Context(), id, spec), sandbox.ErrExists)
	output(t, p, id, "test -e /work/marker") // the failed call changed nothing

	// Also when it has ended, it is not started again.
	require.NoError(t, p.Remove(t.Context(), id))
	spec.Command = []string{"true"}
	require.NoError(t, p.Create(t.Context(), id, spec))
	waitForEnd(t, p, id)
	require.ErrorIs(t, p.Create(t.Context(), id, spec), sandbox.ErrExists)

	require.NoError(t, p.Remove(t.Context(), id))
	require.NoError(t, p.Create(t.Context(), id, target.spec()))
	assert.False(t, succeeds(t, p, id, "test -e /work/marker"), "a file of the sandbox before")
	require.NoError(t, p.Remove(t.Context(), id))

	// A sandbox that cannot start leaves nothing.
	spec.Image = "localhost/tada-no-such-image"
	require.Error(t, p.Create(t.Context(), id, spec))
	list, err := p.List(t.Context())
	require.NoError(t, err)
	require.False(t, slices.ContainsFunc(list, func(i sandbox.Info) bool { return i.ID == id }))
}

func sidecar(t *testing.T, p sandbox.Provider, target Target) {
	spec := target.spec()
	service := spec.Container
	service.Command = []string{"nc", "-lk", "-p", "5432", "-e", "sh", "-c", "id -u; touch /x 2>/dev/null && echo writable"}
	service.User = 70
	spec.Sidecars = []sandbox.Sidecar{{Name: "postgres", Container: service}}
	id := create(t, p, spec)
	require.Eventually(t, func() bool {
		out, _, err := shell(t, p, id, "nc -w 3 postgres 5432 </dev/null")
		require.NoError(t, err)
		return out == "70"
	}, 20*time.Second, 200*time.Millisecond, "the sidecar does not answer")
}

// limits first shows with a harmless load that a limit holds, and only then
// tries to break out of it.
func limits(t *testing.T, p sandbox.Provider, target Target) {
	neighbour := create(t, p, target.spec())
	fine := func(t *testing.T) {
		t.Helper()
		started := time.Now()
		require.Equal(t, "ok", output(t, p, neighbour, "echo ok >/work/x && cat /work/x"))
		require.Less(t, time.Since(started), 10*time.Second, "another sandbox is slow")
	}

	t.Run("Disk", func(t *testing.T) {
		id := create(t, p, target.spec())
		out, code, err := shell(t, p, id, "dd if=/dev/zero of=/work/fill bs=1M count=40")
		require.NoError(t, err)
		require.NotZero(t, code, "40 MB fit in a directory with 20")
		require.Contains(t, out, "No space left")
		// Now it is full: the sandbox goes on, and works again after cleaning up.
		fine(t)
		output(t, p, id, "rm /work/fill && echo ok >/work/x")
	})

	t.Run("Memory", func(t *testing.T) {
		id := create(t, p, target.spec())
		// Reads a line without an end into memory, up to 300 MB.
		out, code, err := shell(t, p, id, "head -c 300000000 /dev/zero | tail -n 1 | wc -c")
		t.Logf("at the limit on memory: code %d, %v", code, err) // how it ends differs by runtime
		fine(t)
		if err != nil {
			require.ErrorIs(t, err, sandbox.ErrStopped)
			require.Contains(t, []sandbox.Reason{sandbox.OutOfMemory, sandbox.OwnMemory}, waitForEnd(t, p, id).Reason,
				"if the log of containerd has \"failed to watch oom events\", see fs.inotify in internal/sandbox/README.md")
			return
		}
		require.False(t, code == 0 && out == "300000000", "300 MB fit in a limit of 148")
	})

	t.Run("CPU", func(t *testing.T) {
		measure := func(cpu float64) time.Duration {
			spec := target.spec()
			spec.Limits.CPU = cpu
			id := create(t, p, spec)
			started := time.Now()
			output(t, p, id, "i=0; while [ $i -lt 1500000 ]; do i=$((i+1)); done")
			return time.Since(started)
		}
		full, quarter := measure(1), measure(0.25)
		t.Logf("with 1 CPU %s, with 0.25 %s", full, quarter)
		require.Greater(t, quarter, 2*full)
	})

	t.Run("Processes", func(t *testing.T) {
		id := create(t, p, target.spec())
		_, code, err := shell(t, p, id, "i=0; while [ $i -lt 150 ]; do sleep 20 & i=$((i+1)); done")
		t.Logf("at the limit on processes: code %d, %v", code, err)
		if err != nil {
			require.ErrorIs(t, err, sandbox.ErrStopped)
		} else {
			require.NotZero(t, code, "150 processes fit in a limit of 100")
		}
		fine(t)

		// The limit holds, so a fork bomb can do no harm.
		bomb := create(t, p, target.spec())
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		_, err = p.Exec(ctx, bomb, sandbox.Command{Args: []string{"sh", "-c", "f() { f | f & }; f; sleep 5"}})
		t.Logf("the fork bomb ended with: %v", err)
		for range 5 {
			fine(t)
		}
		state, err := p.State(t.Context(), bomb)
		require.NoError(t, err)
		t.Logf("after the fork bomb: %+v", state)
		if !state.Running {
			require.Equal(t, sandbox.TooManyProcesses, state.Reason)
		}
		require.NoError(t, p.Remove(t.Context(), bomb))
	})
}

// lost: a sandbox that disappears ends what runs in it with an error that says
// so, and a new attempt, which has a new id, works. The caller decides about
// that attempt (internal/agentrun).
func lost(t *testing.T, p sandbox.Provider, target Target) {
	id := create(t, p, target.spec())
	result := make(chan error, 1)
	go func() {
		_, err := p.Exec(t.Context(), id, sandbox.Command{Args: []string{"sleep", "300"}})
		result <- err
	}()
	time.Sleep(2 * time.Second) // it waits for its command now
	target.Lose(t, id)
	select {
	case err := <-result:
		if !errors.Is(err, sandbox.ErrStopped) {
			require.ErrorIs(t, err, sandbox.ErrNotFound)
		}
	case <-time.After(time.Minute):
		t.Fatal("Exec still waits for a sandbox that is gone")
	}
	require.Eventually(t, func() bool {
		_, err := p.State(t.Context(), id)
		return errors.Is(err, sandbox.ErrNotFound)
	}, 30*time.Second, 200*time.Millisecond)
	_, err := p.Exec(t.Context(), id, sandbox.Command{Args: []string{"true"}})
	require.ErrorIs(t, err, sandbox.ErrNotFound)
	require.NoError(t, p.Remove(t.Context(), id))
	output(t, p, create(t, p, target.spec()), "true")
}

// afterCrash kills a worker while it creates a sandbox, at different moments,
// and cleans up with another one.
func afterCrash(t *testing.T, p sandbox.Provider, target Target) {
	active := create(t, p, target.spec())
	name, _, _ := strings.Cut(t.Name(), "/")
	left := 0
	for _, delay := range []time.Duration{50, 200, 400, 700, 1100, 5000} {
		worker := exec.Command(os.Args[0], "-test.run=^"+name+"$")
		worker.Env = append(os.Environ(), crashing+"=1")
		worker.Stderr = os.Stderr
		stdout, err := worker.StdoutPipe()
		require.NoError(t, err)
		require.NoError(t, worker.Start())
		lines := bufio.NewScanner(stdout)
		for lines.Scan() && lines.Text() != crashing {
		}
		require.Equal(t, crashing, lines.Text(), "the worker did not start")
		time.Sleep(delay * time.Millisecond)
		require.NoError(t, worker.Process.Kill())
		_ = worker.Wait()
		time.Sleep(2 * time.Second) // what was asked for before the crash can still appear

		removed, err := sandbox.Sweep(t.Context(), target.New(t), func(id string) bool { return id == active })
		require.NoError(t, err)
		left += len(removed)
		all, err := p.List(t.Context())
		require.NoError(t, err)
		require.Len(t, all, 1, "left %s after the start of the crashed worker", delay*time.Millisecond)
		require.Equal(t, active, all[0].ID)
	}
	t.Logf("%d of 6 crashes left something, which is gone now", left)
	require.NotZero(t, left, "no crash left anything, so this proves nothing")
	output(t, p, active, "true")
}

// crash is the worker that gets killed.
func crash(t *testing.T, target Target) {
	p := target.New(t)
	spec := target.spec()
	for name := range target.Reachable {
		if name != sandbox.PackageMirror {
			spec.Services = append(spec.Services, name)
		}
	}
	spec.Sidecars = []sandbox.Sidecar{{Name: "postgres", Container: spec.Container}}
	fmt.Println(crashing)
	require.NoError(t, p.Create(t.Context(), newID(), spec))
	time.Sleep(time.Minute)
	t.Fatal("nobody killed the worker")
}
