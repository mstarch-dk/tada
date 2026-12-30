//go:build postgres

// Tests with a real Postgres: `make backlog-test RUN=TestModels`.
package pipeline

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
	_, err := ModelAPI{Pool: w.Pool, Definitions: only(w.set)}.SetModel(auth.WithCaller(w.Context(), w.admin),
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
	answer, err := API{Pool: w.Pool, Definitions: only(w.set)}.StartRun(auth.WithCaller(w.Context(), w.operator),
		connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: item.String(), Settings: settings, WorkType: "bug_fix"}))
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
		b.Obstacle = func(ctx context.Context, q *db.Queries, repository pgtype.UUID, settings db.GetStartSettingsRow) string {
			return Obstacle(ctx, q, only(w.set), repository, settings)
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

	answer, err := ModelAPI{Pool: w.Pool, Definitions: only(w.set)}.ListModels(t.Context(), connect.NewRequest(&tadav1.ListModelsRequest{}))
	require.NoError(t, err)
	var lines []string
	for _, m := range answer.Msg.Models {
		lines = append(lines, m.Role+" "+m.Repository+" "+m.Model+" "+m.SetBy)
		require.Equal(t, m.Role == "reviewer", m.FromDefinition)
		require.Equal(t, m.SetBy != "", m.SetAt.IsValid() && m.SetAt.AsTime().Year() > 2000)
	}
	require.Equal(t, []string{"classifier   ", "criteria   ", "implementer   ", "implementer " + w.name + " " + glm + " " + w.admin.Login, "planner   ", "reviewer  " + claude + " "}, lines)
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
		_, err := API{Pool: w.Pool, Definitions: only(set)}.StartRun(auth.WithCaller(t.Context(), w.operator), connect.NewRequest(&tadav1.StartRunRequest{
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

// TestStartMode: criterion 1 of TASK-30.4 for a run that a person starts. Each mode
// works without the permission of the owner, a run that only plans has none, and an
// agent that reads private data of elsewhere always needs an approval.
func TestStartMode(t *testing.T) {
	w := newReleased(t)
	w.exec("UPDATE repositories SET data_level = 'standard', data_level_set_by = 'x', data_level_set_at = now(), data_level_reason = 'test'")
	set := withReviewer(t, definition.Model{Primary: claude})
	begin := func(mode, pipeline string) (run string, err error) {
		item := w.item("mode "+mode+pipeline, backlog.Change{})
		if pipeline == "" {
			w.release(w.operator, item)
		}
		answer, err := API{Pool: w.Pool, Definitions: only(set)}.StartRun(auth.WithCaller(t.Context(), w.operator), connect.NewRequest(&tadav1.StartRunRequest{
			WorkItemId: item.String(), Mode: mode, Settings: &tadav1.RunSettings{Executor: "openhands", GatewayMode: "live", Model: "mistral-5-flash", Pipeline: pipeline}}))
		if err != nil {
			return "", err
		}
		return answer.Msg.RunId, nil
	}
	stored := func(run string) (is string) {
		t.Helper()
		require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT concat_ws(' ', r.mode, e.data->>'mode', r.without_approval) FROM runs r JOIN events e ON e.run_id = r.id AND e.type = 'run.started' WHERE r.id = $1", run).Scan(&is))
		return is
	}
	for mode, want := range map[string]string{"": "auto auto t", "auto": "auto auto t", "plan": "plan plan t", "manual": "manual manual f"} {
		run, err := begin(mode, "")
		require.NoError(t, err)
		require.Equal(t, want, stored(run))
	}
	w.exec("UPDATE backlogs SET default_mode = 'plan'")
	run, err := begin("", "")
	require.NoError(t, err)
	require.Equal(t, "plan plan t", stored(run))
	_, err = begin("never", "")
	require.ErrorContains(t, err, "auto, plan or manual")
	_, err = begin("auto", "planner")
	require.ErrorContains(t, err, "has no mode")

	definition.Known.Tools["mail/read"] = definition.Tool{PrivateData: true}
	defer delete(definition.Known.Tools, "mail/read")
	reader := set.Agents["implementer"]
	reader.Tools = []string{"backlog/read", "mail/read"}
	set.Agents["implementer"] = reader
	run, err = begin("auto", "")
	require.NoError(t, err)
	require.Equal(t, "auto auto f", stored(run))
}

// TestModelsNeedADecision: criteria 1, 3 and 4 of TASK-21.35, by hand and when
// tada begins by itself.
func TestModelsNeedADecision(t *testing.T) {
	w := newModels(t, shipped(t))
	w.limits("runs-at-once=20")
	w.sets("implementer", "", mistral)
	w.sets("reviewer", "", claude)
	decide := func(allowed bool, level string) {
		t.Helper()
		w.exec(`UPDATE repositories SET data_level = $2, data_level_set_by = 'x', data_level_set_at = now(), data_level_reason = 'test',
			real_model_in_work = $3, real_model_set_by = 'x', real_model_set_at = now(), real_model_reason = 'test' WHERE id = $1`, w.repository, level, allowed)
	}
	live := func(s *tadav1.RunSettings) {
		s.Executor, s.GatewayMode, s.FakeScript, s.Pipeline = "openhands", "live", "", workName
	}
	auto := Settings{Executor: "openhands", GatewayMode: "live", Pipeline: workName}
	const refusal = "tada repositories real-model"

	decide(false, "standard")
	_, _, err := w.begin(live)
	require.ErrorContains(t, err, refusal)
	require.ErrorContains(t, autoStart(t.Context(), w.Pool, w.set, w.name, &auto, by, "test"), refusal)
	require.Zero(t, w.count("runs"))

	decide(true, "eu")
	require.NoError(t, autoStart(t.Context(), w.Pool, w.set, w.name, &auto, by, "test"), "the policy is never, so nobody needs a reviewer")
	run, _, err := w.begin(live)
	require.NoError(t, err)
	require.Equal(t, 1, w.count("runs WHERE id = $1 AND review_policy = 'never' AND settings->'models'->>'implementer' = 'mistral-5-flash' AND NOT settings->'models' ? 'reviewer'", run))
	w.exec("UPDATE backlogs SET review_policy = 'high_risk' WHERE repository_id = $1", w.repository)
	_, _, err = w.begin(live)
	require.ErrorContains(t, err, "does not allow the model "+claude, "a review can be due")
	require.ErrorContains(t, autoStart(t.Context(), w.Pool, w.set, w.name, &auto, by, "test"), "does not allow the model "+claude)
	decide(true, "standard")
	w.sets("reviewer", "", mistral)
	require.ErrorContains(t, autoStart(t.Context(), w.Pool, w.set, w.name, &auto, by, "test"), "both of the family mistral")
	w.sets("reviewer", "", claude)
	require.NoError(t, autoStart(t.Context(), w.Pool, w.set, w.name, &auto, by, "test"))

	// Taken back after the switch and the release: nothing begins, and the page says why.
	item := w.item("released", backlog.Change{Criteria: backlog.Checklist{Add: []string{"It works"}}})
	w.release(w.operator, item)
	decide(false, "standard")
	runs, err := startReleased(t.Context(), w.Pool, w.set)
	require.ErrorContains(t, err, refusal)
	require.Empty(t, runs)
	require.True(t, w.get(item).Released)
	row, err := db.New(w.Pool).GetStartSettings(t.Context(), pgtype.UUID{Bytes: w.repository, Valid: true})
	require.NoError(t, err)
	require.Contains(t, Obstacle(t.Context(), db.New(w.Pool), only(w.set), pgtype.UUID{Bytes: w.repository, Valid: true}, row), refusal)

	decide(true, "standard")
	runs, err = startReleased(t.Context(), w.Pool, w.set)
	require.NoError(t, err)
	require.Len(t, runs, 1)
}
