//go:build linux

// Command sandbox-launcher does in a pod what a pod spec cannot say: the limit
// on processes, the owner of a writable directory, and the refusal of a pod
// that does not isolate as promised. The Kubernetes provider (internal/sandbox/
// kubernetes) puts it into every sandbox, where it runs before the command of
// the sandbox and with no more rights than that.
//
//	sandbox-launcher prepare [-gvisor] [-install <file>] <directory>=<bytes>...
//	sandbox-launcher run   [-gvisor] -processes <n> -file-size <bytes> -mounts <path>,... -- <command>...
//	sandbox-launcher adopt [-gvisor] -processes <n> -file-size <bytes> -mounts <path>,...
//	sandbox-launcher exec [-drain] -processes <n> -file-size <bytes> -- <command>...
//	sandbox-launcher alive
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// refused is the exit code when the launcher does not start the command.
const refused = 125

// messages is where Kubernetes looks for the reason why a container ended.
const messages = "/dev/termination-log"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: sandbox-launcher prepare|run|adopt|exec|alive")
		os.Exit(2)
	}
	mode := os.Args[1]
	flags := flag.NewFlagSet(mode, flag.ExitOnError)
	gvisor := flags.Bool("gvisor", false, "refuse every other kernel, and accept the /tmp of gVisor")
	install := flags.String("install", "", "copy this program to a file")
	var l limits
	flags.Uint64Var(&l.processes, "processes", 0, "limit for the user of the container")
	flags.Uint64Var(&l.fileSize, "file-size", 0, "limit for one file, in bytes")
	drainInput := flags.Bool("drain", false, "read the input to its end, also when the command does not")
	mounts := flags.String("mounts", "", "the mounts that may be there")
	_ = flags.Parse(os.Args[2:]) // it exits after an error

	switch mode {
	case "alive":
	case "prepare":
		fail(prepare(*gvisor, *install, flags.Args()))
	case "run":
		fail(checkMounts(*mounts, *gvisor))
		fail(l.start(flags.Args()))
	case "adopt":
		fail(ready())
		fail(checkMounts(*mounts, *gvisor))
		fail(l.adopt())
	case "exec":
		if *drainInput {
			code, err := drain(os.Args[2:])
			fail(err)
			os.Exit(code)
		}
		fail(l.start(flags.Args()))
	default:
		fail(fmt.Errorf("unknown mode %q", mode))
	}
}

// fail ends the program if there is an error.
func fail(err error) {
	if err == nil {
		return
	}
	message := "tada: " + err.Error()
	if os.Args[1] != "exec" { // which says nothing about the container itself
		_ = os.WriteFile(messages, []byte(message), 0) // the file exists in a container
	}
	fmt.Fprintln(os.Stderr, message)
	code := refused
	// As a shell does it.
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, unix.ENOENT) {
		code = 127
	} else if errors.Is(err, unix.EACCES) {
		code = 126
	}
	os.Exit(code)
}

// prepare runs before all other containers of the pod, in the same kernel and
// user namespace.
func prepare(gvisor bool, install string, dirs []string) error {
	if gvisor {
		version, err := os.ReadFile("/proc/version")
		if err != nil {
			return err
		}
		if !strings.Contains(strings.ToLower(string(version)), "gvisor") {
			return errors.New("gVisor is required, but this is another kernel")
		}
	} else {
		// The limit on processes counts those of a user in the whole user
		// namespace. In that of the node, sandboxes would share it.
		users, err := os.ReadFile("/proc/self/uid_map")
		if err != nil {
			return err
		}
		if fields := strings.Fields(string(users)); len(fields) < 3 || fields[1] == "0" {
			return errors.New("the pod has no user namespace of its own")
		}
	}
	for _, dir := range dirs {
		path, size, _ := strings.Cut(dir, "=")
		limit, err := strconv.ParseUint(size, 10, 63)
		if err != nil {
			return fmt.Errorf("directory %q: %w", dir, err)
		}
		// Kubernetes accepts a limit also when the node does not apply it.
		var stat unix.Statfs_t
		if err := unix.Statfs(path, &stat); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		if got := stat.Blocks * uint64(stat.Bsize); got == 0 || got > limit+64<<10 { //nolint:gosec // a size is positive
			return fmt.Errorf("the limit on a writable directory is %d bytes and not %d", got, limit)
		}
		// Only the user of the container, as with Docker. Git, for example,
		// refuses a directory of somebody else.
		if err := os.Mkdir(filepath.Join(path, "dir"), 0o700); err != nil {
			return err
		}
	}
	if install == "" {
		return nil
	}
	self, err := os.Open("/proc/self/exe")
	if err != nil {
		return err
	}
	defer func() { _ = self.Close() }()
	target, err := os.OpenFile(install, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	_, err = io.Copy(target, self)
	return errors.Join(err, target.Close())
}

// checkMounts finds volumes that the image declares: directories on the disk
// of the node, writable and without a limit.
func checkMounts(allowed string, gvisor bool) error {
	info, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	dirs := strings.Split(allowed, ",")
	for i, dir := range dirs {
		// The kernel names the place itself: /run/x for /var/run/x.
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dirs[i] = real
		}
	}
	if unknown := unknownMounts(string(info), dirs, gvisor); len(unknown) > 0 {
		return fmt.Errorf("the image declares volumes; make them writable directories with a size: %s", strings.Join(unknown, " "))
	}
	return nil
}

// gVisorTmp is how gVisor shows the /tmp that it makes itself when the image
// has nothing there: a tmpfs in the memory of the sandbox, so its files count
// against the limit on memory of the pod. Every directory that comes from
// outside, also one in memory of the node, is 9p under gVisor.
const gVisorTmp = "/tmp rw - tmpfs none rw,mode=01777"

func unknownMounts(info string, allowed []string, gvisor bool) (unknown []string) {
	// What every container has. The user cannot write to the files in /etc.
	always := []string{"/", "/etc/hosts", "/etc/hostname", "/etc/resolv.conf", "/dev", "/proc", "/sys"}
	seen := map[string]bool{}
	for line := range strings.Lines(info) {
		fields := strings.Fields(line)
		if len(fields) < 5 || slices.Contains(always, fields[4]) ||
			strings.HasPrefix(fields[4], "/dev/") || strings.HasPrefix(fields[4], "/proc/") || strings.HasPrefix(fields[4], "/sys/") {
			continue
		}
		if gvisor && strings.Join(fields[4:], " ") == gVisorTmp && !seen["/tmp"] {
			seen["/tmp"] = true
			continue
		}
		// A second one at the same place is a volume that a link hid.
		if slices.Contains(allowed, fields[4]) && !seen[fields[4]] {
			seen[fields[4]] = true
			continue
		}
		unknown = append(unknown, fields[4])
	}
	return unknown
}

// limits that a process and its children cannot raise again.
type limits struct {
	processes uint64
	// fileSize keeps untrusted code from filling the disk of the node through
	// the one file there that it can write: the termination log.
	fileSize uint64
}

func (l limits) all() (map[int]unix.Rlimit, error) {
	if l.processes == 0 || l.fileSize == 0 {
		return nil, errors.New("the limits are required")
	}
	return map[int]unix.Rlimit{
		unix.RLIMIT_NPROC: {Cur: l.processes, Max: l.processes},
		unix.RLIMIT_FSIZE: {Cur: l.fileSize, Max: l.fileSize},
	}, nil
}

// start replaces this program by the command.
func (l limits) start(command []string) error {
	if len(command) == 0 {
		return errors.New("there is no command")
	}
	all, err := l.all()
	if err != nil {
		return err
	}
	if os.Getenv("PATH") == "" { // the default of container runtimes
		_ = os.Setenv("PATH", "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin")
	}
	path, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}
	for resource, limit := range all {
		if err := unix.Setrlimit(resource, &limit); err != nil {
			return fmt.Errorf("cannot set a limit: %w", err)
		}
	}
	return fmt.Errorf("%s: %w", path, unix.Exec(path, command, os.Environ()))
}

// drain runs this program again without -drain, and stays until the input has
// ended. When a command ends without reading all of it, Kubernetes otherwise
// never says that it ended: the rest of the input stays in its way.
func drain(args []string) (int, error) {
	i := slices.Index(args, "-drain") // the first one: that of a command would come later
	args = slices.Delete(slices.Clone(args), i, i+1)
	input, output, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	cmd := exec.Command("/proc/self/exe", append([]string{"exec"}, args...)...) //nolint:noctx // whoever started this program ends the sandbox
	cmd.Stdin, cmd.Stdout, cmd.Stderr = input, os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	_ = input.Close()
	var read atomic.Int64
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		buffer := make([]byte, 32<<10)
		open := true
		for {
			n, err := os.Stdin.Read(buffer)
			if n > 0 {
				read.Add(1)
				if open {
					_, writeErr := output.Write(buffer[:n])
					open = writeErr == nil
				}
			}
			if err != nil {
				_ = output.Close()
				return
			}
		}
	}()
	err = cmd.Wait()
	// Not for ever: somebody can keep the input open without sending anything,
	// and then nothing is in the way.
	for before := int64(-1); before != read.Load(); {
		before = read.Load()
		select {
		case <-ended:
			before = read.Load()
		case <-time.After(time.Second):
		}
	}
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return 0, err
	}
	if signal, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && signal.Signaled() {
		return 128 + int(signal.Signal()), nil
	}
	return cmd.ProcessState.ExitCode(), nil
}

// ready waits until the first process is the command and no longer this
// program, so that a refusal counts before anything else does.
func ready() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	for range 500 {
		command, err := os.ReadFile("/proc/1/cmdline")
		if err != nil {
			return err
		}
		if first, _, _ := strings.Cut(string(command), "\x00"); first != self {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return errors.New("the command did not start")
}

// adopt limits what runs already, for a container with the command of its
// image. Kubernetes does not say what that is, so nothing can go in front.
func (l limits) adopt() error {
	all, err := l.all()
	if err != nil {
		return err
	}
	for range 100 {
		// A process can start another one in between, which has the limits of its
		// parent. So it is done when a round finds nothing without them.
		again := false
		processes, err := filepath.Glob("/proc/[0-9]*")
		if err != nil {
			return err
		}
		for _, process := range processes {
			pid, err := strconv.Atoi(filepath.Base(process))
			if err != nil || pid == os.Getpid() {
				continue
			}
			for resource, limit := range all {
				var old unix.Rlimit
				if err := unix.Prlimit(pid, resource, nil, &old); err != nil || old.Max <= limit.Max {
					if err != nil && !errors.Is(err, unix.ESRCH) {
						return fmt.Errorf("process %d: %w", pid, err)
					}
					continue
				}
				again = true
				if err := unix.Prlimit(pid, resource, &limit, nil); err != nil && !errors.Is(err, unix.ESRCH) {
					return fmt.Errorf("cannot limit process %d: %w", pid, err)
				}
			}
		}
		if !again {
			return nil
		}
	}
	return errors.New("the container starts processes faster than they can be limited")
}
