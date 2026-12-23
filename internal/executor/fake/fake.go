// Package fake is an agent that follows a script instead of a model, so that
// everything around an agent can be tested. It works as a command-line agent
// would: one process that writes its events to a file, read by byte position.
package fake

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"tada/internal/agentrunner"
	"tada/internal/executor"
	"tada/internal/sandbox"
)

// Step of a script.
type Step = agentrunner.FakeStep

// Executor implements executor.Executor with one script.
type Executor struct {
	runner executor.Runner
	name   string
	steps  []Step
}

var _ executor.Executor = (*Executor)(nil)

// New returns an executor for a script. No real agent has a name that begins
// with "fake".
func New(sandboxes sandbox.Provider, script string, steps []Step) *Executor {
	return &Executor{executor.Runner{Sandboxes: sandboxes}, "fake:" + script, steps}
}

// Load returns an executor for each <script>.json in a directory.
func Load(sandboxes sandbox.Provider, dir string) ([]*Executor, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	var all []*Executor
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		var steps []Step
		decoder := json.NewDecoder(bytes.NewReader(data))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&steps); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		all = append(all, New(sandboxes, strings.TrimSuffix(filepath.Base(file), ".json"), steps))
	}
	return all, nil
}

// Name implements executor.Executor.
func (e *Executor) Name() string { return e.name }

// Supports implements executor.Executor. A script does not depend on the model.
func (e *Executor) Supports(string) bool { return true }

// Command implements executor.Executor.
func (e *Executor) Command() []string { return []string{executor.RunnerPath, "init"} }

// Prepare implements executor.Executor.
func (e *Executor) Prepare(ctx context.Context, id string, job executor.Job) (executor.Versions, error) {
	tools, err := e.runner.Prepare(ctx, id, job.Source)
	return executor.Versions{Agent: tools["agent-runner"], Tools: tools}, err
}

// Start implements executor.Executor.
func (e *Executor) Start(ctx context.Context, id string, job executor.Job) error {
	input, err := json.Marshal(agentrunner.FakeJob{
		Steps: e.steps, MaxSteps: job.MaxSteps,
		Model: job.Model, Gateway: job.Gateway, Token: job.Token, System: job.System, Task: job.Task,
		ToolGateway: job.ToolGateway, ToolToken: job.ToolToken,
	})
	if err != nil {
		return err
	}
	return e.runner.Call(ctx, id, "spawn", agentrunner.Process{Args: []string{executor.RunnerPath, "fake-agent"}, Input: string(input)}, nil)
}

// Events implements executor.Executor. The position is a number of bytes.
func (e *Executor) Events(ctx context.Context, id, after string) (executor.Batch, error) {
	batch, _, err := e.read(ctx, id, after)
	return batch, err
}

func (e *Executor) read(ctx context.Context, id, after string) (executor.Batch, agentrunner.FakeLine, error) {
	var last agentrunner.FakeLine
	offset := int64(0)
	if after != "" {
		var err error
		if offset, err = strconv.ParseInt(after, 10, 64); err != nil || offset < 0 {
			return executor.Batch{}, last, fmt.Errorf("the position %q is not a number", after)
		}
	}
	var out agentrunner.Output
	if err := e.runner.Call(ctx, id, "read", agentrunner.Process{Offset: offset}, &out); err != nil {
		return executor.Batch{}, last, err
	}
	batch := executor.Batch{Next: strconv.FormatInt(out.Next, 10), Ended: !out.Running}
	for text := range strings.Lines(out.Lines) {
		last = agentrunner.FakeLine{}
		if err := json.Unmarshal([]byte(text), &last); err != nil {
			return executor.Batch{}, last, fmt.Errorf("event of the fake agent: %w", err)
		}
		batch.Raw = append(batch.Raw, json.RawMessage(strings.TrimSpace(text)))
		if last.Type == agentrunner.FakeEnd {
			continue
		}
		event := last.Event
		event.Time, event.Type = last.Time, executor.EventType(last.Type)
		batch.Events = append(batch.Events, event)
	}
	return batch, last, nil
}

// Send implements executor.Executor.
func (e *Executor) Send(ctx context.Context, id string, input executor.Input) error {
	batch, err := e.Events(ctx, id, "")
	if err != nil {
		return err
	}
	line := agentrunner.FakeLine{Type: agentrunner.FakeInterrupt}
	if !input.Interrupt {
		if batch.Ended {
			return executor.ErrEnded
		}
		line = agentrunner.FakeLine{Type: string(executor.Message), Event: executor.Event{Text: input.Message}}
	}
	data, err := json.Marshal(line)
	if err != nil {
		return err
	}
	return e.runner.Call(ctx, id, "send", agentrunner.Process{Line: string(data)}, nil)
}

// Result implements executor.Executor.
func (e *Executor) Result(ctx context.Context, id string) (executor.Result, error) {
	position := ""
	for {
		batch, last, err := e.read(ctx, id, position)
		switch {
		case err != nil:
			return executor.Result{}, err
		case !batch.Ended:
			return executor.Result{}, errors.New("the agent still works")
		case last.Type == agentrunner.FakeEnd:
			return e.runner.WithPatch(ctx, id, executor.Result{Reason: last.Reason, Detail: last.Detail})
		case len(batch.Raw) == 0:
			return e.runner.WithPatch(ctx, id, executor.Result{Reason: executor.Failed, Detail: "the process of the agent ended without a result"})
		}
		position = batch.Next
	}
}
