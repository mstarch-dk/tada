//go:build postgres

// Tests with a real Postgres: `make backlog-test` starts a throwaway one.
package backlogimport

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/gen/db"
)

type world struct {
	*testing.T
	backlog.Backlog
	repository uuid.UUID
	viewer     backlog.Actor
}

func newWorld(t *testing.T) world {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	w := world{T: t, Backlog: backlog.Backlog{Pool: pool, Service: "test"}, repository: uuid.New(), viewer: backlog.Person(auth.Caller{ID: uuid.New(), Roles: []auth.Role{auth.Viewer}})}
	_, err = pool.Exec(t.Context(), "INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, 'acme/shop-' || $1::uuid::text, $1::uuid::text || '/shop')", w.repository)
	require.NoError(t, err)
	return w
}

func (w world) write(p Plan) error {
	return pgx.BeginFunc(w.Context(), w.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		if err := q.ActAs(w.Context(), db.ActAsParams{Kind: "tada"}); err != nil {
			return err
		}
		return Write(w.Context(), q, w.repository, p)
	})
}

// TestImport stores the fixture project, or the one in BACKLOG_PROJECT, which
// needs the installed Backlog.md. Then it writes the JSON of Backlog.md from
// what is stored, and compares.
func TestImport(t *testing.T) {
	t.Run("fixture", func(t *testing.T) { compareStored(t, project(t)) })
	if dir := os.Getenv("BACKLOG_PROJECT"); dir != "" {
		t.Run("project", func(t *testing.T) {
			p, err := Read(t.Context(), Command(dir))
			require.NoError(t, err)
			compareStored(t, p)
			t.Logf("%d tasks and %d milestones are the same", len(p.Tasks), len(p.Milestones))
		})
	}
}

func compareStored(t *testing.T, p Project) {
	w := newWorld(t)
	plan := Map(p, time.Now())
	require.NoError(t, w.write(plan))

	stored, err := w.List(t.Context(), w.viewer, w.repository, backlog.Filter{})
	require.NoError(t, err)
	require.Len(t, stored, len(p.Tasks)+len(p.Drafts))
	settings, err := w.Settings(t.Context(), w.viewer, w.repository)
	require.NoError(t, err)
	require.Equal(t, plan.Prefix, settings.Prefix)
	for _, i := range stored {
		require.False(t, i.Released || i.Startable || i.TakenBy != "", "%s could begin", i.Number)
	}

	milestones, err := w.Milestones(t.Context(), w.viewer, w.repository)
	require.NoError(t, err)
	require.Len(t, milestones, len(p.Milestones)+len(p.ArchivedMilestones))
	for _, m := range milestones {
		is := func(o ArchivedMilestone) bool {
			return o == ArchivedMilestone{m.Key, m.Title, o.DueDate} && value(o.DueDate) == m.Due
		}
		require.True(t, !m.Archived && slices.ContainsFunc(p.Milestones, func(o Milestone) bool { return is(o.ArchivedMilestone) }) ||
			m.Archived && slices.ContainsFunc(p.ArchivedMilestones, is), "%+v", m)
	}

	for _, task := range p.Tasks {
		id, err := w.Find(t.Context(), w.viewer, w.repository, task.ID)
		require.NoError(t, err)
		require.Equal(t, asJSON(t, comparable(task)), asJSON(t, comparable(w.asTask(id))), task.ID)
	}
	for _, draft := range p.Drafts {
		id, err := w.Find(t.Context(), w.viewer, w.repository, draft.ID)
		require.NoError(t, err)
		back := comparable(w.asTask(id)).Summary
		back.AcceptanceCriteriaCount = draft.AcceptanceCriteriaCount // a loss
		require.Equal(t, asJSON(t, comparable(Task{Listed: Listed{Summary: draft}}).Summary), asJSON(t, back), draft.ID)
	}
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	text, err := json.MarshalIndent(v, "", " ")
	require.NoError(t, err)
	return string(text)
}

// comparable takes away what differs on purpose. Everything else must be the
// same.
func comparable(t Task) Task {
	// Where the file is, and what repeats other tasks or records. The parent is
	// compared at the child, because Backlog.md leaves out those put away.
	t.Path, t.DependencyGraph, t.ResolvedDecisions, t.DecisionNotices, t.Readiness, t.Subtasks = nil, Graph{}, nil, nil, Readiness{}, nil
	t.Archived = t.Archived && t.Status != "Done" // a loss
	// These have no order in tada.
	t.Dependencies, t.Assignees, t.Labels = sorted(t.Dependencies), sorted(t.Assignees), slices.Clone(t.Labels)
	if i := slices.Index(t.Labels, ForPerson); i >= 0 { // a mark, and no label
		t.Labels = append(slices.Delete(t.Labels, i, i+1), ForPerson)
	}
	if t.UpdatedAt == nil {
		t.UpdatedAt = t.CreatedAt
	}
	t.Questions = slices.Clone(t.Questions)
	for i := range t.Questions {
		t.Questions[i].DecisionID = "" // a loss
	}
	return t
}

func sorted(s []string) []string { return append([]string{}, slices.Sorted(slices.Values(s))...) }

// asTask is the way back, without the code of the way in.
func (w world) asTask(id uuid.UUID) Task {
	w.Helper()
	d, err := w.Get(w.Context(), w.viewer, id)
	require.NoError(w, err)
	maybe := func(s string) *string {
		if s == "" {
			return nil
		}
		return &s
	}
	stamp := func(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }
	status := func(state string) string {
		return map[string]string{"ready": "To Do", "in_progress": "In Progress", "done": "Done", "draft": "Draft"}[state]
	}
	created, updated := stamp(d.CreatedAt), stamp(d.UpdatedAt)
	var t Task
	t.Summary = Summary{
		ID: d.Number, Title: d.Title, Status: status(d.State), Type: maybe(d.Type), Priority: maybe(d.Priority), Assignees: d.Assignees, Labels: d.Labels,
		Milestone: maybe(d.Milestone), AcceptanceCriteriaCompleted: int(d.CriteriaMet), AcceptanceCriteriaCount: int(d.Criteria),
		References: d.References, ModifiedFiles: d.ChangedFiles, Ordinal: d.Rank, CreatedAt: &created, UpdatedAt: &updated, DueDate: maybe(d.Due),
	}
	if d.State == backlog.Declined {
		t.Archived = true
		_, t.Status, _ = strings.Cut(d.DeclineReason, "with the status ")
	}
	if d.ForPerson {
		t.Labels = append(t.Labels, "for-person")
	}
	t.IsReady, t.IsBlocked, t.OpenQuestionCount, t.NeedsFeedback = d.Ready, d.Blocked, int(d.OpenQuestions), d.OpenQuestions > 0
	t.Description, t.ImplementationPlan, t.ImplementationNotes, t.FinalSummary = maybe(d.Body), maybe(d.Plan), maybe(d.Notes), maybe(d.FinalSummary)
	t.Documentation, t.Decisions = d.Documentation, d.Decisions
	t.AcceptanceCriteria, t.DefinitionOfDone, t.Comments, t.Questions, t.WorkflowHistory = []Check{}, []Check{}, []Remark{}, []Question{}, []Step{}
	for _, l := range d.Links {
		switch {
		case l.Kind == "parent" && !l.From:
			t.ParentTaskID = &l.Number
		case l.Kind == "blocked_by" && !l.From:
			t.Dependencies = append(t.Dependencies, l.Number)
		case l.Kind != "blocked_by" && l.Kind != "parent":
			w.Errorf("%s has a link %s", d.Number, l.Kind)
		}
	}
	for _, c := range d.AcceptanceCriteria {
		t.AcceptanceCriteria = append(t.AcceptanceCriteria, Check{c.Number, c.Text, c.Met})
	}
	for _, c := range d.DoneList {
		t.DefinitionOfDone = append(t.DefinitionOfDone, Check{c.Number, c.Text, c.Met})
	}
	for _, c := range d.Comments {
		t.Comments = append(t.Comments, Remark{c.Number, Said{c.Text, stamp(c.At), maybe(c.Author)}})
	}
	for _, q := range d.Questions {
		one := Question{Remark: Remark{q.Number, Said{q.Text, stamp(q.AskedAt), maybe(q.AskedBy)}}}
		if q.Answer != "" {
			one.Answer = &Said{q.Answer, stamp(q.AnsweredAt), maybe(q.AnsweredBy)}
		}
		t.Questions = append(t.Questions, one)
	}

	history, err := w.History(w.Context(), w.viewer, id)
	require.NoError(w, err)
	imported := 0
	for _, h := range history {
		if !h.Imported {
			continue
		}
		imported++
		at := stamp(h.At)
		if h.Field == "created" {
			require.Equal(w, created, at)
			t.Reporter = maybe(h.By)
			continue
		}
		last := len(t.WorkflowHistory) - 1
		// One entry of Backlog.md is several here, all with its time.
		if last < 0 || t.WorkflowHistory[last].At != at || h.Field == "state" {
			t.WorkflowHistory = append(t.WorkflowHistory, Step{At: at, Checked: Ticks{[]int32{}, []int32{}}, Unchecked: Ticks{[]int32{}, []int32{}}})
			last++
		}
		step := &t.WorkflowHistory[last]
		if h.Field == "state" {
			var before, after string
			require.NoError(w, json.Unmarshal(h.After, &after))
			if h.Before != nil {
				require.NoError(w, json.Unmarshal(h.Before, &before))
			}
			step.From, step.Status = maybe(status(before)), maybe(status(after))
			continue
		}
		list, number, _ := strings.Cut(h.Field, ".")
		var n int32
		var after struct{ Met bool }
		_, err := fmt.Sscan(number, &n)
		require.NoError(w, err)
		require.NoError(w, json.Unmarshal(h.After, &after))
		ticks := &step.Unchecked
		if after.Met {
			ticks = &step.Checked
		}
		to := &ticks.Done
		if list == "acceptance" {
			to = &ticks.Acceptance
		}
		*to = append(*to, n)
	}
	require.Positive(w, imported)
	return t
}

// TestSecondImport is refused as a whole. Finding what changed is TASK-29.11.
func TestSecondImport(t *testing.T) {
	w := newWorld(t)
	plan := Map(project(t), now)
	require.NoError(t, w.write(plan))
	count := func() (n int) {
		require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT count(*) FROM backlog_history WHERE repository_id = $1", w.repository).Scan(&n))
		return n
	}
	before := count()
	require.Error(t, w.write(plan))
	require.Equal(t, before, count())
}

// TestLimits: what Map lets through fits, and one more does not. So the limits
// of Map are those of the database.
func TestLimits(t *testing.T) {
	w := newWorld(t)
	n := 0
	for name, c := range map[string]struct {
		most int
		set  func(i *Item, size int)
	}{
		"number":     {mostNumber, func(i *Item, size int) { i.Number = "FIX" + strings.Repeat("X", size-6) + "-10" }},
		"title":      {mostTitle, func(i *Item, size int) { i.Title = strings.Repeat("ø", size) }},
		"body":       {mostBody, func(i *Item, size int) { i.Body = strings.Repeat("ø", size) }},
		"plan":       {mostText, func(i *Item, size int) { i.Plan = strings.Repeat("ø", size) }},
		"notes":      {mostText, func(i *Item, size int) { i.Notes = strings.Repeat("ø", size) }},
		"summary":    {mostText, func(i *Item, size int) { i.FinalSummary = strings.Repeat("ø", size) }},
		"labels":     {50, func(i *Item, size int) { i.Labels = slices.Repeat([]string{"l"}, size) }},
		"references": {1000, func(i *Item, size int) { i.References = slices.Repeat([]string{"r"}, size) }},
		"assignee":   {mostName, func(i *Item, size int) { i.Assignees = []string{strings.Repeat("ø", size)} }},
		"criterion": {mostEntry, func(i *Item, size int) {
			i.Criteria = []backlog.Criterion{{Number: 1, Text: strings.Repeat("ø", size)}}
		}},
		"comment": {mostBody, func(i *Item, size int) {
			i.Comments = []backlog.Comment{{Number: 1, Text: strings.Repeat("ø", size), At: now.Add(-time.Hour)}}
		}},
		"question": {mostBody, func(i *Item, size int) {
			i.Questions = []backlog.Question{{Number: 1, Text: strings.Repeat("ø", size), AskedAt: now.Add(-time.Hour)}}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, more := range []int{0, 1} {
				n++
				i := Item{Number: fmt.Sprintf("FIX-%d", n), Title: "t", State: backlog.Ready, Labels: []string{}, References: []string{}, ChangedFiles: []string{}, CreatedAt: now.AddDate(-1, 0, 0), UpdatedAt: now.AddDate(-1, 0, 0)}
				c.set(&i, c.most+more)
				err := w.write(Plan{Items: []Item{i}})
				if more == 0 {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, "SQLSTATE 23514")
				}
			}
		})
	}
	// Lists are measured from above, so their quotes and backslashes must count.
	m := &mapper{}
	for _, one := range []string{`"`, `\`, "a b", "ø,", "{}"} {
		list := []string{}
		for len(m.list("labels", append(list, strings.Repeat(one, 160)), 50, 8192)) > 0 {
			list = append(list, strings.Repeat(one, 160))
		}
		require.NotEmpty(t, list)
		n++
		require.NoError(t, w.write(Plan{Items: []Item{{Number: fmt.Sprintf("FIX-%d", n), Title: "t", State: backlog.Ready, Labels: list, References: []string{}, ChangedFiles: []string{}, CreatedAt: now.AddDate(-1, 0, 0), UpdatedAt: now.AddDate(-1, 0, 0)}}}))
	}
}
