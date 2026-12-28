// Package modelgateway is the only way from a run to a model. It holds the keys
// of the providers, decides whether a call is allowed, and records it with its
// cost (ADR-0003, ADR-0004, threats T07 and T09).
package modelgateway

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"

	"tada/internal/modelgateway/calltime"
	"tada/internal/redact"
	"tada/internal/runtoken"
	"tada/internal/tracing"
)

const (
	maxBody     = 8 << 20          // a conversation of a million tokens has about 2.5 MB
	maxAnswer   = 32 << 20         // of a provider
	maxSettings = 16 << 10         // the limit of the column
	maxAttempts = 3                // the first one and two retries
	maxWait     = time.Minute      // between two attempts
	finishTime  = 10 * time.Second // to record the result
)

// Gateway serves agents.
type Gateway struct {
	Store     Store
	RunTokens string // file with the public keys of orchestrator-worker
	Keys      string // directory with <provider>.key
	Client    *http.Client
	Backoff   time.Duration // before the first retry, then four times as long each
	Modes     []string      // that runs may use; empty: only live
	Scripts   string        // directory with <script>.json, for fake
	Objects   Objects       // for record and replay
	// Only tests set these two. Otherwise they are those of calltime.
	CallTime, LongestAnswer time.Duration

	sent     sentCalls
	versions versions
}

// NewClient returns the client for providers. It has no time limit of its own:
// send has one for the whole call.
func NewClient() *http.Client {
	return &http.Client{
		// A redirect would send the key and the code to another address.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// refusal is an answer to the agent that the gateway gives itself. The text can
// be shown to it.
type refusal struct {
	status  int
	message string
	stop    string // for model_calls.stop_reason, such as StopBudget
}

func (r refusal) Error() string { return r.message }

func refuse(status int, format string, args ...any) error {
	return refusal{status: status, message: fmt.Sprintf(format, args...)}
}

// prepared is a call that may be sent.
type prepared struct {
	mode     string
	req      Request // with the settings that the agent left out
	provider *Provider
	route    Route
	key      string
	body     []byte
	highest  int64
	repeat   string    // for sentCalls; empty if no provider is asked
	earlier  *sentCall // whose answer this request gets, instead of being sent
}

// ServeHTTP accepts a request in Anthropic's Messages format for any model.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
		writeError(w, refusal{status: http.StatusNotFound, message: "only POST /v1/messages is available"})
		return
	}
	claims, token, err := g.authenticate(r)
	if err != nil {
		log.Printf("refused a request without a valid run token: %v", err)
		writeError(w, refusal{status: http.StatusUnauthorized, message: "a valid run token is needed, and no other credential is allowed"})
		return
	}
	// Only for the body: a limit for the whole server would also end long calls.
	conn := http.NewResponseController(w)
	_ = conn.SetReadDeadline(time.Now().Add(time.Minute))
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	_ = conn.SetReadDeadline(time.Time{})
	if err != nil {
		writeError(w, refusal{status: http.StatusRequestEntityTooLarge, message: "the request is too large or incomplete"})
		return
	}

	var p prepared
	var planning *Planning
	decide := func(run Run) (call Call, err error) {
		planning = run.Planning
		p, call, err = g.decide(claims, run, r, body)
		return call, err
	}
	var id uuid.UUID
	who := fmt.Sprintf("run %s, step %s", claims.RunID, claims.StepID)
	if claims.PlanningID != uuid.Nil {
		who = fmt.Sprintf("planning %s", claims.PlanningID)
		id, err = g.Store.BeginPlanning(r.Context(), claims.PlanningID, decide)
	} else {
		id, err = g.Store.Begin(r.Context(), claims.RunID, claims.StepID, decide)
	}
	who = fmt.Sprintf("call %s of %s, mode %s", id, who, shorten(cmp.Or(claims.Mode, runtoken.Live)))
	if refused := (refusal{}); errors.As(err, &refused) && refused.stop == StopRepeated {
		log.Printf("%s: %s", who, refused.message)
		select {
		case <-r.Context().Done(): // the next one can still have it
			return
		case <-p.earlier.done:
		}
		g.sent.remove(p.earlier)
		write(w, p.earlier.answer, p.earlier.failure)
		return
	} else if errors.As(err, &refused) {
		log.Printf("%s: refused with status %d", who, refused.status)
		writeError(w, refused)
		return
	}
	if errors.Is(err, errUnknownRun) {
		log.Printf("%s: %v", who, err)
		writeError(w, refusal{status: http.StatusForbidden, message: "the run is not active"})
		return
	}
	if err != nil {
		log.Printf("%s: cannot be recorded, so it is not sent: %v", who, err)
		writeError(w, refusal{status: http.StatusServiceUnavailable, message: "the call cannot be recorded, so it was not sent"})
		return
	}

	var sent *sentCall
	if p.repeat != "" {
		sent = g.sent.add(id, p.repeat, r.Context())
	}
	traced, end := trace(r.Context(), claims, planning, attribute.String("model", p.req.Model), attribute.String("mode", p.mode))
	answer, result, failure := g.answer(traced, claims, token, id, p)
	if failure != nil {
		end(*failure)
	} else {
		end(nil)
	}
	// Also when the agent no longer waits.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), finishTime)
	defer cancel()
	if err := g.Store.Finish(ctx, id, result); err != nil {
		// It stays pending and counts with its highest cost.
		log.Printf("%s: the result cannot be recorded: %v", who, err)
		answer, failure = nil, &refusal{status: http.StatusServiceUnavailable, message: "the result of the call cannot be recorded"}
	} else if failure != nil {
		log.Printf("%s: failed after %d retries; model_calls has the error", who, result.Retries)
	} else {
		log.Printf("%s: succeeded after %d retries, %d millionths of a euro", who, result.Retries, result.Cost)
	}
	if sent != nil {
		g.sent.finish(sent, answer, failure)
	}
	write(w, answer, failure)
}

// trace starts the span of a call. That of planning says what it was for, so
// that the time and the calls can be counted by kind and by item.
func trace(ctx context.Context, claims runtoken.Claims, planning *Planning, attributes ...attribute.KeyValue) (context.Context, func(error)) {
	const name = "model-gateway: call"
	if planning == nil {
		return tracing.Step(ctx, claims.RunID, claims.StepID, name, attributes...)
	}
	attributes = append(attributes, attribute.String("budget", "planning"), attribute.String("planning.kind", planning.Kind))
	if planning.Item != uuid.Nil {
		attributes = append(attributes, attribute.String("item.id", planning.Item.String()))
	}
	return tracing.Run(ctx, claims.PlanningID, name, attributes...)
}

// write gives the agent the answer, or the reason why there is none.
func write(w http.ResponseWriter, answer []byte, failure *refusal) {
	if failure != nil {
		writeError(w, *failure)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(answer) //nolint:gosec // JSON for a program
}

// answer gets the answer in the way that the mode of the run says. Only live
// and record lead to a provider.
func (g *Gateway) answer(ctx context.Context, claims runtoken.Claims, token string, id uuid.UUID, p prepared) ([]byte, Result, *refusal) {
	switch p.mode {
	case runtoken.Live:
		return g.send(ctx, p)
	case runtoken.Record:
		return g.record(ctx, claims, token, id, p)
	case runtoken.Fake:
		return g.fake(claims.Script, p)
	case runtoken.Replay:
		return g.replay(ctx, claims, token, p)
	}
	return nil, Result{Err: "unknown mode"}, &refusal{status: http.StatusForbidden, message: "the mode is unknown"}
}

// authenticate accepts the run token in either of the two headers that clients
// for Anthropic use. Any other credential is refused: it could send the code to
// the account of somebody else (T09).
func (g *Gateway) authenticate(r *http.Request) (runtoken.Claims, string, error) {
	for _, name := range []string{"Api-Key", "X-Goog-Api-Key", "Proxy-Authorization", "Cookie"} {
		if r.Header.Get(name) != "" {
			return runtoken.Claims{}, "", fmt.Errorf("it has the header %s", name)
		}
	}
	if r.URL.RawQuery != "" {
		return runtoken.Claims{}, "", errors.New("it has parameters in the address")
	}
	tokens := slices.Clone(r.Header.Values("X-Api-Key"))
	for _, value := range r.Header.Values("Authorization") {
		token, ok := strings.CutPrefix(value, "Bearer ")
		if !ok {
			return runtoken.Claims{}, "", errors.New("it has another kind of authorization")
		}
		tokens = append(tokens, token)
	}
	tokens = slices.DeleteFunc(slices.Compact(tokens), func(token string) bool { return token == "" })
	if len(tokens) != 1 {
		return runtoken.Claims{}, "", fmt.Errorf("it has %d different credentials", len(tokens))
	}
	claims, err := runtoken.Verify(g.RunTokens, runtoken.ModelGateway, tokens[0])
	return claims, tokens[0], err
}

// decide makes every check, and prepares the request. Nothing has been sent yet.
func (g *Gateway) decide(claims runtoken.Claims, run Run, r *http.Request, body []byte) (prepared, Call, error) {
	p := prepared{mode: cmp.Or(claims.Mode, runtoken.Live)}
	req, err := parseRequest(body)
	call := Call{Model: shorten(req.Model)}
	// No provider sees these calls, and nobody may take them for real ones.
	offline := p.mode == runtoken.Fake || p.mode == runtoken.Replay
	switch p.mode {
	case runtoken.Fake:
		call.Provider, call.Endpoint = p.mode, "fake:"+shorten(claims.Script)
	case runtoken.Replay:
		call.Provider, call.Endpoint = p.mode, "replay:"+claims.RecordedRun.String()
	}
	if !run.Active {
		return p, call, refuse(http.StatusForbidden, "the run is not active")
	}
	if run.Planning != nil {
		if run.Planning.Paused {
			return p, call, refuse(http.StatusForbidden, "everything or the repository is paused")
		}
		if p.mode != runtoken.Live && p.mode != runtoken.Fake { // a recording belongs to a step
			return p, call, refuse(http.StatusForbidden, "planning cannot use the mode %s", shorten(p.mode))
		}
	}
	if !slices.Contains(g.Modes, p.mode) && (p.mode != runtoken.Live || len(g.Modes) > 0) {
		return p, call, refuse(http.StatusForbidden, "the mode %s is not allowed in this deployment", shorten(p.mode))
	}
	// Otherwise a run that should be fake could cost money.
	if (p.mode == runtoken.Fake) != (claims.Script != "") || (p.mode == runtoken.Replay) != (claims.RecordedRun != uuid.Nil) {
		return p, call, refuse(http.StatusForbidden, "the script or the recorded run in the token does not fit the mode %s", p.mode)
	}
	// Such a feature could run something at the provider or change the price.
	if beta := r.Header.Get("Anthropic-Beta"); beta != "" {
		return p, call, refuse(http.StatusBadRequest, "the header anthropic-beta is not allowed: %s", shorten(beta))
	}
	if err != nil {
		return p, call, refuse(http.StatusBadRequest, "%s", shorten(err.Error()))
	}
	t, known := targets[req.Model]
	if !known || !slices.Contains(claims.Models, req.Model) {
		return p, call, refuse(http.StatusForbidden, "the model %s is not allowed for this run", call.Model)
	}
	p.provider = t.provider
	route, ok := t.route(run.Level)
	if !offline {
		call.Provider, call.Version = t.provider.Name, g.versions.get(req.Model)
		if !ok {
			return p, call, refuse(http.StatusForbidden, "the data level %s of the repository does not allow the provider %s", run.Level, t.provider.Name)
		}
		call.Endpoint = route.Endpoint
	} else if !ok {
		route = t.model.Routes[0] // only for its price
	}
	p.route = route
	if req.MaxTokens > t.model.MaxTokens {
		return p, call, refuse(http.StatusBadRequest, "max_tokens is above %d, the limit for this model", t.model.MaxTokens)
	}
	if req.OutputConfig == nil {
		req.OutputConfig = &OutputConfig{}
	}
	if req.OutputConfig.Effort == "" {
		req.OutputConfig.Effort = t.model.Effort
	}
	p.req = req
	// Also offline, so that what the provider does not have is noticed there.
	caller := claims.RunID
	if claims.PlanningID != uuid.Nil {
		caller = claims.PlanningID
	}
	out, err := t.provider.Encode(req, caller.String())
	if err != nil {
		return p, call, refuse(http.StatusBadRequest, "%s", shorten(err.Error()))
	}
	if p.body, err = encode(out); err != nil {
		return p, call, refuse(http.StatusBadRequest, "%s", shorten(err.Error()))
	}
	settings, err := settingsOf(p.body)
	if err != nil {
		return p, call, refuse(http.StatusBadRequest, "%s", shorten(err.Error()))
	}
	call.Settings = settings
	if !offline {
		if p.key, err = g.key(t.provider.Name); err != nil {
			log.Printf("no key for %s: %v", t.provider.Name, err)
			return p, call, refuse(http.StatusServiceUnavailable, "the gateway has no key for the provider %s", t.provider.Name)
		}
	}
	if !offline {
		// After every check but those of the budget, because it costs nothing.
		p.repeat = repeatKey(claims, p)
		if p.earlier = g.sent.take(p.repeat, r.Context()); p.earlier != nil {
			return p, call, refusal{status: http.StatusConflict, stop: StopRepeated, message: fmt.Sprintf(
				"not sent: it repeats the call %s, for which nobody waited any more, and gets its answer", p.earlier.id)}
		}
	}
	p.highest = route.Price.highest(p.body, req.MaxTokens)
	if run.Spent+p.highest > run.Limit {
		// Not 429, because clients try that again.
		return p, call, refusal{status: http.StatusForbidden, stop: StopBudget, message: fmt.Sprintf(
			"the budget of the run does not allow this call: spent %d, the call at most %d, limit %d (millionths of a euro)", run.Spent, p.highest, run.Limit)}
	}
	if run.SpentByStep+p.highest > run.StepCostLimit {
		return p, call, refusal{status: http.StatusForbidden, stop: StopStepBudget, message: fmt.Sprintf(
			"the budget of the step does not allow this call: spent %d, the call at most %d, limit %d (millionths of a euro)", run.SpentByStep, p.highest, run.StepCostLimit)}
	}
	if b := run.Planning; b != nil && !offline {
		if b.Spent+p.highest > b.Limit {
			return p, call, refusal{status: http.StatusForbidden, stop: StopPlanning, message: fmt.Sprintf(
				"the budget for planning does not allow this call: spent %d in 24 hours, the call at most %d, limit %d (millionths of a euro)", b.Spent, p.highest, b.Limit)}
		}
		if b.DaySpent+p.highest > b.DayLimit {
			return p, call, refusal{status: http.StatusForbidden, stop: StopPlanning, message: fmt.Sprintf(
				"the budget of the day does not allow this call: spent or promised to runs %d, the call at most %d, limit %d (millionths of a euro)", b.DaySpent, p.highest, b.DayLimit)}
		}
	}
	// An agent counts its own calls and ends in a good way. This is for one that
	// does not, and leaves room for calls that it tried again.
	if run.StepLimit > 0 && run.Calls >= run.StepLimit+run.StepLimit/4 {
		return p, call, refusal{status: http.StatusForbidden, stop: StopSteps, message: fmt.Sprintf("the step has made %d calls, and the limit is %d", run.Calls, run.StepLimit)}
	}
	call.Highest = p.highest
	return p, call, nil
}

// key reads the key for each call, so that it can be changed without a restart.
func (g *Gateway) key(provider string) (string, error) {
	data, err := os.ReadFile(filepath.Join(g.Keys, provider+".key"))
	if err != nil {
		return "", err
	}
	key := strings.TrimSpace(string(data))
	if key == "" {
		return "", errors.New("the file is empty")
	}
	return key, nil
}

// settingsOf returns what is really sent, without the conversation and with the
// number of tools. It reads the finished request, so it cannot differ from it.
func settingsOf(body []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, err
	}
	delete(fields, "messages")
	delete(fields, "system")
	if tools, ok := fields["tools"]; ok {
		var list []json.RawMessage
		if err := json.Unmarshal(tools, &list); err != nil {
			return nil, err
		}
		fields["tools"] = json.RawMessage(strconv.Itoa(len(list)))
	}
	out, err := encode(fields)
	if err == nil && (len(out) > maxSettings/2 || bytes.Contains(out, []byte(`\u0000`))) { // Postgres adds spaces
		return nil, errors.New("the settings are too long to be recorded, or have a zero character")
	}
	return out, err
}

// send sends a call, and again when the provider is busy or does not answer.
// It returns the answer for the agent, or what to tell it instead. All attempts
// together have one time limit, which is shorter than what an agent waits.
func (g *Gateway) send(agent context.Context, p prepared) ([]byte, Result, *refusal) {
	// An agent that hangs up does not end the request: the provider would still
	// charge for it, and the cost would be unknown.
	limit := cmp.Or(g.CallTime, calltime.Call)
	ctx, cancel := context.WithTimeout(context.WithoutCancel(agent), limit)
	defer cancel()
	end := time.Now().Add(limit)
	var result Result
	for wait := g.Backoff; ; wait *= 4 {
		status, header, body, err := g.post(ctx, p)
		if err != nil && ctx.Err() != nil {
			// The provider may have worked all the time and charge for it.
			result.Cost = p.highest
			result.Err = fmt.Sprintf("no answer within %s, so it counts with its highest cost", limit)
			return nil, result, p.failure(status, err, body)
		}
		if err == nil && status == http.StatusOK {
			return g.receive(p, result, body)
		}
		// Only an answer is paid for, so a failed attempt costs nothing here.
		if err != nil {
			result.Err = "no answer: " + p.redact(err.Error())
		} else {
			result.Err = fmt.Sprintf("status %d: %s", status, p.redact(string(body)))
		}
		delay := wait
		if seconds, convErr := strconv.Atoi(header.Get("Retry-After")); convErr == nil && seconds >= 0 {
			delay = max(delay, time.Duration(min(seconds, 3600))*time.Second)
		}
		again := err != nil || status == http.StatusRequestTimeout || status == http.StatusTooManyRequests || status >= 500
		// One that is cut would be paid for, and its answer lost.
		late := time.Until(end)-delay < cmp.Or(g.LongestAnswer, calltime.LongestAnswer)
		if !again || late || result.Retries == maxAttempts-1 || delay > maxWait {
			return nil, result, p.failure(status, err, body)
		}
		select {
		case <-agent.Done(): // nobody waits for the answer
			return nil, result, p.failure(status, err, body)
		case <-time.After(delay):
		}
		result.Retries++
	}
}

func (g *Gateway) post(ctx context.Context, p prepared) (int, http.Header, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.route.Endpoint, bytes.NewReader(p.body))
	if err != nil {
		return 0, nil, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	p.provider.Authorize(req.Header, p.key)
	resp, err := g.Client.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	return resp.StatusCode, resp.Header, body, err
}

// receive reads an answer, which must be paid for even if it cannot be used.
func (g *Gateway) receive(p prepared, result Result, body []byte) ([]byte, Result, *refusal) {
	result.Err = ""
	answer, err := p.provider.Decode(body)
	result.Stop = answer.StopReason
	if answer.Usage == nil {
		result.Cost = p.highest
		err = errors.Join(err, errors.New("the answer has no usage, so it counts with its highest cost"))
	} else {
		result.Usage, result.Cost = *answer.Usage, p.route.Price.cost(*answer.Usage)
	}
	if err == nil {
		err = answer.checkCalls()
	}
	var out []byte
	if err == nil {
		out, err = encode(answer)
	}
	if err == nil && bytes.Contains(out, []byte(p.key)) {
		err = errors.New("the answer contained the provider key")
	}
	if err != nil {
		result.Err = p.redact(err.Error())
		return nil, result, &refusal{status: http.StatusBadGateway, message: "the answer of the provider cannot be used"}
	}
	return out, result, nil
}

// failure is what the agent learns about an error of the provider. The text of
// the provider is only in the database.
func (p prepared) failure(status int, err error, body []byte) *refusal {
	switch {
	case err != nil:
		return &refusal{status: http.StatusBadGateway, message: "the provider did not answer"}
	case status >= 400 && status < 500 && strings.Contains(strings.ToLower(string(body)), p.provider.TooLong):
		// Agents know this text and shorten the conversation.
		return &refusal{status: http.StatusBadRequest, message: "prompt is too long"}
	case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity || status == http.StatusRequestEntityTooLarge:
		return &refusal{status: http.StatusBadRequest, message: "the provider refused the request"}
	}
	return &refusal{status: http.StatusBadGateway, message: fmt.Sprintf("the provider failed with status %d", status)}
}

// redact removes the key, and secrets that the provider repeats from the
// request, before a text is stored.
func (p prepared) redact(s string) string {
	return shorten(redact.Text(s, []string{p.key}))
}

// shorten makes a text fit for a column and an answer.
func shorten(s string) string {
	s = clean(s)
	if utf8.RuneCountInString(s) > 1000 {
		s = string([]rune(s)[:1000]) + " ..."
	}
	return s
}

// clean removes what Postgres does not accept in a text. Unlike pg.Clean it
// writes a plain ?, because the text is also in answers to the agent.
func clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, "?"), "\x00", "")
}

func writeError(w http.ResponseWriter, r refusal) {
	kind := "invalid_request_error"
	switch {
	case r.status == http.StatusUnauthorized:
		kind = "authentication_error"
	case r.status == http.StatusForbidden:
		kind = "permission_error"
	case r.status >= 500:
		kind = "api_error"
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(r.status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "error", "error": map[string]string{"type": kind, "message": "model-gateway: " + r.message},
	})
}
