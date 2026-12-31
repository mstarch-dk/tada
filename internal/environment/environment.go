package environment

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"tada/internal/language/languages"
	"tada/internal/sandbox"
)

const (
	maxResults = 64 << 20
	maxOutput  = 64 << 10
)

// Prepare makes a sandbox ready that was created from Snapshot.Sandbox: it
// gives the run its own copy of the dependencies and waits for the services.
// The checkout is still missing. The copy in the image stays as it is, because
// nothing can write there.
//
// A second call changes nothing, because a worker that restarts can make it
// while an agent already works on its copy.
func Prepare(ctx context.Context, provider sandbox.Provider, id string, snapshot Snapshot) error {
	e := &Environment{provider: provider, id: id, snapshot: snapshot}
	const marker = Workspace + "/.prepared"
	unpack := "if test -e " + marker + "; then exit 0; fi; mkdir -p " + Checkout + " " + results +
		"; tar -C " + Workspace + " -xf " + dependencies + writeFiles + "; touch " + marker
	if err := e.shell(ctx, nil, nil, unpack, files()...); err != nil {
		return fmt.Errorf("unpack the dependencies: %w", err)
	}
	for _, service := range snapshot.Specification.Services {
		wait := fmt.Sprintf("until (exec 3<>/dev/tcp/%s/%d) 2>/dev/null; do sleep 0.2; done", service.Name, service.Port)
		if err := e.exec(ctx, nil, nil, "timeout", "60", "bash", "-c", wait); err != nil {
			return fmt.Errorf("the service %s does not answer: %w", service.Name, err)
		}
	}
	return nil
}

// Environment is a sandbox of its own, with the dependencies and the files of
// one version of a repository. Gates use it to run commands that the agent's
// sandbox could not have touched.
type Environment struct {
	provider sandbox.Provider
	id       string
	snapshot Snapshot
	// extra variables for each command
	extra map[string]string
}

// Start makes an environment from a snapshot and the files of a commit, as a
// tar such as that of git archive. Give pull only if the run had the right
// (ADR-0021). Close removes it; after a crash, sandbox.Sweep does.
func Start(ctx context.Context, provider sandbox.Provider, id string, snapshot Snapshot, files io.Reader, lifetime time.Duration, pull bool) (_ *Environment, err error) {
	e := &Environment{provider: provider, id: id, snapshot: snapshot}
	if err := provider.Create(ctx, id, snapshot.Sandbox(lifetime, pull)); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, e.Close(ctx))
		}
	}()
	if err := Prepare(ctx, provider, id, snapshot); err != nil {
		return nil, err
	}
	if err := e.Put(ctx, files); err != nil {
		return nil, err
	}
	return e, nil
}

// Set gives the commands that follow a variable.
func (e *Environment) Set(name, value string) {
	e.extra = maps.Clone(e.extra)
	if e.extra == nil {
		e.extra = map[string]string{}
	}
	e.extra[name] = value
}

// Put unpacks a tar over the checkout.
func (e *Environment) Put(ctx context.Context, files io.Reader) error {
	if err := e.exec(ctx, files, nil, "tar", "-C", Checkout, "-xf", "-"); err != nil {
		return fmt.Errorf("unpack files: %w", err)
	}
	return nil
}

// Install runs the commands that get the dependencies. It is needed only when
// they are not those of the snapshot, because a change added a package.
func (e *Environment) Install(ctx context.Context) error {
	for _, command := range e.snapshot.Specification.Install {
		result, err := e.Run(ctx, command)
		if err != nil {
			return err
		}
		if result.ExitCode != 0 {
			return fmt.Errorf("%s ended with %d:\n%s", command, result.ExitCode, result.Output)
		}
	}
	return nil
}

// Result of a command.
type Result struct {
	Command  string
	ExitCode int // 124 or 137 when it took too long
	Duration time.Duration
	// Output is the end of what it printed. It is chosen by untrusted code.
	Output string
	// Unfinished are the tests that began and did not end, if the report says so.
	Unfinished []string
}

// Run runs a line for bash in the checkout, such as those of the
// specification, with the fixed date. A command that fails gives its exit code
// and no error; an error means that the sandbox itself failed.
func (e *Environment) Run(ctx context.Context, command string) (Result, error) {
	env, err := e.snapshot.Clock(time.Now())
	if err != nil {
		return Result{}, err
	}
	args := []string{"timeout", "--kill-after=10", fmt.Sprintf("%dm", e.snapshot.Specification.TimeoutMinutes), "env", "--chdir=" + Checkout}
	for _, variables := range []map[string]string{env, e.extra} {
		for _, name := range slices.Sorted(maps.Keys(variables)) {
			args = append(args, name+"="+variables[name])
		}
	}
	args = append(args, "bash", "-euo", "pipefail", "-c", command)
	var output tail
	started := time.Now()
	code, err := e.provider.Exec(ctx, e.id, sandbox.Command{Args: args, Stdout: &output, Stderr: &output})
	return Result{Command: command, ExitCode: code, Duration: time.Since(started), Output: output.String()}, err
}

// Test runs tests and reads the outcome of each one. When the results cannot
// be read, there are no outcomes and the problem is in the output, next to what
// the command printed: for the caller that is a failure like any other.
func (e *Environment) Test(ctx context.Context, tests Tests) (Result, Outcomes, error) {
	file := results + "/tests"
	// Earlier commands can have made this impossible, which is their failure.
	var stderr tail
	code, err := e.provider.Exec(ctx, e.id, sandbox.Command{Args: []string{"timeout", "--kill-after=10", "60", "rm", "-rf", file}, Stderr: &stderr})
	if err != nil {
		return Result{}, nil, err
	}
	if code != 0 {
		return Result{Command: tests.Run, ExitCode: code, Output: "the old results cannot be removed: " + stderr.String()}, nil, nil
	}
	with := *e
	with.Set("RESULTS", file)
	result, err := with.Run(ctx, tests.Run)
	if err != nil {
		return result, nil, err
	}
	reports, ok, err := e.reports(ctx, file, tests.Results)
	if err != nil {
		return result, nil, err
	}
	var outcomes Outcomes
	problem := errors.New("the results of the tests are missing or too large")
	if ok {
		outcomes, result.Unfinished, problem = readResults(tests.Results, reports)
	}
	if problem != nil {
		result.Output += "\n" + problem.Error()
		result.ExitCode = cmp.Or(result.ExitCode, 1)
	}
	return result, outcomes, nil
}

// Read returns a file that a command wrote. It is false when there is no such
// file, or none that can be read in a short time: a pipe or a link to a device
// would never end.
func (e *Environment) Read(ctx context.Context, file string) (content []byte, ok bool, err error) {
	var data bytes.Buffer
	out := &limited{to: &data, left: maxResults}
	code, err := e.provider.Exec(ctx, e.id, sandbox.Command{Stdout: out, Args: []string{
		"timeout", "--kill-after=10", "60", "bash", "-c", `test -f "$0" && ! test -L "$0" && head -c "$1" -- "$0"`, file, fmt.Sprint(maxResults + 1),
	}})
	return data.Bytes(), err == nil && code == 0 && out.left >= 0, err
}

// reports returns what a test command left: one file, or all with the ending of the
// format in a directory and those below it. Like Read, it is false when that cannot
// be read in a short time.
func (e *Environment) reports(ctx context.Context, place string, format Format) (found []report, ok bool, err error) {
	content, ok, err := e.Read(ctx, place)
	if err != nil {
		return nil, false, err
	}
	if ok {
		return []report{{content: content}}, true, nil
	}
	var data bytes.Buffer
	out := &limited{to: &data, left: maxResults}
	// find and tar follow no link and open no pipe. A file that still changes is an
	// error of tar.
	code, err := e.provider.Exec(ctx, e.id, sandbox.Command{Stdout: out, Args: []string{
		"timeout", "--kill-after=10", "60", "bash", "-euo", "pipefail", "-c",
		`test -d "$0" && ! test -L "$0" && cd "$0" && find . -type f -name "*$1" -print0 | LC_ALL=C sort -z | tar --null --no-recursion --files-from=- -cf -`,
		place, formats(languages.All)[format].Ending,
	}})
	if err != nil || code != 0 || out.left < 0 {
		return nil, false, err
	}
	files := tar.NewReader(&data)
	for {
		header, err := files.Next()
		if errors.Is(err, io.EOF) {
			return found, true, nil
		}
		if err != nil {
			return nil, false, nil //nolint:nilerr // untrusted code wrote it, so this is its failure
		}
		if header.Typeflag != tar.TypeReg {
			return nil, false, nil // it was exchanged in the meantime
		}
		content, err := io.ReadAll(files)
		if err != nil {
			return nil, false, nil //nolint:nilerr // as above
		}
		found = append(found, report{name: strings.TrimPrefix(header.Name, "./"), content: content})
	}
}

// Close removes the environment, also when ctx has ended.
func (e *Environment) Close(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	return e.provider.Remove(ctx, e.id)
}

func (e *Environment) shell(ctx context.Context, stdin io.Reader, stdout io.Writer, script string, args ...string) error {
	return e.exec(ctx, stdin, stdout, append([]string{"bash", "-euo", "pipefail", "-c", script, "bash"}, args...)...)
}

// exec runs a command that must succeed.
func (e *Environment) exec(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) error {
	var stderr tail
	code, err := e.provider.Exec(ctx, e.id, sandbox.Command{Args: args, Stdin: stdin, Stdout: stdout, Stderr: &stderr})
	if err != nil {
		return err
	}
	if code != 0 {
		return fmt.Errorf("%s ended with %d: %s", args[0], code, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// tail keeps the end of what is written.
type tail struct {
	data    []byte
	dropped bool
}

func (t *tail) Write(data []byte) (int, error) {
	t.data = append(t.data, data...)
	if len(t.data) > 2*maxOutput {
		t.data, t.dropped = append([]byte(nil), t.data[len(t.data)-maxOutput:]...), true
	}
	return len(data), nil
}

func (t *tail) String() string {
	data := t.data
	if len(data) > maxOutput {
		data = data[len(data)-maxOutput:]
	}
	text := strings.ToValidUTF8(string(data), "�")
	if t.dropped || len(data) < len(t.data) {
		return "…" + text
	}
	return text
}
