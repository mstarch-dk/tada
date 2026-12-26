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
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/untrusted"
)

type reader struct {
	repository uuid.UUID
	asked      string
	faults     []string
	criteria   int // long ones, to make the item long
	err        error
}

func (r *reader) SearchAsAgent(_ context.Context, _ backlog.Actor, repository uuid.UUID, query string) ([]backlog.Found, int, error) {
	r.repository, r.asked = repository, query
	return []backlog.Found{{Number: "MR-1", Title: "a\nb", State: "done"}}, 30, r.err
}

func (r *reader) ReadAsAgent(_ context.Context, _ backlog.Actor, repository uuid.UUID, number string) (backlog.ForAgent, error) {
	r.repository, r.asked = repository, number
	item := backlog.ForAgent{
		Found: backlog.Found{Number: "MR-1", Title: "Totals", Type: "bug", State: "done"}, Body: "Wrong <b>sum</b>.", Labels: []string{"ui", "money"},
		FinalSummary: "Rounds once.", Notes: strings.Repeat("n", 30000), Criteria: []backlog.Criterion{{Number: 2, Text: "It adds up", Met: true}},
		Links: []backlog.Link{{Kind: "blocked_by", From: true, Number: "MR-2", Title: "Next", State: "ready"}, {Kind: "parent", Number: "MR-3", Title: "Epic", State: "done"}},
	}
	for n := range r.criteria {
		item.Criteria = append(item.Criteria, backlog.Criterion{Number: int32(n + 3), Text: strings.Repeat("c", 4000)})
	}
	return item, r.err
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

func (r *reader) did(what string, repository uuid.UUID, args ...any) (backlog.Changed, error) {
	given, err := json.Marshal(args)
	r.repository, r.asked = repository, what+string(given)
	return backlog.Changed{Number: "MR-5", Said: []string{"MR-6 waited for it."}, Faults: r.faults}, errors.Join(r.err, err)
}

func (r *reader) ShowPlan(_ context.Context, _ backlog.Actor, repository uuid.UUID, number string) (string, error) {
	_, err := r.did("show", repository, number)
	return "the plan", err
}

func (r *reader) AddToPlan(_ context.Context, _ backlog.Actor, repository uuid.UUID, s backlog.Step) (backlog.Changed, error) {
	return r.did("add", repository, s)
}

func (r *reader) ChangeInPlan(_ context.Context, _ backlog.Actor, repository uuid.UUID, number string, version int32, s backlog.Step) (backlog.Changed, error) {
	return r.did("change", repository, number, version, s)
}

func (r *reader) RemoveFromPlan(_ context.Context, _ backlog.Actor, repository uuid.UUID, number string, version int32, reason string) (backlog.Changed, error) {
	return r.did("remove", repository, number, version, reason)
}

func (r *reader) ChangePlan(_ context.Context, _ backlog.Actor, repository uuid.UUID, version int32, s backlog.About) (backlog.Changed, error) {
	return r.did("about", repository, version, s)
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
		"Description:\n\nWrong <b>sum</b>.\n\nAcceptance criteria:\n\n2. [x] It adds up\n\nResult:\n\nRounds once.\n\nNotes:\n\n"+strings.Repeat("n", 30000)+"\n", text)

	b.criteria = 60
	whole, parts := "", 0
	for number, of := 1, 1; number <= of; number++ {
		text, failed = b.call(t, "read", fmt.Sprintf(`{"number": "MR-1", "part": %d}`, number))
		require.False(t, failed)
		var said int
		_, err := fmt.Sscanf(text, "This is part %d of %d.", &said, &of)
		require.NoError(t, err)
		require.Equal(t, number, said)
		require.LessOrEqual(t, len(text), maxPart+100)
		_, text, _ = strings.Cut(text, "\n\n")
		whole, parts = whole+text, of
	}
	require.Equal(t, 8, parts)
	for n := range 60 {
		require.Contains(t, whole, fmt.Sprintf("\n%d. [ ] %s\n", n+3, strings.Repeat("c", 4000)))
	}
	first, _ := b.call(t, "read", `{"number": "MR-1"}`)
	require.True(t, strings.HasPrefix(first, "This is part 1 of 8. The argument part gives the others.\n\nMR-1: Totals"))
	for _, wrong := range []string{"9", "-1"} {
		text, failed = b.call(t, "read", `{"number": "MR-1", "part": `+wrong+`}`)
		require.True(t, failed)
		require.Equal(t, "there is no part "+wrong+": the answer has 8", text)
	}
}

func TestSplit(t *testing.T) {
	line := strings.Repeat("ü", 999) + "\n"
	for name, c := range map[string]struct {
		text  string
		parts int
	}{
		"empty": {"", 1}, "just fits": {strings.Repeat("x", maxPart), 1}, "one more": {strings.Repeat("x", maxPart+1), 2},
		"lines": {strings.Repeat(line, 100), 3}, "a long line": {line + strings.Repeat("x", 2*maxPart), 3},
		"hidden characters": {strings.Repeat("\u200b", maxPart/4), 2},
	} {
		parts := split(c.text)
		require.Len(t, parts, c.parts, name)
		require.Equal(t, c.text, strings.Join(parts, ""), name)
		for i, part := range parts {
			require.LessOrEqual(t, utf8.RuneCountInString(untrusted.Reveal(part)), maxPart, name)
			if name == "lines" {
				require.True(t, strings.HasSuffix(part, "\n"), "part %d ends within a line", i+1)
			}
		}
	}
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
	require.Equal(t, "{Title:T Summary:S Items:[{Title:a Description:d Work:bug_fix Lines:5 Criteria:[c] WaitsFor:[] Covers:[1] own:false}] NotCovered:[{Part:2 Reason:r}]}", b.asked)
	require.Equal(t, b.headers[headerRepository], b.repository.String())
	text, failed = b.call(t, "plan", `{"title": "faulty"}`)
	require.False(t, failed, "it is stored")
	require.Contains(t, text, "stored as MR-20")
	require.Contains(t, text, "\n- item 1: it has no criteria\nCorrect what you can. If you send the whole plan again")
	text, failed = b.call(t, "plan", `{"title": "T", "items": "all of it"}`)
	require.True(t, failed)
	require.Contains(t, text, "does not have the form")
}

// TestSteps: what is left out stays, an empty list is one, and no argument names
// the plan, the run or the repository.
func TestSteps(t *testing.T) {
	b := newBench(t)
	elsewhere := `, "repository": "` + uuid.NewString() + `", "run": "` + uuid.NewString() + `", "epic": "MR-99", "plan": "MR-99"}`
	for _, c := range [][3]string{
		{"plan_show", `{"number": ""`, `show[""]`},
		{"plan_add", `{"title": "t", "lines": 0, "covers": [2], "waits_for": ["MR-1"], "after": "first"`, `add[{"Title":"t","Description":null,"Work":null,"Lines":0,"Criteria":null,"WaitsFor":["MR-1"],"Covers":[2],"After":"first"}]`},
		{"plan_change", `{"number": "MR-5", "version": 3, "waits_for": []`, `change["MR-5",3,{"Title":null,"Description":null,"Work":null,"Lines":null,"Criteria":null,"WaitsFor":[],"Covers":null,"After":null}]`},
		{"plan_remove", `{"number": "MR-5", "version": 0, "reason": "r"`, `remove["MR-5",0,"r"]`},
		{"plan_about", `{"version": 1, "not_covered": [{"part": 2, "reason": "r"}]`, `about[1,{"Title":null,"Summary":null,"NotCovered":[{"part":2,"reason":"r"}]}]`},
	} {
		text, failed := b.call(t, c[0], c[1]+elsewhere)
		require.False(t, failed, text)
		require.Equal(t, c[2], b.asked)
		require.Equal(t, b.headers[headerRepository], b.repository.String())
	}
	b.faults = make([]string, 60)
	text, _ := b.call(t, "plan_remove", `{"number": "MR-5", "version": 0, "reason": "r"}`)
	require.True(t, strings.HasPrefix(text, "MR-5 is not in the plan any more.\nMR-6 waited for it.\ntada finds 60 faults in the plan now:\n"), text)
	require.True(t, strings.HasSuffix(text, "- and 10 more"))
	for _, wrong := range [][2]string{{"plan_change", `{"number": "MR-5"}`}, {"plan_change", `{"version": "x"}`}, {"plan_approve", `{"version": 1}`}} {
		b.asked = ""
		_, failed := b.call(t, wrong[0], wrong[1])
		require.True(t, failed)
		require.Empty(t, b.asked)
	}
}

func TestFailures(t *testing.T) {
	b := newBench(t)
	text, failed := b.call(t, "delete", `{}`)
	require.True(t, failed)
	require.Contains(t, text, "there is no tool")
	text, failed = b.call(t, "read", `{"number": 7}`)
	require.True(t, failed)
	require.Contains(t, text, "do not have the form")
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
	require.Len(t, a.Result.Tools, 11)
	for _, tool := range a.Result.Tools {
		require.Equal(t, definition.Tool{PrivateData: true, Marked: true, UntrustedContent: tool.Name == "search" || tool.Name == "read" || strings.HasPrefix(tool.Name, "plan_")}, definition.Known.Tools["backlog/"+tool.Name], tool.Name)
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
