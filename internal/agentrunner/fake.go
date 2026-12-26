package agentrunner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"tada/internal/executor"
)

// FakeJob is the input of the fake agent.
type FakeJob struct {
	Steps    []FakeStep
	MaxSteps int
	// For Ask
	Model, Gateway, Token, System, Task string
	// For commands: $TOOL_GATEWAY and $TOOL_TOKEN
	ToolGateway, ToolToken string
}

// FakeStep has one of these.
type FakeStep struct {
	Say     string `json:"say,omitempty"`     // text of the agent
	Run     string `json:"run,omitempty"`     // a shell command in the workspace
	Message bool   `json:"message,omitempty"` // wait for a message, if none came before; it is $MESSAGE in commands
	Ask     bool   `json:"ask,omitempty"`     // ask the model, and say its answer
	Fail    string `json:"fail,omitempty"`    // end with this problem
}

// FakeLine is a line that the fake agent writes or reads.
type FakeLine struct {
	Time  time.Time      `json:"time,omitzero"`
	Event executor.Event `json:"event,omitzero"`
	Type  string         `json:"type"` // of the event, or end, or interrupt
	// For end
	Reason executor.Reason `json:"reason,omitempty"`
	Detail string          `json:"detail,omitempty"`
}

// FakeEnd is the type of the last line.
const FakeEnd = "end"

// FakeInterrupt is the type of a line that stops the agent.
const FakeInterrupt = "interrupt"

// fakeAgent follows a script instead of a model. It behaves like an agent that
// is a command: it reads its job at the start, writes its events to a file, and
// ends.
func fakeAgent(in io.Reader, out io.Writer, inbox string) error {
	var job FakeJob
	if err := json.NewDecoder(in).Decode(&job); err != nil {
		return err
	}
	var failed error
	write := func(line FakeLine) {
		line.Time = time.Now().UTC()
		failed = errors.Join(failed, json.NewEncoder(out).Encode(line))
	}
	event := func(kind executor.EventType, e executor.Event) { write(FakeLine{Type: string(kind), Event: e}) }
	end := func(reason executor.Reason, detail string) error {
		write(FakeLine{Type: FakeEnd, Reason: reason, Detail: detail})
		return failed
	}
	event(executor.Message, executor.Event{Text: job.Task})

	ctx, interrupt := context.WithCancel(context.Background())
	messages := make(chan string, 100)
	go follow(inbox, func(line FakeLine) {
		if line.Type == FakeInterrupt {
			interrupt()
			return
		}
		messages <- line.Event.Text
	})

	message, unread := "", false
	receive := func(text string) {
		message, unread = text, true
		event(executor.Message, executor.Event{Text: text})
	}
	for i, step := range job.Steps {
		for waiting := true; waiting; { // between two steps, as other agents do
			select {
			case text := <-messages:
				receive(text)
			default:
				waiting = false
			}
		}
		if job.MaxSteps > 0 && i >= job.MaxSteps {
			return end(executor.OverLimit, fmt.Sprintf("the limit of %d steps", job.MaxSteps))
		}
		call := fmt.Sprintf("call-%d", i+1)
		switch {
		case step.Fail != "":
			event(executor.Problem, executor.Event{Text: step.Fail})
			return end(executor.Failed, step.Fail)
		case step.Say != "":
			event(executor.Answer, executor.Event{Text: step.Say})
		case step.Message:
			if !unread {
				select {
				case text := <-messages:
					receive(text)
				case <-ctx.Done():
				}
			}
			unread = false
		case step.Run != "":
			event(executor.ToolCall, executor.Event{Tool: "terminal", Call: call, Text: step.Run})
			output, err := fakeCommand(ctx, step.Run, "MESSAGE="+message, "TOOL_GATEWAY="+job.ToolGateway, "TOOL_TOKEN="+job.ToolToken)
			if ctx.Err() == nil {
				event(executor.ToolResult, executor.Event{Tool: "terminal", Call: call, Text: output, Failed: err != nil})
			}
		case step.Ask:
			answer, err := job.ask(ctx)
			if ctx.Err() == nil && err != nil {
				event(executor.Problem, executor.Event{Text: err.Error()})
				return end(executor.Failed, err.Error())
			}
			event(executor.Answer, executor.Event{Text: answer})
		}
		if ctx.Err() != nil {
			return end(executor.Interrupted, "")
		}
	}
	return end(executor.Finished, "")
}

func fakeCommand(ctx context.Context, script string, env ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "bash", "-c", script)
	cmd.Dir = executor.Repo
	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// ask sends the task to the model, always as the first call of a conversation.
func (job FakeJob) ask(ctx context.Context) (string, error) {
	body, err := json.Marshal(map[string]any{
		"model": job.Model, "max_tokens": 1000, "system": job.System,
		"messages": []any{map[string]string{"role": "user", "content": job.Task}},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, job.Gateway+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("X-Api-Key", job.Token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Transport: &http.Transport{}}).Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the model answered with status %d: %s", resp.StatusCode, data)
	}
	var answer struct{ Content []struct{ Text string } }
	if err := json.Unmarshal(data, &answer); err != nil {
		return "", err
	}
	var text strings.Builder
	for _, block := range answer.Content {
		text.WriteString(block.Text)
	}
	return text.String(), nil
}

// follow reads the lines of a file that grows.
func follow(path string, each func(FakeLine)) {
	var f *os.File
	for {
		var err error
		if f, err = os.Open(path); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	reader, partial := bufio.NewReader(f), ""
	for {
		text, err := reader.ReadString('\n')
		partial += text
		if err != nil {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		var line FakeLine
		if json.Unmarshal([]byte(partial), &line) == nil {
			each(line)
		}
		partial = ""
	}
}
