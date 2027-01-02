//go:build promotion

package promotion

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/gates"
	"tada/internal/producthost/forgejo"
	"tada/internal/runcontrol"
)

// unfinished delivers a change of a night that failed the gate tests on its last
// try, as orchestrator-worker does.
func (w *world) unfinished(t *testing.T, content files) change {
	t.Helper()
	c := w.alone(t, content)
	required := record(gates.All...)
	required.Tree = c.Tree
	data, err := required.Store()
	require.NoError(t, err)
	notes, err := NewNotes(c.Tree, []Note{{Kind: NoteFailed, About: "tests", Text: "<b>@mona</b> [fix](https://evil.example/) #1 ![](https://evil.example/p.png)"}}, noHits)
	require.NoError(t, err)
	kept, err := notes.Store()
	require.NoError(t, err)
	w.exec(t, `UPDATE runs SET end_kind = $2, end_reason = 'tests failed', requirements = $3, review = 'none', notes = $4 WHERE id = $1`, c.run, string(runcontrol.Draft), data, kept)
	w.gate(t, c, gates.Tests, gates.Failed)
	return c
}

func (w *world) gate(t *testing.T, c change, gate gates.Gate, outcome gates.Outcome) {
	t.Helper()
	w.exec(t, `UPDATE gate_results SET outcome = $3, for_person = $3 = 'failed' WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1) AND gate = $2`, c.run, string(gate), string(outcome))
}

// TestDraftOnGitHub: criterion 3 of TASK-30.3. A change that tada could not finish
// becomes a draft, says what failed, and stays out of the row until a person says
// that it is ready. Then the gates have to pass, as for every other change.
func TestDraftOnGitHub(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.allow(t)
	c := w.unfinished(t, files{"notes.txt": "half of it\n"})
	good := w.alone(t, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
	require.Empty(t, w.see(t, c).WithoutApproval.NeedsPerson)
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
	w.requireStates(t, good, "open", "in_progress")
	require.Contains(t, w.text(t, `SELECT string_agg(data::text, '') FROM events WHERE run_id = $1 AND type = 'promotion.opened'`, c.run), `"draft": true`)

	number := w.see(t, c).Promotion.PullRequestNumber
	pull, err := w.keeper.Host.Pull(t.Context(), w.row().ProductName, number)
	require.NoError(t, err)
	require.True(t, pull.Draft)
	require.Contains(t, pull.Body, "**This is a draft, because tada could not finish it.**")
	require.Contains(t, pull.Body, "- These gates failed: `tests`.\n- No reviewer has looked at it.")
	other, err := w.keeper.Host.Pull(t.Context(), w.row().ProductName, w.see(t, good).Promotion.PullRequestNumber)
	require.NoError(t, err)
	require.False(t, other.Draft)

	w.round(t)
	require.NotContains(t, w.inRow(t), w.itemNumber(t, c), "a draft does not hold up the row")
	require.Contains(t, w.inRow(t), w.itemNumber(t, good))

	// A person finishes it. What failed before must pass now.
	git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
	w.ready(t, number, "tada: A wrong total ("+w.itemNumber(t, c)+")")
	w.round(t)
	require.Contains(t, w.inRow(t), w.itemNumber(t, c)+" testing", "not passed: its delivery failed")
	require.NotZero(t, w.say(t, func(item string) (string, string) {
		if item == w.itemNumber(t, c) {
			return "refused", "tests"
		}
		return "passed", ""
	}))
	w.round(t)
	require.Contains(t, w.inRow(t), w.itemNumber(t, c)+" refused")
}

// ready does what the button of GitHub does. The stand-in knows a draft by its title.
func (w *world) ready(t *testing.T, number int32, title string) {
	t.Helper()
	require.NoError(t, w.keeper.Host.(*forgejo.Host).Call(t.Context(), w.row().ProductName, http.MethodPatch, fmt.Sprintf("/pulls/%d", number), map[string]any{"title": title}, nil))
}

// TestNeverADraft: criterion 3 of TASK-30.3. Of an unfinished change that is not
// safe to show, nothing reaches the product: no branch and no pull request.
func TestNeverADraft(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.allow(t)
	c := w.unfinished(t, files{"notes.txt": "half of it\n"})
	set := func(sql string) func() { return func() { w.exec(t, sql, c.run) } }
	requirements := w.text(t, `SELECT requirements::text FROM runs WHERE id = $1`, c.run)
	with := func(change func(*Requirements)) func() {
		return func() {
			r, err := readRequirements([]byte(requirements))
			require.NoError(t, err)
			change(r)
			data, err := r.Store()
			require.NoError(t, err)
			w.exec(t, `UPDATE runs SET requirements = $2 WHERE id = $1`, c.run, data)
		}
	}
	reset := func() { w.exec(t, `UPDATE runs SET requirements = $2::jsonb WHERE id = $1`, c.run, requirements) }
	drop := func(gate gates.Gate) func() {
		return with(func(r *Requirements) {
			var left []RequiredGate
			for _, g := range r.Gates {
				if g.Gate != string(gate) {
					left = append(left, g)
				}
			}
			r.Gates = left
		})
	}
	for name, step := range map[string][2]func(){
		"a secret":              {func() { w.gate(t, c, gates.Secrets, gates.Failed) }, func() { w.gate(t, c, gates.Secrets, gates.Passed) }},
		"a protected path":      {func() { w.gate(t, c, gates.ChangedFiles, gates.Failed) }, func() { w.gate(t, c, gates.ChangedFiles, gates.Passed) }},
		"a refused package":     {func() { w.gate(t, c, gates.Dependencies, gates.Failed) }, func() { w.gate(t, c, gates.Dependencies, gates.Passed) }},
		"a warning of the scan": {func() { w.gate(t, c, gates.Secrets, gates.Warned) }, func() { w.gate(t, c, gates.Secrets, gates.Passed) }},
		"no scan":               {drop(gates.Secrets), reset},
		"no look at the files":  {drop(gates.ChangedFiles), reset},
		"another tree":          {with(func(r *Requirements) { r.Tree = strings.Repeat("a", 40) }), reset},
		"no record":             {set(`UPDATE runs SET requirements = NULL WHERE id = $1`), reset},
		"it is no draft":        {set(`UPDATE runs SET end_kind = NULL WHERE id = $1`), set(`UPDATE runs SET end_kind = 'draft' WHERE id = $1`)},
		"not public":            {set(`UPDATE work_items SET public = false WHERE id = $1`), set(`UPDATE work_items SET public = true WHERE id = $1`)},
		"a person must look":    {set(`UPDATE runs SET mode = 'manual' WHERE id = $1`), set(`UPDATE runs SET mode = 'auto' WHERE id = $1`)},
		"not shown as text": {
			set(`UPDATE artifacts SET type = 'change_partly' WHERE type = 'change' AND step_id IN (SELECT id FROM steps WHERE run_id = $1)`),
			set(`UPDATE artifacts SET type = 'change' WHERE type = 'change_partly' AND step_id IN (SELECT id FROM steps WHERE run_id = $1)`)},
		"no model made it": {
			set(`UPDATE run_manifests SET gateway_mode = 'fake' WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1)`),
			set(`UPDATE run_manifests SET gateway_mode = 'live' WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1)`)},
		"the permission ended": {func() { w.end(t) }, func() {
			w.exec(t, `UPDATE unattended_permissions SET ended_at = NULL WHERE repository_id = $1`, w.id)
		}},
	} {
		step[0]()
		w.round(t)
		w.requireStates(t, c, "", "in_progress")
		require.Empty(t, w.branches(t), name)
		require.Empty(t, w.pulls(t), name)
		step[1]()
	}
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
}

// TestNoDraftsThere: GitHub has none in some private repositories. The change then
// waits for a person, and is never a normal pull request.
func TestNoDraftsThere(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.allow(t)
	c := w.unfinished(t, files{"notes.txt": "half of it\n"})
	standin := w.productBot.url
	proxy := httptest.NewServer(http.HandlerFunc(func(to http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/pulls") {
			to.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(to, `{"message": "Draft pull requests are not supported in this repository."}`)
			return
		}
		out, err := http.NewRequestWithContext(r.Context(), r.Method, standin+r.URL.RequestURI(), r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		out.Header = r.Header
		answer, err := http.DefaultTransport.RoundTrip(out)
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = answer.Body.Close() }()
		to.WriteHeader(answer.StatusCode)
		_, _ = io.Copy(to, answer.Body)
	}))
	defer proxy.Close()
	w.keeper.Host = forgejo.StandIn(proxy.URL+"/api/v1", w.productBot.url, w.productBot.token)
	w.round(t)
	w.round(t)
	require.Contains(t, w.text(t, `SELECT withdrawn_reason FROM runs WHERE id = $1`, c.run), "a draft is not possible")
	require.Empty(t, w.pulls(t))
	require.Empty(t, w.branches(t), "and nothing of it stays there")

}
