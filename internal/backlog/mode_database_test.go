//go:build postgres

package backlog

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// modeOf returns the mode of the release and of the run on an item.
func (w world) modeOf(id uuid.UUID) (is string) {
	w.Helper()
	require.NoError(w, w.Pool.QueryRow(w.Context(), "SELECT concat_ws(' ', w.release_mode, r.mode, r.status) FROM work_items w LEFT JOIN runs r ON r.work_item_id = w.id WHERE w.id = $1", id).Scan(&is))
	return is
}

func (w world) changeTo(a Actor, mode string, onlyMore bool, ids ...uuid.UUID) (*tadav1.ChangeModeResponse, error) {
	w.Helper()
	req := &tadav1.ChangeModeRequest{Repository: w.name(), Mode: mode, OnlyMoreStops: onlyMore}
	for _, id := range ids {
		item := w.get(id)
		req.Items = append(req.Items, &tadav1.ItemMode{Number: item.Number, Version: item.Version})
	}
	answer, err := w.releases(a).ChangeMode(w.Context(), connect.NewRequest(req))
	if err != nil {
		return nil, err
	}
	return answer.Msg, nil
}

// TestReleaseMode: criterion 1 of TASK-30.4. Each item gets its own mode, or the
// default of the repository.
func TestReleaseMode(t *testing.T) {
	w := newWorld(t)
	epic := w.item("Epic", Change{})
	a, b := w.item("a", Change{Parent: new("MR-1")}), w.item("b", Change{Parent: new("MR-1")})
	p := w.preview(w.operator, "MR-1")
	require.Equal(t, "auto", p.DefaultMode)
	require.Equal(t, []string{"the owner has not allowed work without an approval in this repository"}, p.NeedsApproval)

	settings, err := w.Settings(t.Context(), w.operator, w.repository)
	require.NoError(t, err)
	settings.DefaultMode = "plan"
	require.ErrorIs(t, w.ChangeSettings(t.Context(), w.operator, w.repository, settings), ErrForbidden)
	require.NoError(t, w.ChangeSettings(t.Context(), w.admin, w.repository, settings))
	settings, err = w.Settings(t.Context(), w.operator, w.repository)
	require.NoError(t, err)
	settings.DefaultMode = ""
	require.NoError(t, w.ChangeSettings(t.Context(), w.admin, w.repository, settings), "a client from before does not change it")
	settings.Version++
	settings.DefaultMode = "always"
	require.ErrorIs(t, w.ChangeSettings(t.Context(), w.admin, w.repository, settings), ErrInvalid)

	choice := func(id uuid.UUID, mode string) Choice {
		item := w.get(id)
		return Choice{Number: item.Number, Version: item.Version, Type: "bug_fix", Parent: w.get(epic).Version, Mode: mode}
	}
	_, err = w.ReleaseAll(t.Context(), w.operator, w.repository, []Choice{choice(a, "manual"), choice(b, "never")})
	require.ErrorIs(t, err, ErrInvalid)
	_, err = w.ReleaseAll(t.Context(), w.operator, w.repository, []Choice{choice(a, "manual"), choice(b, "")})
	require.NoError(t, err)
	require.Equal(t, []string{"manual", "plan"}, []string{w.modeOf(a), w.modeOf(b)})
}

// TestChangeMode: criterion 3 of TASK-30.4. Only a person goes towards fewer stops,
// and only auto lets a run go on that waits for a yes to its plan.
func TestChangeMode(t *testing.T) {
	w := newWorld(t)
	a, b := w.item("a", Change{}), w.item("b", Change{})
	_, err := w.changeTo(w.operator, "plan", false, a)
	require.ErrorContains(t, err, "is not released")
	for _, id := range []uuid.UUID{a, b} {
		require.NoError(t, w.Release(t.Context(), w.operator, id, w.get(id).Version, "bug_fix", "auto"))
	}

	// An assistant may only propose more stops, and so may the command line.
	_, err = w.changeTo(w.robot, "plan", false, a, b)
	require.NoError(t, err)
	require.Equal(t, "plan", w.modeOf(b))
	_, err = w.changeTo(w.robot, "auto", false, a)
	require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = w.changeTo(w.operator, "auto", true, a)
	require.ErrorContains(t, err, "on the page of the item")
	_, err = w.changeTo(w.operator, "never", false, a)
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	_, err = w.releases(w.operator).ChangeMode(t.Context(), connect.NewRequest(&tadav1.ChangeModeRequest{Repository: w.name(), Mode: "auto", Items: []*tadav1.ItemMode{{Number: w.get(a).Number, Version: 1}}}))
	require.Equal(t, connect.CodeAborted, connect.CodeOf(err), "of a version that was not read")
	require.True(t, w.get(a).Released, "a mode ends no release")

	// a works and waits for a yes to its plan. b waits for an answer.
	wait := func(id uuid.UUID, kind string) uuid.UUID {
		run, step := uuid.New(), uuid.New()
		w.exec(`INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by, mode, status) VALUES ($1, $2, 't', 'b', repeat('a', 40), 1, $3, 'plan', 'waiting')`, run, id, w.operator.caller.ID)
		w.exec(`INSERT INTO steps (id, run_id, name, attempt, status) VALUES ($1, $2, 'implement', 1, 'running')`, step, run)
		w.exec(`INSERT INTO plan_versions (step_id, number, content, sha256) VALUES ($1, 1, '{}', repeat('a', 64))`, step)
		w.exec(`INSERT INTO run_waits (run_id, number, step_id, kind) VALUES ($1, 1, $2, $3)`, run, step, kind)
		w.exec(`UPDATE work_items SET state = 'needs_info' WHERE id = $1`, id)
		return run
	}
	run := wait(a, "plan")
	wait(b, "question")
	_, err = w.changeTo(w.operator, "manual", false, a)
	require.NoError(t, err)
	require.Equal(t, "manual manual waiting", w.modeOf(a))
	answer, err := w.changeTo(w.operator, "auto", false, a, b)
	require.NoError(t, err)
	require.Equal(t, []string{run.String()}, answer.WentOn)
	require.Equal(t, []string{"auto auto queued", "auto auto waiting"}, []string{w.modeOf(a), w.modeOf(b)}, "a mode answers no question")
	require.Equal(t, InProgress, w.get(a).State)
	require.Equal(t, 1, w.count("events WHERE type = 'run.answered' AND run_id = $1 AND data->>'how' = 'mode' AND person_id = $2", run, w.operator.caller.ID))
	require.Equal(t, 0, w.count("events WHERE type = 'run.steered'"))
	require.Equal(t, 5, w.count("events WHERE type = 'work_item.mode_changed'"))

	// A finished change waits for its approval, whatever the mode was.
	w.exec(`UPDATE runs SET status = 'succeeded', ended_at = now() WHERE id = $1`, run)
	_, err = w.changeTo(w.operator, "plan", false, a)
	require.ErrorContains(t, err, "decide about its change")
}
