//go:build postgres

package backlog

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// reviewed returns the policy that counts for an item, and what decided it.
func (w world) reviewed(id uuid.UUID) string {
	w.Helper()
	r, err := ReviewOf(w.Context(), db.New(w.Pool), pg.UUID(id), "bug_fix")
	require.NoError(w, err)
	return r.Policy + ", " + r.From
}

func (w world) review(a Actor, id uuid.UUID, policy string, onlyStricter bool) error {
	item := w.get(id)
	_, err := w.ChangeReview(w.Context(), a, w.repository, Choice{Number: item.Number, Version: item.Version}, policy, Asking{OnlyStricter: onlyStricter})
	return err
}

// policies sets those of the repository.
func (w world) policies(standard string, rules ...ReviewRule) {
	w.Helper()
	settings, err := w.Settings(w.Context(), w.operator, w.repository)
	require.NoError(w, err)
	settings.ReviewPolicy, settings.ReviewRules = standard, rules
	require.ErrorIs(w, w.ChangeSettings(w.Context(), w.operator, w.repository, settings), ErrForbidden)
	require.NoError(w, w.ChangeSettings(w.Context(), w.admin, w.repository, settings))
}

// TestReviewPolicies: the choice for the item, then the rules, then the default. A
// released item keeps what the repository said at its release.
func TestReviewPolicies(t *testing.T) {
	w := newWorld(t)
	a, b := w.item("a", Change{Labels: List{Add: []string{"legacy"}}}), w.item("b", Change{})
	require.Equal(t, "never, repository", w.reviewed(a))
	w.policies(ReviewHighRisk, ReviewRule{Label: "legacy", Policy: ReviewAlways})
	require.Equal(t, []string{"always, label legacy", "high_risk, repository"}, []string{w.reviewed(a), w.reviewed(b)})

	for _, id := range []uuid.UUID{a, b} {
		require.NoError(t, w.Release(t.Context(), w.operator, id, w.get(id).Version, "bug_fix", "auto"))
	}
	require.NoError(t, w.Edit(t.Context(), w.robot, a, w.get(a).Version, Change{Labels: List{Remove: []string{"legacy"}}}))
	w.policies(ReviewNever)
	require.True(t, w.get(a).Released)
	require.Equal(t, []string{"always, label legacy", "high_risk, repository"}, []string{w.reviewed(a), w.reviewed(b)}, "neither a label nor a setting takes a review away after the release")

	require.NoError(t, w.review(w.operator, a, ReviewNever, false))
	require.Equal(t, "never, item", w.reviewed(a))
	require.True(t, w.get(a).Released, "a policy ends no release")
	require.NoError(t, w.review(w.operator, a, FollowRepository, false))
	require.Equal(t, "always, label legacy", w.reviewed(a))
}

// TestChangeReview: only a person makes a policy less strict, and only until the
// gates of the run have passed.
func TestChangeReview(t *testing.T) {
	w := newWorld(t)
	w.askers(AskersAssistant)
	a := w.item("a", Change{})
	require.NoError(t, w.review(w.robot, a, ReviewHighRisk, false))
	require.NoError(t, w.review(w.robot, a, ReviewAlways, true))
	for _, policy := range []string{ReviewNever, ReviewHighRisk, ReviewByHand, FollowRepository} {
		require.ErrorIs(t, w.review(w.robot, a, policy, false), ErrForbidden, policy)
		require.ErrorIs(t, w.review(w.operator, a, policy, true), ErrForbidden, policy)
	}
	require.ErrorIs(t, w.review(w.operator, a, "sometimes", false), ErrInvalid)
	require.ErrorIs(t, w.review(w.viewer, a, ReviewAlways, false), ErrForbidden)
	require.NoError(t, w.review(w.operator, a, ReviewByHand, false))
	require.ErrorIs(t, w.review(w.robot, a, ReviewAlways, false), ErrForbidden, "a person wants to look, and an assistant does not take that away")
	require.NoError(t, w.review(w.operator, a, ReviewNever, false))

	run := uuid.New()
	w.exec(`INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by, mode, status, work_type) VALUES ($1, $2, 't', 'b', repeat('a', 40), 1, $3, 'plan', 'running', 'bug_fix')`, run, a, w.operator.caller.ID)
	w.exec(`UPDATE work_items SET state = 'in_progress' WHERE id = $1`, a)
	ofRun := func() (is string) {
		t.Helper()
		require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT concat_ws(', ', review_policy, review_from) FROM runs WHERE id = $1", run).Scan(&is))
		return is
	}
	require.ErrorIs(t, w.review(w.robot, a, ReviewHighRisk, false), ErrForbidden, "a run from before the policies gets its review")
	require.Empty(t, ofRun())
	require.NoError(t, w.review(w.operator, a, ReviewHighRisk, false))
	require.Equal(t, "high_risk, item", ofRun())
	require.NoError(t, w.review(w.robot, a, ReviewAlways, false))
	require.Equal(t, "always, item", ofRun())
	require.Equal(t, 1, w.count("events WHERE type = 'work_item.review_changed' AND data->>'to' = 'always' AND data->>'run' = $1", run.String()))

	require.NoError(t, w.review(w.operator, a, ReviewNever, false))
	w.exec("UPDATE runs SET review_skipped_at = now() WHERE id = $1", run)
	require.ErrorContains(t, w.review(w.operator, a, ReviewAlways, false), "the gates of the run on")
	require.Equal(t, "never, item", ofRun())
	w.exec(`UPDATE runs SET status = 'succeeded', ended_at = now() WHERE id = $1`, run)
	require.ErrorContains(t, w.review(w.operator, a, ReviewAlways, false), "ecide about its change")
}

// askers sets who may ask for a review in the repository.
func (w world) askers(who string, rules ...AskerRule) {
	w.Helper()
	settings, err := w.Settings(w.Context(), w.operator, w.repository)
	require.NoError(w, err)
	settings.Askers, settings.AskerRules = who, rules
	for _, a := range []Actor{w.operator, AssistantOf(w.admin.caller, "claude")} {
		require.ErrorIs(w, w.ChangeSettings(w.Context(), a, w.repository, settings), ErrForbidden)
	}
	require.NoError(w, w.ChangeSettings(w.Context(), w.admin, w.repository, settings))
}

// TestAskers: who may ask for a review. The item comes first, then the rule for the
// type of work that a person confirmed, the repository, and the installation.
func TestAskers(t *testing.T) {
	w := newWorld(t)
	a := w.item("a", Change{})
	now := func(workType string) string {
		t.Helper()
		found, err := AskersOf(t.Context(), db.New(w.Pool), pg.UUID(a), workType)
		require.NoError(t, err)
		return found.Who + ", " + found.From
	}
	choose := func(actor Actor, who string) error {
		_, err := w.ChangeAskers(t.Context(), actor, w.repository, Choice{Number: w.get(a).Number, Version: w.get(a).Version}, who)
		return err
	}
	require.Equal(t, "person, installation", now("bug_fix"), "a new installation")
	err := w.review(w.robot, a, ReviewAlways, false)
	require.ErrorIs(t, err, ErrForbidden)
	require.ErrorContains(t, err, "only a person may ask for a review")
	_, err = w.ChangeReview(t.Context(), w.operator, w.repository, Choice{Number: w.get(a).Number, Version: w.get(a).Version}, ReviewAlways, Asking{OnlyStricter: true, ForAssistant: true})
	require.ErrorIs(t, err, ErrForbidden, "an assistant with the login of its person")

	w.askers(AskersPerson, AskerRule{Type: "refactoring", Askers: AskersAssistant})
	require.Equal(t, []string{"assistant, type refactoring", "person, repository"}, []string{now("refactoring"), now("bug_fix")})
	require.NoError(t, w.Edit(t.Context(), w.robot, a, w.get(a).Version, Change{Type: new("chore")}))
	require.ErrorIs(t, w.review(w.robot, a, ReviewAlways, false), ErrForbidden, "it has changed the type itself")
	w.askers(AskersAssistant, AskerRule{Type: "refactoring", Askers: AskersPerson})
	require.Equal(t, []string{"person, type refactoring", "assistant, repository", "person, type refactoring"}, []string{now("refactoring"), now("bug_fix"), now("")})
	require.NoError(t, w.Edit(t.Context(), w.robot, a, w.get(a).Version, Change{Type: new("bug")}))
	require.ErrorIs(t, w.review(w.robot, a, ReviewAlways, false), ErrForbidden, "nobody has confirmed a type")

	for _, actor := range []Actor{w.robot, w.viewer, AssistantOf(w.admin.caller, "claude")} {
		require.ErrorIs(t, choose(actor, AskersAssistant), ErrForbidden)
	}
	require.ErrorIs(t, choose(w.operator, "everybody"), ErrInvalid)
	require.NoError(t, choose(w.operator, AskersAssistant))
	require.Equal(t, "assistant, item", now(""))
	require.NoError(t, w.review(w.robot, a, ReviewAlways, false))
	require.NoError(t, choose(w.operator, AskersPerson))
	require.ErrorIs(t, w.review(w.robot, a, ReviewAlways, false), ErrForbidden)
	require.NoError(t, choose(w.operator, FollowRepository))
	require.NoError(t, w.Release(t.Context(), w.operator, a, w.get(a).Version, "bug_fix", "auto"))
	require.NoError(t, w.review(w.operator, a, ReviewNever, false))
	require.NoError(t, w.review(w.robot, a, ReviewAlways, false), "a person confirmed the type")

	w.askers(FollowInstallation)
	require.Equal(t, "person, installation", now("bug_fix"))
	settings, err := w.Settings(t.Context(), w.operator, w.repository)
	require.NoError(t, err)
	require.Equal(t, []string{"", AskersPerson}, []string{settings.Askers, settings.InstallationAskers})
	settings.AskerRules = []AskerRule{{Type: "label", Askers: AskersPerson}}
	require.ErrorIs(t, w.ChangeSettings(t.Context(), w.admin, w.repository, settings), ErrInvalid)
	require.Equal(t, 3, w.count("events WHERE type = 'work_item.review_askers_changed' AND work_item_id = $1", a))
	require.Equal(t, 3, w.count("events WHERE type = 'repository.review_askers_changed' AND repository_id = $1", w.repository))
}

// TestReviewable: a review that nobody can do is refused, and never left out.
func TestReviewable(t *testing.T) {
	w := newWorld(t)
	w.Reviewable = func(context.Context, *db.Queries, pgtype.UUID, []byte) error {
		return errors.New("no model may see it")
	}
	w.exec(`UPDATE repositories SET start_settings = '{"executor":"fake:fix","gateway_mode":"fake","fake_script":"s"}' WHERE id = $1`, w.repository)
	a := w.item("a", Change{})
	require.NoError(t, w.review(w.operator, a, ReviewAlways, false), "no run and no release yet")
	require.ErrorContains(t, w.Release(t.Context(), w.operator, a, w.get(a).Version, "bug_fix", "auto"), "no model may see it")
	require.NoError(t, w.review(w.operator, a, ReviewNever, false))
	require.NoError(t, w.Release(t.Context(), w.operator, a, w.get(a).Version, "bug_fix", "auto"))
}
