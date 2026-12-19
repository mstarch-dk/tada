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
