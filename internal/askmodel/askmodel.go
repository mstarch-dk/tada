// Package askmodel sends one question to one model, without an agent. With Ask,
// the request leaves from a sandbox that reaches nothing but model-gateway, for
// whoever has no way there. With Send, the caller has one. The gateway counts and
// limits both like any call of a run.
package askmodel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"tada/internal/environment"
	"tada/internal/sandbox"
)

// maxReply is what is read of an answer, in bytes.
const maxReply = 4 << 20

type (
	// Message is a part of a conversation.
	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	// Request is a question in Anthropic's format, which model-gateway takes for
	// every model.
	Request struct {
		Model     string    `json:"model"`
		MaxTokens int64     `json:"max_tokens"`
		System    string    `json:"system"`
		Messages  []Message `json:"messages"`
	}
)

// Answer is the text of a model. It is not complete unless Stop is EndTurn.
type Answer struct{ Text, Stop string }

// EndTurn is the Stop of a complete answer.
const EndTurn = "end_turn"

// From is where a question comes from.
type From struct {
	Sandboxes sandbox.Provider
	Snapshot  environment.Snapshot // any one with bash and curl
	Gateway   string               // address of model-gateway in the sandbox
	ID        string               // of the sandbox: the step
	Token     string               // of a run, for model-gateway
	Limit     time.Duration        // for the answer
}

// Lifetime of the sandbox for a question with this limit.
func Lifetime(limit time.Duration) time.Duration { return limit + 10*time.Minute }

// Ask sends the question, waits for the answer and removes the sandbox.
func Ask(ctx context.Context, from From, question Request) (_ Answer, err error) {
	request, err := json.Marshal(question)
	if err != nil {
		return Answer{}, err
	}
	if err := from.Sandboxes.Create(ctx, from.ID, spec(from)); err != nil {
		return Answer{}, err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		err = errors.Join(err, from.Sandboxes.Remove(ctx, from.ID))
	}()
	// The token comes in the first line of the input, and the request after it.
	const send = `IFS= read -r token && exec curl -q -sS --fail-with-body --max-time "$1" --header "Content-Type: application/json" --header "X-Api-Key: $token" --data-binary @- "$0"`
	var out, problem bytes.Buffer
	code, err := from.Sandboxes.Exec(ctx, from.ID, sandbox.Command{
		Args:   []string{"bash", "-c", send, from.Gateway + "/v1/messages", fmt.Sprint(int(from.Limit.Seconds()))},
		Stdin:  io.MultiReader(strings.NewReader(from.Token+"\n"), bytes.NewReader(request)),
		Stdout: &limited{to: &out, left: maxReply}, Stderr: &limited{to: &problem, left: 4 << 10},
	})
	if err != nil {
		return Answer{}, err
	}
	if code != 0 {
		return Answer{}, fmt.Errorf("model-gateway: %.1000s %.1000s", strings.TrimSpace(out.String()), strings.TrimSpace(problem.String()))
	}
	return read(out.Bytes())
}

// Refused is what model-gateway says about a question that it did not answer. The
// message is its own, and has nothing of the provider in it.
type Refused struct{ Message string }

func (r Refused) Error() string { return r.Message }

// Send sends the question straight to model-gateway, at this address.
func Send(ctx context.Context, client *http.Client, gateway, token string, question Request) (Answer, error) {
	body, err := json.Marshal(question)
	if err != nil {
		return Answer{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, gateway+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Answer{}, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Api-Key", token)
	response, err := client.Do(request)
	if err != nil {
		return Answer{}, err
	}
	defer func() { _ = response.Body.Close() }()
	reply, err := io.ReadAll(io.LimitReader(response.Body, maxReply))
	if err != nil {
		return Answer{}, err
	}
	if response.StatusCode == http.StatusOK {
		return read(reply)
	}
	var problem struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(reply, &problem) != nil || problem.Error.Message == "" {
		return Answer{}, fmt.Errorf("model-gateway: status %d", response.StatusCode)
	}
	return Answer{}, Refused{Message: problem.Error.Message}
}

func read(reply []byte) (Answer, error) {
	var message struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StopReason string `json:"stop_reason"`
	}
	if err := json.Unmarshal(reply, &message); err != nil {
		return Answer{}, fmt.Errorf("the answer of model-gateway cannot be read: %w", err)
	}
	var text strings.Builder
	for _, block := range message.Content {
		if block.Type == "text" {
			text.WriteString(block.Text + "\n")
		}
	}
	return Answer{Text: text.String(), Stop: message.StopReason}, nil
}

func spec(from From) sandbox.Spec {
	spec := from.Snapshot.Sandbox(Lifetime(from.Limit), false)
	spec.Services, spec.Sidecars = []string{"model-gateway"}, nil
	spec.Env = nil
	spec.Limits = sandbox.Limits{CPU: 1, Memory: 256 << 20, Processes: 128}
	spec.Writable = []sandbox.Dir{{Path: "/tmp", Size: 16 << 20}}
	return spec
}

// limited passes on only so many bytes and drops the rest, because the output of
// a sandbox can be endless.
type limited struct {
	to   io.Writer
	left int
}

func (l *limited) Write(data []byte) (int, error) {
	if part := data[:min(len(data), l.left)]; len(part) > 0 {
		l.left -= len(part)
		if _, err := l.to.Write(part); err != nil {
			return 0, err
		}
	}
	return len(data), nil
}
