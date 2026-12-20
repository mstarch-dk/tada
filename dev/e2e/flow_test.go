//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/stagingsync"
)

const flowSource = "http://e2e.invalid/issue"

// TestFlow leads a work item to staging with one command: the api and the
// worker of the stack, OpenHands in a sandbox, and a script in place of the
// model. No key and no model is needed.
func TestFlow(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "tada")
	out, err := exec.Command(env(t, "GO"), "build", "-o", bin, "tada/cmd/tada").CombinedOutput()
	require.NoError(t, err, string(out))
	home := t.TempDir()
	tada := func(args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Env = []string{"HOME=" + home, "XDG_CONFIG_HOME=" + home, "TADA_API=" + env(t, "API_URL")}
		out, err := cmd.CombinedOutput()
		t.Logf("tada %s:\n%s", strings.Join(args, " "), out)
		return string(out), err
	}
	run := func() (string, error) {
		return tada("run", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "stockroom-fix-with-test", "--source", flowSource,
			"acme/go-stockroom", "../fixtures/go-stockroom/bug/issue.md")
	}

	_, err = tada("login", "--dev", "viewer")
	require.NoError(t, err)
	_, err = run()
	require.Error(t, err, "a viewer must not start a run")
	_, err = tada("login", "--dev", "operator")
	require.NoError(t, err)
	conn, err := pgx.Connect(t.Context(), env(t, "DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	if os.Getenv("SANDBOX_NETWORK") == "" {
		// The cluster has no sandboxes yet (TASK-12.6), so a person gets the run.
		text, err := run()
		require.Error(t, err)
		require.Contains(t, text, "has no sandboxes")
		checkAccepted(t, conn, runID(t, text), "failed", "needs_person")
		return
	}

	takeBack(t, conn)
	text, err := run()
	require.NoError(t, err)
	require.Contains(t, text, "in staging: commit ")
	id := runID(t, text)
	checkAccepted(t, conn, id, "succeeded", "in_progress")

	var calls int
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT count(*) FROM model_calls c JOIN steps s ON s.id = c.step_id
		WHERE s.run_id = $1 AND c.provider = 'fake' AND c.status = 'succeeded'`, id).Scan(&calls))
	assert.GreaterOrEqual(t, calls, 6)
	checkTrace(t, strings.ReplaceAll(id, "-", ""))
}

func runID(t *testing.T, text string) string {
	t.Helper()
	id := regexp.MustCompile(`(?m)^run ([0-9a-f-]{36})$`).FindStringSubmatch(text)
	require.NotNil(t, id)
	return id[1]
}

// checkAccepted looks for the text in the run itself, where a later edit of the
// work item does not reach it.
func checkAccepted(t *testing.T, conn *pgx.Conn, id, status, item string) {
	t.Helper()
	sent, err := os.ReadFile("../fixtures/go-stockroom/bug/issue.md")
	require.NoError(t, err)
	_, body, _ := strings.Cut(string(sent), "\n")
	var gotBody, gotStatus, gotItem string
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT r.body, r.status, w.state FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE r.id = $1", id).
		Scan(&gotBody, &gotStatus, &gotItem))
	assert.Equal(t, strings.TrimSpace(body), gotBody)
	assert.Equal(t, status, gotStatus)
	assert.Equal(t, item, gotItem)
}

// takeBack removes what this test has put in staging before, as if a person had
// closed the pull requests.
func takeBack(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	remote := func(branch string) stagingsync.Remote {
		return stagingsync.Remote{URL: env(t, "FORGEJO_URL") + "/acme/go-stockroom.git", Branch: branch, User: "tada-bot", Token: env(t, "FORGEJO_TOKEN")}
	}
	syncer, err := stagingsync.Open(t.Context(), t.TempDir(), remote("staging/main"), remote("main"))
	require.NoError(t, err)
	_, err = syncer.Sync(t.Context(), func(ctx context.Context, id string) (stagingsync.Promotion, error) {
		var mine bool
		err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE r.id = $1 AND w.source_url = $2)", id, flowSource).Scan(&mine)
		if mine {
			return stagingsync.Promotion{State: stagingsync.Closed}, err
		}
		return stagingsync.Promotion{State: stagingsync.Waiting}, err
	})
	if !errors.Is(err, stagingsync.ErrNoBranch) {
		require.NoError(t, err)
	}
}

// checkTrace finds the spans of all services in one trace, whose id is that of
// the run.
func checkTrace(t *testing.T, id string) {
	t.Helper()
	grafana := os.Getenv("GRAFANA_URL")
	if grafana == "" {
		return
	}
	var sources []struct{ Type, UID string }
	get(t, grafana+"/api/datasources", &sources)
	tempo := slices.IndexFunc(sources, func(s struct{ Type, UID string }) bool { return s.Type == "tempo" })
	require.GreaterOrEqual(t, tempo, 0)
	services := map[string]bool{}
	var body string
	require.Eventually(t, func() bool {
		resp, err := http.Get(grafana + "/api/datasources/proxy/uid/" + sources[tempo].UID + "/api/traces/" + id)
		if err != nil {
			return false
		}
		defer func() { _ = resp.Body.Close() }()
		data, err := io.ReadAll(resp.Body)
		if body = string(data); err != nil || resp.StatusCode != http.StatusOK {
			return false
		}
		for _, service := range []string{"api", "orchestrator-worker", "model-gateway"} {
			services[service] = strings.Contains(body, `"`+service+`"`)
		}
		return services["api"] && services["orchestrator-worker"] && services["model-gateway"] && strings.Contains(body, `"deliver 1"`)
	}, time.Minute, time.Second, "services in the trace: %v", services)
}

func get(t *testing.T, address string, answer any) {
	t.Helper()
	resp, err := http.Get(address)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(answer))
}
