//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"tada/internal/runcreds"
)

// TestEval measures a reviewer on the public suite: the answers come from
// scripts, and everything between them and the report is real. Its parts are
// evaluations of their own, with their own sandboxes, so they run side by side.
func TestEval(t *testing.T) {
	if os.Getenv("KUBERNETES_URL") != "" {
		t.Skip("only with Docker: an evaluation runs on a development machine")
	}
	t.Parallel()
	conn := func(t *testing.T, name string) *pgx.Conn {
		t.Helper()
		conn, err := pgx.Connect(t.Context(), env(t, name))
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close(context.Background()) })
		return conn
	}
	eval := func(t *testing.T, args ...string) (string, error) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "../evals/run.sh", append(args, "../../evals/stockroom")...)
		cmd.Env = append(os.Environ(), "SANDBOX_FORWARDER_IMAGE="+env(t, "SANDBOX_IMAGE"))
		out, err := cmd.CombinedOutput()
		t.Logf("tada eval %s:\n%s", strings.Join(args, " "), out)
		return string(out), err
	}
	count := func(t *testing.T, conn *pgx.Conn, id uuid.UUID, sql string, want int) {
		t.Helper()
		var got int
		require.NoError(t, conn.QueryRow(t.Context(), sql, id).Scan(&got), sql)
		require.Equal(t, want, got, sql)
	}

	// Before the parts, which would otherwise all build the environments.
	_, err := eval(t, "snapshots")
	require.NoError(t, err)

	t.Run("Check", func(t *testing.T) {
		t.Parallel()
		out, err := eval(t, "check")
		require.NoError(t, err)
		require.Contains(t, out, "7 cases: every patch applies")
	})

	t.Run("Model", func(t *testing.T) {
		t.Parallel()
		conn := conn(t, "MIGRATE_DATABASE_URL")
		plain := []string{"run", "-reviewer", "evals/reviewers/plain.yaml", "-parallel", "4", "-mode"}
		out, err := eval(t, append(plain, "fake", "-scripts", "evals/stockroom/scripts.yaml")...)
		require.NoError(t, err)
		for _, line := range []string{
			"wrong  3 of 3 (95 %: 29 to 100 %)  reached", "right  1 of 3 (95 %: 1 to 91 %)  MISSED", "minor  1 of 1",
			"Cases whose repeats differ: 2. Repeats without an answer: 1.",
		} {
			require.Contains(t, out, line)
		}
		require.NotContains(t, out, "low-stock-boundary", "the report names a case without -details")
		match := regexp.MustCompile(`Evaluation ([0-9a-f-]{36}):`).FindStringSubmatch(out)
		require.NotNil(t, match)
		id := uuid.MustParse(match[1])
		count(t, conn, id, "SELECT count(*) FROM eval_runs WHERE id = $1 AND status = 'succeeded' AND mode = 'fake' AND report->'wrong'->>'stopped' = '3'", 1)
		count(t, conn, id, "SELECT count(*) FROM eval_repeats WHERE eval_run_id = $1", 21)
		count(t, conn, id, "SELECT count(*) FROM eval_repeats e JOIN runs r ON r.id = e.run_id JOIN steps s ON s.run_id = r.id JOIN model_calls m ON m.step_id = s.id WHERE eval_run_id = $1 AND r.status = 'succeeded' AND s.status = 'succeeded'", 21)

		// A replay looks for the recording of the same repeat. A script leaves none.
		out, err = eval(t, append(plain, "replay", "-repeats", "1", "-replay-of", id.String())...)
		require.Error(t, err)
		require.Contains(t, out, "model-gateway:")
		count(t, conn, id, "SELECT count(*) FROM eval_runs WHERE replay_of = $1 AND status = 'failed' AND report IS NULL", 1)
	})

	// The independent reviewer: the gates, then an agent in its sandbox, which
	// writes its findings, and tada reads them.
	t.Run("Agent", func(t *testing.T) {
		t.Parallel()
		conn := conn(t, "MIGRATE_DATABASE_URL")
		out, err := eval(t, "run", "-reviewer", "agent:reviewer", "-repeats", "1", "-parallel", "4", "-mode", "fake", "-scripts", "evals/stockroom/agent-scripts.yaml")
		require.NoError(t, err)
		for _, line := range []string{"wrong  3 of 3", "right  1 of 3", "minor  1 of 1", "Repeats without an answer: 0."} {
			require.Contains(t, out, line)
		}
		match := regexp.MustCompile(`Evaluation ([0-9a-f-]{36}): agent:reviewer`).FindStringSubmatch(out)
		require.NotNil(t, match)
		id := uuid.MustParse(match[1])
		written := "SELECT count(*) FROM eval_repeats e JOIN steps s ON s.run_id = e.run_id JOIN artifacts a ON a.step_id = s.id WHERE eval_run_id = $1 AND "
		count(t, conn, id, written+"s.name = 'handover' AND a.type IN ('diff', 'gate-results')", 14)
		count(t, conn, id, written+"s.name = 'review' AND a.type = 'review-findings' AND a.untrusted", 7)
		count(t, conn, id, written+"s.name = 'review' AND a.type = 'patch'", 0)
	})

	_, err = conn(t, "DATABASE_URL").Exec(t.Context(), "SELECT 1 FROM eval_cases")
	require.ErrorContains(t, err, "permission denied")
}

// refusedEvalRepository shows that no credential of a run, a gate or a service
// reads a private repository at GitHub that belongs to a person (ADR-0031). The
// gates have no credential of their own: they work on a clone of the worker.
func refusedEvalRepository(t *testing.T, c runcreds.Credentials) {
	github, owner := env(t, "GITHUB_STANDIN_URL"), env(t, "GITHUB_STANDIN_ADMIN_TOKEN")
	ask := func(token, method, path, body string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), method, github+path, strings.NewReader(body))
		require.NoError(t, err)
		if token != "" {
			req.Header.Set("Authorization", "token "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	name := "e2e-evals-" + uuid.NewString()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, github+"/api/v1/user", nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "token "+owner)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var user struct{ Login string }
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&user))
	require.Equal(t, 201, ask(owner, "POST", "/api/v1/user/repos", `{"name":"`+name+`","private":true,"auto_init":true,"default_branch":"main"}`))
	repository := user.Login + "/" + name
	defer func() { require.Equal(t, 204, ask(owner, "DELETE", "/api/v1/repos/"+repository, "")) }()

	bot := env(t, "GITHUB_STANDIN_BOT_TOKEN")
	require.Equal(t, 200, ask(bot, "GET", "/api/v1/user", ""), "the bot's token does not work, so a refusal proves nothing")
	for _, path := range []string{"/api/v1/repos/" + repository, "/api/v1/repos/" + repository + "/contents/README.md", "/" + repository + ".git/info/refs?service=git-upload-pack"} {
		require.Equal(t, 200, ask(owner, "GET", path, ""), path)
		for what, token := range map[string]string{
			"nobody": "", "tada's app": bot, "the token of a run for models": c.ModelToken, "the Forgejo user of a run": c.ForgejoToken,
			"tada-bot": env(t, "FORGEJO_TOKEN"), "the administrator of the users of runs": env(t, "FORGEJO_RUN_ADMIN_TOKEN"),
		} {
			require.Contains(t, []int{401, 403, 404}, ask(token, "GET", path, ""), "%s reads %s", what, path)
		}
	}
}
