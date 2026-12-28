package backlogimport

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/redact"
)

var update = flag.Bool("update", false, "record again what the installed Backlog.md says about testdata/project")

const recording = "testdata/answers.json"

var now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

// recorded has what Backlog.md 2.0.5 says about testdata/project, by command.
// change can edit the answer to one command. So no test needs Backlog.md, except
// the one that compares the recording with it.
func recorded(t *testing.T, command string, change func(string) string) Run {
	t.Helper()
	raw, err := os.ReadFile(recording)
	require.NoError(t, err)
	var answers map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &answers))
	if command != "" {
		before := string(answers[command])
		after := change(before)
		require.NotEqual(t, before, after, "the change of %q does nothing", command)
		answers[command] = json.RawMessage(after)
	}
	return func(_ context.Context, args ...string) ([]byte, error) {
		answer, ok := answers[strings.Join(args, " ")]
		if !ok {
			return nil, fmt.Errorf("not recorded: %v", args)
		}
		var text string
		if json.Unmarshal(answer, &text) == nil {
			return []byte(text), nil
		}
		return answer, nil
	}
}

// TestRecording compares it with the installed Backlog.md. After a change of the
// project: go test ./internal/backlogimport -run TestRecording -update
func TestRecording(t *testing.T) {
	if _, err := exec.LookPath("backlog"); err != nil {
		t.Skip("Backlog.md is not installed")
	}
	dir := t.TempDir() // outside git, and Backlog.md may leave files there
	require.NoError(t, os.CopyFS(dir, os.DirFS("testdata/project")))
	answers := map[string]json.RawMessage{}
	var lock sync.Mutex // tasks are read at the same time
	_, err := Read(t.Context(), func(ctx context.Context, args ...string) ([]byte, error) {
		out, err := Command(dir)(ctx, args...)
		if err != nil {
			return nil, err
		}
		lock.Lock()
		defer lock.Unlock()
		answer := json.RawMessage(out)
		if !json.Valid(out) || args[0] == "config" {
			answer, err = json.Marshal(string(out))
		}
		answers[strings.Join(args, " ")] = answer
		return out, err
	})
	require.NoError(t, err)
	var got bytes.Buffer
	write := json.NewEncoder(&got)
	write.SetEscapeHTML(false)
	write.SetIndent("", "  ")
	require.NoError(t, write.Encode(answers))
	if *update {
		require.NoError(t, os.WriteFile(recording, got.Bytes(), 0o600))
	}
	want, err := os.ReadFile(recording)
	require.NoError(t, err)
	require.Equal(t, string(want), got.String())
}

func TestUnknownJSON(t *testing.T) {
	const view = "task view FIX-1.2 --json"
	replace := func(old, new string) func(string) string {
		return func(s string) string { return strings.Replace(s, old, new, 1) }
	}
	for name, c := range map[string]struct {
		command string
		change  func(string) string
		says    string
	}{
		"version":          {view, replace(`"schemaVersion": 2`, `"schemaVersion": 3`), "backlog task view FIX-1.2: it has version 3, and this import knows only version 2"},
		"version of list":  {"task list --json", replace(`"schemaVersion": 2`, `"schemaVersion": 1`), "backlog task list: it has version 1"},
		"kind":             {view, replace(`"task-view"`, `"task-list"`), `it is a "task-list", and not a "task-view"`},
		"field":            {view, replace(`"title"`, `"estimate": null, "title"`), "the field task.estimate is unknown"},
		"field outside":    {view, replace(`"task": {`, `"warnings": [], "task": {`), "the field warnings is unknown"},
		"field in a list":  {view, replace(`"checked": true`, `"checked": true, "by": "@sara"`), "the field task.acceptanceCriteria.0.by is unknown"},
		"spelling":         {view, replace(`"dueDate"`, `"duedate"`), "the field task.duedate is unknown"},
		"calculated field": {view, replace(`"missingDependencies"`, `"staleDependencies": [], "missingDependencies"`), "the field task.readiness.staleDependencies is unknown"},
		"missing field":    {view, replace(`"finalSummary": null,`, ``), "the field task.finalSummary is missing"},
		"type of a field":  {view, replace(`"ordinal": 12.5`, `"ordinal": "12.5"`), "ordinal"},
		"null":             {view, replace(`"title": "`, `"title": null, "x": "`), "title"},
		"not JSON":         {view, func(string) string { return `"Task not found"` }, "invalid character"},
		"other task":       {view, replace(`"id": "FIX-1.2"`, `"id": "FIX-7"`), `backlog task view FIX-1.2 gave the task "FIX-7"`},
		"milestones":       {"milestone list --show-completed --json", replace(`"title"`, `"description": "x", "title"`), "the field milestones.0.description is unknown"},
		"drafts":           {"draft list --json", replace(`"title"`, `"description": "x", "title"`), "the field drafts.0.description is unknown"},
		"documents":        {"doc list --json", replace(`"title"`, `"tags": [], "title"`), "the field documents.0.tags is unknown"},
		"setting":          {"config get checkActiveBranches", func(string) string { return `"maybe"` }, "neither true nor false"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := Read(t.Context(), recorded(t, c.command, c.change))
			require.ErrorContains(t, err, c.says)
		})
	}
	require.ErrorContains(t, decode([]byte("{\"schemaVersion\": 2, \"kind\": \"\xff\"}"), "", &struct{}{}), "UTF-8")
}

func project(t *testing.T) Project {
	t.Helper()
	p, err := Read(t.Context(), recorded(t, "", nil))
	require.NoError(t, err)
	return p
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	text, err := json.MarshalIndent(v, "", " ")
	require.NoError(t, err)
	return string(text)
}

// lost has the losses without their explanation.
func lost(p Plan) []string {
	var all []string
	for _, l := range p.Losses {
		all = append(all, strings.TrimSpace(l.Where+" "+l.Field+" "+l.Value))
	}
	return all
}

// fixtureLosses are what tada has no place for in testdata/project.
var fixtureLosses = []string{
	"m-0 description", "m-1 description",
	"FIX-1.1 archived true",
	"FIX-1.2 questions.2.decisionId decision-2",
	"DRAFT-1 texts",
	"the project defaults of the definition of done Documented",
	"the project decision decision-1 Use UTC", "the project decision decision-2 Which format?",
	"the project document doc-1 Guide",
	"the project decision decision-3 Old way", "the project document doc-2 Old guide",
}

func TestMap(t *testing.T) {
	plan := Map(project(t), now)
	require.ElementsMatch(t, fixtureLosses, lost(plan))
	require.Equal(t, "FIX", plan.Prefix)

	items := map[string]Item{}
	for _, i := range plan.Items {
		require.True(t, i.Parent == "" || items[i.Parent].Number != "", "%s comes before its parent", i.Number)
		items[i.Number] = i
	}
	states := map[string]string{}
	for number, i := range items {
		states[number] = i.State
	}
	// FIX-1.1 is done and moved out of the way by Backlog.md; FIX-3 is archived.
	require.Equal(t, map[string]string{"FIX-1": "in_progress", "FIX-1.1": "done", "FIX-1.2": "ready", "FIX-2": "ready", "FIX-3": "declined", "DRAFT-1": "draft"}, states)
	require.Equal(t, "Archived in Backlog.md, with the status To Do", items["FIX-3"].DeclineReason)
	require.True(t, items["FIX-1.2"].ForPerson)
	require.Equal(t, []string{"data", "with space"}, items["FIX-1.2"].Labels)
}

// TestLosses changes one value each, and expects that it is named.
func TestLosses(t *testing.T) {
	text := func(s string) *string { return &s }
	for says, change := range map[string]func(p *Project, full *Task){
		"FIX-1.2 status Waiting":                        func(_ *Project, f *Task) { f.Status = "Waiting" },
		"FIX-1.2 type epic":                             func(_ *Project, f *Task) { f.Type = text("epic") },
		"FIX-1.2 priority urgent":                       func(_ *Project, f *Task) { f.Priority = text("urgent") },
		"FIX-1.2 ordinal -1":                            func(_ *Project, f *Task) { f.Ordinal = new(float64); *f.Ordinal = -1 },
		"FIX-1.2 dueDate soon":                          func(_ *Project, f *Task) { f.DueDate = text("soon") },
		"FIX-1.2 createdAt":                             func(_ *Project, f *Task) { f.CreatedAt = nil },
		"FIX-1.2 createdAt 2026-12-01":                  func(_ *Project, f *Task) { f.CreatedAt = text("2026-12-01") },
		"FIX-1.2 updatedAt yesterday":                   func(_ *Project, f *Task) { f.UpdatedAt = text("yesterday") },
		"FIX-1.2 updatedAt 2027-01-01T00:00:00Z":        func(_ *Project, f *Task) { f.UpdatedAt = text("2027-01-01T00:00:00Z") },
		"FIX-1.2 milestone Some day":                    func(_ *Project, f *Task) { f.Milestone = text("Some day") },
		"FIX-1.2 parentTaskId FIX-99":                   func(_ *Project, f *Task) { f.ParentTaskID = text("FIX-99") },
		"FIX-1.2 dependencies FIX-99":                   func(_ *Project, f *Task) { f.Dependencies = []string{"FIX-99"} },
		"FIX-1.2 dependencies FIX-2":                    func(_ *Project, f *Task) { f.Dependencies = []string{"FIX-2", "FIX-2"} },
		"FIX-1.2 dependencies FIX-1.2":                  func(_ *Project, f *Task) { f.Dependencies = []string{"FIX-1.2"} },
		"FIX-1.2 parentTaskId FIX-1.2":                  func(_ *Project, f *Task) { f.ParentTaskID = text("FIX-1.2") },
		"FIX-1.2 title":                                 func(_ *Project, f *Task) { f.Title = " " },
		"FIX-1.2 title " + strings.Repeat("ø", 501):     func(_ *Project, f *Task) { f.Title = strings.Repeat("ø", 501) },
		"FIX-1.2 description a\x00b":                    func(_ *Project, f *Task) { f.Description = text("a\x00b") },
		"FIX-1.2 labels a\x00":                          func(_ *Project, f *Task) { f.Labels = []string{"a\x00"} },
		"FIX-1.2 labels " + strings.Repeat("l", 8192):   func(_ *Project, f *Task) { f.Labels = []string{strings.Repeat("l", 8192)} },
		"FIX-1.2 assignees " + strings.Repeat("a", 201): func(_ *Project, f *Task) { f.Assignees = []string{strings.Repeat("a", 201)} },
		"FIX-1.2 acceptanceCriteria.1 twice":            func(_ *Project, f *Task) { f.AcceptanceCriteria = []Check{{1, "one", true}, {1, "twice", true}} },
		"FIX-1.2 comments.1.createdAt now":              func(_ *Project, f *Task) { f.Comments[0].CreatedAt = "now" },
		"FIX-1.2 workflowHistory.1.status Waiting":      func(_ *Project, f *Task) { f.WorkflowHistory[0].Status = text("Waiting") },
		"FIX-1.2 workflowHistory.1.from Waiting":        func(_ *Project, f *Task) { f.WorkflowHistory[0].From = text("Waiting") },
		"FIX-1.2 workflowHistory.2.from To Do":          func(_ *Project, f *Task) { f.WorkflowHistory[1].From = text("To Do") },
		"FIX-1.2 workflowHistory.1 long ago":            func(_ *Project, f *Task) { f.WorkflowHistory[0].At = "long ago" },
		"fix-7 id fix-7":                                func(_ *Project, f *Task) { f.ID = "fix-7" },
		"DRAFT-1 id DRAFT-1":                            func(p *Project, _ *Task) { p.Drafts = append(p.Drafts, p.Drafts[0]) },
		"Some day id Some day":                          func(p *Project, _ *Task) { p.Milestones[0].ID = "Some day" },
	} {
		t.Run(says[:min(50, len(says))], func(t *testing.T) {
			p := project(t)
			for i := range p.Tasks {
				if p.Tasks[i].ID == "FIX-1.2" {
					change(&p, &p.Tasks[i])
				}
			}
			require.Contains(t, lost(Map(p, now)), says)
		})
	}
}

func TestLongerCircle(t *testing.T) {
	p := project(t)
	for i := range p.Tasks {
		switch p.Tasks[i].ID { // FIX-2 waits for both, and FIX-1.2 for FIX-1.1
		case "FIX-1.1":
			p.Tasks[i].Dependencies = []string{"FIX-2"}
		case "FIX-1":
			parent := "FIX-1.2"
			p.Tasks[i].ParentTaskID = &parent
		}
	}
	plan := Map(p, now)
	circles := map[string]int{}
	for _, l := range plan.Losses {
		if l.Why == "it makes a circle" {
			circles[l.Field]++
		}
	}
	require.Equal(t, []string{"dependencies", "parentTaskId"}, slices.Sorted(maps.Keys(circles)))
	require.Equal(t, 1, circles["parentTaskId"])
	require.Len(t, plan.Items, 6)
}

func noQuestion([]auth.Typed) error { return nil }

// A person finds the place by the names, and the texts have everything that an
// import would store.
func TestTexts(t *testing.T) {
	key := "ghp_" + strings.Repeat("a", 36)
	p := Plan{Milestones: []Goal{{Key: "m-1", Title: "Pilot"}}, Items: []Item{{
		Number: "MR-1", Title: "One", Body: "with " + key, DoneList: []backlog.Criterion{{Number: 1, Text: key}},
		Comments: []backlog.Comment{{Text: "fine"}, {Text: key}}, FinalSummary: key, History: []Event{{Field: "notes", After: key}},
	}}}
	var found []string
	for _, text := range p.Texts() {
		if len(redact.Find(text.Text)) > 0 {
			found = append(found, text.Field)
		}
	}
	require.Equal(t, []string{"MR-1, description", "MR-1, comments", "MR-1, definition of done", "MR-1, final summary", "MR-1, history"}, found)
	require.Equal(t, auth.Typed{Field: "m-1, title", Text: "Pilot"}, p.Texts()[0])
}
