package modelgateway

import (
	"errors"
	"fmt"
	"net/http"
)

// OpenScale sells open models of several makers behind one key. It is not
// approved yet (ADR-0048), so its routes have no data level, and no run can use
// them, also if there is a key. After the approval they get levelStandard, and
// never levelEU: it names no region. Terms, prices and format checked on
// 2026-12-26 at https://openscale.so/docs.
//
// For another model, add it here with a thinking level that it has, which
// differs (https://openscale.so/docs/chat-completions#reasoning), and its family
// to definition.Known. Leave out the names with "abliterated".
//
// The gateway uses chat completions. OpenScale has Anthropic's format too, but
// does not say there how thinking comes back, what a result with an error does,
// and whether max_tokens includes the thinking.
var _ = register(Provider{
	Name: "openscale",
	Models: []Model{{
		// OpenScale moves this name to each new version by itself.
		Name:      "deepseek/deepseek-v4.1-flash",
		MaxTokens: 32000, // as for the others, to compare them; it allows 384,000
		Effort:    "high",
		Routes: []Route{{
			Endpoint: "https://api.openscale.so/v1/chat/completions",
			Price:    Price{Input: dollar(0.06), CacheRead: dollar(0.003), CacheWrite: dollar(0.06), Output: dollar(0.24)},
		}},
	}},
	Authorize: func(h http.Header, key string) { h.Set("Authorization", "Bearer "+key) },
	Encode:    toOpenScale,
	Decode:    fromOpenScale,
	TooLong:   "context_length_exceeded",
	// Its answers only repeat the name that was asked for. That hugging_face_id
	// names the version is what the list showed, and not a promise of the docs.
	Catalog: &Catalog{Address: "https://api.openscale.so/v1/models", Read: huggingFaceVersions},
})

// The part of OpenScale's format that is needed.
type (
	openScaleRequest struct {
		Model    string             `json:"model"`
		Messages []openScaleMessage `json:"messages"`
		// Includes the thinking for every model, which max_tokens does not.
		MaxTokens       int64      `json:"max_completion_tokens"`
		Stop            []string   `json:"stop,omitempty"`
		Temperature     *float64   `json:"temperature,omitempty"`
		TopP            *float64   `json:"top_p,omitempty"`
		Tools           []chatTool `json:"tools,omitempty"`
		ToolChoice      any        `json:"tool_choice,omitempty"`
		ReasoningEffort string     `json:"reasoning_effort,omitempty"`
	}
	openScaleMessage struct {
		Role       string     `json:"role"`
		Content    string     `json:"content"`
		Reasoning  string     `json:"reasoning_content,omitempty"`
		ToolCalls  []chatCall `json:"tool_calls,omitempty"`
		ToolCallID string     `json:"tool_call_id,omitempty"`
	}
)

func toOpenScale(in Request, _ string) (any, error) {
	if in.TopK != nil || in.Thinking != nil {
		return nil, errors.New("this model has no top_k and no thinking setting; the level is in output_config.effort")
	}
	// It caches by itself, so cache marks are not needed.
	out := openScaleRequest{
		Model: in.Model, MaxTokens: in.MaxTokens, Stop: in.StopSequences, Temperature: in.Temperature, TopP: in.TopP, Tools: toChatTools(in.Tools),
	}
	if in.OutputConfig != nil {
		out.ReasoningEffort = in.OutputConfig.Effort
	}
	if len(in.System) > 0 {
		out.Messages = append(out.Messages, openScaleMessage{Role: "system", Content: in.System.text()})
	}
	for i, turn := range in.Messages {
		messages, err := turnToOpenScale(turn)
		if err != nil {
			return nil, fmt.Errorf("message %d: %w", i, err)
		}
		out.Messages = append(out.Messages, messages...)
	}
	if c := in.ToolChoice; c != nil {
		switch c.Type {
		case "auto", "none":
			out.ToolChoice = c.Type
		case "any":
			out.ToolChoice = "required"
		case "tool":
			out.ToolChoice = chatTool{Type: "function", Function: chatFunction{Name: c.Name}}
		default:
			return nil, fmt.Errorf("this model has no tool choice %q", c.Type)
		}
		if c.DisableParallel {
			return nil, errors.New("this model has no setting against several calls of tools in one answer")
		}
	}
	return out, nil
}

func turnToOpenScale(turn Turn) ([]openScaleMessage, error) {
	var results []openScaleMessage // come before the text of the same turn
	var texts, thoughts Blocks
	message := openScaleMessage{Role: turn.Role}
	for _, b := range turn.Content {
		switch b.Type {
		case blockText:
			if b.Text != "" {
				texts = append(texts, b)
			}
		case blockThinking:
			thoughts = append(thoughts, Block{Text: b.Thinking})
		case blockToolUse:
			call, err := toChatCall(b)
			if err != nil {
				return nil, err
			}
			message.ToolCalls = append(message.ToolCalls, call)
		case blockToolResult:
			results = append(results, openScaleMessage{Role: "tool", ToolCallID: b.ToolUseID, Content: chatResult(b)})
		default:
			return nil, fmt.Errorf("this model has no content of type %q", b.Type)
		}
	}
	message.Content, message.Reasoning = texts.text(), thoughts.text()
	if message.Content == "" && message.Reasoning == "" && len(message.ToolCalls) == 0 {
		return results, nil
	}
	return append(results, message), nil
}

func fromOpenScale(body []byte) (Answer, error) {
	out, message, err := fromChat[openScaleMessage](body)
	if err != nil {
		return out, err
	}
	if message.Reasoning != "" {
		// LiteLLM expects a signature. OpenScale has none.
		out.Content = append(out.Content, Block{Type: blockThinking, Thinking: message.Reasoning, Signature: "openscale"})
	}
	if message.Content != "" {
		out.Content = append(out.Content, Block{Type: blockText, Text: message.Content})
	}
	out.Content = append(out.Content, fromChatCalls(message.ToolCalls)...)
	return out, nil
}
