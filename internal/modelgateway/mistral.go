package modelgateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// Mistral, approved for standard, and for eu through its EU endpoint only, which
// costs 10 % more (ADR-0017). Mistral may train on what it gets. Terms and
// prices checked on 2026-12-19 at
// https://docs.mistral.ai/models/mistral-5-flash. Not checked: whether the EU
// endpoint has this model. If not, calls at the level eu fail.
//
// Mistral does not accept Anthropic's format, so this file translates. OpenHands
// could talk to Mistral itself, but its LiteLLM removes the earlier thinking,
// which Mistral says to send back.
var _ = register(Provider{
	Name: "mistral",
	Models: []Model{{
		Name:      "mistral-5-flash",
		MaxTokens: 32000, // as for the others, to compare them; Mistral allows 256K
		Effort:    "high",
		Routes: []Route{
			{
				Levels:   []string{levelStandard},
				Endpoint: "https://api.mistral.ai/v1/chat/completions",
				Price:    Price{Input: euro(0.1785), CacheRead: euro(0.0213), CacheWrite: euro(0.1785), Output: euro(0.51)},
			},
			{
				Levels:   []string{levelEU},
				Endpoint: "https://api.eu.mistral.ai/v1/chat/completions",
				Price:    Price{Input: euro(0.19635), CacheRead: euro(0.02343), CacheWrite: euro(0.19635), Output: euro(0.561)},
			},
		},
	}},
	Authorize: func(h http.Header, key string) { h.Set("Authorization", "Bearer "+key) },
	Encode:    toMistral,
	Decode:    fromMistral,
	TooLong:   "maximum context length",
})

// The part of Mistral's format that is needed.
type (
	chatRequest struct {
		Model             string        `json:"model"`
		Messages          []chatMessage `json:"messages"`
		MaxTokens         int64         `json:"max_tokens"`
		Stop              []string      `json:"stop,omitempty"`
		Temperature       float64       `json:"temperature"`
		TopP              float64       `json:"top_p"`
		Tools             []chatTool    `json:"tools,omitempty"`
		ToolChoice        any           `json:"tool_choice,omitempty"`
		ParallelToolCalls *bool         `json:"parallel_tool_calls,omitempty"`
		ReasoningEffort   string        `json:"reasoning_effort,omitempty"`
		PromptCacheKey    string        `json:"prompt_cache_key,omitempty"`
	}
	chatMessage struct {
		Role       string     `json:"role"`
		Content    chatChunks `json:"content"`
		ToolCalls  []chatCall `json:"tool_calls,omitempty"`
		ToolCallID string     `json:"tool_call_id,omitempty"`
		Name       string     `json:"name,omitempty"`
	}
	chatChunk struct {
		Type     string      `json:"type"`
		Text     string      `json:"text,omitempty"`
		Thinking []chatChunk `json:"thinking,omitempty"`
	}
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
	chatAnswer struct {
		ID      string `json:"id"`
		Model   string `json:"model"`
		Choices []struct {
			Message      chatMessage `json:"message"`
			FinishReason string      `json:"finish_reason"`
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

// chatChunks is content, which is a string unless there is thinking in it.
type chatChunks []chatChunk

func (c chatChunks) MarshalJSON() ([]byte, error) {
	switch {
	case len(c) == 0:
		return []byte(`""`), nil
	case len(c) == 1 && c[0].Type == blockText:
		return encode(c[0].Text)
	}
	return encode([]chatChunk(c))
}

func (c *chatChunks) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		*c = nil
		if text != "" {
			*c = chatChunks{{Type: blockText, Text: text}}
		}
		return nil
	}
	return json.Unmarshal(data, (*[]chatChunk)(c))
}

func toMistral(in Request, runID string) (any, error) {
	if in.TopK != nil || in.Thinking != nil {
		return nil, errors.New("this model has no top_k and no thinking setting; the level is in output_config.effort")
	}
	// The model card recommends 1 for both. Cache marks are not needed: Mistral
	// caches by itself, and finds cached text better with a key.
	out := chatRequest{
		Model: in.Model, MaxTokens: in.MaxTokens, Stop: in.StopSequences, Temperature: 1, TopP: 1, PromptCacheKey: runID,
	}
	if in.OutputConfig != nil {
		out.ReasoningEffort = in.OutputConfig.Effort
	}
	if in.Temperature != nil {
		out.Temperature = *in.Temperature
	}
	if in.TopP != nil {
		out.TopP = *in.TopP
	}
	if len(in.System) > 0 {
		out.Messages = append(out.Messages, chatMessage{Role: "system", Content: chatChunks{{Type: blockText, Text: in.System.text()}}})
	}
	names := map[string]string{} // of tools, by the id of the call
	for i, turn := range in.Messages {
		messages, err := turnToMistral(turn, names)
		if err != nil {
			return nil, fmt.Errorf("message %d: %w", i, err)
		}
		out.Messages = append(out.Messages, messages...)
	}
	for _, t := range in.Tools {
		out.Tools = append(out.Tools, chatTool{Type: "function", Function: chatFunction{Name: t.Name, Description: t.Description, Parameters: t.InputSchema}})
	}
	if c := in.ToolChoice; c != nil {
		switch c.Type {
		case "auto", "any", "none":
			out.ToolChoice = c.Type
		case "tool":
			out.ToolChoice = chatTool{Type: "function", Function: chatFunction{Name: c.Name}}
		default:
			return nil, fmt.Errorf("this model has no tool choice %q", c.Type)
		}
		if c.DisableParallel {
			out.ParallelToolCalls = new(bool)
		}
	}
	return out, nil
}

func turnToMistral(turn Turn, names map[string]string) ([]chatMessage, error) {
	var results []chatMessage // come before the text of the same turn
	message := chatMessage{Role: turn.Role}
	for _, b := range turn.Content {
		switch b.Type {
		case blockText:
			if b.Text != "" {
				message.Content = append(message.Content, chatChunk{Type: blockText, Text: b.Text})
			}
		case blockThinking:
			message.Content = append(message.Content, chatChunk{Type: blockThinking, Thinking: []chatChunk{{Type: blockText, Text: b.Thinking}}})
		case blockToolUse:
			names[b.ID] = b.Name
			call := chatCall{ID: b.ID, Type: "function"}
			call.Function.Name = b.Name
			arguments, err := encode(string(b.Input))
			if err != nil {
				return nil, err
			}
			call.Function.Arguments = arguments
			message.ToolCalls = append(message.ToolCalls, call)
		case blockToolResult:
			text := b.Content.text()
			if b.IsError {
				text = "Error: " + text // Mistral has no field for it
			}
			results = append(results, chatMessage{Role: "tool", ToolCallID: b.ToolUseID, Name: names[b.ToolUseID], Content: chatChunks{{Type: blockText, Text: text}}})
		default:
			return nil, fmt.Errorf("this model has no content of type %q", b.Type)
		}
	}
	if len(message.Content) == 0 && len(message.ToolCalls) == 0 {
		return results, nil
	}
	return append(results, message), nil
}

func fromMistral(body []byte) (Answer, error) {
	out := Answer{Type: "message", Role: "assistant", Content: []Block{}}
	var in chatAnswer
	if err := json.Unmarshal(body, &in); err != nil {
		return out, fmt.Errorf("the answer cannot be read: %w", err)
	}
	out.ID, out.Model = in.ID, in.Model
	if u := in.Usage; u != nil {
		out.Usage = &Usage{Input: u.PromptTokens - u.Details.CachedTokens, CacheRead: u.Details.CachedTokens, Output: u.CompletionTokens}
	}
	if len(in.Choices) != 1 {
		return out, fmt.Errorf("the answer has %d choices", len(in.Choices))
	}
	choice := in.Choices[0]
	switch choice.FinishReason {
	case "stop":
		out.StopReason = "end_turn"
	case "tool_calls":
		out.StopReason = "tool_use"
	case "length", "model_length":
		out.StopReason = "max_tokens"
	default:
		return out, fmt.Errorf("the answer ended with %q", choice.FinishReason)
	}
	for _, c := range choice.Message.Content {
		switch c.Type {
		case blockText:
			out.Content = append(out.Content, Block{Type: blockText, Text: c.Text})
		case blockThinking:
			var thinking strings.Builder
			for _, part := range c.Thinking {
				if part.Type != blockText {
					return out, fmt.Errorf("the thinking has a part of type %q", part.Type)
				}
				thinking.WriteString(part.Text)
			}
			// LiteLLM expects a signature. Mistral has none.
			out.Content = append(out.Content, Block{Type: blockThinking, Thinking: thinking.String(), Signature: "mistral"})
		default:
			return out, fmt.Errorf("the answer has content of type %q", c.Type)
		}
	}
	for _, c := range choice.Message.ToolCalls {
		raw := c.Function.Arguments
		var text string
		if json.Unmarshal(raw, &text) == nil {
			raw = json.RawMessage(text)
		}
		input, err := object(raw)
		if err != nil {
			if out.StopReason == "max_tokens" {
				continue // the limit cut this call off
			}
			return out, fmt.Errorf("call of the tool %q: %w", c.Function.Name, err)
		}
		out.Content = append(out.Content, Block{Type: blockToolUse, ID: c.ID, Name: c.Function.Name, Input: input})
	}
	return out, nil
}
