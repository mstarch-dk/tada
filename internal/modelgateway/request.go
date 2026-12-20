package modelgateway

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Request is what an agent may send: the part of Anthropic's Messages format
// that tada supports. A provider gets a new request made from these fields, so
// nothing reaches it that is not named here. An unknown field is refused and
// not dropped, because a setting that disappears without an error has already
// cost a run.
type Request struct {
	Model         string        `json:"model"`
	MaxTokens     int64         `json:"max_tokens"`
	Messages      []Turn        `json:"messages"`
	System        Blocks        `json:"system,omitempty"`
	StopSequences []string      `json:"stop_sequences,omitempty"`
	Stream        bool          `json:"stream,omitempty"`
	Temperature   *float64      `json:"temperature,omitempty"`
	TopP          *float64      `json:"top_p,omitempty"`
	TopK          *int64        `json:"top_k,omitempty"`
	Tools         []Tool        `json:"tools,omitempty"`
	ToolChoice    *ToolChoice   `json:"tool_choice,omitempty"`
	Thinking      *Thinking     `json:"thinking,omitempty"`
	OutputConfig  *OutputConfig `json:"output_config,omitempty"`
	CacheControl  *CacheControl `json:"cache_control,omitempty"`
}

type (
	// Turn is one message of the conversation.
	Turn struct {
		Role    string `json:"role"`
		Content Blocks `json:"content"`
	}
	// Tool is a tool that the agent runs itself.
	Tool struct {
		Type         string        `json:"type,omitempty"`
		Name         string        `json:"name"`
		Description  string        `json:"description,omitempty"`
		InputSchema  any           `json:"input_schema"`
		CacheControl *CacheControl `json:"cache_control,omitempty"`
	}
	// ToolChoice says whether the model must use a tool.
	ToolChoice struct {
		Type            string `json:"type"`
		Name            string `json:"name,omitempty"`
		DisableParallel bool   `json:"disable_parallel_tool_use,omitempty"`
	}
	// Thinking turns thinking on and off. How much is in OutputConfig.
	Thinking struct {
		Type         string `json:"type"`
		BudgetTokens int64  `json:"budget_tokens,omitempty"`
		Display      string `json:"display,omitempty"`
	}
	// OutputConfig has the thinking level.
	OutputConfig struct {
		Effort string `json:"effort,omitempty"`
	}
	// CacheControl marks the end of a part that the provider may cache. A
	// longer time to live has another price and is refused.
	CacheControl struct {
		Type string `json:"type"`
	}
	// Block is a part of a message. Which fields it has depends on its type.
	Block struct {
		Type         string          `json:"type"`
		Text         string          `json:"text"`
		Thinking     string          `json:"thinking"`
		Signature    string          `json:"signature"`
		Data         string          `json:"data"`
		ID           string          `json:"id"`
		Name         string          `json:"name"`
		Input        json.RawMessage `json:"input"`
		ToolUseID    string          `json:"tool_use_id"`
		Content      Blocks          `json:"content"`
		IsError      bool            `json:"is_error"`
		CacheControl *CacheControl   `json:"cache_control"`
	}
	// Blocks is content, which can also be written as one string.
	Blocks []Block
)

// Types of blocks.
const (
	blockText             = "text"
	blockThinking         = "thinking"
	blockRedactedThinking = "redacted_thinking"
	blockToolUse          = "tool_use"
	blockToolResult       = "tool_result"
)

// UnmarshalJSON also accepts a string.
func (b *Blocks) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var text string
		if err := json.Unmarshal(data, &text); err != nil {
			return err
		}
		*b = Blocks{{Type: blockText, Text: text}}
		return nil
	}
	return decodeStrict(data, (*[]Block)(b))
}

// MarshalJSON writes the fields that the type has, also when they are empty:
// providers need the empty text of a thinking block back.
func (b Block) MarshalJSON() ([]byte, error) {
	out := map[string]any{"type": b.Type}
	switch b.Type {
	case blockText:
		out["text"] = b.Text
	case blockThinking:
		out["thinking"], out["signature"] = b.Thinking, b.Signature
	case blockRedactedThinking:
		out["data"] = b.Data
	case blockToolUse:
		out["id"], out["name"], out["input"] = b.ID, b.Name, b.Input
	case blockToolResult:
		out["tool_use_id"] = b.ToolUseID
		if len(b.Content) > 0 {
			out["content"] = b.Content
		}
		if b.IsError {
			out["is_error"] = true
		}
	default:
		return nil, fmt.Errorf("content of type %q is not allowed", b.Type)
	}
	if b.CacheControl != nil {
		out["cache_control"] = b.CacheControl
	}
	return encode(out)
}

// text joins blocks that are known to be text.
func (b Blocks) text() string {
	var parts []string
	for _, e := range b {
		parts = append(parts, e.Text)
	}
	return strings.Join(parts, "\n")
}

func (b Blocks) only(where string, types ...string) error {
	for _, e := range b {
		allowed := false
		for _, t := range types {
			allowed = allowed || e.Type == t
		}
		switch {
		case !allowed:
			// Among others images and documents, which the provider could
			// fetch from any address, and the results of tools that ran there.
			return fmt.Errorf("content of type %q is not allowed in %s", e.Type, where)
		case e.CacheControl != nil && e.CacheControl.Type != "ephemeral":
			return fmt.Errorf("cache_control of type %q is not allowed", e.CacheControl.Type)
		case e.Type == blockToolResult:
			if err := e.Content.only("the result of a tool", blockText); err != nil {
				return err
			}
		case e.Type == blockToolUse:
			if _, err := object(e.Input); err != nil {
				return fmt.Errorf("input of the tool %q: %w", e.Name, err)
			}
		}
	}
	return nil
}

// parseRequest reads a request and refuses everything that tada does not
// support, above all what would run or fetch something at the provider (T09).
func parseRequest(body []byte) (Request, error) {
	var req Request
	if err := decodeStrict(body, &req); err != nil {
		return req, fmt.Errorf("the request cannot be read: %w", err)
	}
	if req.MaxTokens <= 0 {
		return req, errors.New("max_tokens is missing")
	}
	if len(req.Messages) == 0 {
		return req, errors.New("messages is empty")
	}
	if req.Stream {
		return req, errors.New("streaming is not supported")
	}
	if req.CacheControl != nil && req.CacheControl.Type != "ephemeral" {
		return req, fmt.Errorf("cache_control of type %q is not allowed", req.CacheControl.Type)
	}
	if err := req.System.only("system", blockText); err != nil {
		return req, err
	}
	for i, turn := range req.Messages {
		var err error
		switch turn.Role {
		case "user":
			err = turn.Content.only("a user message", blockText, blockToolResult)
		case "assistant":
			err = turn.Content.only("an assistant message", blockText, blockThinking, blockRedactedThinking, blockToolUse)
		default:
			err = fmt.Errorf("role %q is not allowed", turn.Role)
		}
		if err != nil {
			return req, fmt.Errorf("message %d: %w", i, err)
		}
	}
	for _, tool := range req.Tools {
		// Tools of another type run at the provider, such as a web search.
		if tool.Type != "" && tool.Type != "custom" {
			return req, fmt.Errorf("tools of type %q are not allowed, only those that the agent runs itself", tool.Type)
		}
		if _, ok := tool.InputSchema.(map[string]any); tool.Name == "" || !ok {
			return req, errors.New("a tool needs a name and an input_schema")
		}
		if err := checkSchema(tool.InputSchema); err != nil {
			return req, fmt.Errorf("tool %q: %w", tool.Name, err)
		}
	}
	return req, nil
}

// checkSchema refuses references that the provider would have to fetch.
func checkSchema(v any) error {
	switch v := v.(type) {
	case []any:
		for _, e := range v {
			if err := checkSchema(e); err != nil {
				return err
			}
		}
	case map[string]any:
		for key, e := range v {
			if ref, ok := e.(string); ok && (key == "$ref" || key == "$dynamicRef") && !strings.HasPrefix(ref, "#") {
				return errors.New("the schema refers to another address")
			}
			if err := checkSchema(e); err != nil {
				return err
			}
		}
	}
	return nil
}

// object returns raw if it is a JSON object.
func object(raw json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return nil, errors.New("not a JSON object")
	}
	return raw, nil
}

func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return errors.New("there is something after the end")
	}
	return nil
}

// encode is json.Marshal without escapes for HTML.
func encode(v any) ([]byte, error) {
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}
