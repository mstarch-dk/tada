package modelgateway

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"tada/internal/modelgateway/calltime"
	"tada/internal/runtoken"
)

// sentCall is a call that was sent to a provider. If its agent hangs up, it goes
// on, because the provider charges for it anyway. An equal request of the same
// step then gets its answer, so that the run does not pay twice.
//
// Two equal requests can also be meant, for two different answers. Then the
// agent still waits for the first one when it sends the second, and both are
// sent. So only an answer that nobody waits for is given to another request.
type sentCall struct {
	id      uuid.UUID
	key     string
	waiting context.Context // of the request that waits for the answer now
	done    chan struct{}   // closed when the two below are there
	answer  []byte
	failure *refusal
}

// sentCalls are in memory: a call ends with the process that sent it.
type sentCalls struct {
	mu    sync.Mutex
	calls []*sentCall
}

// repeatKey is equal for equal requests of one step, or of one planning work, to
// the same address.
func repeatKey(claims runtoken.Claims, p prepared) string {
	return strings.Join([]string{claims.RunID.String(), claims.StepID.String(), claims.PlanningID.String(), p.mode, p.route.Endpoint, hash(p.body)}, " ")
}

func (s *sentCalls) add(id uuid.UUID, key string, waiting context.Context) *sentCall {
	call := &sentCall{id: id, key: key, waiting: waiting, done: make(chan struct{})}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call)
	return call
}

// take returns an equal call that nobody waits for any more, or nil. From then
// on the new request waits for it.
func (s *sentCalls) take(key string, waiting context.Context) *sentCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, call := range s.calls {
		if call.key == key && call.waiting.Err() != nil {
			call.waiting = waiting
			return call
		}
	}
	return nil
}

// finish hands over the answer. One that nobody waits for is kept for a while.
// A failure is not kept: the agent may try again.
func (s *sentCalls) finish(call *sentCall, answer []byte, failure *refusal) {
	s.mu.Lock()
	call.answer, call.failure = answer, failure
	close(call.done)
	keep := failure == nil && call.waiting.Err() != nil
	s.mu.Unlock()
	if keep {
		time.AfterFunc(calltime.Keep, func() { s.remove(call) })
	} else {
		s.remove(call)
	}
}

func (s *sentCalls) remove(call *sentCall) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = slices.DeleteFunc(s.calls, func(c *sentCall) bool { return c == call })
}
