// Package openhands runs the OpenHands agent server (ADR-0003). The server is
// the main process of the sandbox and listens only there; requests go through
// agent-runner. Its API has no key: everything in the sandbox runs as the same
// user, so the agent could read one.
//
// The names and formats here were tried with version 1.73.1. The project
// releases several times a week, so run `make agentrun-test` after a change.
package openhands

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"tada/internal/agentrunner"
	"tada/internal/executor"
	"tada/internal/modelgateway/calltime"
	"tada/internal/sandbox"
)

// ServerPath is the server in every image with an agent.
const ServerPath = "/opt/tada/bin/openhands-agent-server"

const (
	address   = "http://127.0.0.1:8000"
	startTime = 3 * time.Minute // of the server; under gVisor it takes about 20 seconds
	maxAnswer = 32000           // tokens; the limit of model-gateway
)

// models that OpenHands was tried with through model-gateway.
var models = []string{"claude-sonnet-5-5", "mistral-5-flash", "zai-org/GLM-5.3"}

// Executor implements executor.Executor.
type Executor struct{ runner executor.Runner }

var _ executor.Executor = (*Executor)(nil)

// New returns the executor.
func New(sandboxes sandbox.Provider) *Executor {
	return &Executor{executor.Runner{Sandboxes: sandboxes}}
}

// Name implements executor.Executor.
func (e *Executor) Name() string { return "openhands" }

// Supports implements executor.Executor.
func (e *Executor) Supports(model string) bool { return slices.Contains(models, model) }

// Command implements executor.Executor. The variables are for the server, and
// commands of the agent see them too.
func (e *Executor) Command() []string {
	return []string{
		executor.RunnerPath, "init", "env",
		"OH_ENABLE_VSCODE=false", "OH_PRELOAD_TOOLS=false", "OPENHANDS_SUPPRESS_BANNER=1", "LOG_JSON=true", "LC_ALL=C.UTF-8",
		ServerPath,
	}
}

// Prepare implements executor.Executor.
func (e *Executor) Prepare(ctx context.Context, id string, job executor.Job) (executor.Versions, error) {
	tools, err := e.runner.Prepare(ctx, id, job.Source)
	if err != nil {
		return executor.Versions{}, err
	}
	for started := time.Now(); ; {
		response, err := e.send(ctx, id, http.MethodGet, "/health", nil)
		if err != nil {
			return executor.Versions{}, err
		}
		if response.Status == http.StatusOK {
			break
		}
		if time.Since(started) > startTime {
			return executor.Versions{}, fmt.Errorf("the agent server does not start: status %d", response.Status)
		}
		select {
		case <-ctx.Done():
			return executor.Versions{}, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	var info struct {
		Version string
		SDK     string `json:"sdk_version"`
		Tools   string `json:"tools_version"`
		Python  string `json:"python_version"`
	}
	if err := e.api(ctx, id, http.MethodGet, "/server_info", nil, &info); err != nil {
		return executor.Versions{}, err
	}
	if info.Version == "" {
		return executor.Versions{}, errors.New("the agent server does not name its version")
	}
	tools["openhands-sdk"], tools["openhands-tools"], tools["openhands-python"] = info.SDK, info.Tools, info.Python
	return executor.Versions{Agent: info.Version, Tools: tools}, nil
}

// Start implements executor.Executor. For an id that exists, the server returns
// the conversation as it is.
func (e *Executor) Start(ctx context.Context, id string, job executor.Job) error {
	llm := func(purpose string) map[string]any {
		return map[string]any{
			"model": "anthropic/" + job.Model, "base_url": job.Gateway, "api_key": job.Token, "usage_id": purpose,
			"stream": false, "max_output_tokens": cmp.Or(job.MaxAnswer, maxAnswer),
			"timeout": int(calltime.Agent.Seconds()),
		}
	}
	request := map[string]any{
		"conversation_id": conversation(id),
		"workspace":       map[string]any{"kind": "LocalWorkspace", "working_dir": executor.Repo},
		"agent": map[string]any{
			"kind": "Agent", "llm": llm("agent"),
			"tools":     []any{map[string]any{"name": "terminal"}, map[string]any{"name": "file_editor"}, map[string]any{"name": "task_tracker"}},
			"condenser": map[string]any{"kind": "LLMSummarizingCondenser", "llm": llm("condenser")},
			// Nothing may come from the repository or from the home directory. The
			// values below are the defaults today.
			"mcp_config": servers(job),
			"agent_context": map[string]any{
				"system_message_suffix": job.System, "skills": []any{},
				"load_user_skills": false, "load_public_skills": false, "load_memory": false,
			},
		},
		"hook_config": nil, "plugins": nil, "autotitle": false, "worktree": false,
		"max_iterations":  job.MaxSteps,
		"initial_message": message(job.Task, true),
	}
	return e.api(ctx, id, http.MethodPost, "/api/conversations", request, nil)
}

// servers has agentgateway, which gives its tools their names. If it does not
// answer, OpenHands goes on without them.
func servers(job executor.Job) map[string]any {
	if job.ToolToken == "" {
		return map[string]any{}
	}
	return map[string]any{"tada": map[string]any{
		"url": job.ToolGateway, "transport": "http", "headers": map[string]string{"Authorization": "Bearer " + job.ToolToken},
	}}
}

// conversation is the id of the only conversation in a sandbox.
func conversation(id string) string {
	return uuid.NewSHA1(uuid.Nil, []byte("tada:"+id)).String()
}

func message(text string, run bool) map[string]any {
	return map[string]any{"role": "user", "run": run, "content": []any{map[string]any{"type": "text", "text": text}}}
}

// state of the conversation, in the words of OpenHands.
func (e *Executor) state(ctx context.Context, id string) (string, error) {
	var info struct {
		Status string `json:"execution_status"`
	}
	err := e.api(ctx, id, http.MethodGet, "/api/conversations/"+conversation(id), nil, &info)
	return info.Status, err
}

// ended is false for idle, which is the state before the first step.
func ended(status string) bool { return status != "running" && status != "idle" }

type page struct {
	Items []json.RawMessage
	Next  string `json:"next_page_id"`
}

func (e *Executor) page(ctx context.Context, id, query string) (page, error) {
	var p page
	return p, e.api(ctx, id, http.MethodGet, "/api/conversations/"+conversation(id)+"/events/search?limit=100"+query, nil, &p)
}

// Events implements executor.Executor. The position is the id of the last event.
func (e *Executor) Events(ctx context.Context, id, after string) (executor.Batch, error) {
	// First, so that nothing is missing when it says that the agent ended.
	status, err := e.state(ctx, id)
	if err != nil {
		return executor.Batch{}, err
	}
	p, err := e.page(ctx, id, "&page_id="+url.QueryEscape(after))
	if err != nil {
		return executor.Batch{}, err
	}
	batch := executor.Batch{Next: after, Ended: ended(status)}
	for i, raw := range p.Items {
		var item event
		if err := json.Unmarshal(raw, &item); err != nil {
			return executor.Batch{}, fmt.Errorf("%w: an event cannot be read: %w", executor.ErrHistory, err)
		}
		if i == 0 && after != "" {
			// A page begins with the event that it is asked for. For an id that
			// does not exist, the server begins at the start without an error.
			if item.ID != after {
				return executor.Batch{}, executor.ErrHistory
			}
			continue
		}
		batch.Raw, batch.Next = append(batch.Raw, raw), item.ID
		if translated, ok := item.translate(); ok {
			batch.Events = append(batch.Events, translated)
		}
	}
	if after != "" && len(p.Items) == 0 {
		return executor.Batch{}, executor.ErrHistory
	}
	return batch, nil
}

type content []struct{ Text string }

func (c content) String() string {
	var texts []string
	for _, part := range c {
		texts = append(texts, part.Text)
	}
	return strings.Join(texts, "\n")
}

// event has the fields of all kinds of events that tada shows.
type event struct {
	ID, Kind, Source string
	Timestamp        string
	LLMMessage       struct{ Content content } `json:"llm_message"`
	ToolName         string                    `json:"tool_name"`
	ToolCallID       string                    `json:"tool_call_id"`
	Action           struct{ Kind, Message string }
	ToolCall         struct{ Arguments string } `json:"tool_call"`
	Observation      struct {
		Content  content
		IsError  bool `json:"is_error"`
		ExitCode *int `json:"exit_code"`
	}
	Error        string
	Code, Detail string
}

func (i event) translate() (executor.Event, bool) {
	out := executor.Event{Tool: i.ToolName, Call: i.ToolCallID}
	// The time has no zone in some events; then it is UTC.
	out.Time, _ = time.Parse(time.RFC3339Nano, strings.TrimSuffix(strings.TrimSuffix(i.Timestamp, "+00:00"), "Z")+"Z")
	switch i.Kind {
	case "MessageEvent":
		out.Type, out.Text = executor.Answer, i.LLMMessage.Content.String()
		if i.Source == "user" {
			out.Type = executor.Message
		}
	case "ActionEvent":
		out.Type, out.Text = executor.ToolCall, i.ToolCall.Arguments
		if i.Action.Kind == "FinishAction" {
			out.Type, out.Text, out.Tool, out.Call = executor.Answer, i.Action.Message, "", ""
		}
	case "ObservationEvent":
		out.Type, out.Text = executor.ToolResult, i.Observation.Content.String()
		out.Failed = i.Observation.IsError || i.Observation.ExitCode != nil && *i.Observation.ExitCode != 0
	case "AgentErrorEvent":
		out.Type, out.Text, out.Failed = executor.ToolResult, i.Error, true
	case "ConversationErrorEvent":
		out.Type, out.Text = executor.Problem, i.Code+": "+i.Detail
	default:
		return executor.Event{}, false // such as the state of the conversation, which is in the raw events
	}
	return out, true
}

// Send implements executor.Executor.
func (e *Executor) Send(ctx context.Context, id string, input executor.Input) error {
	path := "/api/conversations/" + conversation(id)
	if input.Interrupt {
		return e.api(ctx, id, http.MethodPost, path+"/interrupt", nil, nil)
	}
	status, err := e.state(ctx, id)
	if err != nil {
		return err
	}
	if ended(status) {
		return executor.ErrEnded
	}
	// Without "run", a message that comes too late does not wake an agent that
	// tada counts as ended.
	return e.api(ctx, id, http.MethodPost, path+"/events", message(input.Message, false), nil)
}

// Result implements executor.Executor.
func (e *Executor) Result(ctx context.Context, id string) (executor.Result, error) {
	status, err := e.state(ctx, id)
	if err != nil {
		return executor.Result{}, err
	}
	result := executor.Result{Reason: executor.Failed, Detail: "OpenHands ended with the status " + status}
	switch status {
	case "running", "idle":
		return executor.Result{}, errors.New("the agent still works")
	case "finished":
		result = executor.Result{Reason: executor.Finished}
	case "paused":
		result = executor.Result{Reason: executor.Interrupted}
	case "stuck":
		result.Detail = "the agent repeated itself without progress"
	case "error":
		p, err := e.page(ctx, id, "&kind=ConversationErrorEvent")
		if err != nil {
			return executor.Result{}, err
		}
		if len(p.Items) > 0 {
			var last event
			if err := json.Unmarshal(p.Items[len(p.Items)-1], &last); err != nil {
				return executor.Result{}, err
			}
			result.Detail = last.Code + ": " + last.Detail
			if last.Code == "MaxIterationsReached" {
				result.Reason = executor.OverLimit
			}
		}
	}
	return e.runner.WithPatch(ctx, id, result)
}

func (e *Executor) send(ctx context.Context, id, method, path string, body any) (agentrunner.Response, error) {
	request := agentrunner.Request{Method: method, URL: address + path}
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return agentrunner.Response{}, err
		}
		request.Body = data
	}
	var response agentrunner.Response
	return response, e.runner.Call(ctx, id, "http", request, &response)
}

// api makes a call that must succeed.
func (e *Executor) api(ctx context.Context, id, method, path string, body, answer any) error {
	response, err := e.send(ctx, id, method, path, body)
	if err != nil {
		return err
	}
	if response.Status < 200 || response.Status > 299 {
		return fmt.Errorf("OpenHands: %s %s: status %d: %.1000s", method, path, response.Status, response.Body)
	}
	if answer == nil {
		return nil
	}
	if err := json.Unmarshal(response.Body, answer); err != nil {
		return fmt.Errorf("OpenHands: %s %s: %w", method, path, err)
	}
	return nil
}
