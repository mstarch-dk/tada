package backlogtools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/backlog"
	"tada/internal/definition"
)

type reader struct {
	repository uuid.UUID
	asked      string
	err        error
}

func (r *reader) SearchAsAgent(_ context.Context, _ backlog.Actor, repository uuid.UUID, query string) ([]backlog.Found, int, error) {
	r.repository, r.asked = repository, query
	return []backlog.Found{{Number: "MR-1", Title: "a\nb", State: "done"}}, 30, r.err
}

func (r *reader) ReadAsAgent(_ context.Context, _ backlog.Actor, repository uuid.UUID, number string) (backlog.ForAgent, error) {
	r.repository, r.asked = repository, number
	return backlog.ForAgent{
		Found: backlog.Found{Number: "MR-1", Title: "Totals", Type: "bug", State: "done"}, Body: "Wrong <b>sum</b>.", Labels: []string{"ui", "money"},
		FinalSummary: "Rounds once.", Notes: strings.Repeat("n", 30000), Criteria: []backlog.Criterion{{Number: 2, Text: "It adds up", Met: true}},
		Links: []backlog.Link{{Kind: "blocked_by", From: true, Number: "MR-2", Title: "Next", State: "ready"}, {Kind: "parent", Number: "MR-3", Title: "Epic", State: "done"}},
	}, r.err
}

func (r *reader) AskAsAgent(_ context.Context, _ backlog.Actor, repository uuid.UUID, question, reason string) (backlog.Decision, error) {
	r.repository, r.asked = repository, question+"|"+reason
	if question == "known" {
		return backlog.Decision{Request: 3, Answer: "no", Reason: "Too slow"}, r.err
	}
	return backlog.Decision{Request: 4}, r.err
}

func (r *reader) ProposeAsAgent(_ context.Context, _ backlog.Actor, repository uuid.UUID, c backlog.Change) (backlog.Proposal, error) {
	r.repository, r.asked = repository, *c.Title+"|"+*c.Body+"|"+*c.Type
	return backlog.Proposal{Number: "MR-9", Known: *c.Title == "known", Left: 3}, r.err
}

func (r *reader) NoteAsAgent(_ context.Context, _ backlog.Actor, repository uuid.UUID, n backlog.ClosingNote) error {
	r.repository, r.asked = repository, n.Step.String()+"|"+n.Done+"|"+n.Decided+"|"+n.NotChecked
	return r.err
}

func (r *reader) PlanAsAgent(_ context.Context, _ backlog.Actor, repository uuid.UUID, p backlog.Plan) (backlog.Planned, error) {
	r.repository, r.asked = repository, fmt.Sprintf("%+v", p)
	return backlog.Planned{Epic: "MR-20", Items: len(p.Items), Faults: map[string][]string{"faulty": {"item 1: it has no criteria"}}[p.Title]}, r.err
}

type bench struct {
	*reader
	Server
	headers map[string]string
}

func newBench(t *testing.T) *bench {
	t.Helper()
	key := filepath.Join(t.TempDir(), "key")
	require.NoError(t, os.WriteFile(key, []byte("secret\n"), 0o600))
	r := &reader{}
	return &bench{r, Server{Backlog: r, KeyFile: key}, map[string]string{
		"Authorization": "Bearer secret", headerRun: uuid.NewString(), headerStep: uuid.NewString(), headerRepository: uuid.NewString(),
	}}
}

func (b *bench) ask(t *testing.T, body string) (int, string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	for k, v := range b.headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	b.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// call returns the text of the result, and whether it is an error.
func (b *bench) call(t *testing.T, tool, arguments string) (string, bool) {
	t.Helper()
	code, body := b.ask(t, `{"jsonrpc":"2.0","id":"x","method":"tools/call","params":{"name":"`+tool+`","arguments":`+arguments+`}}`)
	require.Equal(t, http.StatusOK, code)
	var a struct {
		ID     string
		Result struct {
			Content []struct{ Type, Text string }
			IsError bool
		}
	}
	require.NoError(t, json.Unmarshal([]byte(body), &a))
	require.Equal(t, "x", a.ID)
	require.Len(t, a.Result.Content, 1)
	return a.Result.Content[0].Text, a.Result.IsError
}

func TestTools(t *testing.T) {
	b := newBench(t)
	text, failed := b.call(t, "search", `{"query": "sum"}`)
	require.False(t, failed)
	require.Equal(t, "MR-1 [done] a b\n\nThese are 1 of 30 items. Add a word to find fewer.\n", text)
	require.Equal(t, []string{b.headers[headerRepository], "sum"}, []string{b.repository.String(), b.asked})

	text, failed = b.call(t, "read", `{"number": "MR-1", "repository": "`+uuid.NewString()+`"}`)
	require.False(t, failed)
	require.Equal(t, b.headers[headerRepository], b.repository.String(), "never from the arguments")
	require.Equal(t, "MR-1: Totals\nState: done\nType: bug\nLabels: ui, money\nLink: is waited for by MR-2 [ready] Next\nLink: part of MR-3 [done] Epic\n\n"+
		"Description:\n\nWrong <b>sum</b>.\n\nAcceptance criteria:\n\n2. [x] It adds up\n\nResult:\n\nRounds once.\n\nNotes:\n\n"+strings.Repeat("n", 20000)+"\n\n[tada: the rest is not here, because it is too long]\n", text)
}

func TestAsk(t *testing.T) {
	b := newBench(t)
	text, failed := b.call(t, "ask", `{"question": "May we?", "reason": "r", "repository": "`+uuid.NewString()+`"}`)
	require.False(t, failed)
	require.Equal(t, "A person has to answer request 4. tada ends your work now. Do nothing else.", text)
	require.Equal(t, []string{b.headers[headerRepository], "May we?|r"}, []string{b.repository.String(), b.asked})
	text, _ = b.call(t, "ask", `{"question": "known", "reason": "r"}`)
	require.Equal(t, "A person has decided about this already, in request 3. The answer is no: Too slow", text)
}

// TestWrites: what an agent sends beside the texts, such as an item, a run or a
// step, counts for nothing.
func TestWrites(t *testing.T) {
	b := newBench(t)
	more := `, "number": "MR-1", "state": "ready", "run": "` + uuid.NewString() + `", "step": "` + uuid.NewString() + `", "repository": "` + uuid.NewString() + `"}`
	text, failed := b.call(t, "propose", `{"title": "T", "description": "D", "type": "bug"`+more)
	require.False(t, failed)
	require.Equal(t, "MR-9 is a draft now, and a person decides about it. You can propose 3 more.", text)
	require.Equal(t, []string{b.headers[headerRepository], "T|D|bug"}, []string{b.repository.String(), b.asked})
	text, _ = b.call(t, "propose", `{"title": "known"}`)
	require.Equal(t, "This was proposed already, as MR-9. Nothing was changed.", text)

	text, failed = b.call(t, "note", `{"done": "a", "decided": "b", "not_checked": "c"`+more)
	require.False(t, failed)
	require.Contains(t, text, "The note is kept")
	require.Equal(t, []string{b.headers[headerRepository], b.headers[headerStep] + "|a|b|c"}, []string{b.repository.String(), b.asked})
	b.err = backlog.Refuse(backlog.ErrRefused, "a run may propose at most 5 items")
	text, failed = b.call(t, "propose", `{"title": "T"}`)
	require.True(t, failed)
	require.Equal(t, "a run may propose at most 5 items", text)
	b.asked = ""
	delete(b.headers, headerStep)
	_, failed = b.call(t, "note", `{"done": "a", "decided": "b", "not_checked": "c"}`)
	require.True(t, failed)
	require.Empty(t, b.asked)
}

// TestPlan: what stands beside the plan, such as a state, counts for nothing.
func TestPlan(t *testing.T) {
	b := newBench(t)
	const plan = `{"title": "T", "summary": "S", "state": "ready", "run": "x", "items": [{"title": "a", "description": "d", "work": "bug_fix", "lines": 5,
		"criteria": ["c"], "waits_for": [], "covers": [1], "state": "ready", "released": true}], "not_covered": [{"part": 2, "reason": "r"}]}`
	text, failed := b.call(t, "plan", plan)
	require.False(t, failed)
	require.Equal(t, "The plan is stored as MR-20, with 1 drafts, and a person decides about them. End your work.", text)
	require.Equal(t, "{Title:T Summary:S Items:[{Title:a Description:d Work:bug_fix Lines:5 Criteria:[c] WaitsFor:[] Covers:[1]}] NotCovered:[{Part:2 Reason:r}]}", b.asked)
	require.Equal(t, b.headers[headerRepository], b.repository.String())
	text, failed = b.call(t, "plan", `{"title": "faulty"}`)
	require.False(t, failed, "it is stored")
	require.Contains(t, text, "stored as MR-20")
	require.Contains(t, text, "\n- item 1: it has no criteria\nCorrect what you can and send the whole plan again")
	text, failed = b.call(t, "plan", `{"title": "T", "items": "all of it"}`)
	require.True(t, failed)
	require.Contains(t, text, "does not have the form")
}

func TestFailures(t *testing.T) {
	b := newBench(t)
	text, failed := b.call(t, "delete", `{}`)
	require.True(t, failed)
	require.Contains(t, text, "there is no tool")
	text, failed = b.call(t, "read", `{"number": 7}`)
	require.True(t, failed)
	require.Contains(t, text, "must be texts")
	b.err = errors.New("password=x at 10.0.0.1")
	text, failed = b.call(t, "read", `{"number": "MR-1"}`)
	require.True(t, failed)
	require.Equal(t, "The backlog cannot be read at the moment.", text)

	b = newBench(t)
	for _, header := range []string{headerRun, headerRepository} {
		was := b.headers[header]
		b.headers[header] = "x"
		_, failed = b.call(t, "read", `{"number": "MR-1"}`)
		require.True(t, failed, header)
		b.headers[header] = was
	}
	require.Empty(t, b.asked)
}

func TestAccess(t *testing.T) {
	b := newBench(t)
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, wrong := range []string{"", "secret", "Bearer ", "Bearer secret2"} {
		b.headers["Authorization"] = wrong
		code, _ := b.ask(t, list)
		require.Equal(t, http.StatusUnauthorized, code, wrong)
	}
	require.NoError(t, os.WriteFile(b.KeyFile, []byte("\n"), 0o600))
	b.headers["Authorization"] = "Bearer "
	code, _ := b.ask(t, list)
	require.Equal(t, http.StatusUnauthorized, code, "an empty key opens nothing")
}

// TestProtocol: mcp-gateway looks at the list for no run, and must know each tool.
func TestProtocol(t *testing.T) {
	b := newBench(t)
	delete(b.headers, headerRun)
	delete(b.headers, headerRepository)
	code, body := b.ask(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	require.Equal(t, http.StatusOK, code)
	var a struct {
		Result struct{ Tools []struct{ Name string } }
	}
	require.NoError(t, json.Unmarshal([]byte(body), &a))
	require.Len(t, a.Result.Tools, 6)
	for _, tool := range a.Result.Tools {
		require.Equal(t, definition.Tool{PrivateData: true, UntrustedContent: tool.Name == "search" || tool.Name == "read"}, definition.Known.Tools["backlog/"+tool.Name], tool.Name)
	}
	for body, want := range map[string]int{
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`: http.StatusAccepted, `{"id":1,"method":"initialize"}`: http.StatusOK,
		`x`: http.StatusBadRequest, `{"id":1,"method":"` + strings.Repeat("x", maxRequest) + `"}`: http.StatusBadRequest,
	} {
		code, _ := b.ask(t, body)
		require.Equal(t, want, code, "%.60s", body)
	}
	_, body = b.ask(t, `{"id":1,"method":"prompts/list"}`)
	require.Contains(t, body, "-32601")
}
