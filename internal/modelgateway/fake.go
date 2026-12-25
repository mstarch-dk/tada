package modelgateway

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"

	"tada/internal/runtoken"
)

var scriptName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// scriptAnswer is an answer in a script: content blocks, a plain text, or an
// object with either of them that also says why the answer ended.
type scriptAnswer struct {
	Content    Blocks `json:"content"`
	StopReason string `json:"stop_reason"`
}

// UnmarshalJSON implements json.Unmarshaler.
func (a *scriptAnswer) UnmarshalJSON(data []byte) error {
	if !bytes.HasPrefix(data, []byte("{")) {
		return json.Unmarshal(data, &a.Content)
	}
	type plain scriptAnswer // without this method
	return decodeStrict(data, (*plain)(a))
}

// fake answers from a script: a list with one answer per call. The conversation
// says which one is next, so nothing has to be remembered, and a request that is
// sent twice gets the same answer.
func (g *Gateway) fake(script string, p prepared) ([]byte, Result, *refusal) {
	fail := func(status int, format string, args ...any) ([]byte, Result, *refusal) {
		message := fmt.Sprintf(format, args...)
		return nil, Result{Err: message}, &refusal{status: status, message: message}
	}
	if !scriptName.MatchString(script) {
		return fail(http.StatusBadRequest, "the name of the script is not valid")
	}
	data, err := os.ReadFile(filepath.Join(g.Scripts, script+".json"))
	if errors.Is(err, os.ErrNotExist) {
		return fail(http.StatusBadRequest, "there is no script %s", script)
	}
	var steps []scriptAnswer
	if err == nil {
		err = decodeStrict(data, &steps)
	}
	if err != nil {
		return fail(http.StatusBadRequest, "the script %s cannot be read: %s", script, shorten(err.Error()))
	}
	step := 0
	for _, turn := range p.req.Messages {
		if turn.Role == "assistant" {
			step++
		}
	}
	if step >= len(steps) {
		return fail(http.StatusBadRequest, "the script %s has only %d answers", script, len(steps))
	}
	content := steps[step].Content
	if err := content.only("a script", blockText, blockThinking, blockToolUse); err != nil {
		return fail(http.StatusBadRequest, "answer %d of the script %s: %s", step+1, script, shorten(err.Error()))
	}
	answer := Answer{
		ID: fmt.Sprintf("msg_%s_%d", runtoken.Fake, step+1), Type: "message", Role: "assistant", Model: p.req.Model,
		Content: content, StopReason: "end_turn",
	}
	for i := range content {
		if content[i].Type == blockToolUse {
			content[i].ID = fmt.Sprintf("toolu_%s_%d_%d", runtoken.Fake, step+1, i+1)
			answer.StopReason = "tool_use"
		}
	}
	answer.StopReason = cmp.Or(steps[step].StopReason, answer.StopReason)
	size, err := encode(content)
	if err != nil {
		return fail(http.StatusBadRequest, "answer %d of the script %s: %s", step+1, script, shorten(err.Error()))
	}
	answer.Usage = &Usage{Input: tokens(p.body), Output: tokens(size)}
	return p.offline(answer)
}

// offline finishes an answer that no provider gave. Its cost is what it would
// have been, so that the budget of the run works as in a real one.
func (p prepared) offline(answer Answer) ([]byte, Result, *refusal) {
	err := answer.checkCalls()
	var out []byte
	if err == nil {
		out, err = encode(answer)
	}
	if err != nil {
		return nil, Result{Err: shorten(err.Error())}, &refusal{status: http.StatusBadGateway, message: "the answer cannot be used"}
	}
	return out, Result{Usage: *answer.Usage, Cost: p.route.Price.cost(*answer.Usage), Stop: answer.StopReason}, nil
}
