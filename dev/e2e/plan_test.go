//go:build e2e

package e2e

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const planSpecification = `# E2E specification: page size

The report needs a page size of its own.

- The page size is a number from 1 to 100.
- It is stored with each report.
- It has nice colours.
`

// TestPlan turns a specification into drafts with one command: the stack,
// OpenHands in a sandbox, the real tools, and a script in place of the model. The
// first plan of the script forgets two parts, and tada sends it back. Then a
// person lets an agent change the plan.
func TestPlan(t *testing.T) {
	if os.Getenv("KUBERNETES_URL") != "" {
		t.Skip("only on compose: the cluster differs in nothing that a plan uses, and TestFlow and TestTools run there")
	}
	t.Parallel()
	admin, tada := newClient(t), newClient(t)
	_, err := admin("login", "--dev", "admin")
	require.NoError(t, err)
	_, err = tada("login", "--dev", "operator")
	require.NoError(t, err)
	conn, err := pgx.Connect(t.Context(), env(t, "ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	unpause(t, conn)

	// An administrator approves the tools, exactly as they are offered.
	for _, tool := range []string{"backlog/plan", "backlog/plan_show", "backlog/plan_add", "backlog/plan_change", "backlog/plan_remove", "backlog/plan_about"} {
		var approve []string
		require.Eventually(t, func() bool {
			text, err := admin("tools", "show", tool)
			approve = regexp.MustCompile(`tools approve (` + tool + `) ([0-9a-f]{64})`).FindStringSubmatch(text)
			return err == nil && (approve != nil || strings.HasPrefix(text, tool+": approved"))
		}, time.Minute, time.Second, "mcp-gateway has not read %s", tool)
		if approve == nil { // somebody uses it here
			continue
		}
		_, err = admin("tools", "approve", approve[1], approve[2])
		require.NoError(t, err)
		defer func() {
			_, err := admin("tools", "block", tool, "the test has ended")
			assert.NoError(t, err)
		}()
	}

	file := filepath.Join(t.TempDir(), "specification.md")
	require.NoError(t, os.WriteFile(file, []byte(planSpecification), 0o600))
	text, err := tada("plan", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "plans-a-specification", "acme/go-stockroom", file)
	require.NoError(t, err)
	epic := regexp.MustCompile(`the plan is (GS-\d+), with 2 drafts\. Nothing is released`).FindStringSubmatch(text)
	require.NotNil(t, epic, text)
	run := runID(t, text)

	rows, err := conn.Query(t.Context(), `SELECT w.number, w.title, w.state, w.for_person, w.released_at IS NOT NULL AS released FROM work_items w
		WHERE w.id IN (SELECT h.item_id FROM backlog_history h JOIN actors a ON a.id = h.actor_id WHERE a.run_id = $1 AND h.field = 'created') ORDER BY w.created_at, w.number`, run)
	require.NoError(t, err)
	type item struct {
		Number, Title, State string
		ForPerson, Released  bool
	}
	made, err := pgx.CollectRows(rows, pgx.RowToStructByPos[item])
	require.NoError(t, err)
	var origin, state string
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT w.number, w.state FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE r.id = $1", run).Scan(&origin, &state))
	defer func() { // the list of this stack is for people too
		rows, err := conn.Query(context.Background(), `SELECT w.number FROM work_items w JOIN work_items o ON o.repository_id = w.repository_id AND o.number = $1
			WHERE w.id = o.id OR w.id IN (SELECT h.item_id FROM backlog_history h JOIN actors a ON a.id = h.actor_id JOIN runs r ON r.id = a.run_id WHERE r.work_item_id = o.id AND h.field = 'created')`, origin)
		if !assert.NoError(t, err) {
			return
		}
		all, err := pgx.CollectRows(rows, pgx.RowTo[string])
		assert.NoError(t, err)
		for _, number := range all {
			_, err := tada("item", "archive", "--repo", "acme/go-stockroom", number, "only a test")
			assert.NoError(t, err)
		}
	}()
	assert.Equal(t, "needs_person", state)
	require.Len(t, made, 3, "the epic and two items: the second version of the plan took the places of the first")
	for _, i := range made {
		assert.Equal(t, "draft", i.State, i.Title)
		assert.False(t, i.Released, i.Title)
		assert.Equal(t, i.Title == "E2E plan: a column for the page size", i.ForPerson, i.Title)
	}

	text, err = tada("item", "view", "--repo", "acme/go-stockroom", epic[1])
	require.NoError(t, err)
	assert.Contains(t, text, "Not covered: 1 of 4 parts")
	assert.Contains(t, text, "It has nice colours.")
	text, err = tada("plan", "--repo", "acme/go-stockroom", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "plans-a-specification", origin)
	require.Error(t, err, "a second plan")
	assert.Contains(t, text, "has a plan already, "+epic[1])

	// A person asks for a change. The agent makes it in small steps.
	text, err = tada("rework", "--repo", "acme/go-stockroom", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "reworks-a-plan", "--request", "Do the colours too, and first.", epic[1])
	require.NoError(t, err)
	assert.Contains(t, text, "round 1 of the plan "+epic[1]+": 1 items added, 0 removed and 1 changed or moved. The plan has 3 drafts")
	text, err = tada("item", "view", "--repo", "acme/go-stockroom", epic[1])
	require.NoError(t, err)
	assert.Contains(t, text, "Not covered: 0 of 4 parts")
	assert.Contains(t, text, "First the colours, then the column")
	var request, outcome string
	var added int
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT r.request, r.outcome, (SELECT count(*) FROM backlog_history h JOIN actors a ON a.id = h.actor_id WHERE a.run_id = r.run_id AND h.field = 'created')
		FROM plan_rounds r JOIN work_items w ON w.id = r.epic_id JOIN repositories p ON p.id = w.repository_id WHERE w.number = $1 AND p.staging_name = 'acme/go-stockroom'`, epic[1]).Scan(&request, &outcome, &added))
	assert.Equal(t, []any{"Do the colours too, and first.", "succeeded", 1}, []any{request, outcome, added})
}
