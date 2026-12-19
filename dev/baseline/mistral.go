package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Mistral has no endpoint in Anthropic's format. This file translates, so that
// the agent has the same settings with every model. OpenHands could also talk
// to Mistral itself, but its LiteLLM 1.108.3 removes the earlier thinking,
// which Mistral says to send back.
//
// What the translation does not know is refused. A setting that disappears
// without an error has already cost a run.

// The part of Anthropic's format that the agent uses.
type (
	messagesRequest struct {
		Model         string          `json:"model"`
		MaxTokens     int64           `json:"max_tokens"`
		Messages      []messagesTurn  `json:"messages"`
		System        blocks          `json:"system"`
		StopSequences []string        `json:"stop_sequences"`
		Stream        bool            `json:"stream"` // always false, see checkRequest
		Temperature   *float64        `json:"temperature"`
		TopP          *float64        `json:"top_p"`
		Tools         []messagesTool  `json:"tools"`
		ToolChoice    *messagesChoice `json:"tool_choice"`
		OutputConfig  struct {
			Effort string `json:"effort"`
		} `json:"output_config"`
		CacheControl any `json:"cache_control"` // not needed, Mistral caches by itself
	}
	messagesTurn struct {
		Role    string `json:"role"`
		Content blocks `json:"content"`
	}
	messagesTool struct {
		Type         string          `json:"type"`
		Name         string          `json:"name"`
		Description  string          `json:"description"`
		InputSchema  json.RawMessage `json:"input_schema"`
		CacheControl any             `json:"cache_control"`
	}
	messagesChoice struct {
		Type            string `json:"type"`
		Name            string `json:"name"`
		DisableParallel bool   `json:"disable_parallel_tool_use"`
	}
	block struct {
		Type         string          `json:"type"`
		Text         string          `json:"text,omitempty"`
		Thinking     string          `json:"thinking,omitempty"`
		Signature    string          `json:"signature,omitempty"`
		ID           string          `json:"id,omitempty"`
		Name         string          `json:"name,omitempty"`
		Input        json.RawMessage `json:"input,omitempty"`
		ToolUseID    string          `json:"tool_use_id,omitempty"`
		Content      blocks          `json:"content,omitempty"`
		IsError      bool            `json:"is_error,omitempty"`
		CacheControl any             `json:"cache_control,omitempty"`
	}
	messagesAnswer struct {
		ID           string  `json:"id"`
		Type         string  `json:"type"`
		Role         string  `json:"role"`
		Model        string  `json:"model"`
		Content      []block `json:"content"`
		StopReason   string  `json:"stop_reason"`
		StopSequence *string `json:"stop_sequence"`
		Usage        *usage  `json:"usage,omitempty"`
	}
)

// blocks is content, which can also be written as one string.
type blocks []block

func (b *blocks) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		*b = blocks{{Type: "text", Text: text}}
		return nil
	}
	return decodeStrict(data, (*[]block)(b))
}

// text joins blocks that may only be text.
func (b blocks) text() (string, error) {
	var parts []string
	for _, e := range b {
		if e.Type != "text" {
			return "", fmt.Errorf("content of type %q cannot be translated here", e.Type)
		}
		parts = append(parts, e.Text)
	}
	return strings.Join(parts, "\n"), nil
}

// The part of Mistral's format that is needed.
type (
	chatRequest struct {
		Model             string        `json:"model"`
		Messages          []chatMessage `json:"messages"`
		MaxTokens         int64         `json:"max_tokens,omitempty"`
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
		Content    chunks     `json:"content"`
		ToolCalls  []chatCall `json:"tool_calls,omitempty"`
		ToolCallID string     `json:"tool_call_id,omitempty"`
		Name       string     `json:"name,omitempty"`
	}
	chunk struct {
		Type     string  `json:"type"`
		Text     string  `json:"text,omitempty"`
		Thinking []chunk `json:"thinking,omitempty"`
	}
	chatTool struct {
		Type     string       `json:"type"`
		Function chatFunction `json:"function"`
	}
	chatFunction struct {
		Name        string          `json:"name"`
		Description string          `json:"description,omitempty"`
		Parameters  json.RawMessage `json:"parameters,omitempty"`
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

// chunks is content, which is a string unless there is thinking in it.
type chunks []chunk

func (c chunks) MarshalJSON() ([]byte, error) {
	switch {
	case len(c) == 0:
		return []byte(`""`), nil
	case len(c) == 1 && c[0].Type == "text":
		return json.Marshal(c[0].Text)
	}
	return json.Marshal([]chunk(c))
}

func (c *chunks) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		*c = nil
		if text != "" {
			*c = chunks{{Type: "text", Text: text}}
		}
		return nil
	}
	return json.Unmarshal(data, (*[]chunk)(c))
}

func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// toMistral translates a request that checkRequest has accepted.
func toMistral(body []byte, cacheKey string) ([]byte, error) {
	var in messagesRequest
	if err := decodeStrict(body, &in); err != nil {
		return nil, fmt.Errorf("cannot be translated for Mistral: %w", err)
	}
	// The model card recommends 1 for both.
	out := chatRequest{
		Model: in.Model, MaxTokens: in.MaxTokens, Stop: in.StopSequences, Temperature: 1, TopP: 1,
		ReasoningEffort: in.OutputConfig.Effort, PromptCacheKey: cacheKey,
	}
	if in.Temperature != nil {
		out.Temperature = *in.Temperature
	}
	if in.TopP != nil {
		out.TopP = *in.TopP
	}
	if len(in.System) > 0 {
		text, err := in.System.text()
		if err != nil {
			return nil, fmt.Errorf("system: %w", err)
		}
		out.Messages = append(out.Messages, chatMessage{Role: "system", Content: chunks{{Type: "text", Text: text}}})
	}
	names := map[string]string{} // of tools, by the id of the call
	for i, turn := range in.Messages {
		messages, err := turn.toMistral(names)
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
			return nil, fmt.Errorf("tool choice %q cannot be translated", c.Type)
		}
		if c.DisableParallel {
			out.ParallelToolCalls = new(bool)
		}
	}
	return encode(out)
}

func (turn messagesTurn) toMistral(names map[string]string) ([]chatMessage, error) {
	var tools []chatMessage // results come before the text of the same turn
	message := chatMessage{Role: turn.Role}
	for _, b := range turn.Content {
		switch {
		case b.Type == "text":
			if b.Text != "" {
				message.Content = append(message.Content, chunk{Type: "text", Text: b.Text})
			}
		case b.Type == "thinking" && turn.Role == "assistant":
			message.Content = append(message.Content, chunk{Type: "thinking", Thinking: []chunk{{Type: "text", Text: b.Thinking}}})
		case b.Type == "tool_use" && turn.Role == "assistant":
			names[b.ID] = b.Name
			call := chatCall{ID: b.ID, Type: "function"}
			call.Function.Name = b.Name
			arguments, err := json.Marshal(string(b.Input))
			if err != nil {
				return nil, err
			}
			call.Function.Arguments = arguments
			message.ToolCalls = append(message.ToolCalls, call)
		case b.Type == "tool_result" && turn.Role == "user":
			text, err := b.Content.text()
			if err != nil {
				return nil, fmt.Errorf("result of a tool: %w", err)
			}
			if b.IsError {
				text = "Error: " + text // Mistral has no field for it
			}
			tools = append(tools, chatMessage{Role: "tool", ToolCallID: b.ToolUseID, Name: names[b.ToolUseID], Content: chunks{{Type: "text", Text: text}}})
		default:
			return nil, fmt.Errorf("%q from %q cannot be translated", b.Type, turn.Role)
		}
	}
	if len(message.Content) == 0 && len(message.ToolCalls) == 0 {
		return tools, nil
	}
	return append(tools, message), nil
}

// fromMistral translates an answer. With an error, the result still has the
// usage if it is known, because the answer must be paid for.
func fromMistral(body []byte) (messagesAnswer, error) {
	out := messagesAnswer{Type: "message", Role: "assistant", Content: []block{}}
	var in chatAnswer
	if err := json.Unmarshal(body, &in); err != nil {
		return out, fmt.Errorf("answer from Mistral: %w", err)
	}
	out.ID, out.Model = in.ID, in.Model
	if u := in.Usage; u != nil {
		out.Usage = &usage{InputTokens: u.PromptTokens - u.Details.CachedTokens, CacheReadTokens: u.Details.CachedTokens, OutputTokens: u.CompletionTokens}
	}
	if len(in.Choices) != 1 {
		return out, fmt.Errorf("answer from Mistral with %d choices", len(in.Choices))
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
		return out, fmt.Errorf("answer from Mistral ended with %q", choice.FinishReason)
	}
	for _, c := range choice.Message.Content {
		switch c.Type {
		case "text":
			out.Content = append(out.Content, block{Type: "text", Text: c.Text})
		case "thinking":
			var thinking strings.Builder
			for _, part := range c.Thinking {
				if part.Type != "text" {
					return out, fmt.Errorf("thinking from Mistral with a part of type %q", part.Type)
				}
				thinking.WriteString(part.Text)
			}
			// LiteLLM expects a signature. Mistral has none.
			out.Content = append(out.Content, block{Type: "thinking", Thinking: thinking.String(), Signature: "mistral"})
		default:
			return out, fmt.Errorf("answer from Mistral with content of type %q", c.Type)
		}
	}
	for _, c := range choice.Message.ToolCalls {
		input, err := arguments(c.Function.Arguments)
		if err != nil {
			if out.StopReason == "max_tokens" {
				continue // the limit cut this call off
			}
			return out, fmt.Errorf("call of %s: %w", c.Function.Name, err)
		}
		out.Content = append(out.Content, block{Type: "tool_use", ID: c.ID, Name: c.Function.Name, Input: input})
	}
	return out, nil
}

// arguments returns the arguments of a tool call as a JSON object.
func arguments(raw json.RawMessage) (json.RawMessage, error) {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		raw = json.RawMessage(text)
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil || object == nil {
		return nil, errors.New("the arguments are not a JSON object")
	}
	return raw, nil
}
