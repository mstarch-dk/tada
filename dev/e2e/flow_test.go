//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/stagingsync"
)

// Each test that leads a work item to an agent has a source of its own, so that
// takeBack does not touch the runs of the tests beside it.
const (
	flowSource  = "http://e2e.invalid/issue"
	stopSource  = "http://e2e.invalid/stop"
	steerSource = "http://e2e.invalid/steer"
)

// besideFlow is held by a test while it has a run. tada lets two runs work at
// once (runs_at_once in run_controls): one is that of TestFlow, and the others
// take turns, so that none waits in the queue. They begin while the change of
// TestFlow is not in staging: with it, the tests of staging would run again
// first, which takes about 20 seconds.
var besideFlow sync.Mutex

// TestFlow leads a work item to staging with one command: the api and the
// worker of the stack, OpenHands in a sandbox, and a script in place of the
// model. No key and no model is needed: the gateway has none, and in kind no
// pod of the stack reaches an address outside it during the run. The agent sees
// secrets on its way, and none of them may be stored.
func TestFlow(t *testing.T) {
	t.Parallel()
	tada := newClient(t)
	run := func() (string, error) { return tada(runFlow(flowSource)...) }

	_, err := tada("login", "--dev", "viewer")
	require.NoError(t, err)
	_, err = run()
	require.Error(t, err, "a viewer must not start a run")
	_, err = tada("login", "--dev", "operator")
	require.NoError(t, err)
	conn, err := pgx.Connect(t.Context(), env(t, "DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	takeBack(t, conn, flowSource)
	putSecretInRepository(t)
	since := time.Now()
	inKind := os.Getenv("KUBERNETES_URL") != ""
	checkNoProviderKey(t)
	var deleted chan error
	var outside func()
	if !inKind {
		waitForVersion(t, conn)
	}
	if inKind {
		outside = cutOffOutside(t)
		deleted = deletePod(t, conn)
	}
	text, err := run()
	require.NoError(t, err)
	require.Contains(t, text, "in staging: commit ")
	id := runID(t, text)
	checkAccepted(t, conn, id, "succeeded", "in_progress")

	if inKind {
		require.NoError(t, <-deleted)
		checkNewAttempt(t, conn, id)
		outside() // still cut off at the end
	}

	var calls, others int
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE c.provider = 'fake' AND c.status = 'succeeded'),
		count(*) FILTER (WHERE c.provider <> 'fake') FROM model_calls c JOIN steps s ON s.id = c.step_id WHERE s.run_id = $1`, id).Scan(&calls, &others))
	assert.GreaterOrEqual(t, calls, 6)
	assert.Zero(t, others, "calls of the run that went to a provider")
	checkDefinitions(t, conn, id)
	trace := checkTrace(t, strings.ReplaceAll(id, "-", ""))
	checkNoSecrets(t, tada, conn, id, since, trace)

	// A person looks at it. No model did the work, so not even an approver can
	// send it to the product. A rejection takes it out of staging.
	text, err = tada("review", id)
	require.NoError(t, err)
	for _, part := range []string{"== Difference", "+func TestLastPageMayBeShorter", "existing_tests", "A script or a recording did a part of this work"} {
		assert.Contains(t, text, part)
	}
	// The agent has left a plan next to its change, and tada keeps no secret of it.
	var assumptions, plans string
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT (SELECT coalesce(string_agg(p.text, '; ' ORDER BY p.text), '') FROM plan_assumptions p JOIN steps s ON s.id = p.step_id WHERE s.run_id = $1),
		(SELECT coalesce(string_agg(a.type, ' ' ORDER BY a.type), '') FROM artifacts a JOIN steps s ON s.id = a.step_id WHERE s.run_id = $1 AND a.type IN ('diff', 'plan'))`, id).Scan(&assumptions, &plans))
	assert.Equal(t, "postgres://tada:[secret removed]@db:5432/tada is the database.; The last page may be shorter than the others.", assumptions)
	assert.Equal(t, "diff plan", plans)
	var tree string
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT staging_tree FROM runs WHERE id = $1", id).Scan(&tree))
	text, err = tada("approve", id, tree)
	require.Error(t, err)
	assert.Contains(t, text, "you need the role approver")
	_, err = tada("login", "--dev", "approver")
	require.NoError(t, err)
	text, err = tada("approve", id, tree)
	require.Error(t, err)
	assert.Contains(t, text, "and not a model")
	_, err = tada("reject", id, tree, "only a test")
	require.NoError(t, err)
	checkAccepted(t, conn, id, "succeeded", "needs_person")
	waitForNone(t, conn, flowSource)
}

func runFlow(source string, flags ...string) []string {
	return slices.Concat([]string{"run", "--pipeline", "bugfix"}, flags, []string{
		"--mode", "fake", "--script", "stockroom-fix-with-secrets", "--source", source,
		"acme/go-stockroom", "../fixtures/go-stockroom/bug/issue.md",
	})
}

// checkDefinitions looks for the definitions in the manifest of a run. In
// compose, the seed has signed version 1 of platform-config, so the worker knows
// the version of each one that has not changed since the stack was seeded.
func checkDefinitions(t *testing.T, conn *pgx.Conn, run string) {
	t.Helper()
	var definitions, unknown int
	require.NoError(t, conn.QueryRow(t.Context(), `SELECT count(*), count(*) FILTER (WHERE NOT d ? 'version'
			AND EXISTS (SELECT FROM definition_versions v WHERE encode(sha256(convert_to(v.files->>((d->>'kind') || 's/' || (d->>'name') || '.yaml'), 'UTF8')), 'hex') = d->>'sha256'))
		FROM run_manifests m JOIN steps s ON s.id = m.step_id, jsonb_array_elements(m.definitions) d WHERE s.run_id = $1`, run).Scan(&definitions, &unknown))
	assert.GreaterOrEqual(t, definitions, 5)
	assert.Zero(t, unknown, "definitions whose version is in the database, and not in the manifest")
}

// waitForVersion waits for version 1 of platform-config, which the seed has
// signed. In kind nothing copies it.
func waitForVersion(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	require.Eventually(t, func() bool {
		var versions int
		return conn.QueryRow(t.Context(), "SELECT count(*) FROM definition_versions").Scan(&versions) == nil && versions > 0
	}, time.Minute, time.Second, "no version of platform-config is in Postgres")
}

// checkNoProviderKey shows that the gateway has no key of a provider: in compose
// its directory of keys is empty, and in kind there is no Secret for it.
func checkNoProviderKey(t *testing.T) {
	t.Helper()
	command := strings.Fields(env(t, "GATEWAY_KEYS"))
	out, err := exec.Command(command[0], command[1:]...).CombinedOutput()
	require.NoError(t, err, string(out))
	require.Empty(t, strings.TrimSpace(string(out)), "the gateway has keys of providers; the flow must work without (TASK-12.4), so unset TADA_PROVIDER_KEYS")
}

// cutOffOutside forbids every pod of the stack, the gateway included, to reach
// an address outside the cluster until the test ends. Cilium lets a rule that
// forbids win over the rules of the chart that allow. A probe with the label of
// the gateway, and so its rules, shows that it works. The returned function
// checks it again.
func cutOffOutside(t *testing.T) func() {
	t.Helper()
	const policy = `apiVersion: cilium.io/v2
kind: CiliumNetworkPolicy
metadata: {name: e2e-no-outside}
spec:
  endpointSelector: {}
  egressDeny:
    - toCIDRSet:
        - {cidr: 0.0.0.0/0, except: [10.0.0.0/8, 100.64.0.0/10, 169.254.0.0/16, 172.16.0.0/12, 192.168.0.0/16]}
---
apiVersion: v1
kind: Pod
metadata:
  name: e2e-outside-probe
  # Never ready, so that the Service of the gateway sends it nothing.
  labels: {app: model-gateway, tada/test: e2e}
spec:
  terminationGracePeriodSeconds: 0
  automountServiceAccountToken: false
  enableServiceLinks: false
  containers:
    - name: agnhost
      image: registry.k8s.io/e2e-test-images/agnhost:2.68.0@sha256:bca0907778bb7505ffc553c3cc7ff58d0d532ba5529797546e080e931b25d062
      args: [pause]
      readinessProbe: {exec: {command: ["false"]}, periodSeconds: 3600}
`
	out, err := kubectl(policy, "apply", "--filename", "-")
	require.NoError(t, err, out)
	t.Cleanup(func() {
		out, err := kubectl(policy, "delete", "--filename", "-", "--ignore-not-found", "--wait=false")
		assert.NoError(t, err, out)
	})
	out, err = kubectl("", "wait", "--for=jsonpath={.status.phase}=Running", "pod/e2e-outside-probe", "--timeout=180s")
	require.NoError(t, err, out)
	check := func() {
		t.Helper()
		// An address, so that DNS cannot be the reason. agnhost says TIMEOUT
		// when the packets are dropped.
		out, err := kubectl("", "exec", "e2e-outside-probe", "--", "/agnhost", "connect", "--timeout=3s", "1.1.1.1:443")
		require.Error(t, err, "the probe reaches an address outside")
		require.Contains(t, out, "TIMEOUT")
		t.Logf("outside the cluster: blocked (%s)", out)
	}
	check()
	return check
}

// newClient builds the client, with a home of its own.
func newClient(t *testing.T) func(args ...string) (string, error) {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "tada")
	out, err := exec.Command(env(t, "GO"), "build", "-o", bin, "tada/cmd/tada").CombinedOutput()
	require.NoError(t, err, string(out))
	home := t.TempDir()
	return func(args ...string) (string, error) {
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Env = []string{"HOME=" + home, "XDG_CONFIG_HOME=" + home, "TADA_API=" + env(t, "API_URL")}
		out, err := cmd.CombinedOutput()
		t.Logf("tada %s:\n%s", strings.Join(args, " "), out)
		return string(out), err
	}
}

// TestStopWorkingAgent stops a run whose agent works, with the client and on the
// server. The sandbox is a container or a pod, and goes within 30 seconds.
func TestStopWorkingAgent(t *testing.T) {
	t.Parallel()
	besideFlow.Lock()
	defer besideFlow.Unlock()
	tada := newClient(t)
	_, err := tada("login", "--dev", "operator")
	require.NoError(t, err)
	conn, err := pgx.Connect(t.Context(), env(t, "DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	takeBack(t, conn, stopSource)
	exists := func(step string) bool {
		t.Helper()
		var out string
		var err error
		if os.Getenv("KUBERNETES_URL") != "" {
			out, err = kubectl("", "--namespace", os.Getenv("SANDBOX_NAMESPACE"), "get", "pod", step, "--ignore-not-found", "--output", "name")
		} else {
			var data []byte
			data, err = exec.Command("docker", "ps", "--all", "--quiet", "--filter", "name="+step).CombinedOutput()
			out = string(data)
		}
		require.NoError(t, err, out)
		return strings.TrimSpace(out) != ""
	}
	for _, onServer := range []bool{false, true} {
		waitForNone(t, conn, flowSource)
		text, err := tada(runFlow(stopSource, "--detach")...)
		require.NoError(t, err)
		id := runID(t, text)
		var step string
		require.Eventually(t, func() bool {
			return conn.QueryRow(t.Context(), `SELECT s.id FROM steps s JOIN agent_runs a ON a.step_id = s.id
				WHERE s.run_id = $1 AND s.status = 'running' AND a.position <> ''`, id).Scan(&step) == nil
		}, 5*time.Minute, 100*time.Millisecond, "no agent works")
		require.True(t, exists(step))

		began := time.Now()
		if onServer {
			server := strings.Fields(env(t, "ON_SERVER"))
			out, err := exec.Command(server[0], append(server[1:], "stop", "run", id, "end-to-end test")...).CombinedOutput()
			require.NoError(t, err, string(out))
			t.Logf("%s", out)
		} else {
			_, err := tada("stop", "run", id, "end-to-end test")
			require.NoError(t, err)
		}
		for exists(step) {
			require.Less(t, time.Since(began), 30*time.Second, "the sandbox is still there")
			time.Sleep(200 * time.Millisecond)
		}
		t.Logf("on the server: %t; the sandbox is gone after %s", onServer, time.Since(began).Round(100*time.Millisecond))
		checkAccepted(t, conn, id, "stopped", "needs_person")
	}
}

// deletePod deletes the pod of the next agent while it works, as a node that
// is drained does. It knows the pod by the first answer of the model.
func deletePod(t *testing.T, conn *pgx.Conn) chan error {
	t.Helper()
	var before time.Time
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT now()").Scan(&before))
	done := make(chan error, 1)
	go func() {
		// The test uses its own connection at the same time.
		conn, err := pgx.Connect(t.Context(), os.Getenv("DATABASE_URL"))
		if err != nil {
			done <- err
			return
		}
		defer func() { _ = conn.Close(context.Background()) }()
		for deadline := time.Now().Add(10 * time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			var step string
			err := conn.QueryRow(t.Context(), `SELECT s.id FROM steps s JOIN runs r ON r.id = s.run_id JOIN work_items w ON w.id = r.work_item_id
				JOIN model_calls c ON c.step_id = s.id
				WHERE w.source_url = $1 AND r.created_at >= $2 AND s.name = 'implement' AND c.status = 'succeeded' LIMIT 1`, flowSource, before).Scan(&step)
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err == nil {
				var out string
				if out, err = kubectl("", "--namespace", os.Getenv("SANDBOX_NAMESPACE"), "delete", "pod", step, "--wait=false"); err != nil {
					err = fmt.Errorf("%w: %s", err, out)
				}
			}
			done <- err
			return
		}
		done <- errors.New("no agent has worked")
	}()
	return done
}

// checkNewAttempt finds the agent whose pod is gone, and the one after it.
func checkNewAttempt(t *testing.T, conn *pgx.Conn, run string) {
	t.Helper()
	rows, err := conn.Query(t.Context(), "SELECT status FROM steps WHERE run_id = $1 AND name = 'implement' ORDER BY attempt", run)
	require.NoError(t, err)
	states, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.Equal(t, []string{"failed", "succeeded"}, states, "the agent of the deleted pod, and the next one")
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

// takeBack withdraws what the test with this source has put in staging before.
// The running service integrations then takes it out, and makes the branch if
// there is none.
func takeBack(t *testing.T, conn *pgx.Conn, source string) {
	t.Helper()
	unpause(t, conn)
	_, err := conn.Exec(t.Context(), `UPDATE runs r SET withdrawn_at = now(), withdrawn_reason = 'an earlier end-to-end test'
		FROM work_items w WHERE w.id = r.work_item_id AND w.source_url = $1 AND r.withdrawn_at IS NULL AND r.ended_at IS NOT NULL`, source)
	require.NoError(t, err)
	waitForNone(t, conn, source)
}

// unpause: earlier failures can have paused the repository.
func unpause(t *testing.T, conn *pgx.Conn) {
	t.Helper()
	_, err := conn.Exec(t.Context(), "UPDATE repositories SET paused_at = NULL, paused_reason = NULL, failures_count_from = now() WHERE staging_name = 'acme/go-stockroom'")
	require.NoError(t, err)
}

// waitForNone waits until no change of the test with this source is in staging.
func waitForNone(t *testing.T, conn *pgx.Conn, source string) {
	t.Helper()
	remote := stagingsync.Remote{URL: env(t, "FORGEJO_URL") + "/acme/go-stockroom.git", Branch: "staging/main", User: "tada-bot", Token: env(t, "FORGEJO_TOKEN")}
	syncer, err := stagingsync.Open(t.Context(), t.TempDir(), remote, remote)
	require.NoError(t, err)
	var last error
	defer func() { t.Logf("the last look at staging: %v", last) }()
	require.Eventually(t, func() bool {
		now, err := syncer.Read(t.Context())
		if last = err; err != nil {
			return false
		}
		ids := []string{}
		for _, change := range now.Changes {
			ids = append(ids, change.ID)
		}
		var mine int
		last = conn.QueryRow(t.Context(), `SELECT count(*) FROM runs r JOIN work_items w ON w.id = r.work_item_id
			WHERE r.id::text = ANY($1) AND w.source_url = $2`, ids, source).Scan(&mine)
		return last == nil && mine == 0
	}, 5*time.Minute, time.Second, "integrations does not keep staging in step") // it may still be compiling
}

// checkTrace finds the spans of all services in one trace, whose id is that of
// the run, and returns it.
func checkTrace(t *testing.T, id string) string {
	t.Helper()
	grafana := os.Getenv("GRAFANA_URL")
	if grafana == "" {
		return ""
	}
	tempo := datasource(t, grafana, "tempo")
	services := map[string]bool{}
	var body string
	require.Eventually(t, func() bool {
		resp, err := http.Get(grafana + "/api/datasources/proxy/uid/" + tempo + "/api/traces/" + id)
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
	return body
}

// datasource returns the id of the store of this type in Grafana.
func datasource(t *testing.T, grafana, kind string) string {
	t.Helper()
	var sources []struct{ Type, UID string }
	get(t, grafana+"/api/datasources", &sources)
	at := slices.IndexFunc(sources, func(s struct{ Type, UID string }) bool { return s.Type == kind })
	require.GreaterOrEqual(t, at, 0)
	return sources[at].UID
}

func get(t *testing.T, address string, answer any) {
	t.Helper()
	resp, err := http.Get(address)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NoError(t, json.NewDecoder(resp.Body).Decode(answer))
}
