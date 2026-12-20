// Command standin plays Anthropic for the test in dev/agentrun. It answers over
// TLS from a script, so that model-gateway needs no change to be tested.
// Usage: standin <script.json> <cert.pem> <key.pem> <provider key>
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
)

func main() {
	if len(os.Args) != 5 {
		log.Fatal("usage: standin <script.json> <cert.pem> <key.pem> <provider key>")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var script []any
	if err := json.Unmarshal(data, &script); err != nil {
		log.Fatal(err)
	}
	http.HandleFunc("POST /v1/messages", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string `json:"model"`
			Messages []struct {
				Role string `json:"role"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || r.Header.Get("X-Api-Key") != os.Args[4] {
			http.Error(w, "bad request or key", http.StatusBadRequest)
			return
		}
		step := 0
		for _, m := range req.Messages {
			if m.Role == "assistant" {
				step++
			}
		}
		if step >= len(script) {
			http.Error(w, "the script has ended", http.StatusBadRequest)
			return
		}
		stop := "end_turn"
		content, calls := script[step].([]any)
		if calls {
			stop = "tool_use"
			for i, block := range content {
				block.(map[string]any)["id"] = fmt.Sprintf("toolu_%d_%d", step, i)
			}
		} else {
			content = []any{map[string]any{"type": "text", "text": script[step]}}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id": fmt.Sprintf("msg_%d", step), "type": "message", "role": "assistant", "model": req.Model,
			"content": content, "stop_reason": stop, "stop_sequence": nil,
			"usage": map[string]int{"input_tokens": 100, "output_tokens": 10},
		})
	})
	log.Fatal(http.ListenAndServeTLS(":443", os.Args[2], os.Args[3], nil))
}
