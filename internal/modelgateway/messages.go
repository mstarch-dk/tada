package modelgateway

import (
	"encoding/json"
	"fmt"
)

// For providers that accept Anthropic's Messages format themselves.

func encodeMessages(req Request, _ string) (any, error) { return req, nil }

func decodeMessages(body []byte) (Answer, error) {
	var answer Answer
	if err := json.Unmarshal(body, &answer); err != nil {
		return Answer{Usage: answer.Usage}, fmt.Errorf("the answer cannot be read: %w", err)
	}
	answer.Type, answer.Role = "message", "assistant"
	for _, b := range answer.Content {
		switch b.Type {
		case blockText, blockThinking, blockRedactedThinking, blockToolUse:
		default:
			return answer, fmt.Errorf("the answer has content of type %q", b.Type)
		}
	}
	// It is cut in the same way, only by the size of the whole conversation.
	if answer.StopReason == "model_context_window_exceeded" {
		answer.StopReason = StopCutOff
	}
	if answer.Content == nil {
		answer.Content = []Block{}
	}
	return answer, nil
}
