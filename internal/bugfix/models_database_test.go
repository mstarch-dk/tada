//go:build postgres

// Tests with a real Postgres: `make backlog-test RUN=TestModels`.
package bugfix

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

const (
	claude, mistral, glm = "claude-sonnet-5-5", "mistral-5-flash", "zai-org/GLM-5.3"
	other                = "acme/other"
)

type modelWorld struct {
	released
	set *definition.Set
}

func newModels(t *testing.T, set *definition.Set) modelWorld {
	t.Helper()
	w := modelWorld{newReleased(t), set}
	w.exec("DELETE FROM role_models")
	w.exec("INSERT INTO repositories (staging_name, product_name) VALUES ($1, $1)", other)
	return w
}

func (w modelWorld) change(role, repository, model string) error {
	_, err := ModelAPI{Pool: w.Pool, Definitions: w.set}.SetModel(auth.WithCaller(w.Context(), w.admin),
		connect.NewRequest(&tadav1.SetModelRequest{Role: role, Repository: repository, Model: model}))
	return err
}

func (w modelWorld) sets(role, repository, model string) {
	w.Helper()
	require.NoError(w, w.change(role, repository, model))
}

// begin starts a run on a new item by hand.
func (w modelWorld) begin(change func(*tadav1.RunSettings)) (uuid.UUID, map[string]string, error) {
	w.Helper()
	settings := &tadav1.RunSettings{Executor: "fake:fix", GatewayMode: "fake", FakeScript: "s"}
	if change != nil {
		change(settings)
	}
	item := w.item("by hand", backlog.Change{})
	answer, err := API{Pool: w.Pool, Definitions: w.set}.StartRun(auth.WithCaller(w.Context(), w.operator),
		connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: item.String(), Settings: settings}))
	if err != nil {
		require.Equal(w, connect.CodeInvalidArgument, connect.CodeOf(err), "%v", err)
		return uuid.Nil, nil, err
	}
	return uuid.MustParse(answer.Msg.RunId), answer.Msg.Models, nil
}

// stored returns the settings of a run.
func (w modelWorld) stored(run uuid.UUID) Settings {
	w.Helper()
	s, err := parseSettings(w.run(run).Settings)
	require.NoError(w, err)
	return s
}

// TestModelsOfStart: criterion 1 of TASK-21.30. The nearest choice counts.
func TestModelsOfStart(t *testing.T) {
	w := newModels(t, withReviewer(t, definition.Model{Primary: claude}))
	_, _, err := w.begin(nil)
	require.ErrorContains(t, err, "no model is set for the role implementer. An administrator sets one with tada models set")
	require.Zero(t, w.count("runs"))

	expect := func(why, implementer, reviewer string, change func(*tadav1.RunSettings)) {
		t.Helper()
		run, models, err := w.begin(change)
		require.NoError(t, err, why)
		want := map[string]string{"implementer": implementer, "reviewer": reviewer}
		require.Equal(t, want, models, why)
		require.Equal(t, want, w.stored(run).Models, why)
		require.Equal(t, implementer, w.stored(run).Model, "for a worker that knows no Models")
	}
	w.sets("implementer", "", mistral)
	expect("for all, and the definition", mistral, claude, nil)
	w.sets("implementer", w.name, glm)
	expect("the repository", glm, claude, nil)
	w.sets("implementer", other, claude)
	expect("another repository does not count", glm, claude, nil)
	expect("an operator chose", mistral, claude, func(s *tadav1.RunSettings) { s.Model = mistral })
	expect("an operator chose both", claude, mistral, func(s *tadav1.RunSettings) { s.Model, s.Models = claude, map[string]string{"reviewer": mistral} })
	w.sets("reviewer", "", mistral)
	expect("before the definition", glm, mistral, nil)
	w.sets("reviewer", "", "")
	w.sets("implementer", w.name, "")
	expect("taken back", mistral, claude, nil)

	for want, change := range map[string]func(*tadav1.RunSettings){
		"has no model":               func(s *tadav1.RunSettings) { s.Model = "gpt" },
		"has no agent with the role": func(s *tadav1.RunSettings) { s.Models = map[string]string{"planner": claude} },
		"two models for the role":    func(s *tadav1.RunSettings) { s.Model, s.Models = glm, map[string]string{"implementer": claude} },
		"both of the family claude":  func(s *tadav1.RunSettings) { s.Model = claude },
		"both of the family mistral": func(s *tadav1.RunSettings) { s.Models = map[string]string{"reviewer": mistral} },
		"both of the family glm":     func(s *tadav1.RunSettings) { s.Model, s.Models = glm, map[string]string{"reviewer": glm} },
		"its data level is none":     func(s *tadav1.RunSettings) { s.GatewayMode, s.FakeScript = "live", "" },
	} {
		before := w.count("runs")
		_, _, err := w.begin(change)
		require.ErrorContains(t, err, want)
		require.Equal(t, before, w.count("runs"), "refused before there is a run, and so before a model is asked")
	}
}

// TestModelsAndDataLevel: criterion 3. A run whose second agent may not see the
// code does not begin, although the first one may.
func TestModelsAndDataLevel(t *testing.T) {
	w := newModels(t, withReviewer(t, definition.Model{Primary: claude}))
	w.sets("implementer", "", mistral)
	live := func(s *tadav1.RunSettings) { s.Executor, s.GatewayMode, s.FakeScript = "openhands", "live", "" }
	level := func(level string) {
		w.exec("UPDATE repositories SET data_level = $2, data_level_set_by = 'x', data_level_set_at = now(), data_level_reason = 'test' WHERE id = $1", w.repository, level)
	}
	level("eu")
	_, _, err := w.begin(live)
	require.ErrorContains(t, err, "the data level eu of the repository does not allow the model claude-sonnet-5-5 of the role reviewer")
	require.Zero(t, w.count("runs"))
	level("standard")
	_, _, err = w.begin(live)
	require.NoError(t, err)
}

// TestModelsOfReleased: criteria 4 and 5. The start by itself uses the same
// setting, as it is at that moment, and a run keeps what it began with.
func TestModelsOfReleased(t *testing.T) {
	w := newModels(t, withReviewer(t, definition.Model{Primary: claude}))
	w.limits("runs-at-once=20")
	preview := func() []string {
		t.Helper()
		b := w.Backlog
		b.Obstacle = func(ctx context.Context, q *db.Queries, repository pgtype.UUID, settings []byte, level string) string {
			return Obstacle(ctx, q, w.set, repository, settings, level)
		}
		p, err := b.PreviewRelease(t.Context(), backlog.Person(w.operator), w.repository, []string{w.get(w.item("look", backlog.Change{})).Number})
		require.NoError(t, err)
		return p.Obstacles
	}
	begins := func(title string) uuid.UUID {
		t.Helper()
		item := w.item(title, backlog.Change{})
		w.release(w.operator, item)
		runs, err := startReleased(t.Context(), w.Pool, w.set)
		require.NoError(t, err)
		require.Len(t, runs, 1)
		return runs[0]
	}
	require.ErrorContains(t, autoStart(t.Context(), w.Pool, w.set, w.name, &made, by, "test"), "no model is set for the role implementer")
	require.Contains(t, preview()[0], "No run can begin by itself: no model is set for the role implementer")
	w.sets("implementer", "", mistral)
	require.Empty(t, preview())
	// The model that an older version stored does not count.
	w.exec(`UPDATE repositories SET start_settings = start_settings || '{"model": "zai-org/GLM-5.3"}' WHERE id = $1`, w.repository)
	first := begins("first")
	require.Equal(t, map[string]string{"implementer": mistral, "reviewer": claude}, w.stored(first).Models)

	w.sets("implementer", w.name, glm)
	second := begins("second")
	require.Equal(t, glm, w.stored(second).Models["implementer"])
	require.Equal(t, mistral, w.stored(first).Models["implementer"], "a run under way keeps its model")

	// The rule about families holds here too, and the item waits.
	w.sets("implementer", w.name, claude)
	require.Contains(t, preview()[0], "both of the family claude")
	item := w.item("third", backlog.Change{})
	w.release(w.operator, item)
	runs, err := startReleased(t.Context(), w.Pool, w.set)
	require.ErrorContains(t, err, "both of the family claude")
	require.Empty(t, runs)
	require.True(t, w.get(item).Released)
	w.sets("implementer", w.name, "")
	runs, err = startReleased(t.Context(), w.Pool, w.set)
	require.NoError(t, err)
	require.Len(t, runs, 1)
}

// TestModelsAreRecorded: criterion 5, with who and when.
func TestModelsAreRecorded(t *testing.T) {
	w := newModels(t, shipped(t))
	w.sets("implementer", "", mistral)
	w.sets("implementer", w.name, claude)
	w.sets("implementer", w.name, glm)
	w.sets("implementer", "", "")
	for want, err := range map[string]error{
		"no agent has the role":   w.change("poet", "", claude),
		"has no model":            w.change("implementer", "", "gpt"),
		"does not know this repo": w.change("implementer", "acme/none", claude),
		"no model is set there":   w.change("implementer", "", ""),
	} {
		require.ErrorContains(t, err, want)
	}
	rows, err := w.Pool.Query(t.Context(), `SELECT data->>'before', data->>'model', repository_id IS NOT NULL FROM events
		WHERE type = 'model.changed' AND person_id = $1 AND data->>'role' = 'implementer' ORDER BY id`, w.admin.ID)
	require.NoError(t, err)
	var got [][]any
	for rows.Next() {
		values, err := rows.Values()
		require.NoError(t, err)
		got = append(got, values)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, [][]any{{"", mistral, false}, {"", claude, true}, {claude, glm, true}, {mistral, "", false}}, got)

	answer, err := ModelAPI{Pool: w.Pool, Definitions: w.set}.ListModels(t.Context(), connect.NewRequest(&tadav1.ListModelsRequest{}))
	require.NoError(t, err)
	var lines []string
	for _, m := range answer.Msg.Models {
		lines = append(lines, m.Role+" "+m.Repository+" "+m.Model+" "+m.SetBy)
		require.Equal(t, m.Role == "reviewer", m.FromDefinition)
		require.Equal(t, m.SetBy != "", m.SetAt.IsValid() && m.SetAt.AsTime().Year() > 2000)
	}
	require.Equal(t, []string{"classifier   ", "implementer   ", "implementer " + w.name + " " + glm + " " + w.admin.Login, "planner   ", "reviewer  " + claude + " "}, lines)
}

// TestReleasedOnlyPublic: where the owner allows work without an approval in a
// public repository, no run begins on an item without the mark, by hand or by
// itself (criterion 4 of TASK-30.2).
func TestReleasedOnlyPublic(t *testing.T) {
	w := newReleased(t)
	marked, unmarked := w.item("marked", backlog.Change{}), w.item("unmarked", backlog.Change{})
	w.release(w.operator, marked, unmarked)
	w.exec("UPDATE work_items SET public = true WHERE id = $1", marked)
	w.exec(`INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private)
		SELECT repository_id, $2, 'r', false FROM work_items WHERE id = $1`, marked, w.admin.ID)
	require.Equal(t, []string{"marked"}, w.start())

	set := withReviewer(t, definition.Model{Primary: claude})
	begin := func() error {
		_, err := API{Pool: w.Pool, Definitions: set}.StartRun(auth.WithCaller(t.Context(), w.operator), connect.NewRequest(&tadav1.StartRunRequest{
			WorkItemId: unmarked.String(), Settings: &tadav1.RunSettings{Executor: "fake:fix", GatewayMode: "fake", FakeScript: "s", Model: "mistral-5-flash"},
		}))
		return err
	}
	err := begin()
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), "%v", err)
	require.ErrorContains(t, err, "marked as public")
	w.exec("DELETE FROM unattended_permissions")
	require.NoError(t, begin())
}

// TestStartWithoutApproval: criterion 1 of TASK-30.2. A person can choose it only
// while the repository may work that way, and only for a run that can become a pull
// request.
func TestStartWithoutApproval(t *testing.T) {
	w := newReleased(t)
	item := w.item("marked", backlog.Change{})
	w.release(w.operator, item)
	w.exec("UPDATE work_items SET public = true WHERE id = $1", item)
	w.exec("UPDATE repositories SET data_level = 'standard', data_level_set_by = 'x', data_level_set_at = now(), data_level_reason = 'test' WHERE id = (SELECT repository_id FROM work_items WHERE id = $1)", item)
	set := withReviewer(t, definition.Model{Primary: claude})
	begin := func(change func(*tadav1.StartRunRequest)) (string, error) {
		m := &tadav1.StartRunRequest{WorkItemId: item.String(), WithoutApproval: true, WorkType: "bug_fix", Settings: &tadav1.RunSettings{Executor: "openhands", GatewayMode: "live", Model: "mistral-5-flash"}}
		if change != nil {
			change(m)
		}
		answer, err := API{Pool: w.Pool, Definitions: set}.StartRun(auth.WithCaller(t.Context(), w.operator), connect.NewRequest(m))
		if err != nil {
			return "", err
		}
		return answer.Msg.RunId, nil
	}
	refused := func(why string, change func(*tadav1.StartRunRequest)) {
		t.Helper()
		_, err := begin(change)
		require.ErrorContains(t, err, why)
	}
	refused("only a test", func(m *tadav1.StartRunRequest) {
		m.Settings = &tadav1.RunSettings{Executor: "fake:fix", GatewayMode: "fake", FakeScript: "s", Model: "mistral-5-flash"}
	})
	refused("has no change", func(m *tadav1.StartRunRequest) { m.Settings.Pipeline = "planner" })
	refused("the owner has not allowed it", nil)
	w.exec(`INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) SELECT repository_id, $2, 'r', false FROM work_items WHERE id = $1`, item, w.admin.ID)
	refused("has not looked", nil)
	w.exec("INSERT INTO product_looks (repository_id, looked_at, private, obstacles) SELECT repository_id, now(), false, '{\"no rules\"}' FROM work_items WHERE id = $1", item)
	refused("no rules", nil)
	w.exec("UPDATE product_looks SET obstacles = '{}'")

	definition.Known.Tools["mail/read"] = definition.Tool{PrivateData: true}
	defer delete(definition.Known.Tools, "mail/read")
	reader := set.Agents["implementer"]
	with := reader
	with.Tools = []string{"backlog/read", "mail/read"}
	set.Agents["implementer"] = with
	refused("private data of elsewhere, which a pull request could show: mail/read", nil)
	set.Agents["implementer"] = reader

	run, err := begin(nil)
	require.NoError(t, err)
	var chosen, recorded string
	require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT r.without_approval::text, e.data->>'without_approval' FROM runs r JOIN events e ON e.run_id = r.id AND e.type = 'run.started' WHERE r.id = $1", run).Scan(&chosen, &recorded))
	require.Equal(t, "true true", chosen+" "+recorded)
}
