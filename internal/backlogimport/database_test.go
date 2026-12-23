//go:build postgres

// Tests with a real Postgres: `make backlog-test` starts a throwaway one.
package backlogimport

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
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
	repository                         uuid.UUID
	viewer, operator, admin, assistant backlog.Actor // the last is that of the admin
}

func newWorld(t *testing.T) world {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	w := world{T: t, Backlog: backlog.Backlog{Pool: pool, Service: "test"}, repository: uuid.New()}
	person := func(role auth.Role) auth.Caller {
		id := uuid.New()
		_, err := pool.Exec(t.Context(), "INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'import-test', $1::uuid::text, $2)", id, role)
		require.NoError(t, err)
		return auth.Caller{ID: id, Login: string(role), Roles: []auth.Role{role}}
	}
	admin := person(auth.Admin)
	w.viewer, w.operator, w.admin = backlog.Person(person(auth.Viewer)), backlog.Person(person(auth.Operator)), backlog.Person(admin)
	w.assistant = backlog.AssistantOf(admin, "claude")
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

	back := map[string]Task{}
	for _, t := range w.export().Tasks {
		back[t.ID] = t
	}
	for _, task := range p.Tasks {
		require.Equal(t, asJSON(t, comparable(task)), asJSON(t, comparable(back[task.ID])), task.ID)
	}
	for _, draft := range p.Drafts {
		one := comparable(back[draft.ID]).Summary
		one.AcceptanceCriteriaCount = draft.AcceptanceCriteriaCount // a loss
		require.Equal(t, asJSON(t, comparable(Task{Listed: Listed{Summary: draft}}).Summary), asJSON(t, one), draft.ID)
	}
}

func (w world) export() Out {
	w.Helper()
	whole, err := w.Export(w.Context(), w.operator, w.repository)
	require.NoError(w, err)
	return Unmap(whole)
}

func (w world) load(p Plan) (bool, error) {
	return Import(w.Context(), w.Backlog, w.admin, w.repository, p, len(p.Losses))
}

// comparable takes away what differs on purpose. Everything else must be the
// same.
func comparable(t Task) Task {
	// Where the file is, and what repeats other tasks or records. The parent is
	// compared at the child, because Backlog.md leaves out those put away.
	t.Path, t.DependencyGraph, t.ResolvedDecisions, t.DecisionNotices, t.Readiness, t.Subtasks = nil, Graph{}, nil, nil, Readiness{}, nil
	t.Archived = t.Archived && t.Status != "Done" // a loss
	t.Labels = slices.Clone(t.Labels)
	if i := slices.Index(t.Labels, ForPerson); i >= 0 { // a mark, and no label
		t.Labels = append(slices.Delete(t.Labels, i, i+1), ForPerson)
	}
	t.Questions = slices.Clone(t.Questions)
	for i := range t.Questions {
		t.Questions[i].DecisionID = "" // a loss
	}
	return t
}

// TestRoundTrip is import, export and import again, with the installed
// Backlog.md: for the fixture project, and for the one in BACKLOG_PROJECT. It
// compares the whole JSON of each task view, and prints every difference.
func TestRoundTrip(t *testing.T) {
	if _, err := exec.LookPath("backlog"); err != nil {
		t.Skip("Backlog.md is not installed")
	}
	t.Run("fixture", func(t *testing.T) {
		require.Equal(t, map[string][]string{
			"path":   {"FIX-1.1", "FIX-1.2"},
			"labels": {"FIX-1.2"}, // the mark for a person comes last
			// Done and put away: it is only done, and no longer missing in the epic.
			"archived": {"FIX-1.1"}, "subtasks": {"FIX-1"},
			// Decisions are no part of the backlog of tada.
			"questions": {"FIX-1.2"}, "decisionNotices": {"FIX-1.2"}, "resolvedDecisions": {"FIX-1.2"},
		}, roundTrip(t, project(t)))
	})
	if dir := os.Getenv("BACKLOG_PROJECT"); dir != "" {
		t.Run("project", func(t *testing.T) {
			p, err := Read(t.Context(), Command(dir))
			require.NoError(t, err)
			differences := roundTrip(t, p)
			t.Logf("%d tasks. Fields that differ, with their tasks: %s", len(p.Tasks), asJSON(t, differences))
			for field := range differences { // those of the fixture, which the README lists
				require.Contains(t, []string{"path", "labels", "archived", "subtasks", "questions", "decisionNotices", "resolvedDecisions"}, field)
			}
		})
	}
}

// roundTrip returns the tasks that differ, by field.
func roundTrip(t *testing.T, p Project) map[string][]string {
	first, second := newWorld(t), newWorld(t)
	there, err := first.load(Map(p, time.Now()))
	require.NoError(t, err)
	require.False(t, there)
	files, missing := Files(first.export())
	for _, l := range missing {
		t.Log("missing:", l)
	}
	require.Empty(t, missing, "a backlog from Backlog.md has a field for everything")
	again, err := Read(t.Context(), Command(save(t, files)))
	require.NoError(t, err)
	require.Len(t, again.Tasks, len(p.Tasks))

	// What came back gives the same backlog and the same files.
	there, err = second.load(Map(again, time.Now()))
	require.NoError(t, err)
	require.False(t, there)
	filesAgain, _ := Files(second.export())
	if len(p.Drafts) == 0 { // their texts are not in the JSON
		require.Equal(t, files, filesAgain)
	}

	back := map[string]Task{}
	for _, one := range again.Tasks {
		back[one.ID] = one
	}
	differences := map[string][]string{}
	fields := func(one Task) (all map[string]json.RawMessage) {
		require.NoError(t, json.Unmarshal([]byte(asJSON(t, one)), &all))
		return all
	}
	for _, one := range p.Tasks {
		before, after := fields(one), fields(back[one.ID])
		require.Len(t, after, len(before))
		for name, value := range before {
			if string(value) == string(after[name]) {
				continue
			}
			differences[name] = append(differences[name], one.ID)
			if name != "path" {
				t.Logf("%s %s\nbefore %s\nafter  %s", one.ID, name, value, after[name])
			}
		}
	}
	for _, all := range differences {
		slices.SortFunc(all, byNumber)
	}
	return differences
}

// TestSecondImport changes nothing if everything is as it was. Otherwise it
// names what is not, and still changes nothing.
func TestSecondImport(t *testing.T) {
	p := project(t)
	plan := Map(p, now)
	other := func(change func(*Project)) Plan {
		q := project(t)
		change(&q)
		return Map(q, now)
	}
	edit := func(number string, c backlog.Change) func(world) {
		return func(w world) {
			id, err := w.Find(t.Context(), w.operator, w.repository, number)
			require.NoError(t, err)
			d, err := w.Get(t.Context(), w.operator, id)
			require.NoError(t, err)
			require.NoError(t, w.Edit(t.Context(), w.operator, id, d.Version, c))
		}
	}
	milestone := func(c backlog.MilestoneChange) func(world) {
		return func(w world) {
			all, err := w.Milestones(t.Context(), w.viewer, w.repository)
			require.NoError(t, err)
			require.NoError(t, w.EditMilestone(t.Context(), w.operator, all[0].ID, all[0].Version, c))
		}
	}
	nothing := func(world) {}
	for name, c := range map[string]struct {
		inTada func(world)
		plan   Plan
		says   string // empty: it is there already
	}{
		"the same":                   {nothing, plan, ""},
		"later":                      {nothing, Map(p, now.AddDate(0, 0, 1)), ""},
		"description of a milestone": {milestone(backlog.MilestoneChange{Body: new("By hand")}), plan, ""},
		"a text":                     {edit("FIX-2", backlog.Change{Notes: backlog.Text{Append: []string{"x"}}}), plan, "FIX-2 was changed in tada since: notes, by operator, 20"},
		"a comment":                  {edit("FIX-2", backlog.Change{Comments: []string{"x"}}), plan, "FIX-2 was changed in tada since: comment.1, by operator"},
		"a label":                    {edit("FIX-1.2", backlog.Change{Labels: backlog.List{Add: []string{"x"}}}), plan, "FIX-1.2 was changed in tada since: labels"},
		"there and back": {func(w world) {
			edit("FIX-2", backlog.Change{Title: new("x")})(w)
			edit("FIX-2", backlog.Change{Title: new("Bare")})(w)
		}, plan, "FIX-2 was changed in tada since: title"},
		"title of a milestone": {milestone(backlog.MilestoneChange{Title: new("Other")}), plan, "m-0 is another milestone in tada, or was changed"},
		"deleted": {func(w world) {
			id, err := w.Find(t.Context(), w.admin, w.repository, "FIX-3")
			require.NoError(t, err)
			require.NoError(t, w.Delete(t.Context(), w.admin, id, 1))
		}, plan, "FIX-3 was deleted in tada"},
		"other text in Backlog.md":    {nothing, other(func(p *Project) { p.Tasks[0].ImplementationNotes = new("New") }), p.Tasks[0].ID + " was changed in Backlog.md since: Notes"},
		"other history in Backlog.md": {nothing, other(func(p *Project) { p.Tasks[0].WorkflowHistory = nil }), p.Tasks[0].ID + " was changed in Backlog.md since: History"},
		"new in Backlog.md":           {nothing, other(func(p *Project) { p.Tasks[0].ID = "FIX-9" }), "FIX-9 is new in Backlog.md"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			there, err := w.load(plan)
			require.NoError(t, err)
			require.False(t, there)
			c.inTada(w)
			before := w.count()
			there, err = w.load(c.plan)
			if c.says == "" {
				require.NoError(t, err)
				require.True(t, there)
			} else {
				require.ErrorIs(t, err, backlog.ErrRefused)
				require.ErrorContains(t, err, c.says)
			}
			require.Equal(t, before, w.count())
		})
	}
}

// count has the entries of the history and of the audit log.
func (w world) count() (n [2]int) {
	require.NoError(w, w.Pool.QueryRow(w.Context(), "SELECT (SELECT count(*) FROM backlog_history WHERE repository_id = $1), (SELECT count(*) FROM events WHERE repository_id = $1)", w.repository).Scan(&n[0], &n[1]))
	return n
}

// TestImportBesideOthers: items of tada that are there already stay, and one
// with the same number stops the import.
func TestImportBesideOthers(t *testing.T) {
	plan := Map(project(t), now)
	w := newWorld(t)
	own, err := w.Create(t.Context(), w.operator, w.repository, backlog.Change{Title: new("Own")})
	require.NoError(t, err)
	_, err = w.load(plan)
	require.NoError(t, err)
	d, err := w.Get(t.Context(), w.viewer, own)
	require.NoError(t, err)
	require.Equal(t, "Own", d.Title)

	w = newWorld(t)
	require.NoError(t, w.ChangeSettings(t.Context(), w.admin, w.repository, backlog.Settings{Prefix: "FIX", Version: 1}))
	_, err = w.Create(t.Context(), w.operator, w.repository, backlog.Change{Title: new("Own")})
	require.NoError(t, err)
	before := w.count()
	_, err = w.load(plan)
	require.ErrorContains(t, err, "FIX-1 was made in tada, and is another item")
	require.Equal(t, before, w.count())
}

// TestRightsOfFiles: only a person exports or imports, and the audit log has it.
func TestRightsOfFiles(t *testing.T) {
	w := newWorld(t)
	plan := Map(project(t), now)
	agent := backlog.Run(uuid.New())
	for name, who := range map[string]backlog.Actor{"viewer": w.viewer, "operator": w.operator, "assistant of an admin": w.assistant, "run": agent, "tada": backlog.Tada()} {
		_, err := Import(t.Context(), w.Backlog, who, w.repository, plan, len(plan.Losses))
		require.ErrorIs(t, err, backlog.ErrForbidden, name)
	}
	for name, who := range map[string]backlog.Actor{"viewer": w.viewer, "assistant of an admin": w.assistant, "run": agent, "tada": backlog.Tada()} {
		_, err := w.Export(t.Context(), who, w.repository)
		require.ErrorIs(t, err, backlog.ErrForbidden, name)
	}
	require.Equal(t, [2]int{}, w.count())

	_, err := Import(t.Context(), w.Backlog, w.admin, w.repository, plan, len(plan.Losses)-1)
	require.ErrorContains(t, err, "values of the project have no place in tada, and you accepted")
	require.Equal(t, [2]int{}, w.count())

	_, err = w.load(plan)
	require.NoError(t, err)
	w.export()
	var events []string
	require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT array_agg(type || ' ' || (data ->> 'items') ORDER BY id) FROM events WHERE repository_id = $1 AND person_id IS NOT NULL", w.repository).Scan(&events))
	require.Equal(t, []string{"backlog.imported 6", "backlog.exported 6"}, events)
}

// TestExportOfTada has what Backlog.md does not know, made in tada.
func TestExportOfTada(t *testing.T) {
	w := newWorld(t)
	create := func(c backlog.Change) backlog.Details {
		id, err := w.Create(t.Context(), w.operator, w.repository, c)
		require.NoError(t, err)
		d, err := w.Get(t.Context(), w.viewer, id)
		require.NoError(t, err)
		return d
	}
	edit := func(d backlog.Details, c backlog.Change) backlog.Details {
		require.NoError(t, w.Edit(t.Context(), w.operator, d.ID, d.Version, c))
		d, err := w.Get(t.Context(), w.viewer, d.ID)
		require.NoError(t, err)
		return d
	}
	one := create(backlog.Change{Title: new("One"), Criteria: backlog.Checklist{Add: []string{"a", "b", "c"}}, ForPerson: new(true)})
	one = edit(one, backlog.Change{Criteria: backlog.Checklist{Check: []int32{1, 3}}})
	one = edit(one, backlog.Change{Criteria: backlog.Checklist{Remove: []int32{2}}, State: new(backlog.NeedsPerson)})
	two := create(backlog.Change{Title: new("Two"), Related: backlog.List{Add: []string{one.Number}}, State: new(backlog.Draft), Body: new("Of a draft")})
	three := create(backlog.Change{Title: new("Three")})
	three = edit(three, backlog.Change{State: new(backlog.Declined), DeclineReason: "Not\nwanted"})
	_, err := w.Raise(t.Context(), w.operator, w.repository, backlog.NewRequest{Question: "May we?", Reason: "It helps", Waiting: []string{one.Number}})
	require.NoError(t, err)
	require.NoError(t, w.ChangeSettings(t.Context(), w.admin, w.repository, backlog.Settings{Prefix: "NEW", Version: 1}))
	four := create(backlog.Change{Title: new("Four")})
	require.Equal(t, "NEW-1", four.Number)

	o := w.export()
	tasks := map[string]Task{}
	for _, one := range o.Tasks {
		tasks[one.ID] = one
	}
	first := tasks[one.Number]
	require.Equal(t, []Check{{1, "a", true}, {2, "c", true}}, first.AcceptanceCriteria)
	require.Equal(t, "Needs Person", first.Status)
	require.Equal(t, []string{ForPerson}, first.Labels)
	require.Equal(t, "operator", *first.Reporter)
	var states []string // the ticks can be in an entry of their own, or with a state of the same second
	var ticks []int32
	for _, step := range first.WorkflowHistory {
		if step.Status != nil {
			states = append(states, value(step.From)+">"+*step.Status)
		}
		ticks = append(ticks, step.Checked.Acceptance...)
	}
	require.Equal(t, []string{">To Do", "To Do>Needs Person"}, states)
	require.Equal(t, []int32{1, 2}, ticks)
	require.True(t, tasks[three.Number].Archived)
	require.Equal(t, "Of a draft", *tasks[two.Number].Description)

	files, missing := Files(o)
	require.Equal(t, prefixOf(one.Number), o.Prefix, "that of most items")
	var says []string
	for _, l := range missing {
		says = append(says, l.String())
	}
	all := strings.Join(says, "\n")
	for _, want := range []string{
		one.Number + " acceptance criterion: 3 (it is number 2", two.Number + " related: " + one.Number, three.Number + " declined: Not", "request 1: May we?. Reason: It helps. Waiting: " + one.Number,
		"NEW-1 (Backlog.md shows only numbers with " + o.Prefix,
	} {
		require.Contains(t, all, want)
	}
	require.Equal(t, MissingFile, files[len(files)-1].Path)

	if _, err := exec.LookPath("backlog"); err != nil {
		t.Skip("Backlog.md is not installed")
	}
	p, err := Read(t.Context(), Command(save(t, files)))
	require.NoError(t, err)
	back := map[string]string{}
	for _, i := range Map(p, time.Now()).Items {
		back[i.Number] = i.State
	}
	require.Equal(t, map[string]string{one.Number: "needs_person", two.Number: "draft", three.Number: "declined"}, back)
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
