//go:build e2e

package e2e

import (
	"context"
	"os"
	"regexp"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSteerAgent uses the commands of the pilot one after the other, as the
// owner does (TASK-12.13): a work item, a run on it that is followed live, a
// message to its agent, and an interrupt. The agent is a script that waits for
// the message. A viewer may neither steer nor stop it.
func TestSteerAgent(t *testing.T) {
	t.Parallel()
	if os.Getenv("KUBERNETES_URL") != "" {
		t.Skip("the cluster offers no fake agents")
	}
	besideFlow.Lock()
	defer besideFlow.Unlock()
	tada := newClient(t)
	_, err := tada("login", "--dev", "operator")
	require.NoError(t, err)
	conn, err := pgx.Connect(t.Context(), env(t, "DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	takeBack(t, conn, steerSource)
	waitForNone(t, conn, flowSource)

	text, err := tada("item", "--source", steerSource, "acme/go-stockroom", "../fixtures/go-stockroom/bug/issue.md")
	require.NoError(t, err)
	item := regexp.MustCompile(`(?m)^work item ([0-9a-f-]{36})$`).FindStringSubmatch(text)
	require.NotNil(t, item)
	text, err = tada("start", "--pipeline", "bugfix", "--detach", "--executor", "fake:listens", "--model", "claude-sonnet-5-5", "--mode", "fake", "--script", "stockroom-fix", item[1])
	require.NoError(t, err)
	id := runID(t, text)

	type result struct {
		text string
		err  error
	}
	followed := make(chan result, 1)
	go func() {
		text, err := tada("follow", id)
		followed <- result{text, err}
	}()

	var step string
	require.Eventually(t, func() bool {
		return conn.QueryRow(t.Context(), `SELECT s.id FROM steps s JOIN agent_runs a ON a.step_id = s.id
			WHERE s.run_id = $1 AND s.status = 'running' AND a.position <> ''`, id).Scan(&step) == nil
	}, 5*time.Minute, 200*time.Millisecond, "no agent works")

	viewer := newClient(t)
	_, err = viewer("login", "--dev", "viewer")
	require.NoError(t, err)
	for _, command := range [][]string{{"message", id, "hello"}, {"interrupt", id}} {
		text, err := viewer(command...)
		require.Error(t, err, "a viewer must not %s", command[0])
		assert.Contains(t, text, "you need the role operator")
		assert.Contains(t, text, "tada whoami")
	}

	// The terminal of whoever follows the run must not get the escape.
	_, err = tada("message", id, "Fix the page count too.\x1b[2J")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		var delivered bool
		var events int
		err := conn.QueryRow(t.Context(), `SELECT bool_and(m.delivered_at IS NOT NULL),
			(SELECT count(*) FROM agent_events e WHERE e.step_id = $1 AND e.type = 'message' AND e.data::text LIKE '%Fix the page count too.%')
			FROM run_messages m WHERE m.step_id = $1`, step).Scan(&delivered, &events)
		return err == nil && delivered && events == 1
	}, time.Minute, 200*time.Millisecond, "the agent has not got the message")
	// It goes on, and then sleeps.
	require.Eventually(t, func() bool {
		var sleeps bool
		err := conn.QueryRow(t.Context(), `SELECT EXISTS (SELECT FROM agent_events WHERE step_id = $1 AND type = 'tool_call' AND data::text LIKE '%sleep 600%')`, step).Scan(&sleeps)
		return err == nil && sleeps
	}, time.Minute, 200*time.Millisecond, "the agent does not go on")

	_, err = tada("interrupt", id, "end-to-end test")
	require.NoError(t, err)
	var end result
	select {
	case end = <-followed:
	case <-time.After(5 * time.Minute):
		t.Fatal("tada follow does not end")
	}
	require.Error(t, end.err, "the run did not reach staging")
	for _, want := range []string{
		"implement 1: running", "the agent has got 1 of 1 messages", "the agent is told to stop", "implement 1: stopped: interrupted",
		"Why it ended:", "Cost: ", "agent: ", "interrupted", "artifacts/" + step + "/patch/", "orchestrator-worker patch " + id,
		"tada transcript " + id, "Gate results:",
	} {
		assert.Contains(t, end.text, want)
	}
	assert.NotContains(t, end.text, "\x1b")
	checkAccepted(t, conn, id, "failed", "needs_person")

	text, err = tada("show", id)
	require.NoError(t, err)
	assert.Contains(t, text, "Why it ended:")
	assert.Contains(t, text, "1 message from a person; it reached the agent")
	text, err = tada("message", id, "too late")
	require.Error(t, err)
	assert.Contains(t, text, "no agent works in this run now")

	var steered int
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT count(*) FROM events WHERE run_id = $1 AND type = 'run.steered'`, id).Scan(&steered))
	assert.Equal(t, 1, steered)
}
