// Package executor is the interface to the agents that tada runs (ADR-0003).
// An agent works in a sandbox, and everything that tada knows about its program
// is in one implementation: package openhands wraps an HTTP server, package
// fake a process that writes a file, as command-line agents do.
//
// What an agent reports is a claim and not evidence. Package agentrun decides
// what a run was worth.
package executor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"tada/internal/changelimits"
)

// Directories of every sandbox with an agent. They are writable and start empty.
const (
	Workspace = "/workspace"      // the parent of Repo, because git replaces files there
	Repo      = "/workspace/repo" // the checkout
	Home      = "/home/agent"
)

// ErrEnded means that the agent no longer works, so it gets no message.
var ErrEnded = errors.New("the agent has ended")

// ErrHistory means that the events no longer contain the position. The agent
// can change its own history, so it is not read again from the start.
var ErrHistory = errors.New("the history of the agent was changed")

// Executor runs one kind of agent. The id is that of the sandbox, which has one
// agent. Every method can be repeated and called from another process than the
// one before: the agent does not depend on the caller. An error that wraps
// sandbox.ErrStopped or sandbox.ErrNotFound means that the agent is lost.
type Executor interface {
	// Name is recorded in the manifest.
	Name() string
	// Supports says whether the agent can work with a model. Anything else is
	// refused before a sandbox is made.
	Supports(model string) bool
	// Command is the main process of the sandbox.
	Command() []string

	// Prepare makes the workspace, and returns the versions for the manifest.
	// What was prepared before stays as it is.
	Prepare(ctx context.Context, id string, job Job) (Versions, error)
	// Start starts the agent, unless it was started before.
	Start(ctx context.Context, id string, job Job) error
	// Events returns what happened after a position. The first one is empty.
	Events(ctx context.Context, id, after string) (Batch, error)
	// Send gives the agent a message while it works, or stops it. Stopping an
	// agent that has ended is no error.
	Send(ctx context.Context, id string, input Input) error
	// Result says how the work of an agent ended that no longer works.
	Result(ctx context.Context, id string) (Result, error)
}

// Job is everything that an agent gets. All of it counts as known to the agent
// and to everything that it runs, so it has only credentials of the run.
type Job struct {
	Source Source

	// Model is the name at model-gateway, Gateway its address in the sandbox,
	// and Token the run token for it.
	Model, Gateway, Token string

	// ToolGateway is the address of MCP in the sandbox, and ToolToken the run
	// token for it. Both are empty for an agent without tools of tada. An agent
	// must also work when the address does not answer.
	ToolGateway, ToolToken string

	// System is what tada tells the agent about its work, and Task is the work.
	System, Task string

	MaxSteps  int // calls of the model
	MaxAnswer int // tokens of one answer; 0 for the default of the agent
}

// Source says what is in the workspace.
type Source struct {
	// Copy is a directory of the sandbox with a checkout, perhaps with installed
	// dependencies. If it is the place of the checkout itself, what is there
	// stays. Empty for none.
	Copy string `json:"copy,omitempty"`
	// Repository is an address for git, without credentials. Empty leaves what
	// Copy brought.
	Repository string `json:"repository,omitempty"`
	// Commit is checked out, as the branch Branch.
	Commit string `json:"commit,omitempty"`
	Branch string `json:"branch,omitempty"`
	// User and Token are for Repository. They are used once and not stored.
	User  string `json:"user,omitempty"`
	Token string `json:"token,omitempty"`
	// Context has the files with instructions and settings for agents, such as
	// AGENTS.md, from main of the product. Those in the checkout are replaced
	// by these, and the others removed (threat T02).
	Context map[string]string `json:"context,omitempty"`
}

// Versions of an executor and what belongs to it.
type Versions struct {
	Agent string
	Tools map[string]string
}

// Batch is a part of what happened.
type Batch struct {
	Events []Event
	// Raw are the events as the agent wrote them, also those that tada has no
	// type for.
	Raw []json.RawMessage
	// Next is the position after this batch.
	Next string
	// Ended means that the agent no longer works. More events can follow until
	// a batch has none.
	Ended bool
}

// Event in tada's own schema.
type Event struct {
	Time time.Time `json:"-"`
	Type EventType `json:"-"`
	Tool string    `json:"tool,omitempty"` // for ToolCall and ToolResult
	Call string    `json:"call,omitempty"` // links a result to its call
	Text string    `json:"text,omitempty"`
	// Failed means that the tool reported an error.
	Failed bool `json:"failed,omitempty"`
}

// EventType is a kind of event.
type EventType string

// Values of EventType.
const (
	Message    EventType = "message"     // to the agent
	Answer     EventType = "answer"      // text of the agent
	ToolCall   EventType = "tool_call"   // what the agent wants to do
	ToolResult EventType = "tool_result" // what came of it
	Problem    EventType = "problem"     // an error of the agent's program
)

// Input from a person.
type Input struct {
	Message   string
	Interrupt bool // stops the agent; Message is ignored
}

// Result is how the work of an agent ended.
type Result struct {
	Reason Reason
	Detail string // for people
	Patch  []byte // against the checkout as it was prepared; empty if nothing changed
	// LeftOut are files that were too large for the patch. Then it is not the
	// whole work, and Reason is not Finished.
	LeftOut []LeftOut
}

// Patch is the answer of agent-runner about the work of an agent.
type Patch struct {
	Patch   []byte
	LeftOut []LeftOut `json:",omitempty"`
}

// LeftOut is a changed file that is not in the patch.
type LeftOut struct {
	Path  string
	Bytes int64
}

// Missing says what is not in the patch, for a person. Empty: nothing.
func Missing(files []LeftOut) string {
	if len(files) == 0 {
		return ""
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = fmt.Sprintf("%s (%.1f MB)", f.Path, float64(f.Bytes)/(1<<20))
	}
	return "the change was too large to leave the sandbox. These files are not kept: " + changelimits.List(names)
}

// Reason why an agent stopped.
type Reason string

// Values of Reason. Finished says nothing about the quality of the work.
const (
	Finished    Reason = "finished"
	Interrupted Reason = "interrupted"
	OverLimit   Reason = "over_limit"
	Failed      Reason = "failed"
)
