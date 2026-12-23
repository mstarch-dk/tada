package modelgateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"tada/internal/modelgateway/calltime"
	"tada/internal/runtoken"
)

// slow is a gateway behind real connections, with a provider that answers when
// the test says so.
type slow struct {
	*bench
	server *httptest.Server
	sent   atomic.Int64
	begun  chan bool // one for each call that reached the provider
	answer chan bool // lets one call end
}

func newSlow(t *testing.T) *slow {
	s := &slow{bench: newBench(t), begun: make(chan bool, 10), answer: make(chan bool, 10)}
	s.Client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		s.sent.Add(1)
		s.begun <- true
		select {
		case <-s.answer:
			return respond(http.StatusOK, messagesAnswer)
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	})
	s.server = httptest.NewServer(s.bench)
	t.Cleanup(func() {
		close(s.answer)
		s.server.Close()
	})
	return s
}

type reply struct {
	status int
	body   string
	err    error
}

// ask sends a request in the background. The agent waits until ctx ends.
func (s *slow) ask(ctx context.Context, t *testing.T, claims runtoken.Claims, body string) <-chan reply {
	t.Helper()
	key, err := signingKey()
	if err != nil {
		t.Fatal(err)
	}
	claims.Models = []string{sonnet}
	token, err := runtoken.Sign(key, runtoken.ModelGateway, time.Hour, claims)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, s.server.URL+"/v1/messages", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("X-Api-Key", token)
	out := make(chan reply, 1)
	go func() {
		response, err := http.DefaultClient.Do(r)
		if err != nil {
			out <- reply{err: err}
			return
		}
		defer func() { _ = response.Body.Close() }()
		data, err := io.ReadAll(response.Body)
		out <- reply{response.StatusCode, string(data), err}
	}()
	return out
}

// giveUp sends a request, and hangs up while the provider works on it. It
// returns when the gateway has noticed.
func (s *slow) giveUp(t *testing.T, claims runtoken.Claims, body string) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	got := s.ask(ctx, t, claims, body)
	<-s.begun
	cancel()
	if r := <-got; r.err == nil {
		t.Fatal("the agent got an answer before it gave up")
	}
	eventually(t, func() bool {
		s.Gateway.sent.mu.Lock()
		defer s.Gateway.sent.mu.Unlock()
		calls := s.Gateway.sent.calls
		return calls[len(calls)-1].waiting.Err() != nil
	})
}

func eventually(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("this did not happen in 10 seconds")
		}
	}
}

// state is what the store has: the rows, and what the run has spent.
func (s *slow) state() (rows []recorded, spent int64) {
	s.store.mu.Lock()
	defer s.store.mu.Unlock()
	return append(rows, s.store.calls...), s.store.run.Spent
}

func (s *slow) want(t *testing.T, sent, spent int64) {
	t.Helper()
	if _, got := s.state(); s.sent.Load() != sent || got != spent {
		t.Errorf("the provider got %d calls and the run spent %d, want %d and %d", s.sent.Load(), got, sent, spent)
	}
}

func newClaims() runtoken.Claims { return runtoken.Claims{RunID: uuid.New(), StepID: uuid.New()} }

// OpenHands gives up and asks again while the first call still runs. Before
// TASK-33.1 the provider then worked on both, and the run paid for both.
func TestAgentThatGivesUpPaysOnce(t *testing.T) {
	s, claims := newSlow(t), newClaims()
	s.giveUp(t, claims, ask(sonnet))
	again := s.ask(t.Context(), t, claims, ask(sonnet))
	eventually(t, func() bool { rows, _ := s.state(); return len(rows) == 2 })
	s.answer <- true
	if r := <-again; r.err != nil || r.status != http.StatusOK || !strings.Contains(r.body, `"text":"Hi"`) {
		t.Fatalf("the second request got %+v", r)
	}
	s.want(t, 1, 3924)
	rows, _ := s.state()
	if rows[0].Status != "succeeded" || rows[1].Status != "refused" || !strings.Contains(rows[1].Err, "repeats the call") {
		t.Errorf("recorded %+v", rows)
	}
}

// The answer comes between the two requests. It is given out once.
func TestAnswerThatNobodyWaitedFor(t *testing.T) {
	s, claims := newSlow(t), newClaims()
	s.giveUp(t, claims, ask(sonnet))
	s.answer <- true
	eventually(t, func() bool { rows, _ := s.state(); return rows[0].Status == "succeeded" })
	if r := <-s.ask(t.Context(), t, claims, ask(sonnet)); r.status != http.StatusOK {
		t.Fatalf("the second request got %+v", r)
	}
	s.want(t, 1, 3924)
	s.answer <- true
	if r := <-s.ask(t.Context(), t, claims, ask(sonnet)); r.status != http.StatusOK {
		t.Fatalf("the third request got %+v", r)
	}
	s.want(t, 2, 2*3924)
}

// Also an agent that gives up more than once pays once.
func TestAgentThatGivesUpTwice(t *testing.T) {
	s, claims := newSlow(t), newClaims()
	s.giveUp(t, claims, ask(sonnet))
	ctx, cancel := context.WithCancel(t.Context())
	second := s.ask(ctx, t, claims, ask(sonnet))
	eventually(t, func() bool { rows, _ := s.state(); return len(rows) == 2 })
	cancel()
	<-second
	eventually(t, func() bool {
		s.Gateway.sent.mu.Lock()
		defer s.Gateway.sent.mu.Unlock()
		return s.Gateway.sent.calls[0].waiting.Err() != nil
	})
	third := s.ask(t.Context(), t, claims, ask(sonnet))
	eventually(t, func() bool { rows, _ := s.state(); return len(rows) == 3 })
	s.answer <- true
	if r := <-third; r.status != http.StatusOK {
		t.Fatalf("the third request got %+v", r)
	}
	s.want(t, 1, 3924)
}

// What must not get the answer of another call.
func TestNotARepeatedRequest(t *testing.T) {
	first := newClaims()
	for name, c := range map[string]struct {
		claims runtoken.Claims
		body   string
	}{
		"another run":     {runtoken.Claims{RunID: uuid.New(), StepID: first.StepID}, ask(sonnet)},
		"another step":    {runtoken.Claims{RunID: first.RunID, StepID: uuid.New()}, ask(sonnet)},
		"another request": {first, strings.Replace(ask(sonnet), "Hello", "Hallo", 1)},
		"other settings":  {first, strings.Replace(ask(sonnet), "100", "99", 1)},
	} {
		t.Run(name, func(t *testing.T) {
			s := newSlow(t)
			s.giveUp(t, first, ask(sonnet))
			second := s.ask(t.Context(), t, c.claims, c.body)
			<-s.begun // it is sent
			s.answer <- true
			s.answer <- true
			if r := <-second; r.status != http.StatusOK {
				t.Fatalf("got %+v", r)
			}
			eventually(t, func() bool { _, spent := s.state(); return spent == 2*3924 })
		})
	}
	t.Run("equal on purpose", func(t *testing.T) {
		s := newSlow(t)
		one := s.ask(t.Context(), t, first, ask(sonnet))
		<-s.begun
		two := s.ask(t.Context(), t, first, ask(sonnet))
		<-s.begun
		s.answer <- true
		s.answer <- true
		if a, b := <-one, <-two; a.status != http.StatusOK || b.status != http.StatusOK {
			t.Fatalf("got %+v and %+v", a, b)
		}
		s.want(t, 2, 2*3924)
	})
}

// A run that was stopped gets nothing, also not what it has paid for. The call
// that is under way is recorded with its real cost.
func TestRepeatedRequestOfAStoppedRun(t *testing.T) {
	s, claims := newSlow(t), newClaims()
	s.giveUp(t, claims, ask(sonnet))
	s.store.mu.Lock()
	s.store.run.Active = false
	s.store.mu.Unlock()
	if r := <-s.ask(t.Context(), t, claims, ask(sonnet)); r.status != http.StatusForbidden {
		t.Errorf("got %+v", r)
	}
	s.answer <- true
	eventually(t, func() bool { rows, _ := s.state(); return rows[0].Status == "succeeded" })
	s.want(t, 1, 3924)
}

// The budget has no room for a second call, and the repeated request needs none.
func TestRepeatedRequestNeedsNoMoney(t *testing.T) {
	s, claims := newSlow(t), newClaims()
	s.store.run.Limit = 1500 // one call can cost about 1000
	s.giveUp(t, claims, ask(sonnet))
	again := s.ask(t.Context(), t, claims, ask(sonnet))
	eventually(t, func() bool { rows, _ := s.state(); return len(rows) == 2 })
	s.answer <- true
	if r := <-again; r.status != http.StatusOK {
		t.Errorf("got %+v", r)
	}
}

// A call that reaches the limit of the gateway may be charged for, so it counts
// with its highest cost, and it is not sent again.
func TestCallThatTakesTooLong(t *testing.T) {
	s := newSlow(t)
	s.CallTime, s.LongestAnswer = 50*time.Millisecond, time.Millisecond
	r := <-s.ask(t.Context(), t, newClaims(), ask(sonnet))
	rows, spent := s.state()
	if r.status != http.StatusBadGateway || s.sent.Load() != 1 || rows[0].Status != "failed" || spent != rows[0].Highest || !strings.Contains(rows[0].Err, "highest cost") {
		t.Errorf("got %+v, sent %d, spent %d, recorded %+v", r, s.sent.Load(), spent, rows)
	}
}

// No further attempt if a slow answer to it would be cut.
func TestNoLateAttempt(t *testing.T) {
	for name, c := range map[string]struct {
		callTime time.Duration
		sent     int
	}{"enough time": {time.Hour, maxAttempts}, "too late": {time.Minute, 1}} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.CallTime, b.LongestAnswer = c.callTime, time.Minute
			b.answer = always(http.StatusServiceUnavailable, "busy")
			if w := b.call(t, ask(sonnet)); w.Code != http.StatusBadGateway || len(b.sent) != c.sent || b.store.run.Spent != 0 {
				t.Errorf("status %d, sent %d, spent %d", w.Code, len(b.sent), b.store.run.Spent)
			}
		})
	}
}

// A restart waits for a call, also when its agent has given up.
func TestRestartWaitsForCalls(t *testing.T) {
	s := newSlow(t)
	s.giveUp(t, newClaims(), ask(sonnet))
	stopped := make(chan error, 1)
	go func() { stopped <- s.server.Config.Shutdown(t.Context()) }()
	select {
	case err := <-stopped:
		t.Fatalf("it stopped during a call: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	s.answer <- true
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if rows, spent := s.state(); rows[0].Status != "succeeded" || spent != 3924 {
		t.Errorf("spent %d, recorded %+v", spent, rows)
	}
}

// TestTimesFit fails if somebody waits for less time than the one behind it may
// work. The agent gets calltime.Agent from internal/executor/openhands.
func TestTimesFit(t *testing.T) {
	longest := calltime.Call + 2*storageTime + finishTime // record stores the request and the answer
	atLeast := func(name string, got, want time.Duration) {
		t.Helper()
		if got < want {
			t.Errorf("%s is %s, and must be at least %s", name, got, want)
		}
	}
	atLeast("the time that an agent waits", calltime.Agent, longest)
	atLeast("the time for a restart", calltime.Stop, longest)
	atLeast("the time of a call", calltime.Call, calltime.LongestAnswer+maxWait)
	atLeast("the time that an answer is kept", calltime.Keep, 64*time.Second) // the longest wait of OpenHands
	if limit := NewClient().Timeout; limit != 0 {
		t.Errorf("the client has a limit of its own, %s", limit)
	}
	for file, pattern := range map[string]string{
		"../../deploy/pilot/platform/compose.yaml":            `(?s)\n  model-gateway:\n(?:    [^\n]*\n)*?    stop_grace_period: (\d+)s`,
		"../../deploy/helm/tada/templates/model-gateway.yaml": `terminationGracePeriodSeconds: (\d+)`,
	} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := regexp.MustCompile(pattern).FindSubmatch(text)
		if found == nil {
			t.Errorf("%s does not say how long model-gateway may take to stop", file)
			continue
		}
		seconds, err := strconv.Atoi(string(found[1]))
		if err != nil {
			t.Fatal(err)
		}
		atLeast(file, time.Duration(seconds)*time.Second, calltime.Stop+5*time.Second)
	}
}
