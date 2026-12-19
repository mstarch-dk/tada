package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
)

// fakeCommand is a model that runs the commands of a script, one per request,
// and then says that it is done. The script is a JSON list of shell commands.
func fakeCommand(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: fake <script.json>")
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		return err
	}
	var script []string
	if err := json.Unmarshal(data, &script); err != nil {
		return err
	}
	return http.ListenAndServe(":8080", fakeModel(script))
}

func fakeModel(script []string) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/v1/messages", fakeMessages(script))
	mux.Handle("/v1/chat/completions", fakeMistral(script))
	return mux
}

// fakeMistral is the same in Mistral's format. Every answer has thinking, and a
// request without all the earlier thinking is rejected.
func fakeMistral(script []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		step, open := 0, map[string]bool{}
		for _, m := range req.Messages {
			switch m.Role {
			case "assistant":
				want := fmt.Sprintf("thought %d", step)
				if len(m.Content) == 0 || len(m.Content[0].Thinking) != 1 || m.Content[0].Thinking[0].Text != want {
					http.Error(w, want+" was not sent back", http.StatusUnprocessableEntity)
					return
				}
				for _, c := range m.ToolCalls {
					open[c.ID] = true
				}
				step++
			case "tool":
				if !open[m.ToolCallID] || m.Name == "" {
					http.Error(w, "result without its call: "+m.ToolCallID, http.StatusUnprocessableEntity)
					return
				}
				delete(open, m.ToolCallID)
			}
		}
		if len(open) > 0 || req.ReasoningEffort != "high" || req.MaxTokens != 32000 || req.PromptCacheKey == "" {
			http.Error(w, "calls without a result, or wrong settings", http.StatusUnprocessableEntity)
			return
		}
		content := []any{map[string]any{"type": "thinking", "thinking": []any{map[string]any{"type": "text", "text": fmt.Sprintf("thought %d", step)}}}}
		message, reason := map[string]any{"role": "assistant"}, "stop"
		if step < len(script) {
			arguments, _ := json.Marshal(map[string]any{"command": script[step]})
			message["tool_calls"] = []any{map[string]any{
				"id": fmt.Sprintf("call%05d", step), "function": map[string]any{"name": "terminal", "arguments": string(arguments)},
			}}
			reason = "tool_calls"
		} else {
			content = append(content, map[string]any{"type": "text", "text": "Done."})
		}
		message["content"] = content
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": fmt.Sprintf("chat_%d", step), "object": "chat.completion", "model": req.Model,
			"choices": []any{map[string]any{"index": 0, "message": message, "finish_reason": reason}},
			"usage": map[string]any{
				"prompt_tokens": 2, "completion_tokens": 1, "total_tokens": 3,
				"prompt_tokens_details": map[string]any{"cached_tokens": 1},
			},
		})
	})
}

func fakeMessages(script []string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role string `json:"role"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		step := 0
		for _, m := range req.Messages {
			if m.Role == "assistant" {
				step++
			}
		}
		content, stop := map[string]any{"type": "text", "text": "Done."}, "end_turn"
		if step < len(script) {
			content = map[string]any{
				"type": "tool_use", "id": fmt.Sprintf("toolu_%d", step), "name": "terminal",
				"input": map[string]any{"command": script[step]},
			}
			stop = "tool_use"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": fmt.Sprintf("msg_%d", step), "type": "message", "role": "assistant", "model": req.Model,
			"content": []any{content}, "stop_reason": stop, "stop_sequence": nil,
			"usage": map[string]int{"input_tokens": 1, "output_tokens": 1},
		})
	})
}
