package modelgateway

import (
	"encoding/json"
	"fmt"
)

// The parts of chat completions that are the same at every provider with this
// format. What a message looks like differs, above all its thinking, so each
// provider has that in its own file.

type (
	chatTool struct {
		Type     string       `json:"type"`
		Function chatFunction `json:"function"`
	}
	chatFunction struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
		Parameters  any    `json:"parameters,omitempty"`
	}
	chatCall struct {
		ID       string `json:"id"`
		Type     string `json:"type,omitempty"`
		Function struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"` // a string with JSON, or an object
		} `json:"function"`
	}
	// chatAnswer is an answer with messages of the type M.
	chatAnswer[M any] struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Choices []struct {
			Message      M      `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Usage *struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
			Details          struct {
				CachedTokens int64 `json:"cached_tokens"`
			} `json:"prompt_tokens_details"`
		} `json:"usage"`
	}
)

func toChatTools(tools []Tool) (out []chatTool) {
	for _, t := range tools {
		out = append(out, chatTool{Type: "function", Function: chatFunction{Name: t.Name, Description: t.Description, Parameters: t.InputSchema}})
	}
	return out
}

func toChatCall(b Block) (chatCall, error) {
	call := chatCall{ID: b.ID, Type: "function"}
	call.Function.Name = b.Name
	arguments, err := encode(string(b.Input))
	call.Function.Arguments = arguments
	return call, err
}

// chatResult is the text of the result of a tool. The format has no field for a
// result that is an error.
func chatResult(b Block) string {
	if b.IsError {
		return "Error: " + b.Content.text()
	}
	return b.Content.text()
}

// fromChat reads an answer, and returns its only message for the content. The
// answer has the usage also with an error, because it must be paid for.
func fromChat[M any](body []byte) (Answer, M, error) {
	out := Answer{Type: "message", Role: "assistant", Content: []Block{}}
	var in chatAnswer[M]
	var none M
	if err := json.Unmarshal(body, &in); err != nil {
		return out, none, fmt.Errorf("the answer cannot be read: %w", err)
	}
	out.ID, out.Model = in.ID, in.Model
	if u := in.Usage; u != nil {
		out.Usage = &Usage{Input: u.PromptTokens - u.Details.CachedTokens, CacheRead: u.Details.CachedTokens, Output: u.CompletionTokens}
	}
	if len(in.Choices) != 1 {
		return out, none, fmt.Errorf("the answer has %d choices", len(in.Choices))
	}
	switch reason := in.Choices[0].FinishReason; reason {
	case "stop":
		out.StopReason = "end_turn"
	case "tool_calls":
		out.StopReason = "tool_use"
	case "length", "model_length":
		out.StopReason = StopCutOff
	default:
		return out, none, fmt.Errorf("the answer ended with %q", reason)
	}
	return out, in.Choices[0].Message, nil
}

func fromChatCalls(calls []chatCall) (out []Block) {
	for _, c := range calls {
		raw := c.Function.Arguments
		var text string
		if json.Unmarshal(raw, &text) == nil {
			raw = json.RawMessage(text)
		}
		out = append(out, Block{Type: blockToolUse, ID: c.ID, Name: c.Function.Name, Input: raw})
	}
	return out
}
