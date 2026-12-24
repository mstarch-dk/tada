// Package sandbox gives each run a place of its own, where hostile code can do
// no harm: no way out except the permitted services, no rights, and limits on
// what it can use (ADR-0005, threats T06 and T10).
//
// Provider says what a sandbox is, without saying how it is made. Package
// docker implements it, and package sandboxtest has the contract test that
// every implementation must pass.
package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// PackageMirror is the name of the service that only runs with
// Spec.PullPackages reach (ADR-0021).
const PackageMirror = "package-mirror"

var (
	// ErrExists means that there is already something with this id. Create
	// never returns a sandbox that was made before.
	ErrExists = errors.New("the sandbox exists already")
	// ErrNotFound means that there is no sandbox with this id.
	ErrNotFound = errors.New("there is no such sandbox")
	// ErrStopped means that the sandbox has ended and lost its files.
	ErrStopped = errors.New("the sandbox has stopped")
	// ErrUnproven means that the server must first pass the proof of ADR-0005.
	// Trying again does not help until a person has run it.
	ErrUnproven = errors.New("the sandbox server has not passed the proof since its last change")
	// ErrNoRoom means that the other sandboxes may use so much memory that this
	// one does not fit on the server now. Create has waited for it already.
	ErrNoRoom = errors.New("the server has no memory for another sandbox")
	// ErrTooLarge means that the sandbox never fits on this server.
	ErrTooLarge = errors.New("the sandbox may use more memory than the server has")
)

// Provider creates and removes sandboxes. Its methods can be called at the
// same time, also from several processes.
type Provider interface {
	// Ready fails with ErrUnproven where Create would. A run asks before it
	// begins; Create can still fail later, when the server has changed.
	Ready(ctx context.Context) error

	// Create makes a new sandbox and starts its command. The id is chosen by
	// the caller, so that a second call for the same run fails with ErrExists
	// instead of making a second sandbox. After any other error, nothing is
	// left. After a crash something can be left, which Sweep removes. Use a new
	// id for a new attempt: the clean-up of a failed call can come late.
	Create(ctx context.Context, id string, spec Spec) error

	// Exec runs a command in a sandbox, as the user of the sandbox, and waits
	// for it. A command that fails gives its exit code and no error. Ending the
	// context ends the waiting, not the command.
	Exec(ctx context.Context, id string, cmd Command) (exitCode int, err error)

	// State says whether the sandbox runs, and otherwise why it ended.
	State(ctx context.Context, id string) (State, error)

	// Remove deletes everything of a sandbox. It is no error if there is
	// nothing, so it can be repeated.
	Remove(ctx context.Context, id string) error

	// List returns every sandbox of this provider, with those that were only
	// created in part.
	List(ctx context.Context) ([]Info, error)
}

// Spec describes a sandbox.
type Spec struct {
	Container

	// Services are the names of the services that answer in this sandbox, each
	// under its name. Their addresses are part of the configuration of the
	// provider, so a run cannot ask for another destination.
	Services []string

	// PullPackages also permits the package mirror. Whoever starts the run
	// decides it by the role of a person (ADR-0021).
	PullPackages bool

	// Sidecars are started before the sandbox, for tests that need a service
	// such as a database. They answer under their names, perhaps a little later
	// than the sandbox starts.
	Sidecars []Sidecar

	// Lifetime is the time after which Sweep removes the sandbox in any case.
	Lifetime time.Duration
}

// Container is a set of processes with one image and one set of limits.
type Container struct {
	Image   string
	Command []string // empty for the command of the image
	// Env must hold nothing that the code in the sandbox may not know.
	Env map[string]string
	// User is the numeric user and group of every process, never root.
	User int
	// Writable are the only directories that can be changed. They start empty,
	// and hide what the image has there.
	Writable []Dir
	Limits   Limits
}

// Dir is a writable directory, and the limit on the disk space of a sandbox.
type Dir struct {
	Path string
	Size int64 // bytes
}

// Limits are the most that a container can use. All are required.
type Limits struct {
	CPU       float64 // number of processors
	Memory    int64   // bytes, for processes; files in Writable come on top
	Processes int     // gVisor needs about two for each process (docs/research/gvisor.md)
}

// AllMemory is what the container can use: its files are in memory too.
func (c Container) AllMemory() int64 {
	memory := c.Limits.Memory
	for _, dir := range c.Writable {
		memory += dir.Size
	}
	return memory
}

// Sidecar is a service of one sandbox.
type Sidecar struct {
	Name string
	Container
}

// Command is a command in a sandbox. Its arguments can be read by others on
// the machines between, so secrets go through Stdin.
type Command struct {
	Args  []string
	Stdin io.Reader // nil for none
	// Output is chosen by untrusted code and can be endless: the writer must
	// have a limit. Nil discards it.
	Stdout, Stderr io.Writer
}

// State of a sandbox.
type State struct {
	Running  bool
	ExitCode int
	Reason   Reason // empty while it runs
}

// Reason why a sandbox ended.
type Reason string

const (
	// Exited means that its command ended.
	Exited Reason = "exited"
	// OutOfMemory means that it was ended for lack of memory, and nothing says
	// whether at its own limit or because the server had none left.
	OutOfMemory Reason = "out of memory"
	// OwnMemory means that it reached its own limit on memory.
	OwnMemory Reason = "out of memory, at its own limit"
	// ServerMemory means that the server had no memory left, so the sandbox is
	// not to blame, and a new one can work.
	ServerMemory Reason = "out of memory, because the server had none left"
	// TooManyProcesses means that gVisor gave up, which it does at the limit on
	// processes. It is not certain: another failure of gVisor, or a command
	// that ends with code 2, looks the same.
	TooManyProcesses Reason = "too many processes"
)

// AtLimit says whether the sandbox ended at one of its limits, as far as is known.
func (r Reason) AtLimit() bool {
	return r == OutOfMemory || r == OwnMemory || r == TooManyProcesses
}

// Info is an entry of List.
type Info struct {
	ID      string
	Expires time.Time
}

var (
	idPattern   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,48}[a-z0-9])?$`)
	namePattern = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,28}[a-z0-9])?$`)
	envPattern  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	pathPattern = regexp.MustCompile(`^(/[A-Za-z0-9._-]+)+$`)
)

// CheckID says whether an id can be used: lower case letters, digits and
// hyphens, at most 50, such as a UUID with the number of the attempt.
func CheckID(id string) error {
	if !idPattern.MatchString(id) {
		return fmt.Errorf("sandbox id %q: want at most 50 lower case letters, digits and hyphens", id)
	}
	return nil
}

// CheckName says whether a name can be used for a service or a sidecar.
func CheckName(name string) error {
	if !namePattern.MatchString(name) || name == "localhost" {
		return fmt.Errorf("name %q: want at most 30 lower case letters, digits and hyphens", name)
	}
	return nil
}

// Check refuses what no provider may start. Every provider calls it first.
func (s Spec) Check() error {
	if err := s.check(); err != nil {
		return fmt.Errorf("sandbox: %w", err)
	}
	names := map[string]bool{}
	for _, name := range s.Services {
		switch {
		case name == PackageMirror:
			return errors.New("the package mirror is not a service by name; set PullPackages")
		case CheckName(name) != nil:
			return CheckName(name)
		case names[name]:
			return fmt.Errorf("the name %q is used twice", name)
		}
		names[name] = true
	}
	for _, sidecar := range s.Sidecars {
		if err := CheckName(sidecar.Name); err != nil {
			return err
		}
		if names[sidecar.Name] || sidecar.Name == PackageMirror {
			return fmt.Errorf("the name %q is used twice", sidecar.Name)
		}
		names[sidecar.Name] = true
		if err := sidecar.check(); err != nil {
			return fmt.Errorf("sidecar %s: %w", sidecar.Name, err)
		}
	}
	if s.Lifetime < time.Second {
		return errors.New("a sandbox needs a lifetime")
	}
	return nil
}

func (c Container) check() error {
	switch {
	case c.Image == "" || strings.HasPrefix(c.Image, "-"):
		return fmt.Errorf("image %q", c.Image)
	case c.User <= 0:
		return errors.New("the user must be a number above zero, because zero is root")
	case !(c.Limits.CPU >= 0.01) || math.IsInf(c.Limits.CPU, 0) || c.Limits.Memory < 16<<20 || c.Limits.Processes < 1:
		return errors.New("limits on CPU, memory (at least 16 MiB) and processes are required")
	case len(c.Command) > 0 && c.Command[0] == "":
		return errors.New("the command is empty")
	}
	for name, value := range c.Env {
		if !envPattern.MatchString(name) || strings.ContainsAny(value, "\n\r\x00") {
			return fmt.Errorf("variable %q: a name has letters, digits and underscores, and a value is one line", name)
		}
	}
	for i, dir := range c.Writable {
		if !pathPattern.MatchString(dir.Path) || path.Clean(dir.Path) != dir.Path || dir.Size < 1<<12 {
			return fmt.Errorf("writable directory %q: want a full path and a size", dir.Path)
		}
		if slices.ContainsFunc(c.Writable[:i], func(other Dir) bool { return other.Path == dir.Path }) {
			return fmt.Errorf("writable directory %q is there twice", dir.Path)
		}
	}
	return nil
}

// Sweep removes the sandboxes that nobody needs: those that keep refuses, and
// those past their lifetime. The worker calls it when it starts and every few
// minutes, so that nothing is left after a crash.
//
// A run must count as active before its sandbox is created, or Sweep removes a
// sandbox that is just being made.
func Sweep(ctx context.Context, p Provider, keep func(id string) bool) (removed []string, err error) {
	all, err := p.List(ctx)
	if err != nil {
		return nil, err
	}
	var failed []error
	for _, info := range all {
		if keep(info.ID) && time.Now().Before(info.Expires) {
			continue
		}
		if err := p.Remove(ctx, info.ID); err != nil {
			failed = append(failed, fmt.Errorf("sandbox %s: %w", info.ID, err))
			continue
		}
		removed = append(removed, info.ID)
	}
	return removed, errors.Join(failed...)
}
