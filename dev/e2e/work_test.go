//go:build e2e

package e2e

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

const (
	workSource     = "http://e2e.invalid/work"
	releasedSource = "http://e2e.invalid/released"
)

// TestWork leads an item through the pipeline work, with OpenHands as the
// implementer and as the reviewer, each with a script of its own. Both see
// secrets, the reviewer repeats one in a finding, and none may be stored. It is not
// parallel: tada lets two runs work at once, and the parallel tests use both.
func TestWork(t *testing.T) {
	tada := newClient(t)
	_, err := tada("login", "--dev", "operator")
	require.NoError(t, err)
	conn, err := pgx.Connect(t.Context(), env(t, "ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	clearEarlier(t, conn, tada)
	putSecretInRepository(t)
	since := time.Now()

	text, err := tada("run", "--type", "bug_fix", "--review", "always", "--mode", "fake",
		"--script", "stockroom-fix-with-secrets", "--script", "reviewer=review-agent-repeats-a-secret", "--model", "mistral-5-flash", "--source", workSource,
		"acme/go-stockroom", "../fixtures/go-stockroom/bug/issue.md")
	require.NoError(t, err)
	id := runID(t, text)
	checkAccepted(t, conn, id, "succeeded", "in_progress")
	var steps, review, models string
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT r.review, (SELECT string_agg(name || ' ' || status, ', ' ORDER BY started_at) FROM steps WHERE run_id = r.id),
		(SELECT string_agg(DISTINCT s.name || ' ' || c.model, ', ') FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = r.id)
		FROM runs r WHERE r.id = $1`, id).Scan(&review, &steps, &models))
	assert.Equal(t, "passed", review)
	assert.Equal(t, "baseline succeeded, implement succeeded, commit succeeded, gates succeeded, review succeeded, deliver succeeded", steps)
	assert.Equal(t, "implement mistral-5-flash, review claude-sonnet-5-5", models)
	checkNoSecrets(t, tada, conn, id, since, "") // TestFlow has the trace
	text, err = tada("review", id)
	require.NoError(t, err)
	assert.Contains(t, text, "settings/old-server.txt has [secret removed], and the change does not touch it.")
	assert.NotContains(t, text, canary)

	_, err = tada("login", "--dev", "approver")
	require.NoError(t, err)
	var tree string
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT staging_tree FROM runs WHERE id = $1", id).Scan(&tree))
	_, err = tada("reject", id, tree, "only a test")
	require.NoError(t, err)
}

// TestReleasedWork releases items of the three types that are no bug, in a
// repository that has chosen the pipeline work, and tada begins them by itself. It
// is not parallel, because it changes the settings of the repository.
func TestReleasedWork(t *testing.T) {
	if os.Getenv("KUBERNETES_URL") != "" {
		t.Skip("only on compose: the cluster differs in nothing that a release uses, and TestFlow and TestWork run there")
	}
	const repository = "acme/go-stockroom"
	ctx := t.Context()
	conn, err := pgx.Connect(ctx, env(t, "ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	tada := newClient(t)
	_, err = tada("login", "--dev", "admin")
	require.NoError(t, err)
	clearEarlier(t, conn, tada)

	// The stack is for people too, so everything is put back as it was.
	var id string
	var settings, model *string
	require.NoError(t, conn.QueryRow(ctx, `SELECT p.id::text, p.start_settings::text, (SELECT m.model FROM role_models m WHERE m.repository_id = p.id AND m.role = 'reviewer')
		FROM repositories p WHERE p.staging_name = $1`, repository).Scan(&id, &settings, &model))
	var numbers []string
	defer func() {
		_, err := conn.Exec(context.Background(), "UPDATE repositories SET start_settings = $2::jsonb WHERE id = $1::uuid", id, settings)
		assert.NoError(t, err)
		if model == nil {
			_, err = conn.Exec(context.Background(), "DELETE FROM role_models WHERE repository_id = $1::uuid AND role = 'reviewer'", id)
		} else {
			_, err = conn.Exec(context.Background(), "UPDATE role_models SET model = $2 WHERE repository_id = $1::uuid AND role = 'reviewer'", id, *model)
		}
		assert.NoError(t, err)
	}()
	var implementer string
	require.NoError(t, conn.QueryRow(ctx, `SELECT model FROM role_models WHERE role = 'implementer' AND (repository_id IS NULL OR repository_id = $1::uuid) ORDER BY repository_id NULLS LAST LIMIT 1`, id).Scan(&implementer))
	reviewer := "mistral-5-flash" // of another family than the implementer
	if implementer == reviewer {
		reviewer = "claude-sonnet-5-5"
	}
	_, err = tada("models", "set", "reviewer", reviewer, repository)
	require.NoError(t, err)

	items := tadav1connect.NewBacklogServiceClient(http.DefaultClient, env(t, "API_URL"))
	releases := tadav1connect.NewReleaseServiceClient(http.DefaultClient, env(t, "API_URL"))
	server := strings.Fields(env(t, "ON_SERVER"))
	runs := map[string]string{}
	for _, c := range []struct{ work, script, criterion, review string }{
		{"small_feature", "stockroom-adds-a-feature", "Len says how many items the stock list has", "always"},
		{"test_addition", "stockroom-adds-a-test", "", ""},
		{"refactoring", "stockroom-refactors", "", "never"},
	} {
		// The script is a setting of the repository, so each item begins before the next.
		out, err := exec.CommandContext(ctx, server[0], append(server[1:], "auto-start", repository, "on", "pipeline=work", "mode=fake", "script="+c.script, "script=reviewer=review-agent-pass", "end-to-end test")...).CombinedOutput()
		require.NoError(t, err, string(out))
		title, body := "E2E: "+c.work, "The stock list needs this."
		change := &tadav1.ItemChange{Title: &title, Description: &body}
		if c.criterion != "" {
			change.AcceptanceCriteria = &tadav1.ChecklistChange{Add: []string{c.criterion}}
		}
		made, err := items.CreateItem(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.CreateItemRequest{Repository: repository, Change: change})))
		require.NoError(t, err)
		number := made.Msg.Item.Number
		numbers = append(numbers, number)
		_, err = conn.Exec(ctx, "UPDATE work_items SET source_url = $3 WHERE repository_id = $1::uuid AND number = $2", id, number, releasedSource)
		require.NoError(t, err)
		seen, err := releases.PreviewRelease(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.PreviewReleaseRequest{Repository: repository, Numbers: []string{number}})))
		require.NoError(t, err)
		require.Contains(t, seen.Msg.Types, c.work)
		require.Empty(t, seen.Msg.Items[0].Refused)
		_, err = releases.ReleaseItems(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.ReleaseItemsRequest{Repository: repository, Items: []*tadav1.ItemRelease{
			{Number: number, Version: seen.Msg.Items[0].Details.Item.Version, Type: c.work, Review: c.review},
		}})))
		require.NoError(t, err)
		require.Eventually(t, func() bool {
			var run string
			err := conn.QueryRow(ctx, "SELECT r.id::text FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE w.repository_id = $1::uuid AND w.number = $2", id, number).Scan(&run)
			runs[c.work] = run
			return err == nil
		}, 5*time.Minute, time.Second, "%s does not begin by itself: %v", c.work, seen.Msg.Obstacles)
	}
	for work, run := range runs {
		var status, reason, stored, review string
		var skipped int
		require.Eventually(t, func() bool {
			require.NoError(t, conn.QueryRow(ctx, `SELECT status, coalesce(end_reason, ''), coalesce(work_type, ''), coalesce(review, ''), coalesce(jsonb_array_length(requirements->'not_applied'), 0)
				FROM runs WHERE id = $1::uuid AND settings->>'pipeline' = 'work'`, run).Scan(&status, &reason, &stored, &review, &skipped))
			return status != "running" && status != "queued"
		}, 10*time.Minute, time.Second, "the run %s of the %s does not end", run, work)
		reviewed := map[string]string{"small_feature": "passed"}[work] // the others need none by their policy
		assert.Equal(t, []string{"succeeded", work, reviewed}, []string{status, stored, review}, reason)
		assert.Positive(t, skipped, "a %s has gates that do not apply", work)
	}
	_, err = tada("login", "--dev", "approver")
	require.NoError(t, err)
	for _, run := range runs {
		var tree *string
		require.NoError(t, conn.QueryRow(ctx, "SELECT staging_tree FROM runs WHERE id = $1::uuid", run).Scan(&tree))
		if tree != nil {
			_, err = tada("reject", run, *tree, "only a test")
			assert.NoError(t, err)
		}
	}
	_, err = tada("login", "--dev", "operator")
	require.NoError(t, err)
	for _, number := range numbers {
		_, err := tada("item", "archive", "--repo", repository, number, "only a test")
		assert.NoError(t, err)
	}
}

// clearEarlier removes what a suite that was broken off has left: its runs can
// wait in the queue, begin now, and take the places of the new ones. Only one
// suite at a time has the stack, and the parallel tests have not begun.
func clearEarlier(t *testing.T, conn *pgx.Conn, tada func(...string) (string, error)) {
	t.Helper()
	sources := []string{workSource, releasedSource, flowSource, stopSource, steerSource}
	active := func() []string {
		rows, err := conn.Query(t.Context(), `SELECT r.id::text FROM runs r JOIN work_items w ON w.id = r.work_item_id
			WHERE w.source_url = ANY($1) AND r.ended_at IS NULL`, sources)
		require.NoError(t, err)
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		return ids
	}
	for _, id := range active() {
		if _, err := tada("stop", "run", id, "left by an earlier end-to-end test"); err != nil {
			t.Logf("run %s: %v", id, err) // it can have ended by itself
		}
	}
	require.Eventually(t, func() bool { return len(active()) == 0 }, 2*time.Minute, time.Second, "runs of an earlier suite do not end")
	for _, source := range sources {
		takeBack(t, conn, source)
	}
}
