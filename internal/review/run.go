package review

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"tada/internal/agentrun"
	"tada/internal/artifact"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/sandbox"
)

// Artifacts are the handoffs of the run. *artifact.Store has them.
type Artifacts interface {
	Begin(ctx context.Context, step uuid.UUID, inputs definition.Inputs, untrusted bool) ([]artifact.Ref, error)
	Read(ctx context.Context, run, step, id uuid.UUID) (artifact.Ref, json.RawMessage, error)
	Write(ctx context.Context, step uuid.UUID, content artifact.Content) (artifact.Ref, error)
}

var _ Artifacts = (*artifact.Store)(nil)

// Reviewer runs the step.
type Reviewer struct {
	// Agent and Prompt come from a definition.Set, so they are checked.
	Agent  definition.Agent
	Prompt definition.Prompt
	// Runs needs an Issuer whose credentials have no token for git.
	Runs      *agentrun.Runner
	Artifacts Artifacts
}

// Job is one review. The same step must always come with the same values.
type Job struct {
	Run, Step uuid.UUID // both running; the run has the artifacts diff and gate-results, and perhaps plan
	// Title and Body of the work item.
	Title, Body string
	// Snapshot of the version before the change, and Files that version as a tar.
	Snapshot environment.Snapshot
	Files    func(ctx context.Context, to io.Writer) error
	// Context has the instructions for agents, from main of the product.
	Context map[string]string
	// For the manifest.
	GatewayMode, DataLevel string
	Definitions            []agentrun.Definition
	// Limits of the run that are below the budget of the agent. 0 for none.
	MaxSteps          int
	MaxTime, MaxQuiet time.Duration
	Until             time.Time // the end of the whole run; zero for none
}

// lower returns the limit of a run if it has one below the budget.
func lower[T int | time.Duration](budget, limit T) T {
	if limit > 0 {
		return min(budget, limit)
	}
	return budget
}

// Check refuses a definition that this step cannot follow, so that nothing in it
// is ignored without a word.
func (r *Reviewer) Check() error {
	a := r.Agent
	inputs := definition.Inputs{definition.WorkItem: definition.Required, definition.GateResults: definition.Required, definition.Diff: definition.Required, definition.Plan: definition.Optional}
	same := len(a.Inputs) == len(inputs)
	for name, need := range inputs {
		same = same && a.Inputs[name] == need
	}
	switch {
	case a.Role != "reviewer":
		return fmt.Errorf("the agent %s has the role %s, and not reviewer", a.Name, a.Role)
	case !same:
		return errors.New("a reviewer needs exactly the inputs work-item, gate-results and diff, and plan as an optional one")
	case len(a.Outputs) != 1 || a.Outputs[0] != definition.ReviewFindings:
		return errors.New("a reviewer has the output review-findings and no other")
	case a.Repository != definition.Read:
		return errors.New("a reviewer needs the right read on the repository")
	case a.Model.Primary == "" || a.Model.Fallback != "":
		return errors.New("a reviewer needs one model, and a fallback does not work yet")
	case len(a.Guides) > 0:
		return errors.New("a reviewer cannot have guides yet")
	case len(a.Tools) > 0 || a.Sandbox.Egress.Packages || len(a.Sandbox.Egress.Addresses) > 0:
		return errors.New("a reviewer has no tools, packages or extra addresses")
	}
	return nil
}

// Result of the step. When the outcome is Finished, the run has the artifact
// review-findings. Any other outcome means that there is no review, which never
// speaks for the change.
type Result struct {
	agentrun.Outcome
	// Task is what the agent got, and Output what it wrote, for a recording.
	// Output is empty if it wrote nothing, or if an earlier call has read it.
	Task   string
	Output []byte
}

// Review lets the agent work. After an error or a crash, call it again.
func (r *Reviewer) Review(ctx context.Context, job Job) (result Result, err error) {
	if err := r.Check(); err != nil {
		return Result{}, err
	}
	in, err := r.inputs(ctx, job)
	if err != nil {
		return Result{}, err
	}
	if result.Task, err = Task(r.Prompt, in); err != nil {
		return Result{}, err
	}
	patch, err := in.Diff.PatchBytes()
	if err != nil {
		return Result{}, err
	}
	budget := r.Agent.Budget
	limit := lower(time.Duration(budget.Minutes)*time.Minute, job.MaxTime)
	result.Outcome, err = r.Runs.Run(ctx, agentrun.Attempt{
		Step: job.Step, Executor: r.Agent.Executor, Model: r.Agent.Model.Primary, GatewayMode: job.GatewayMode, DataLevel: job.DataLevel, Definitions: job.Definitions,
		// Without an address of a repository, the sandbox reaches no git host.
		Environment: agentrun.Environment{
			Spec: job.Snapshot.Sandbox(limit, false), Hash: job.Snapshot.SHA256(), Copy: environment.Checkout,
			Prepare: func(ctx context.Context, sandboxes sandbox.Provider, id string) error {
				if err := environment.Prepare(ctx, sandboxes, id, job.Snapshot); err != nil {
					return err
				}
				clock, err := job.Snapshot.Clock(time.Now())
				if err != nil {
					return err
				}
				return checkout(ctx, sandboxes, id, job.Files, patch, starter(clock))
			},
		},
		Context: job.Context, Task: result.Task,
		Output: &agentrun.Output{File: OutputFile, Take: func(ctx context.Context, content []byte) (string, error) {
			result.Output = content
			findings, err := Read(content, in.Gates)
			if errors.Is(err, ErrUnusable) {
				return err.Error(), nil
			}
			if err == nil {
				_, err = r.Artifacts.Write(ctx, job.Step, findings)
			}
			return "", err
		}},
		MaxSteps: lower(budget.ModelCalls, job.MaxSteps), MaxTime: limit, MaxQuiet: lower(time.Duration(budget.QuietMinutes)*time.Minute, job.MaxQuiet),
		Until: job.Until,
	})
	return result, err
}

func (r *Reviewer) inputs(ctx context.Context, job Job) (Input, error) {
	in := Input{Title: job.Title, Body: job.Body}
	refs, err := r.Artifacts.Begin(ctx, job.Step, r.Agent.Inputs, r.Agent.Trifecta.UntrustedContent)
	if err != nil {
		return in, err
	}
	for _, ref := range refs {
		_, content, err := r.Artifacts.Read(ctx, job.Run, job.Step, ref.ID)
		if err != nil {
			return in, err
		}
		switch ref.Kind {
		case definition.Diff:
			err = json.Unmarshal(content, &in.Diff)
		case definition.GateResults:
			err = json.Unmarshal(content, &in.Gates)
		case definition.Plan:
			err = json.Unmarshal(content, &in.Plan)
		}
		if err != nil {
			return in, fmt.Errorf("artifact %s: %w", ref.Kind, err)
		}
	}
	if in.Diff.Tree == "" || in.Gates.Tree != in.Diff.Tree {
		return in, errors.New("the results of the gates are not about this change")
	}
	return in, nil
}

// checkout puts the version before the change in the sandbox, as the only commit
// of a new repository, and the change as a file next to it. History and remotes
// are left out: they could have the answer to what is asked. Author and date are
// fixed, so that a replay sees the same commit.
//
// A second call changes nothing, because the agent can already work.
func checkout(ctx context.Context, sandboxes sandbox.Provider, id string, files func(context.Context, io.Writer) error, patch []byte, start string) error {
	const (
		marker = environment.Workspace + "/.checked-out"
		unpack = `if test -e ` + marker + `; then exec cat >/dev/null; fi; tar -C ` + environment.Checkout + ` -xf -`
		commit = `if test -e ` + marker + `; then exec cat >/dev/null; fi; cat >` + PatchFile + `; printf %s "$0" >` + RunFile + `; chmod 755 ` + RunFile + `
export HOME=/tmp GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_AUTHOR_DATE='2026-01-01T00:00:00Z' GIT_COMMITTER_DATE='2026-01-01T00:00:00Z'
cd ` + environment.Checkout + `
rm -rf .git
git init --quiet --initial-branch=main
git add --all
git -c user.name=tada -c user.email=tada@tada.invalid commit --quiet --no-verify --allow-empty --message 'The version before the change'
touch ` + marker
	)
	reader, writer := io.Pipe()
	defer func() { _ = reader.Close() }() // ends the archive, also when the sandbox fails
	go func() { writer.CloseWithError(files(ctx, writer)) }()
	for _, step := range []struct {
		script string
		input  io.Reader
	}{{unpack, reader}, {commit, bytes.NewReader(patch)}} {
		var problem bytes.Buffer
		code, err := sandboxes.Exec(ctx, id, sandbox.Command{
			Args: []string{"bash", "-euo", "pipefail", "-c", step.script, start}, Stdin: step.input, Stderr: &limited{to: &problem, left: 4 << 10},
		})
		if err != nil {
			return err
		}
		if code != 0 {
			return fmt.Errorf("the checkout for the reviewer: exit code %d: %s", code, bytes.TrimSpace(problem.Bytes()))
		}
	}
	return nil
}

// starter is a script that runs its arguments with some variables. The agent
// itself has the real date, because its requests need it.
func starter(variables map[string]string) string {
	var script strings.Builder
	script.WriteString("#!/bin/sh\n")
	for _, name := range slices.Sorted(maps.Keys(variables)) {
		script.WriteString("export " + name + "='" + strings.ReplaceAll(variables[name], "'", `'\''`) + "'\n")
	}
	return script.String() + "exec \"$@\"\n"
}

// limited drops what is too much, because a sandbox can print without an end.
type limited struct {
	to   *bytes.Buffer
	left int
}

func (l *limited) Write(data []byte) (int, error) {
	part := data[:min(len(data), l.left)]
	l.left -= len(part)
	l.to.Write(part)
	return len(data), nil
}
