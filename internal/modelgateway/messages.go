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
		case blockText, blockThinking, blockRedactedThinking:
		case blockToolUse:
			if _, err := object(b.Input); err != nil {
				return answer, fmt.Errorf("call of the tool %q: %w", b.Name, err)
			}
		default:
			return answer, fmt.Errorf("the answer has content of type %q", b.Type)
		}
	}
	if answer.Content == nil {
		answer.Content = []Block{}
	}
	return answer, nil
}
