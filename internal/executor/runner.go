package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"tada/internal/sandbox"
)

// RunnerPath is agent-runner in every image with an agent.
const RunnerPath = "/opt/tada/bin/agent-runner"

// maxOutput of one call, as JSON. It is more than agent-runner gives.
const maxOutput = 64 << 20

// Runner calls agent-runner in a sandbox. Its requests go through standard
// input, because others can read the arguments of a command.
type Runner struct{ Sandboxes sandbox.Provider }

// Call runs one operation of agent-runner, and reads its answer.
func (r Runner) Call(ctx context.Context, id, operation string, request, answer any) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	data, err := json.Marshal(request)
	if err != nil {
		return err
	}
	stdout, stderr := limited{max: maxOutput}, limited{max: 4 << 10}
	code, err := r.Sandboxes.Exec(ctx, id, sandbox.Command{
		Args: []string{RunnerPath, operation}, Stdin: bytes.NewReader(data), Stdout: &stdout, Stderr: &stderr,
	})
	switch {
	case err != nil:
		return fmt.Errorf("agent-runner %s: %w", operation, err)
	case code != 0:
		return fmt.Errorf("agent-runner %s: exit code %d: %s", operation, code, strings.TrimSpace(stderr.kept.String()))
	case stdout.over:
		return fmt.Errorf("agent-runner %s: the answer is too long", operation)
	case answer == nil:
		return nil
	}
	if err := json.Unmarshal(stdout.kept.Bytes(), answer); err != nil {
		return fmt.Errorf("agent-runner %s: %w", operation, err)
	}
	return nil
}

// Prepare makes the workspace and returns the versions of the tools around the
// agent.
func (r Runner) Prepare(ctx context.Context, id string, source Source) (map[string]string, error) {
	var versions map[string]string
	if err := r.Call(ctx, id, "prepare", source, &versions); err != nil {
		return nil, err
	}
	return versions, nil
}

// Patch returns what changed in the workspace since Prepare.
func (r Runner) Patch(ctx context.Context, id string) (Patch, error) {
	var answer Patch
	err := r.Call(ctx, id, "patch", nil, &answer)
	return answer, err
}

// WithPatch adds the patch to a result. Work that cannot be read is a failure,
// and so is work of which only a part can be kept, but a lost sandbox is an
// error.
func (r Runner) WithPatch(ctx context.Context, id string, result Result) (Result, error) {
	patch, err := r.Patch(ctx, id)
	switch {
	case errors.Is(err, sandbox.ErrStopped), errors.Is(err, sandbox.ErrNotFound), err != nil && ctx.Err() != nil:
		return Result{}, err
	case err != nil:
		return Result{Reason: Failed, Detail: "the change cannot be read: " + err.Error()}, nil //nolint:nilerr // the result has it
	}
	result.Patch, result.LeftOut = patch.Patch, patch.LeftOut
	if len(patch.LeftOut) > 0 && result.Reason == Finished {
		result.Reason = Failed // never on to the gates, which would judge something else
		result.Detail = "it left a change that is not complete"
	}
	return result, nil
}

// limited keeps the start of what a sandbox prints. The buffer has a name of its
// own: io.Copy would use the ReadFrom of an embedded one, and pass the limit by.
type limited struct {
	kept bytes.Buffer
	max  int
	over bool
}

func (l *limited) Write(data []byte) (int, error) {
	room := l.max - l.kept.Len()
	l.over = l.over || len(data) > room
	l.kept.Write(data[:min(len(data), room)])
	return len(data), nil
}
