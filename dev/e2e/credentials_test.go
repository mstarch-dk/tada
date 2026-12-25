//go:build e2e

package e2e

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	osexec "os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/runcreds"
	"tada/internal/runtoken"
	"tada/internal/sandbox"
	"tada/internal/sandbox/docker"
)

// TestCredentialsEnd shows that the running orchestrator-worker blocks the
// Forgejo user of a run whose own worker never came back, and deletes it when
// the run is deleted. The run ends with a stop on the server. Before that, it looks for tada's own secrets in a sandbox
// with the credentials of the run. Everything else about them is in
// `make credentials-test`.
func TestCredentialsEnd(t *testing.T) {
	t.Parallel()
	forgejo, admin := env(t, "FORGEJO_URL"), env(t, "FORGEJO_ADMIN_TOKEN") // tada-admin, only to prepare and to look
	status := func(token, method, path, body string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(context.Background(), method, forgejo+"/api/v1"+path, strings.NewReader(body))
		require.NoError(t, err)
		req.Header.Set("Authorization", "token "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	pool, err := pgxpool.New(t.Context(), env(t, "DATABASE_URL"))
	require.NoError(t, err)
	defer pool.Close()
	cleaner, err := pgxpool.New(t.Context(), env(t, "ADMIN_DATABASE_URL")) // a service cannot delete events
	require.NoError(t, err)
	defer cleaner.Close()
	id := uuid.New() // of every row
	exec := func(sql string) {
		t.Helper()
		_, err := cleaner.Exec(context.Background(), sql, id)
		require.NoError(t, err, sql)
	}

	// A repository of its own, so that the seeded ones stay as they are.
	name := "e2e-" + id.String()
	require.Equal(t, 201, status(admin, "POST", "/admin/users/acme/repos", `{"name":"`+name+`","private":true,"auto_init":true,"default_branch":"main"}`))
	defer func() { require.Equal(t, 204, status(admin, "DELETE", "/repos/acme/"+name, "")) }()
	base, err := branchCommit(t.Context(), forgejo, admin, "acme/"+name, "main")
	require.NoError(t, err)

	remove := func() {
		for _, sql := range []string{
			"DELETE FROM events WHERE run_id = $1 OR repository_id = $1", "DELETE FROM steps WHERE id = $1", "DELETE FROM runs WHERE id = $1",
			"DELETE FROM backlog_history WHERE repository_id = $1", "DELETE FROM work_items WHERE id = $1", "DELETE FROM item_numbers WHERE repository_id = $1",
			"DELETE FROM backlogs WHERE repository_id = $1", "DELETE FROM product_looks WHERE repository_id = $1", "DELETE FROM repositories WHERE id = $1", "DELETE FROM people WHERE id = $1",
		} {
			exec(sql)
		}
	}
	defer remove()
	exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'e2e', $1::uuid::text, 'e2e')")
	exec("INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, 'acme/e2e-' || $1::uuid::text, 'acme/e2e-' || $1::uuid::text)")
	exec("INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 'e2e', '', $1)")
	exec(`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
		VALUES ($1, $1, 'running', 'e2e', '', '` + base + `', 0, $1)`)
	exec("INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')")

	keeper := runcreds.Keeper{
		Queries: db.New(pool), Pool: pool, SigningKey: env(t, "RUN_TOKEN_KEY"),
		Admin: runcreds.Forgejo{URL: forgejo, Token: env(t, "FORGEJO_RUN_ADMIN_TOKEN")},
		Bot:   runcreds.Forgejo{URL: forgejo, Token: env(t, "FORGEJO_TOKEN")},
	}
	c, err := keeper.Issue(t.Context(), runtoken.Claims{RunID: id, StepID: id}, time.Minute)
	require.NoError(t, err)
	defer func() { _ = status(admin, "DELETE", "/admin/users/"+c.ForgejoUser+"?purge=true", "") }()
	own := func() int { return status(c.ForgejoToken, "GET", "/repos/acme/"+name, "") }
	require.Equal(t, 200, own())
	t.Run("Sandbox", func(t *testing.T) { searchSandbox(t, c) })
	t.Run("EvalCases", func(t *testing.T) { refusedEvalRepository(t, c) })

	// Without a login, as an administrator on the server.
	// Only its own repository: other tests have runs too.
	server := strings.Fields(env(t, "ON_SERVER"))
	start := time.Now()
	out, err := osexec.Command(server[0], append(server[1:], "stop", "repository", "acme/"+name, "end-to-end test")...).CombinedOutput()
	require.NoError(t, err, string(out))
	require.Contains(t, string(out), id.String())
	require.Less(t, time.Since(start), 30*time.Second)
	var ended string
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT status FROM runs WHERE id = $1", id).Scan(&ended))
	require.Equal(t, "stopped", ended)
	require.Equal(t, 403, own(), "the command itself blocks the user")
	t.Logf("blocked %s after the end of the run", time.Since(start).Round(time.Second))
	remove()
	require.Eventually(t, func() bool { return status(admin, "GET", "/users/"+c.ForgejoUser, "") == 404 },
		5*time.Minute, time.Second, "the user is not deleted")
}

// searchSandbox reads every file and the environment of every process in a
// sandbox that has the credentials of a run.
func searchSandbox(t *testing.T, c runcreds.Credentials) {
	network := os.Getenv("SANDBOX_NETWORK")
	if network == "" {
		t.Skip("only with Docker: what is in a sandbox does not depend on the provider")
	}
	p, err := docker.New(t.Context(), docker.Config{
		Namespace: fmt.Sprintf("e2e-credentials-%d", os.Getpid()), Runtime: "runc", Image: env(t, "SANDBOX_IMAGE"), Network: network,
		Services: map[string]docker.Service{
			"forgejo":             {Port: 3000, Target: "forgejo:3000"},
			sandbox.PackageMirror: {Port: 8080, Target: "package-mirror:8080"},
		},
	})
	require.NoError(t, err)
	defer func() { require.NoError(t, p.Remove(context.Background(), "credentials")) }()
	require.NoError(t, p.Create(t.Context(), "credentials", sandbox.Spec{
		Container: sandbox.Container{
			Image: sandboxImage, Command: []string{"sleep", "600"}, User: 1000,
			Writable: []sandbox.Dir{{Path: "/work", Size: 1 << 20}},
			Limits:   sandbox.Limits{CPU: 1, Memory: 128 << 20, Processes: 100},
		},
		Services: []string{"forgejo"}, Lifetime: 10 * time.Minute,
	}))
	// Everything that Credentials has, as the executor passes it on.
	given := strings.Join([]string{c.ModelToken, c.ForgejoUser, c.ForgejoToken, c.Branch}, "\n")
	run := func(stdin string, args ...string) []byte {
		var out limited
		code, err := p.Exec(t.Context(), "credentials", sandbox.Command{Args: args, Stdin: strings.NewReader(stdin), Stdout: &out})
		require.NoError(t, err)
		require.False(t, out.full, "the sandbox has more than the test reads")
		t.Logf("%s: exit code %d, %d bytes", args[0], code, out.Len())
		return out.Bytes()
	}
	run(given, "sh", "-c", "cat >/work/credentials")
	found := run("", "sh", "-c", `cat /proc/[0-9]*/environ /proc/[0-9]*/cmdline 2>/dev/null
		find / \( -path /proc -o -path /sys -o -path /dev \) -prune -o -type f -exec cat {} + 2>/dev/null`)

	key, err := os.ReadFile(env(t, "RUN_TOKEN_KEY"))
	require.NoError(t, err)
	require.True(t, bytes.Contains(found, []byte(c.ForgejoToken)), "the search does not work: it misses the run's own token")
	for what, secret := range map[string]string{
		"the administrator's token": env(t, "FORGEJO_RUN_ADMIN_TOKEN"),
		"the token of tada-bot":     env(t, "FORGEJO_TOKEN"),
		"the signing key":           strings.Split(string(key), "\n")[1],
		"the database":              "postgres://tada",
	} {
		require.NotEmpty(t, secret, what)
		require.False(t, bytes.Contains(found, []byte(secret)), "%s is in the sandbox", what)
	}
}

// limited keeps the first 64 MB of what a sandbox says.
type limited struct {
	bytes.Buffer
	full bool
}

func (l *limited) Write(p []byte) (int, error) {
	if l.Len()+len(p) > 64<<20 {
		l.full = true
		return len(p), nil
	}
	return l.Buffer.Write(p)
}
