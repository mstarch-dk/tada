package modelgateway

import (
	"cmp"
	"encoding/json"
	"fmt"
)

// cutOffInput stands in the place of the input of a call that the limit of an
// answer cut off. No tool has this field, so the agent does not run the call and
// reports an error. The model finds the reason in its own call too.
var cutOffInput = json.RawMessage(`{"tada_cut_off":"This call was not run. Your answer reached its limit of tokens, thinking included, before the call was complete. Make the call again with less in it: write a long file or a long text in several smaller calls."}`)

// checkCalls checks the calls of tools in an answer, for every provider and in
// every mode. If the answer reached its limit, the call at its end is cut off.
// Some providers leave half of a JSON text there, and some an object without what
// was missing, which an agent would run.
func (a *Answer) checkCalls() error {
	for i := range a.Content {
		b := &a.Content[i]
		if b.Type != blockToolUse {
			continue
		}
		_, err := object(b.Input)
		switch {
		case a.StopReason == StopCutOff && (err != nil || i == len(a.Content)-1):
			// The cut can also be before these two, and without them the agent
			// could not answer the call.
			b.ID, b.Name = cmp.Or(b.ID, hash([]byte(a.ID))[:9]), cmp.Or(b.Name, "unknown")
			b.Input = cutOffInput
		case err != nil:
			return fmt.Errorf("call of the tool %q: %w", b.Name, err)
		}
	}
	return nil
}
