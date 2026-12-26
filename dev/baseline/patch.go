package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// protected lists paths that decide how the work is checked (R6 in ADR-0006),
// or that tools on the reviewer's machine act on.
var protected = []string{".github", ".claude", ".mcp.json", "claude.md", "agents.md"}

func isProtected(path string) bool {
	// Windows and macOS do not distinguish upper and lower case.
	path = strings.ToLower(path)
	for _, p := range protected {
		if path == p || strings.HasPrefix(path, p+"/") || strings.HasSuffix(path, "/"+p) || strings.Contains(path, "/"+p+"/") {
			return true
		}
	}
	return false
}

// git runs git on the host without the owner's settings and hooks.
func git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null"}, args...)...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0")
	return output(cmd)
}

func output(cmd *exec.Cmd) (string, error) {
	out, err := cmd.Output()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		err = fmt.Errorf("%s: %w: %s", filepath.Base(cmd.Path), err, strings.TrimSpace(string(exit.Stderr)))
	}
	return string(out), err
}

// checkPatch applies a patch from a sandbox to a clean checkout and returns
// the changed files. An error means that the patch must not be used.
func checkPatch(ctx context.Context, checkout, patch string) ([]string, error) {
	if info, err := os.Stat(patch); err != nil || info.Size() == 0 {
		return nil, err
	}
	if _, err := git(ctx, checkout, "apply", "--index", "--whitespace=nowarn", patch); err != nil {
		return nil, err
	}
	raw, err := git(ctx, checkout, "diff", "--cached", "--raw", "--no-renames", "-z", "HEAD")
	if err != nil {
		return nil, err
	}
	// :<old mode> <new mode> <old id> <new id> <status> NUL <path> NUL
	fields := strings.Split(strings.TrimSuffix(raw, "\x00"), "\x00")
	var files []string
	var problems []error
	for i := 0; i+1 < len(fields); i += 2 {
		info, path := strings.Fields(strings.TrimPrefix(fields[i], ":")), fields[i+1]
		files = append(files, path)
		if isProtected(path) {
			problems = append(problems, fmt.Errorf("changes the protected path %q", path))
		}
		if len(info) < 2 || info[1] == "120000" || info[1] == "160000" {
			problems = append(problems, fmt.Errorf("adds a link or submodule: %q", path))
		}
	}
	return files, errors.Join(problems...)
}
