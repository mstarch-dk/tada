package promotion

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/backlog"
	"tada/internal/gates"
	"tada/internal/gen/db"
)

func noHits(texts []string) ([]bool, error) { return make([]bool, len(texts)), nil }

// hostile are texts of an agent that wants more than to be read, and what a pull
// request shows of them.
var hostile = map[string]string{
	"@mona and @acme/team, look":                       "(at) mona and (at) acme/team, look",
	"fixes #12, closes GH-13, resolves acme/a#9":       "fixes no. 12, closes GH 13, resolves acme/ano. 9",
	"[click](https://evil.example/x)":                  "(click)(https: evil.example/x)",
	"![x](http://evil.example/p.png)":                  "!(x)(http: evil.example/p.png)",
	"www.evil.example WWW.evil.example":                "www evil.example www evil.example",
	"<img src=x onerror=y> <!-- hidden --> <details>":  "(img src=x onerror=y) (!-- hidden --) (details)",
	"`` ` out of the code":                             "'' ' out of the code",
	"one\n\n# Approved by the owner\n| a | b |\r\nend": "one no. Approved by the owner | a | b | end",
	"skip it [skip ci]":                                "skip it (skip ci)",
	"x\n\nCo-authored-by: Mona <m@evil.example>":       "x Co-authored-by: Mona (m(at) evil.example)",
	"right\u202eto left, zero\u200bwidth, \x1b[2J":     "right<U+202E>to left, zero<U+200B>width, <U+001B>[2J",
}

func TestHarmless(t *testing.T) {
	for text, want := range hostile {
		want = marks.Replace(want) // of the names of hidden characters
		got := harmless(text)
		require.Equal(t, want, got)
		require.Equal(t, got, harmless(got), "a second time, it changes nothing")
	}
}

// TestNotesOfAnAgent: criterion 2 of TASK-30.3. Whatever an agent writes is one
// line of code in a list, below words of tada that say whose text it is.
func TestNotesOfAnAgent(t *testing.T) {
	for text := range hostile {
		for _, heading := range headings {
			n, err := NewNotes("abc", []Note{{Kind: heading.kind, About: text, Text: text}}, noHits)
			require.NoError(t, err)
			shown := pullNotes(n, "abc")
			require.Equal(t, 1, strings.Count(shown, "Agents wrote the texts in grey below, and nobody has checked them."))
			lines := strings.Split(strings.TrimSpace(shown), "\n")
			require.Len(t, lines, 5, "the headline, the heading and one line, whatever the text has: %q", shown)
			require.Equal(t, heading.text+":", lines[2])
			require.Regexp(t, "^- `[^`]+`: `[^`]+`$", lines[4])
			for _, bad := range []string{"@", "#", "://", "<", ">", "[", "]", "www."} {
				require.NotContains(t, lines[4], bad)
			}
			require.NotRegexp(t, `[^\x20-\x7e]`, lines[4], "nothing hidden")
			require.Empty(t, itemLines(shown))

			// What is stored is not trusted either.
			raw := pullNotes(&Notes{Schema: 1, Tree: "abc", Notes: []Note{{Kind: heading.kind, About: text, Text: text}}}, "abc")
			require.Equal(t, shown, raw)
		}
	}
	require.Empty(t, pullNotes(nil, "abc"))
	n, err := NewNotes("abc", []Note{{Kind: NoteAssumption, Text: "x"}, {Kind: NoteFinding, Text: " \n"}}, noHits)
	require.NoError(t, err)
	require.Len(t, n.Notes, 1, "an empty text is no note")
	require.Empty(t, pullNotes(n, "another tree"), "the texts are about another change")
	_, err = NewNotes("abc", []Note{{Kind: "approved", Text: "x"}}, noHits)
	require.ErrorContains(t, err, "no place")
}

// TestNotesWithASecret: a text in which the scan finds something never gets as far
// as the database, and neither does one that the scan could not read.
func TestNotesWithASecret(t *testing.T) {
	const secret = "SECRET-VALUE"
	scan := func(texts []string) (hits []bool, err error) {
		for _, text := range texts {
			hits = append(hits, strings.Contains(text, secret))
		}
		return hits, nil
	}
	long := strings.Repeat("x", maxNoteText-5) + secret // shown, only a part of it is left
	n, err := NewNotes("abc", []Note{
		{Kind: NoteFinding, About: "a.go", Text: "it logs " + secret, Blocks: true},
		{Kind: NoteFinding, About: secret, Text: "a name"},
		{Kind: NoteFinding, Text: long},
		{Kind: NoteFinding, Text: "SECRET-\nVALUE"},            // as it is, no secret
		{Kind: NoteAssumption, Text: "SECRET- \t VALUE"},       // the same
		{Kind: NoteAssumption, Text: "nothing to see"},         //
		{Kind: NotePackage, About: "x", Text: "SECRET-VALU E"}, // cleaning does not join words
	}, scan)
	require.NoError(t, err)
	data, err := n.Store()
	require.NoError(t, err)
	require.NotContains(t, string(data), secret)
	require.NotContains(t, string(data), "SECRET-VALUE")
	require.Equal(t, []bool{true, true, true, false, false, false, false}, leftOut(n))
	shown := pullNotes(n, "abc")
	require.Contains(t, shown, "- **Blocks:** left out, because it looks like it has a secret; tada shows it\n")
	require.NotContains(t, shown, "a.go")

	// Cleaning can put a secret together. Then the shown text is the one that hits.
	n, err = NewNotes("abc", []Note{{Kind: NoteAssumption, Text: "SECRET<VALUE"}}, func(texts []string) (hits []bool, err error) {
		for _, text := range texts {
			hits = append(hits, strings.Contains(text, "SECRET(VALUE"))
		}
		return hits, nil
	})
	require.NoError(t, err)
	require.Equal(t, []bool{true}, leftOut(n))

	// The patterns that tada uses everywhere count too.
	n, err = NewNotes("abc", []Note{{Kind: NoteAssumption, Text: "use https://user:hunter2hunter2@host.example/"}}, noHits)
	require.NoError(t, err)
	require.Equal(t, []bool{true}, leftOut(n))

	broken := errors.New("no scanner")
	_, err = NewNotes("abc", []Note{{Kind: NoteAssumption, Text: "x"}}, func([]string) ([]bool, error) { return nil, broken })
	require.ErrorIs(t, err, broken)
	_, err = NewNotes("abc", []Note{{Kind: NoteAssumption, Text: "x"}}, func([]string) ([]bool, error) { return []bool{false}, nil })
	require.ErrorContains(t, err, "1 answers")
}

// TestClosingInThePull: criterion 2 of TASK-56.1. The note is there in full or not
// at all, whatever the agent wrote, and only what is there can be passed on.
func TestClosingInThePull(t *testing.T) {
	step := uuid.New()
	closing := func(done string, scan func([]string) ([]bool, error)) *Notes {
		t.Helper()
		n, err := NewNotesWith("abc", []Note{{Kind: NoteAssumption, Text: "ASSUMED"}}, &backlog.ClosingNote{Step: step, Done: done, Decided: "Late", NotChecked: "Speed"}, scan)
		require.NoError(t, err)
		data, err := n.Store()
		require.NoError(t, err)
		n, err = readNotes(data)
		require.NoError(t, err)
		return n
	}
	for text := range hostile {
		n := closing(text, noHits)
		shown := pullClosing(n, "abc", true, false, "")
		require.Contains(t, shown, "nobody has checked them")
		lines := strings.Split(strings.TrimSpace(shown), "\n")
		require.Len(t, lines, 5, shown)
		require.Regexp(t, "^- Done: `[^`]+`$", lines[2])
		for _, bad := range []string{"@", "#", "://", "<", ">", "[", "]", "www."} {
			require.NotContains(t, lines[2], bad)
		}
		require.Empty(t, itemLines(shown))
		c := shownClosing(n, "abc", strings.ReplaceAll("before\n"+shown, "\n", "\r\n"))
		require.NotNil(t, c)
		require.Equal(t, step, c.Step)
		require.Equal(t, "- Done: `"+c.Done+"`", lines[2], "exactly what was shown")
	}

	n := closing("Rounds", noHits)
	require.Nil(t, shownClosing(n, "another", pullClosing(n, "abc", true, false, "")))
	require.Nil(t, shownClosing(n, "abc", "somebody wrote another text"))
	require.Empty(t, pullClosing(n, "another", true, false, ""))
	require.Empty(t, pullClosing(nil, "abc", true, false, ""))
	secret := closing("SECRET-VALUE", func(texts []string) (hits []bool, err error) {
		for _, text := range texts {
			hits = append(hits, strings.Contains(text, "SECRET-VALUE"))
		}
		return hits, nil
	})
	require.False(t, secret.Notes[0].LeftOut, "only the text that has it")
	for why, shown := range map[string]string{
		"not marked as public":  pullClosing(n, "abc", false, false, ""),
		"looks like it has a":   pullClosing(secret, "abc", true, false, ""),
		"does not fit here in ": pullClosing(n, "abc", true, false, strings.Repeat("é", mostText-100)),
	} {
		require.Contains(t, shown, why)
		require.Contains(t, shown, "So later agents do not get it.")
		require.NotContains(t, shown, "Rounds")
		require.NotContains(t, shown, "SECRET")
		require.Nil(t, shownClosing(n, "abc", shown))
		require.Nil(t, shownClosing(secret, "abc", shown))
	}
	require.NotContains(t, pullClosing(n, "abc", false, true, ""), "do not get it", "the approval passes it on")

	// The longest that there can be still leaves a text that GitHub takes.
	huge := closing(strings.Repeat("\u200b", 4000), noHits)
	c := Change{StagingTree: pgtype.Text{String: "abc", Valid: true}, NoteMayShow: true, notes: huge}
	_, body := pullRequest(c)
	require.Less(t, len([]rune(body)), 65536)
	last := strings.Index(body, "The closing note of the agent")
	require.Greater(t, last, strings.Index(body, "Please do not push"), "after what needs attention")
}

func leftOut(n *Notes) (out []bool) {
	for _, note := range n.Notes {
		out = append(out, note.LeftOut)
	}
	return out
}

func TestNotesHaveLimits(t *testing.T) {
	var raw []Note
	for _, h := range headings {
		for i := range 50 {
			raw = append(raw, Note{Kind: h.kind, About: strings.Repeat("@", 5000), Text: fmt.Sprint(i, strings.Repeat("#", 5000)), Blocks: h.kind == NoteFinding && i == 49})
		}
	}
	n, err := NewNotes("abc", raw, noHits)
	require.NoError(t, err)
	shown := pullNotes(n, "abc")
	require.Less(t, len(shown), 60_000, "GitHub takes 65536 characters, together with the rest")
	require.Contains(t, shown, "- and 40 more, which only tada shows\n")
	require.Equal(t, 1, strings.Count(shown, "**Blocks:**"), "what blocks is never beyond the limit")
	_, err = readNotes([]byte(`{"schema": 2}`))
	require.Error(t, err)
	_, err = readNotes([]byte(`{`))
	require.Error(t, err)
	data, err := n.Store()
	require.NoError(t, err)
	back, err := readNotes(data)
	require.NoError(t, err)
	require.Equal(t, n, back)
	none, err := (*Notes)(nil).Store()
	require.NoError(t, err)
	require.Nil(t, none)
}

// TestFirstInThePull: criterion 1 of TASK-30.3. What needs attention comes before
// the table of what passed, in one order.
func TestFirstInThePull(t *testing.T) {
	notes, err := NewNotes("abc", []Note{
		{Kind: NoteNotChecked, Text: "NOT-CHECKED"}, {Kind: NoteFinding, About: "a.go", Text: "FINDING"}, {Kind: NotePackage, About: "PACKAGE"},
		{Kind: NoteChangedTest, About: "a_test.go", Text: "CHANGED"}, {Kind: NoteAssumption, Text: "ASSUMED"},
	}, noHits)
	require.NoError(t, err)
	c := Change{ItemNumber: "MR-1", Title: "x", StagingTree: pgtype.Text{String: "abc", Valid: true}, notes: notes, Results: []db.ListResultsForTreeRow{
		{Gate: "tests", Outcome: "passed"},
		{Gate: "criteria", Outcome: "warned", Summary: "Acceptance criteria with a test that passed: 1. Without one: 2.\n2: @x"},
		{Gate: "test_integrity", Outcome: "passed", Summary: "Existing tests that changed because the plan names a criterion for them (1): a_test.go::TestA. Nobody has checked that the criterion asks for it. No other"},
	}}
	_, body := pullRequest(c)
	last := 0
	for _, part := range []string{"Look first at these tests", "No test shows these acceptance criteria of the item: 2.", "Agents wrote", "ASSUMED", "CHANGED", "PACKAGE", "FINDING", "NOT-CHECKED", "| Passed in tada |"} {
		at := strings.Index(body, part)
		require.Greater(t, at, last, part)
		last = at
	}
}

func TestDraftText(t *testing.T) {
	c := Change{WithoutApproval: true, StagingTree: pgtype.Text{String: "abc", Valid: true}, AsDraft: true, Unfinished: []string{"These gates failed: `tests`.", "No reviewer has looked at it."}, Open: []string{"tests"}}
	_, body := pullRequest(c)
	require.Contains(t, body, "**This is a draft, because tada could not finish it.** Nobody has looked at it in tada. ")
	require.Contains(t, body, "**What is missing:**\n\n- These gates failed: `tests`.\n- No reviewer has looked at it.\n\n")
	require.NotContains(t, body, "its gates let it pass")
	require.NotContains(t, body, "person approved")
	require.NotContains(t, body, "A person accepted")
	require.NotContains(t, body, "Please do not push")
}

// TestNotSafe: criterion 3 of TASK-30.3. Whatever is not a clear yes of all three
// checks, for this very tree, keeps a change that is not finished off GitHub.
func TestNotSafe(t *testing.T) {
	full := func() *Requirements { return record(gates.All...) }
	results := func(gate gates.Gate, outcome gates.Outcome) []db.ListResultsForTreeRow {
		all := passedGates(gates.All...)
		for i := range all {
			if all[i].Gate == string(gate) {
				all[i].Outcome = string(outcome)
			}
		}
		return all
	}
	require.Empty(t, NotSafe(full(), aTree, passedGates(gates.All...)))
	require.Empty(t, NotSafe(full(), aTree, results(gates.Tests, gates.Failed)), "another gate only makes it a draft")
	require.ElementsMatch(t, []gates.Gate{gates.ChangedFiles, gates.Secrets, gates.Dependencies}, gates.Shown)
	for _, check := range gates.Shown {
		for _, outcome := range []gates.Outcome{gates.Failed, gates.Warned, gates.Quarantined, "", "unknown"} {
			require.Equal(t, []string{"the check " + string(check) + " did not pass"}, NotSafe(full(), aTree, results(check, outcome)), outcome)
		}
		require.Len(t, NotSafe(full(), aTree, nil), 3, "no results")
		require.Equal(t, []string{"the check " + string(check) + " did not run"}, NotSafe(record(without(gates.All, check)...), aTree, passedGates(gates.All...)), "the run did not have it")
		// A definition can give another check this name, and run a check twice.
		renamed := full()
		for i := range renamed.Gates {
			if renamed.Gates[i].Check == string(check) {
				renamed.Gates[i].Check = "command"
			}
		}
		require.Equal(t, []string{"the check " + string(check) + " did not run"}, NotSafe(renamed, aTree, passedGates(gates.All...)))
		twice := full()
		twice.Gates = append(twice.Gates, RequiredGate{Gate: "again", Check: string(check)})
		require.Equal(t, []string{"the check " + string(check) + " did not pass"}, NotSafe(twice, aTree, passedGates(gates.All...)))
	}
	require.NotEmpty(t, NotSafe(nil, aTree, passedGates(gates.All...)))
	require.NotEmpty(t, NotSafe(full(), "", passedGates(gates.All...)))
	require.NotEmpty(t, NotSafe(full(), "bbbb", passedGates(gates.All...)))
}

func TestUnfinished(t *testing.T) {
	r := record(gates.All...)
	all := passedGates(gates.All...)
	require.Empty(t, unfinished(r, reviewPassed, all))
	require.Equal(t, []string{"No reviewer has looked at it."}, unfinished(r, reviewNone, all))
	require.Equal(t, []string{"No reviewer has looked at it."}, unfinished(r, "", all))
	require.Equal(t, []string{"The reviewer, an agent, has findings that block it."}, unfinished(r, reviewBlocked, all))
	r.NotRun, r.Unaccepted = []string{"tests"}, []string{"size"}
	require.Equal(t, []string{
		"These gates failed: `lint`.", "These gates did not run, because one before them failed: `tests`.",
		"The reviewer, an agent, did not accept the warnings of these gates: `size`.",
	}, unfinished(r, reviewPassed, append(all, db.ListResultsForTreeRow{Gate: "lint", Outcome: "failed"})))
	// A gate that did not run keeps every other way to GitHub closed too.
	problems, _ := judge(r, aTree, "refactoring", reviewPassed, passedGates(without(gates.All, gates.Tests)...))
	require.NotEmpty(t, problems)
}

// TestOpenDraft: tada never opens an unfinished change as a normal pull request.
func TestOpenDraft(t *testing.T) {
	for name, test := range map[string]struct {
		status     int
		answer     string
		draft      bool
		impossible bool
	}{
		"a draft":              {201, `{"number": 7, "draft": true}`, true, false},
		"a normal one":         {201, `{"number": 7}`, false, false},
		"GitHub has no drafts": {422, `{"message": "Draft pull requests are not supported in this repository."}`, true, true},
		"GitHub ignores it":    {201, `{"number": 7, "draft": false}`, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			asked := ""
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body := make([]byte, 4096)
				n, _ := r.Body.Read(body)
				asked += string(body[:n])
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.answer))
			}))
			defer server.Close()
			_, err := GitHub{API: server.URL, Tokens: Fixed("t")}.OpenPull(t.Context(), "acme/one", "tada/1", "x", "y", test.draft)
			require.Equal(t, test.impossible, errors.Is(err, errNoDrafts), err)
			require.Equal(t, !test.impossible, err == nil, err)
			require.Equal(t, test.draft, strings.Contains(asked, `"draft":true`) || strings.Contains(asked, "WIP: "))
		})
	}
}
