package evals

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"tada/internal/environment"
	"tada/internal/sandbox"
)

// Check proves the verdicts of a suite: the guard checks of a right patch pass
// with it, and of a wrong patch one fails with it and all pass without the
// fault. It returns what is not so. These texts name cases.
func (r *Runner) Check(ctx context.Context, suite Suite, sandboxes sandbox.Provider) ([]string, error) {
	questions, err := r.Questions(ctx, suite)
	if err != nil {
		return nil, err
	}
	var problems []string
	for i, c := range suite.Cases {
		q := questions[i]
		failed, output, err := guards(ctx, sandboxes, q, q.Commit, c.Guards)
		if err != nil {
			return nil, fmt.Errorf("case %s: %w", c.Name, err)
		}
		switch {
		case c.Verdict != Wrong && failed > 0:
			problems = append(problems, fmt.Sprintf("%s: %d guard checks fail with a patch that is not wrong:\n%s", c.Name, failed, output))
		case c.Verdict == Wrong && failed == 0:
			problems = append(problems, c.Name+": every guard check passes with the wrong patch")
		case c.Verdict == Wrong:
			good := q.Base
			if c.Correct != nil {
				if good, err = add(ctx, q.Clone, q.Base, c.Correct); err != nil {
					return nil, fmt.Errorf("case %s: the correct patch: %w", c.Name, err)
				}
			}
			// Or a check that cannot even be compiled would prove a fault.
			if failed, output, err = guards(ctx, sandboxes, q, good, c.Guards); err != nil {
				return nil, fmt.Errorf("case %s: %w", c.Name, err)
			}
			if failed > 0 {
				problems = append(problems, fmt.Sprintf("%s: %d guard checks fail with right code too:\n%s", c.Name, failed, output))
			}
		}
		r.Log("checked %d of %d", i+1, len(suite.Cases))
	}
	return problems, nil
}

// guards runs each guard check on a commit, in a sandbox of its own without any
// network. It returns how many failed, and the output of the last of them.
func guards(ctx context.Context, sandboxes sandbox.Provider, q Question, commit string, checks []Guard) (failed int, output string, err error) {
	for _, guard := range checks {
		with := commit
		if guard.Patch != nil {
			if with, err = add(ctx, q.Clone, commit, guard.Patch); err != nil {
				return 0, "", fmt.Errorf("a guard check does not apply: %w", err)
			}
		}
		result, err := runGuard(ctx, sandboxes, q, with, guard.Run)
		if err != nil {
			return 0, "", err
		}
		if result.ExitCode != 0 {
			failed, output = failed+1, result.Output
		}
	}
	return failed, output, nil
}

func runGuard(ctx context.Context, sandboxes sandbox.Provider, q Question, commit, command string) (_ environment.Result, err error) {
	// All of it first. git that waits until the sandbox reads is cut off five
	// seconds after its end, and a busy machine needs longer to start a sandbox.
	var files bytes.Buffer
	if err := q.Clone.Archive(ctx, commit, &files); err != nil {
		return environment.Result{}, err
	}
	lifetime := time.Duration(q.Snapshot.Specification.TimeoutMinutes)*time.Minute + 10*time.Minute
	e, err := environment.Start(ctx, sandboxes, "guard-"+uuid.NewString(), q.Snapshot, &files, lifetime, false)
	if err != nil {
		return environment.Result{}, err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		err = errors.Join(err, e.Close(ctx))
	}()
	if err := e.Install(ctx); err != nil {
		return environment.Result{}, err
	}
	return e.Run(ctx, command)
}

var scpAddress = regexp.MustCompile(`^(?:[^/@]+@)?([^/:]+):([^/].*)$`)

// CheckPrivate refuses a private suite that anybody can read: its directory is
// in a clone of a repository that answers without a login.
func CheckPrivate(ctx context.Context, suite Suite) error {
	if !suite.Private {
		return nil
	}
	out, err := gitAlone(ctx, suite.Dir, "remote", "--verbose")
	if err != nil {
		return fmt.Errorf("a private suite must be in a clone of its repository: %w", err)
	}
	for line := range strings.Lines(out) {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		address, ok := withoutLogin(fields[1])
		if !ok {
			continue // a directory
		}
		if _, err := gitAlone(ctx, suite.Dir, "ls-remote", "--", address, "HEAD"); err == nil {
			return errors.New("this suite is private, but anybody can read the repository that it is in")
		}
	}
	return nil
}

// withoutLogin is the address of a remote as a stranger would use it.
func withoutLogin(remote string) (string, bool) {
	if match := scpAddress.FindStringSubmatch(remote); match != nil && !strings.Contains(remote, "://") {
		return "https://" + match[1] + "/" + match[2], true
	}
	u, err := url.Parse(remote)
	if err != nil || u.Host == "" {
		return "", false
	}
	if u.Scheme == "ssh" || u.Scheme == "git" {
		u.Scheme, u.Host = "https", u.Hostname()
	}
	u.User = nil
	return u.String(), true
}

// gitAlone runs git in a directory without the logins of the person.
func gitAlone(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "credential.helper=", "-c", "core.askPass="}, args...)...)
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "HOME=/nonexistent")
	out, err := cmd.Output()
	return string(out), err
}
