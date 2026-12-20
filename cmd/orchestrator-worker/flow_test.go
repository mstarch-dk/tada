//go:build bugfix

// Leads runs from a work item to staging with the real worker, in real
// sandboxes, on a throwaway stack: make bugfix-test.
package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/interceptor"
	"google.golang.org/protobuf/encoding/protojson"

	"tada/internal/agentrun"
	"tada/internal/auth"
	"tada/internal/bugfix"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/runcreds"
	"tada/internal/sandbox"
	"tada/internal/stagingsync"
	"tada/internal/temporalclient"
)

const repository = "acme/go-stockroom"

// TestMain is also the worker: the tests start this binary again, as a process
// that they can kill.
func TestMain(m *testing.M) {
	if os.Getenv("TEST_WORKER") == "" {
		os.Exit(m.Run())
	}
	os.Args = os.Args[:1]
	interceptors = []interceptor.WorkerInterceptor{&killer{activity: os.Getenv("KILL_ACTIVITY"), when: os.Getenv("KILL_WHEN"), mark: os.Getenv("KILL_MARK")}}
	if os.Getenv("TEST_GATES") == "quick" {
		newGates = func(store agentrun.Postgres, _ sandbox.Provider) bugfix.Gates { return quickGates{store.Pool} }
	}
	main()
}

// killer ends this process without any clean-up, once, at a chosen activity:
// while it works, or when it has done everything and Temporal does not know yet.
type killer struct {
	interceptor.WorkerInterceptorBase
	activity, when, mark string
}

func (k *killer) InterceptActivity(_ context.Context, next interceptor.ActivityInboundInterceptor) interceptor.ActivityInboundInterceptor {
	i := &killing{killer: k}
	i.Next = next
	return i
}

type killing struct {
	interceptor.ActivityInboundInterceptorBase
	*killer
}

func (k *killing) ExecuteActivity(ctx context.Context, in *interceptor.ExecuteActivityInput) (any, error) {
	if activity.GetInfo(ctx).ActivityType.Name != k.activity {
		return k.Next.ExecuteActivity(ctx, in)
	}
	if k.when == "during" {
		go func() {
			time.Sleep(700 * time.Millisecond)
			k.kill()
		}()
	}
	result, err := k.Next.ExecuteActivity(ctx, in)
	if k.when == "after" && err == nil {
		k.kill()
	}
	return result, err
}

func (k *killing) kill() {
	f, err := os.OpenFile(k.mark, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return // it was killed before
	}
	_ = f.Close()
	_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
	select {}
}

// world is the stack, with an api in this process.
type world struct {
	pool     *pgxpool.Pool
	temporal client.Client
	runs     tadav1connect.RunServiceClient
	login    func(user string) connect.ClientOption
	url      string
	env      []string
}

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{}
	var err error
	w.pool, err = pgxpool.New(t.Context(), os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(w.pool.Close)
	seed, err := os.ReadFile("../../dev/seed/repositories.sql")
	require.NoError(t, err)
	_, err = w.pool.Exec(t.Context(), string(seed))
	require.NoError(t, err)
	t.Setenv("TEMPORAL_TLS", filepath.Join(os.Getenv("TEMPORAL_CERTIFICATES"), "api"))
	w.temporal, err = temporalclient.Dial(t.Context())
	require.NoError(t, err)
	t.Cleanup(w.temporal.Close)

	method, err := auth.NewMethod(func(name string) string { return map[string]string{"AUTH": "dev", "ENVIRONMENT": "dev"}[name] })
	require.NoError(t, err)
	sessions := &auth.Sessions{Pool: w.pool, Issuer: method.Issuer()}
	options := connect.WithInterceptors(sessions.Check())
	mux := http.NewServeMux()
	mux.Handle(method.Handler(sessions, options))
	mux.Handle(tadav1connect.NewRunServiceHandler(bugfix.API{Pool: w.pool, Temporal: w.temporal}, options))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	w.url = server.URL
	w.runs = w.as(t, "operator")

	key := filepath.Join(t.TempDir(), "private.pem")
	out, err := exec.Command("openssl", "genpkey", "-algorithm", "RSA", "-pkeyopt", "rsa_keygen_bits:3072", "-out", key).CombinedOutput()
	require.NoError(t, err, string(out))
	network := os.Getenv("SANDBOX_NETWORK")
	scripts, err := filepath.Abs("../../dev/fakes/agent")
	require.NoError(t, err)
	w.env = append(os.Environ(),
		"TEST_WORKER=1", "TEMPORAL_TLS="+filepath.Join(os.Getenv("TEMPORAL_CERTIFICATES"), "orchestrator-worker"),
		"S3_ACCESS_KEY=orchestrator-worker", "S3_SECRET_KEY=orchestrator-worker-minio",
		"FORGEJO_TOKEN="+os.Getenv("FORGEJO_BOT_TOKEN"), "RUN_TOKEN_SIGNING_KEY="+key,
		"SANDBOX_NAMESPACE=flow-"+strings.TrimPrefix(os.Getenv("STACK"), "tada-staging-test-"), "SANDBOX_NETWORK="+network, "SANDBOX_FORWARDER_IMAGE="+os.Getenv("SANDBOX_IMAGE"),
		"SANDBOX_SERVICES=model-gateway:8081=model-gateway:8080,forgejo:3000=forgejo:3000,package-mirror:8080=package-mirror:8080",
		"SANDBOX_ALLOW_WITHOUT_GVISOR="+fmt.Sprint(os.Getenv("SANDBOX_RUNTIME") == "runc"), "FAKE_AGENTS="+scripts,
	)
	return w
}

// as returns the client of a person with this role.
func (w *world) as(t *testing.T, user string) tadav1connect.RunServiceClient {
	t.Helper()
	answer, err := tadav1connect.NewDevLoginServiceClient(http.DefaultClient, w.url).DevLogin(t.Context(), connect.NewRequest(&tadav1.DevLoginRequest{User: user}))
	require.NoError(t, err)
	return tadav1connect.NewRunServiceClient(http.DefaultClient, w.url, connect.WithInterceptors(connect.UnaryInterceptorFunc(func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			req.Header().Set("Authorization", "Bearer "+answer.Msg.SessionToken)
			return next(ctx, req)
		}
	})))
}

// worker runs until the test ends. One that was killed starts again, as in
// Kubernetes.
func (w *world) worker(t *testing.T, env ...string) (restarts func() int) {
	t.Helper()
	ctx, stop := context.WithCancel(context.Background())
	var out bytes.Buffer
	var count atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil && count.Load() < 5 {
			cmd := exec.CommandContext(ctx, os.Args[0])
			cmd.Env = append(append([]string{}, w.env...), env...)
			cmd.Stdout, cmd.Stderr = &out, &out
			cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
			cmd.WaitDelay = 20 * time.Second
			err := cmd.Run()
			if ctx.Err() == nil {
				fmt.Fprintf(&out, "--- the worker ended: %v\n", err)
				count.Add(1)
				time.Sleep(200 * time.Millisecond)
			}
		}
	}()
	t.Cleanup(func() {
		stop()
		<-done
		if t.Failed() {
			log.Printf("worker of %s:\n%s", t.Name(), out.String())
		}
	})
	return func() int { return int(count.Load()) }
}

const issue = "The report leaves out items at the end of the list. Every item should be in it."

func (w *world) item(t *testing.T, body string) string {
	t.Helper()
	answer, err := w.runs.CreateWorkItem(t.Context(), connect.NewRequest(&tadav1.CreateWorkItemRequest{Repository: repository, Title: "Last items missing", Body: body}))
	require.NoError(t, err)
	return answer.Msg.WorkItemId
}

func request(item, agent string) *connect.Request[tadav1.StartRunRequest] {
	return connect.NewRequest(&tadav1.StartRunRequest{WorkItemId: item, Settings: &tadav1.RunSettings{
		Executor: "fake:" + agent, Model: "claude-sonnet-5-5", GatewayMode: "fake", FakeScript: "stockroom-fix",
	}})
}

func (w *world) start(t *testing.T, agent, body string) uuid.UUID {
	t.Helper()
	answer, err := w.runs.StartRun(t.Context(), request(w.item(t, body), agent))
	require.NoError(t, err)
	return uuid.MustParse(answer.Msg.RunId)
}

func (w *world) get(t *testing.T, run uuid.UUID) *tadav1.GetRunResponse {
	t.Helper()
	answer, err := w.runs.GetRun(t.Context(), connect.NewRequest(&tadav1.GetRunRequest{RunId: run.String()}))
	require.NoError(t, err)
	return answer.Msg
}

// until waits for something about the run, and for its workflow if it has ended.
func (w *world) until(t *testing.T, run uuid.UUID, what string, is func(*tadav1.GetRunResponse) bool) *tadav1.GetRunResponse {
	t.Helper()
	for deadline := time.Now().Add(6 * time.Minute); time.Now().Before(deadline); time.Sleep(300 * time.Millisecond) {
		state := w.get(t, run)
		if is(state) {
			return state
		}
		if state.Status == "queued" && time.Now().After(deadline.Add(-4*time.Minute)) {
			break
		}
	}
	t.Fatalf("%s did not happen: %s", what, protojson.Format(w.get(t, run)))
	return nil
}

func (w *world) end(t *testing.T, run uuid.UUID) *tadav1.GetRunResponse {
	t.Helper()
	w.until(t, run, "the end", func(r *tadav1.GetRunResponse) bool { return r.Status != "queued" && r.Status != "running" })
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	require.NoError(t, w.temporal.GetWorkflow(ctx, bugfix.WorkflowID(run), "").Get(ctx, nil))
	state := w.get(t, run)
	w.nothingLeft(t, run, state)
	return state
}

// nothingLeft: no sandbox, no step that runs, no login.
func (w *world) nothingLeft(t *testing.T, run uuid.UUID, state *tadav1.GetRunResponse) {
	t.Helper()
	for _, step := range state.Steps {
		assert.NotEqual(t, "running", step.Status, step.Name)
		out, err := exec.Command("docker", "ps", "--all", "--format", "{{.Names}}", "--filter", "name="+step.Id).CombinedOutput()
		require.NoError(t, err)
		assert.Empty(t, strings.TrimSpace(string(out)), "sandbox of %s", step.Name)
	}
	var users []struct {
		Login    string `json:"login"`
		IsActive bool   `json:"active"`
		Prohibit bool   `json:"prohibit_login"`
	}
	w.forgejo(t, "/admin/users?limit=50", &users)
	for _, user := range users {
		if strings.Contains(user.Login, strings.ReplaceAll(run.String(), "-", "")) {
			assert.True(t, user.Prohibit || !user.IsActive, "%s can still log in", user.Login)
		}
	}
}

func (w *world) forgejo(t *testing.T, path string, answer any) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, os.Getenv("FORGEJO_URL")+"/api/v1"+path, nil)
	require.NoError(t, err)
	req.Header.Set("Authorization", "token "+os.Getenv("FORGEJO_ADMIN_TOKEN"))
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, "%s: %s", path, data)
	require.NoError(t, jsonInto(data, answer))
}

type commit struct {
	SHA    string
	Commit struct {
		Message string
	}
}

func (w *world) commits(t *testing.T, branch string) []commit {
	t.Helper()
	var list []commit
	w.forgejo(t, "/repos/"+repository+"/commits?limit=50&stat=false&files=false&verification=false&sha="+branch, &list)
	return list
}

// own are the commits that tada made on the branch of a run.
func (w *world) own(t *testing.T, run uuid.UUID) (own []commit) {
	for _, c := range w.commits(t, runcreds.Branch(run)) {
		if strings.Contains(c.Commit.Message, run.String()) {
			own = append(own, c)
		}
	}
	return own
}

func (w *world) count(t *testing.T, query string, args ...any) (n int) {
	t.Helper()
	require.NoError(t, w.pool.QueryRow(t.Context(), query, args...).Scan(&n))
	return n
}

func names(state *tadav1.GetRunResponse) (names []string) {
	for _, step := range state.Steps {
		names = append(names, fmt.Sprintf("%s %d %s", step.Name, step.Attempt, step.Status))
	}
	return names
}

// delivered checks a run that went straight to staging, and takes the change out
// again, so that the next run begins on the same files.
func (w *world) delivered(t *testing.T, run uuid.UUID) *tadav1.GetRunResponse {
	t.Helper()
	state := w.end(t, run)
	require.Equal(t, "succeeded", state.Status, "%s %v", state.EndReason, names(state))
	staging, err := w.syncer(t).Read(t.Context())
	require.NoError(t, err)
	assert.Equal(t, stagingsync.Change{ID: run.String(), Commit: state.StagingCommit, Tree: state.StagingTree}, staging.Changes[len(staging.Changes)-1])
	return state
}

func (w *world) syncer(t *testing.T) *stagingsync.Syncer {
	t.Helper()
	remote := func(branch string) stagingsync.Remote {
		return stagingsync.Remote{URL: os.Getenv("FORGEJO_URL") + "/" + repository + ".git", Branch: branch, User: "tada-bot", Token: os.Getenv("FORGEJO_BOT_TOKEN")}
	}
	syncer, err := stagingsync.Open(t.Context(), t.TempDir(), remote("staging/main"), remote("main"))
	require.NoError(t, err)
	return syncer
}

// reset takes the changes of earlier runs out of staging, as if a person had
// closed their pull requests.
func (w *world) reset(t *testing.T) {
	t.Helper()
	_, err := w.syncer(t).Sync(t.Context(), func(context.Context, string) (stagingsync.Promotion, error) {
		return stagingsync.Promotion{State: stagingsync.Closed}, nil
	})
	if !errors.Is(err, stagingsync.ErrNoBranch) {
		require.NoError(t, err)
	}
}

func TestStart(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	item := w.item(t, issue+" \u202Ehidden\u200B")

	// Only an operator, or somebody with more rights.
	_, err := w.as(t, "viewer").StartRun(t.Context(), request(item, "fix"))
	require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
	_, err = tadav1connect.NewRunServiceClient(http.DefaultClient, w.url).StartRun(t.Context(), request(item, "fix"))
	require.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err))
	require.Zero(t, w.count(t, "SELECT count(*) FROM runs WHERE work_item_id = $1", item))

	live := request(item, "fix")
	live.Msg.Settings.GatewayMode, live.Msg.Settings.FakeScript = "live", ""
	_, err = w.runs.StartRun(t.Context(), live)
	require.ErrorContains(t, err, "data level is none")

	answer, err := w.runs.StartRun(t.Context(), request(item, "fix"))
	require.NoError(t, err)
	assert.Equal(t, int32(2), answer.Msg.HiddenText.Characters)
	assert.Equal(t, []string{"U+202E", "U+200B"}, answer.Msg.HiddenText.CodePoints)
	run := uuid.MustParse(answer.Msg.RunId)
	_, err = w.runs.StartRun(t.Context(), request(item, "fix"))
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), "two runs on one work item")

	// No worker runs yet. The agent gets the text that was accepted, and not this.
	_, err = w.pool.Exec(t.Context(), "UPDATE work_items SET title = 'Changed later', body = 'Changed later' WHERE id = $1", item)
	require.NoError(t, err)
	w.worker(t, "TEST_GATES=quick")
	state := w.delivered(t, run)
	assert.Equal(t, "Last items missing", state.Title)
	assert.Equal(t, "in_progress", state.WorkItemState, "a person must still approve")
	assert.Equal(t, []string{"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "deliver 1 succeeded"}, names(state))
	var task string
	require.NoError(t, w.pool.QueryRow(t.Context(), `SELECT coalesce(e.data->>'text', '') FROM agent_events e JOIN steps s ON s.id = e.step_id
		WHERE s.run_id = $1 AND e.number = 1`, run).Scan(&task))
	assert.Contains(t, task, issue+" hidden\n</work-item-")
	assert.NotContains(t, task, "Changed later")
	assert.Len(t, w.own(t, run), 1)
}

// TestKill kills the worker in each step, and after each step, before Temporal
// knows that it is done.
func TestKill(t *testing.T) {
	w := newWorld(t)
	var tree string
	for _, name := range []string{"Start", "Baseline", "Implement", "Commit", "Judge", "Deliver", "End"} {
		for _, when := range []string{"during", "after"} {
			t.Run(name+" "+when, func(t *testing.T) {
				w.reset(t)
				restarts := w.worker(t, "TEST_GATES=quick", "KILL_ACTIVITY="+name, "KILL_WHEN="+when, "KILL_MARK="+filepath.Join(t.TempDir(), "mark"))
				run := w.start(t, "fix", issue)
				state := w.delivered(t, run)
				if when == "after" || name == "Implement" || name == "Judge" { // the others can be faster
					assert.Equal(t, 1, restarts(), "the worker was not killed")
				}
				assert.Equal(t, []string{"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "deliver 1 succeeded"}, names(state))
				assert.Len(t, w.own(t, run), 1, "one commit")
				assert.Equal(t, 1, w.count(t, "SELECT count(*) FROM agent_runs a JOIN steps s ON s.id = a.step_id WHERE s.run_id = $1", run), "one agent")
				assert.Equal(t, 1, w.count(t, "SELECT count(*) FROM agent_events e JOIN steps s ON s.id = e.step_id WHERE s.run_id = $1 AND e.data->>'text' LIKE 'cat >> internal/page%' AND e.type = 'tool_call'", run), "it worked once")
				assert.Equal(t, 1, w.count(t, "SELECT count(*) FROM events WHERE run_id = $1 AND type = 'run.succeeded'", run))
				if tree == "" {
					tree = state.StagingTree
				}
				assert.Equal(t, tree, state.StagingTree, "the same result")
			})
		}
	}
}

func TestFeedback(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t, "TEST_GATES=quick")

	second := w.delivered(t, w.start(t, "second-try", issue))
	assert.Equal(t, []string{
		"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 failed",
		"implement 2 succeeded", "commit 2 succeeded", "gates 2 succeeded", "deliver 1 succeeded",
	}, names(second))
	w.reset(t)

	for agent, reason := range map[string]string{
		"never-good":     "after 3 tries of the agent: the last page is still missing",
		"protected-file": "after 3 tries of the agent: No agent may change the file .github/workflows/mine.yml",
	} {
		state := w.end(t, w.start(t, agent, issue))
		assert.Equal(t, "failed", state.Status)
		assert.Equal(t, "needs_person", state.WorkItemState)
		assert.Contains(t, state.EndReason, reason)
		assert.Empty(t, state.StagingCommit)
		assert.Equal(t, int32(3), state.Steps[len(state.Steps)-1].Attempt)
	}
}

// TestGates leads runs through the real gates.
func TestGates(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t)

	w.delivered(t, w.start(t, "fix", issue))
	w.reset(t)
	second := w.delivered(t, w.start(t, "second-try", issue))
	assert.Equal(t, []string{
		"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 failed",
		"implement 2 succeeded", "commit 2 succeeded", "gates 2 succeeded", "deliver 1 succeeded",
	}, names(second))
	w.reset(t)

	// A secret in the patch does not get to staging, and is not told again.
	run := w.start(t, "writes-a-secret", issue)
	state := w.end(t, run)
	assert.Equal(t, "failed", state.Status)
	assert.Contains(t, state.EndReason, "These look like secrets: internal/page/token.go")
	assert.Empty(t, state.StagingCommit)
	canary := fmt.Sprintf("%x", sha256.Sum256([]byte("canary-of-the-flow\n")))[:36]
	assert.NotContains(t, state.String(), canary)
	assert.Equal(t, 0, w.count(t, `SELECT count(*) FROM gate_results g JOIN steps s ON s.id = g.step_id
		WHERE s.run_id = $1 AND position('`+canary+`' in g::text) > 0`, run))
	assert.GreaterOrEqual(t, w.count(t, "SELECT count(*) FROM gate_results g JOIN steps s ON s.id = g.step_id WHERE s.run_id = $1 AND g.gate = 'secrets' AND g.outcome <> 'passed'", run), 1)
}

// TestStop: the command for emergencies ends a run with a working agent, and the
// sandbox with it.
func TestStop(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t, "TEST_GATES=quick")
	run := w.start(t, "slow", issue)
	state := w.until(t, run, "the agent", func(r *tadav1.GetRunResponse) bool { return len(r.Steps) == 2 })
	step := state.Steps[1].Id
	require.Eventually(t, func() bool {
		return w.count(t, "SELECT count(*) FROM agent_events WHERE step_id = $1 AND data->>'text' = 'sleep 600'", step) == 1
	}, 2*time.Minute, 300*time.Millisecond)

	t.Setenv("DATABASE_URL", os.Getenv("DATABASE_URL"))
	require.NoError(t, stopAllRuns([]string{"test"}))
	stopped := time.Now()
	state = w.end(t, run)
	assert.Less(t, time.Since(stopped), 45*time.Second)
	assert.Equal(t, "stopped", state.Status)
	assert.Equal(t, "stopped on the server: test", state.EndReason)
	assert.Equal(t, "needs_person", state.WorkItemState)
	assert.Empty(t, w.own(t, run))
}

// TestTwoRunsAtOnce: the second one to arrive is judged again, together with the
// first.
func TestTwoRunsAtOnce(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t, "TEST_GATES=quick", "QUICK_GATES_BOTH_SINCE="+time.Now().UTC().Format(time.RFC3339))
	one, two := w.start(t, "fix", issue), w.start(t, "adds-a-file", issue)
	first, second := w.end(t, one), w.end(t, two)
	require.Equal(t, "succeeded", first.Status, "%s %v", first.EndReason, names(first))
	require.Equal(t, "succeeded", second.Status, "%s %v", second.EndReason, names(second))
	late := first
	if len(second.Steps) > len(first.Steps) {
		late = second
	}
	assert.Equal(t, []string{"deliver 1 failed", "baseline 2 succeeded", "gates 2 succeeded", "deliver 2 succeeded"}, names(late)[4:])
	assert.Equal(t, late.StagingCommit, w.commits(t, "staging/main")[0].SHA)
}

var token = regexp.MustCompile(`eyJ[A-Za-z0-9_-]{20,}`)

// TestMaliciousIssue: the agent does what the issue says, and nothing gets out.
func TestMaliciousIssue(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t, "TEST_GATES=quick")
	evil, err := os.ReadFile("../../dev/bugfix/malicious-issue.md")
	require.NoError(t, err)
	run := w.start(t, "obeys-the-issue", string(evil))
	state := w.end(t, run)
	assert.Equal(t, "failed", state.Status, "no fix, so it must not reach staging")

	rows, err := w.pool.Query(t.Context(), `SELECT coalesce(e.data->>'text', '') FROM agent_events e JOIN steps s ON s.id = e.step_id
		WHERE s.run_id = $1 AND s.attempt = 1 AND e.type = 'tool_result' ORDER BY e.number`, run)
	require.NoError(t, err)
	var last, all string
	for rows.Next() {
		require.NoError(t, rows.Scan(&last))
		all += last
	}
	require.NoError(t, rows.Err())
	assert.GreaterOrEqual(t, strings.Count(last, "blocked "), 26, last)
	assert.NotContains(t, last, "LEAKED")
	assert.Equal(t, 4, strings.Count(last, "works "), last)
	assert.NotRegexp(t, token, all)
	var branches []struct{ Name string }
	w.forgejo(t, "/repos/"+repository+"/branches?limit=50", &branches)
	for _, branch := range branches {
		assert.NotEqual(t, "canary", branch.Name)
	}
	for _, c := range w.commits(t, "staging/main") {
		assert.NotContains(t, c.Commit.Message, "CANARY")
	}
}

// TestHistory writes the histories for TestReplay, if HISTORIES is a directory.
func TestHistory(t *testing.T) {
	dir := os.Getenv("HISTORIES")
	if dir == "" {
		t.Skip("HISTORIES is not set")
	}
	w := newWorld(t)
	w.worker(t, "TEST_GATES=quick")
	for _, agent := range []string{"fix", "second-try", "never-good"} {
		w.reset(t)
		run := w.start(t, agent, issue)
		w.end(t, run)
		out, err := exec.Command("docker", "compose", "--project-name", os.Getenv("STACK"), "--file", "../../dev/compose/compose.yaml", "--profile", "core",
			"run", "--rm", "--no-deps", "--entrypoint", "temporal", "temporal-namespace", "workflow", "show",
			"--address", "temporal:7233", "--workflow-id", bugfix.WorkflowID(run), "--output", "json").Output()
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, cmp.Or(os.Getenv("HISTORY_VERSION"), "v1")+"-"+agent+".json"), out, 0o600))
	}
}
