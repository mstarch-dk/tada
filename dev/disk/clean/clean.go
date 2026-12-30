// Package clean keeps the caches of a development machine under a fixed size.
//
// Go and Docker do not do that themselves: Go has no limit on size, and Docker
// takes its limit from the disk it sees. In WSL2 that is a virtual disk that can
// be larger than the Windows drive on which it is a file. That file does not
// shrink by itself, so it is no use to clean up only after it has grown.
//
// It never deletes a volume, a container, or an image of another project.
package clean

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	// lowCache is what each build cache keeps when space is low.
	lowCache = 10 * GB
	// logLines is how much of the log stays.
	logLines = 500
)

// Machine is what the clean-up works on, so that tests can replace it.
type Machine struct {
	Dry bool

	out         io.Writer
	state       string // the directory of the lock and the log
	goCache     string
	goLimit     uint64
	dockerLimit uint64
	least       uint64
	left        func() (space, error)
	run         func(ctx context.Context, name string, args ...string) (string, error)
	now         func() time.Time
}

// settings are the limits that can be changed, in GB.
var settings = map[string]uint64{"TADA_GO_CACHE_GB": 40, "TADA_DOCKER_CACHE_GB": 40, "TADA_DISK_LEAST_GB": Least / GB}

func setting(name string) (uint64, error) {
	value := os.Getenv(name)
	if value == "" {
		return settings[name] * GB, nil
	}
	n, err := strconv.ParseUint(value, 10, 16)
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole number of GB, not %q", name, value)
	}
	return n * GB, nil
}

// This is the machine that the program runs on.
func This(out io.Writer) (*Machine, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	m := &Machine{out: out, state: filepath.Join(home, ".cache", "tada"), left: left, run: run, now: time.Now}
	for name, to := range map[string]*uint64{"TADA_GO_CACHE_GB": &m.goLimit, "TADA_DOCKER_CACHE_GB": &m.dockerLimit, "TADA_DISK_LEAST_GB": &m.least} {
		if *to, err = setting(name); err != nil {
			return nil, err
		}
	}
	if path, err := run(context.Background(), "go", "env", "GOCACHE"); err == nil {
		m.goCache = strings.TrimSpace(path)
	}
	return m, nil
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, args[0], err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

// Clean does every step, also when an earlier one failed.
func (m *Machine) Clean(ctx context.Context) error {
	if !m.Dry {
		unlock, _, err := m.lock("disk", true)
		if err != nil {
			return err
		}
		defer unlock()
	}
	before, err := m.left()
	if err != nil {
		return err
	}
	goLimit, dockerLimit := m.goLimit, m.dockerLimit
	if before.free < Low {
		fmt.Fprintf(m.out, "%s free on %s: the build caches keep at most %s each\n", human(before.free), before.where, human(lowCache))
		goLimit, dockerLimit = min(goLimit, lowCache), min(dockerLimit, lowCache)
	}
	var problems []error
	var report []string
	for _, step := range []struct {
		name string
		do   func() (string, error)
	}{
		{"Go build cache", func() (string, error) { return m.trimGo(goLimit) }},
		{"old images of tada", func() (string, error) { return m.oldImages(ctx) }},
		// After the images, because layers that an image uses do not go.
		{"Docker build cache", func() (string, error) { return m.trimDocker(ctx, dockerLimit) }},
		{"images in kind", func() (string, error) { return m.kindImages(ctx) }},
	} {
		if err := ctx.Err(); err != nil {
			return err
		}
		said, err := step.do()
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", step.name, err))
			said = strings.TrimPrefix(said+"; FAILED", "; ")
		}
		fmt.Fprintf(m.out, "%-20s %s\n", step.name, said)
		report = append(report, step.name+": "+said)
	}
	if m.Dry {
		return errors.Join(problems...)
	}
	if after, err := m.left(); err == nil {
		fmt.Fprintf(m.out, "%-20s %s on %s\n", "free now", human(after.free), after.where)
		report = append(report, "free: "+human(after.free))
	}
	if err := m.log(strings.Join(report, "; ")); err != nil {
		problems = append(problems, err)
	}
	return errors.Join(problems...)
}

// Guard is for a check that is about to start: with little space it cleans up,
// and returns an error if there is still too little.
func (m *Machine) Guard(ctx context.Context) error {
	now, err := m.left()
	if err != nil || now.free >= Low {
		return err
	}
	problem := m.Clean(ctx)
	if now, err = m.left(); err != nil {
		return err
	}
	if now.free >= m.least {
		if problem != nil {
			fmt.Fprintln(m.out, "disk:", problem)
		}
		return nil
	}
	return errors.Join(fmt.Errorf("only %s left on %s, so the check does not start. See \"The disk is full\" in docs/dev-setup.md", human(now.free), now.where), problem)
}

// lock takes a lock of dev/lock.sh. Without wait it returns false if another has it.
func (m *Machine) lock(name string, wait bool) (unlock func(), taken bool, err error) {
	if err := os.MkdirAll(m.state, 0o755); err != nil {
		return nil, false, err
	}
	file, err := os.OpenFile(filepath.Join(m.state, name+".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, false, err
	}
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	for {
		err = syscall.Flock(int(file.Fd()), how) //nolint:gosec // a file descriptor fits
		if !errors.Is(err, syscall.EINTR) {
			break
		}
	}
	if err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, false, nil
		}
		return nil, false, err
	}
	// dev/lock.sh shows this to those who wait.
	_ = file.Truncate(0)
	_, _ = fmt.Fprintf(file, "the disk clean-up since %s\n", m.now().Format(time.TimeOnly))
	return func() { _ = file.Close() }, true, nil
}

func (m *Machine) log(line string) error {
	name := filepath.Join(m.state, "disk.log")
	old, err := os.ReadFile(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	lines := strings.SplitAfter(string(old), "\n")
	lines = append(lines[:len(lines)-1], m.now().Format(time.DateTime)+" "+line+"\n")
	lines = lines[max(0, len(lines)-logLines):]
	return os.WriteFile(name, []byte(strings.Join(lines, "")), 0o644)
}
