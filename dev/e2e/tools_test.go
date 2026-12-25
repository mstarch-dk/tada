//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/runtoken"
	"tada/internal/sandbox"
)

// TestTools calls a tool of the MCP server for tests from a sandbox, through the
// agentgateway and the mcp-gateway of the stack, after an administrator has
// approved it, and the same with the server of the backlog. What the gateways
// refuse, internal/mcpgateway tests.
func TestTools(t *testing.T) {
	t.Parallel()
	pool, err := pgxpool.New(t.Context(), env(t, "DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	pem, err := os.ReadFile(env(t, "RUN_TOKEN_KEY"))
	require.NoError(t, err)
	key, err := jwt.ParseRSAPrivateKeyFromPEM(pem)
	require.NoError(t, err)

	client := tadav1connect.NewToolServiceClient(http.DefaultClient, env(t, "API_URL"))
	var echo, search *tadav1.Tool
	require.Eventually(t, func() bool {
		list, err := client.ListTools(t.Context(), devLogin(t, "viewer", connect.NewRequest(&tadav1.ListToolsRequest{})))
		if err != nil {
			return false
		}
		for _, tool := range list.Msg.Tools {
			if tool.Server == "fixture" && tool.Name == "echo" && tool.Offered != nil {
				echo = tool
			}
			if tool.Server == "backlog" && tool.Name == "search" && tool.Offered != nil {
				search = tool
			}
		}
		return echo != nil && search != nil
	}, time.Minute, time.Second, "mcp-gateway has not read the tools of mcp-fixture and backlog-tools")
	approve := &tadav1.ApproveToolRequest{Server: "fixture", Name: "echo", Sha256: echo.Offered.Sha256}
	_, err = client.ApproveTool(t.Context(), devLogin(t, "approver", connect.NewRequest(approve)))
	require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = client.ApproveTool(t.Context(), devLogin(t, "admin", connect.NewRequest(approve)))
	require.NoError(t, err)

	if search.Approved == nil || search.Approved.Sha256 != search.Offered.Sha256 { // otherwise somebody uses it here
		_, err = client.ApproveTool(t.Context(), devLogin(t, "admin", connect.NewRequest(&tadav1.ApproveToolRequest{Server: "backlog", Name: "search", Sha256: search.Offered.Sha256})))
		require.NoError(t, err)
		block := devLogin(t, "admin", connect.NewRequest(&tadav1.BlockToolRequest{Server: "backlog", Name: "search", Reason: "the test has ended"}))
		t.Cleanup(func() {
			_, err := client.BlockTool(context.Background(), block)
			assert.NoError(t, err)
		})
	}

	id := uuid.New()                                                     // of every row
	admin, err := pgxpool.New(t.Context(), env(t, "ADMIN_DATABASE_URL")) // a service cannot delete a work item
	require.NoError(t, err)
	t.Cleanup(admin.Close)
	t.Cleanup(func() {
		for _, statement := range []string{ // the calls go with the step
			"DELETE FROM steps WHERE id = $1", "DELETE FROM runs WHERE id = $1",
			"DELETE FROM backlog_history WHERE repository_id = $1", "DELETE FROM work_items WHERE id = $1", "DELETE FROM item_numbers WHERE repository_id = $1",
			"DELETE FROM backlogs WHERE repository_id = $1", "DELETE FROM product_looks WHERE repository_id = $1", "DELETE FROM repositories WHERE id = $1", "DELETE FROM people WHERE id = $1",
		} {
			_, err := admin.Exec(context.Background(), statement, id)
			assert.NoError(t, err, statement)
		}
	})
	for _, statement := range []string{
		"INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'e2e', $1::uuid::text, 'e2e')",
		"INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)",
		"INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 'e2e', '', $1)",
		`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
			VALUES ($1, $1, 'running', 'e2e', '', repeat('a', 40), 1000000, $1)`,
		"INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')",
	} {
		_, err := pool.Exec(t.Context(), statement, id)
		require.NoError(t, err, statement)
	}
	token, err := runtoken.Sign(key, runtoken.MCPGateway, 10*time.Minute, runtoken.Claims{RunID: id, StepID: id, Tools: []string{"fixture/echo", "backlog/search"}})
	require.NoError(t, err)

	config := composeSandboxes
	if os.Getenv("KUBERNETES_URL") != "" {
		config = kindSandboxes
	}
	newProvider, ports, _ := config(t)
	provider := newProvider(t)
	box := uuid.NewString()
	require.NoError(t, provider.Create(t.Context(), box, sandbox.Spec{
		Container: sandbox.Container{
			Image: sandboxImage, Command: []string{"sleep", "600"}, User: 1000,
			Limits: sandbox.Limits{CPU: 1, Memory: 128 << 20, Processes: 64},
		},
		Services: []string{"agentgateway"}, Lifetime: 10 * time.Minute,
	}))
	t.Cleanup(func() { _ = provider.Remove(t.Context(), box) })
	callWith := func(token, tool string, arguments map[string]string) string {
		t.Helper()
		body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
			"name": tool, "arguments": arguments,
		}})
		require.NoError(t, err)
		var out, errs bytes.Buffer
		_, err = provider.Exec(t.Context(), box, sandbox.Command{
			Args: []string{"wget", "-q", "-T", "20", "-O", "-", "--header", "Content-Type: application/json", "--header", "Accept: application/json, text/event-stream",
				"--header", "Authorization: Bearer " + token, "--post-data", string(body), fmt.Sprintf("http://agentgateway:%d/mcp", ports["agentgateway"])},
			Stdout: &out, Stderr: &errs,
		})
		require.NoError(t, err)
		return out.String() + errs.String()
	}
	call := func(token, tool string) string {
		t.Helper()
		return callWith(token, "fixture_"+tool, map[string]string{"text": "hello from a sandbox"})
	}
	// The first answer can need a moment: the forwarder and the policies start too.
	require.Eventually(t, func() bool { return strings.Contains(call(token, "echo"), "hello from a sandbox") }, 30*time.Second, time.Second)
	assert.Contains(t, call(token, "injected"), "does not allow the tool")
	assert.Contains(t, call("x", "echo"), "401")
	// The item of this run is not released, so there is nothing to find.
	assert.Contains(t, callWith(token, "backlog_search", map[string]string{"query": "e2e"}), "No released or finished item")

	var succeeded, refused int
	require.NoError(t, pool.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE tool = 'echo' AND status = 'succeeded' AND arguments->>'text' = 'hello from a sandbox' AND result_bytes > 0),
		count(*) FILTER (WHERE tool = 'injected' AND status = 'refused') FROM tool_calls WHERE step_id = $1 AND trace_id = replace($1::uuid::text, '-', '')`, id).Scan(&succeeded, &refused))
	assert.Positive(t, succeeded)
	assert.Equal(t, 1, refused)

	_, err = client.BlockTool(t.Context(), devLogin(t, "admin", connect.NewRequest(&tadav1.BlockToolRequest{Server: "fixture", Name: "echo", Reason: "the test has ended"})))
	require.NoError(t, err)
	assert.Contains(t, call(token, "echo"), "nobody has approved")
}
