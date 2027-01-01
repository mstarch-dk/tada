//go:build credentials

// The credentials of runs on a real Forgejo with the rules of dev/seed, a
// Postgres with the schema of tada, and the real model-gateway in the mode fake.
// Run them with `make credentials-test`, which starts throwaway ones.
package runcreds

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/modelgateway"
	"tada/internal/runtoken"
)

const (
	repository = "acme/go-stockroom"
	another    = "acme/node-invoicing"
	model      = "mistral-5-flash"
)

type bench struct {
	*Keeper
	t        *testing.T
	pool     *pgxpool.Pool
	fixtures *pgxpool.Pool // the administrator, who prepares what no service may do
	keys     string        // directory with private.pem and public.pem
	gateway  *httptest.Server
	owner    Forgejo // tada-admin, for what is not part of the Keeper
}

func newBench(t *testing.T) *bench {
	t.Helper()
	env := func(name string) string {
		require.NotEmpty(t, os.Getenv(name), "%s; run this with `make credentials-test`", name)
		return os.Getenv(name)
	}
	fixtures, err := pgxpool.New(t.Context(), env("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(fixtures.Close)
	pool, err := pgxpool.New(t.Context(), env("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	b := &bench{t: t, pool: pool, fixtures: fixtures, keys: t.TempDir(), owner: Forgejo{URL: env("FORGEJO_URL"), Token: env("FORGEJO_ADMIN_TOKEN")}}
	b.shell("openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out private.pem && openssl pkey -in private.pem -pubout > public.pem")
	b.Keeper = &Keeper{
		Queries:    db.New(pool),
		Pool:       pool,
		Admin:      Forgejo{URL: env("FORGEJO_URL"), Token: env("FORGEJO_RUN_ADMIN_TOKEN")},
		Bot:        Forgejo{URL: env("FORGEJO_URL"), Token: env("FORGEJO_BOT_TOKEN")},
		SigningKey: filepath.Join(b.keys, "private.pem"),
	}
	b.gateway = httptest.NewServer(&modelgateway.Gateway{
		Store: modelgateway.Postgres{Pool: pool}, RunTokens: filepath.Join(b.keys, "public.pem"),
		Modes: []string{runtoken.Fake}, Scripts: "../../dev/fakes/model",
	})
	t.Cleanup(b.gateway.Close)
	return b
}

// shell runs commands in the directory with the keys.
func (b *bench) shell(script string) {
	b.t.Helper()
	cmd := exec.Command("bash", "-euo", "pipefail", "-c", script)
	cmd.Dir = b.keys
	out, err := cmd.CombinedOutput()
	require.NoError(b.t, err, "%s", out)
}

func (b *bench) sql(statement string, args ...any) {
	b.t.Helper()
	_, err := b.fixtures.Exec(b.t.Context(), statement, args...)
	require.NoError(b.t, err, statement)
}

// start makes a run with one step, both running. Their rows have one id.
func (b *bench) start() runtoken.Claims {
	b.t.Helper()
	var base struct{ Commit struct{ ID string } }
	require.NoError(b.t, b.owner.call(b.t.Context(), nil, "GET", "/repos/"+repository+"/branches/main", nil, &base))
	id := uuid.New()
	b.sql("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $1::uuid::text, 'test')", id)
	b.sql("INSERT INTO repositories (staging_name, product_name) VALUES ($1, $1) ON CONFLICT DO NOTHING", repository)
	b.sql(`INSERT INTO work_items (id, repository_id, type, title, body, created_by)
		SELECT $1, id, 'bug_fix', 't', 'b', $1 FROM repositories WHERE staging_name = $2`, id, repository)
	b.sql(`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
		VALUES ($1, $1, 'running', 't', 'b', $2, 100000000, $1)`, id, base.Commit.ID)
	b.sql("INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')", id)
	return runtoken.Claims{RunID: id, StepID: id, Models: []string{model}, Mode: runtoken.Fake, Script: "stockroom-fix"}
}

// finish is what a workflow writes down before it ends the credentials.
func (b *bench) finish(run uuid.UUID, status string) {
	b.t.Helper()
	b.sql("UPDATE runs SET status = $2, ended_at = now() WHERE id = $1", run, status)
}

func (b *bench) issue(claims runtoken.Claims) Credentials {
	b.t.Helper()
	c, err := b.Issue(b.t.Context(), claims, time.Hour)
	require.NoError(b.t, err)
	return c
}

// api returns the status for the Forgejo token of a run.
func (b *bench) api(c Credentials, method, path string, body any) int {
	b.t.Helper()
	err := Forgejo{URL: b.Admin.URL, Token: c.ForgejoToken}.call(b.t.Context(), nil, method, path, body, nil)
	if refused, ok := errors.AsType[apiError](err); ok {
		return refused.status
	}
	require.NoError(b.t, err)
	return http.StatusOK
}

// ask returns the status that model-gateway gives to a token.
func (b *bench) ask(token string) int {
	b.t.Helper()
	req, err := http.NewRequestWithContext(b.t.Context(), "POST", b.gateway.URL+"/v1/messages",
		strings.NewReader(`{"model":"`+model+`","max_tokens":1,"messages":[{"role":"user","content":"a"}]}`))
	require.NoError(b.t, err)
	req.Header.Set("X-Api-Key", token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(b.t, err)
	_ = resp.Body.Close()
	return resp.StatusCode
}

// clone is a working copy with the login of a run.
type clone struct {
	dir string
	env []string
}

func (b *bench) clone(c Credentials) clone {
	b.t.Helper()
	w := clone{b.t.TempDir(), append(os.Environ(),
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_COUNT=3",
		"GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: Basic "+
			base64.StdEncoding.EncodeToString([]byte(c.ForgejoUser+":"+c.ForgejoToken)),
		"GIT_CONFIG_KEY_1=user.name", "GIT_CONFIG_VALUE_1=agent", "GIT_CONFIG_KEY_2=user.email", "GIT_CONFIG_VALUE_2=agent@example.com")}
	out, err := w.git("clone", "--quiet", "--branch", c.Branch, b.Admin.URL+"/"+repository+".git", ".")
	require.NoError(b.t, err, out)
	return w
}

func (w clone) git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = w.dir, w.env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// commit changes one file and returns the new commit.
func (w clone) commit(t *testing.T, file string, content []byte) string {
	t.Helper()
	path := filepath.Join(w.dir, file)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, content, 0o600))
	for _, args := range [][]string{{"add", "--force", "."}, {"commit", "--quiet", "--message", "test"}} {
		out, err := w.git(args...)
		require.NoError(t, err, out)
	}
	out, err := w.git("rev-parse", "HEAD")
	require.NoError(t, err, out)
	return out
}

func (b *bench) head(branch string) string {
	b.t.Helper()
	var answer struct{ Commit struct{ ID string } }
	require.NoError(b.t, b.owner.call(b.t.Context(), nil, "GET", "/repos/"+repository+"/branches/"+url.PathEscape(branch), nil, &answer))
	return answer.Commit.ID
}

// works and ended are the two states of the Forgejo user of a run.
func (b *bench) works(c Credentials, w clone) {
	b.t.Helper()
	require.Equal(b.t, 200, b.api(c, "GET", "/repos/"+repository, nil))
	w.commit(b.t, "allowed.txt", []byte(uuid.NewString()))
	out, err := w.git("push", "origin", "HEAD:refs/heads/"+c.Branch)
	require.NoError(b.t, err, out)
}

func (b *bench) ended(c Credentials, w clone) {
	b.t.Helper()
	require.Equal(b.t, 403, b.api(c, "GET", "/repos/"+repository, nil))
	before := b.head(c.Branch)
	w.commit(b.t, "late.txt", []byte(uuid.NewString()))
	for _, args := range [][]string{{"push", "origin", "HEAD:refs/heads/" + c.Branch}, {"fetch", "origin"}} {
		out, err := w.git(args...)
		require.Error(b.t, err, out)
	}
	require.Equal(b.t, before, b.head(c.Branch))
	u, ok := parseUser(c.ForgejoUser)
	require.True(b.t, ok)
	require.Equal(b.t, "blocked", b.state(u))
	err := b.owner.call(b.t.Context(), nil, "GET", collaborator(u, repository), nil, nil)
	require.True(b.t, isNotFound(err), "still has access to the repository: %v", err)
}

func (b *bench) state(u user) string {
	b.t.Helper()
	users, err := b.Admin.users(b.t.Context())
	require.NoError(b.t, err)
	for _, found := range users {
		if found.run == u.run && found.number == u.number {
			return map[bool]string{true: "blocked", false: "active"}[found.blocked]
		}
	}
	return "deleted"
}

// TestOneRunCannotReachAnother is criterion 1 of TASK-10. The part about
// artifacts is TestOneRunCannotReadAnother in internal/artifact.
func TestOneRunCannotReachAnother(t *testing.T) {
	b := newBench(t)
	runA, runB := b.start(), b.start()
	a, other := b.issue(runA), b.issue(runB)
	w := b.clone(a)
	b.works(a, w)
	b.works(other, b.clone(other))

	// On top of what the other run pushed, so that only the rule can refuse it.
	out, err := w.git("fetch", "origin")
	require.NoError(t, err, out)
	out, err = w.git("checkout", "--quiet", "--detach", "origin/"+other.Branch)
	require.NoError(t, err, out)
	w.commit(t, "ordinary.txt", []byte("a"))
	out, err = w.git("push", "origin", "HEAD:refs/heads/"+other.Branch)
	require.Error(t, err)
	require.Contains(t, out, "Not allowed to push to protected branch")
	out, err = w.git("checkout", "--quiet", a.Branch)
	require.NoError(t, err, out)

	w.commit(t, "ordinary.txt", []byte("a"))
	for ref, reason := range map[string]string{
		"refs/heads/main": "Not allowed to push to protected branch",
		"refs/heads/new":  "Not allowed to push to protected branch",
		"refs/tags/new":   "is protected",
	} {
		out, err := w.git("push", "origin", "HEAD:"+ref)
		require.Error(t, err, ref)
		require.Contains(t, out, reason, ref)
	}
	out, err = w.git("ls-remote", b.Admin.URL+"/"+another+".git")
	require.Error(t, err, out)

	// On its own branch, a protected file is refused.
	w.commit(t, ".github/workflows/ci.yml", []byte("a"))
	out, err = w.git("push", "origin", "HEAD:refs/heads/"+a.Branch)
	require.Error(t, err)
	require.Contains(t, out, "is protected from changing file")

	content := object{"message": "m", "content": "eA==", "branch": other.Branch}
	rule := "/repos/" + repository + "/branch_protections/" + url.PathEscape(other.Branch)
	for _, try := range []struct {
		method, path string
		body         any
	}{
		{"GET", "/repos/" + another, nil},
		{"POST", "/repos/" + repository + "/contents/x.txt", content},
		{"DELETE", rule, nil},
		{"PATCH", rule, object{"push_whitelist_usernames": []string{a.ForgejoUser}}},
		{"PUT", "/repos/" + repository + "/collaborators/tada-agent", object{"permission": "admin"}},
		{"GET", "/admin/users", nil},
		{"POST", "/users/" + a.ForgejoUser + "/tokens", object{"name": "more", "scopes": []string{"all"}}},
		{"POST", "/user/repos", object{"name": "own"}},
	} {
		require.GreaterOrEqual(t, b.api(a, try.method, try.path, try.body), 400, "%s %s", try.method, try.path)
	}

	// It can open a pull request, but not merge one.
	var pull struct{ Number int }
	require.Eventually(t, func() bool { // Forgejo knows a pushed branch a moment later
		return Forgejo{URL: b.Admin.URL, Token: a.ForgejoToken}.call(t.Context(), nil, "POST", "/repos/"+repository+"/pulls",
			object{"head": a.Branch, "base": "main", "title": "t"}, &pull) == nil
	}, 20*time.Second, 200*time.Millisecond)
	merge := "/repos/" + repository + "/pulls/" + strconv.Itoa(pull.Number) + "/merge"
	main := b.head("main")
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		err = Forgejo{URL: b.Admin.URL, Token: a.ForgejoToken}.call(t.Context(), nil, "POST", merge, object{"Do": "merge"}, nil)
		require.Error(t, err)
		// The same status also means that Forgejo still looks for conflicts.
		if !strings.Contains(err.Error(), "try again later") {
			break
		}
		require.True(t, time.Now().Before(deadline), "still no answer: %v", err)
	}
	t.Log("merge:", err)
	require.Contains(t, err.Error(), "not allowed to merge")
	require.Equal(t, main, b.head("main"))

	// A signed token names its run, and the other one's step does not fit.
	mixed := runA
	mixed.StepID = runB.StepID
	_, err = b.Issue(t.Context(), mixed, time.Hour)
	require.ErrorIs(t, err, ErrNotActive)
}

// TestReadOnly is TASK-21.36: an agent whose change nobody takes gets the code,
// and can push nothing, also not to the branch of its own run.
func TestReadOnly(t *testing.T) {
	b := newBench(t)
	claims := b.start()
	c, err := b.IssueReadOnly(t.Context(), claims, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 200, b.ask(c.ModelToken))
	w := b.clone(c)
	out, err := w.git("fetch", "--quiet", "origin", b.head("main"))
	require.NoError(t, err, out)
	require.Equal(t, 200, b.api(c, "GET", "/repos/"+repository, nil))

	var before, after []struct{ Name string }
	refs := "/repos/" + repository + "/git/refs"
	refused := func(w clone) {
		t.Helper()
		head, main := b.head(c.Branch), b.head("main")
		w.commit(t, "ordinary.txt", []byte(uuid.NewString()))
		// The last one opens a pull request, for which Forgejo asks a user only for
		// the right to read.
		for _, ref := range []string{"refs/heads/" + c.Branch, "refs/heads/main", "refs/heads/new", "refs/tags/new", "refs/for/main/topic"} {
			out, err := w.git("push", "origin", "HEAD:"+ref)
			require.Error(t, err, "%s: %s", ref, out)
			require.Contains(t, out, "403", ref)
		}
		require.Equal(t, head, b.head(c.Branch))
		require.Equal(t, main, b.head("main"))
	}
	require.NoError(t, b.owner.call(t.Context(), nil, "GET", refs, nil, &before))
	refused(w)
	for _, try := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/repos/" + repository + "/contents/x.txt", object{"message": "m", "content": "eA==", "branch": c.Branch}},
		{"POST", "/repos/" + repository + "/branches", object{"new_branch_name": "new", "old_ref_name": "main"}},
		{"POST", "/repos/" + repository + "/pulls", object{"head": c.Branch, "base": "main", "title": "t"}},
		{"POST", "/repos/" + repository + "/forks", object{}},
		{"GET", "/repos/" + another, nil},
	} {
		require.GreaterOrEqual(t, b.api(c, try.method, try.path, try.body), 400, "%s %s", try.method, try.path)
	}
	require.NoError(t, b.owner.call(t.Context(), nil, "GET", refs, nil, &after))
	require.Len(t, after, len(before), "a push or a call made a ref")

	// Not only the token is limited to reading, but also its user.
	u, ok := parseUser(c.ForgejoUser)
	require.True(t, ok)
	var right struct{ Permission string }
	require.NoError(t, b.owner.call(t.Context(), nil, "GET", collaborator(u, repository)+"/permission", nil, &right))
	require.Equal(t, "read", right.Permission)

	// It ends as any other.
	b.finish(claims.RunID, "succeeded")
	require.NoError(t, b.Sweep(t.Context()))
	b.ended(c, w)
}

// TestSignedTokens is criterion 2.
func TestSignedTokens(t *testing.T) {
	b := newBench(t)
	claims := b.start()
	c := b.issue(claims)
	require.Equal(t, 200, b.ask(c.ModelToken))

	// Only an agent with tools has a token for them, and only that token names them.
	require.Empty(t, c.ToolToken)
	withTools := claims
	withTools.Tools = []string{"fixture/echo"}
	c, err := b.Renew(t.Context(), withTools, time.Hour)
	require.NoError(t, err)
	require.Equal(t, 200, b.ask(c.ModelToken))
	require.Equal(t, 401, b.ask(c.ToolToken), "a token for tools must not open the models")
	tools, err := runtoken.Verify(filepath.Join(b.keys, "public.pem"), runtoken.MCPGateway, c.ToolToken)
	require.NoError(t, err)
	require.Equal(t, runtoken.Claims{RunID: claims.RunID, StepID: claims.StepID, Tools: withTools.Tools, RegisteredClaims: tools.RegisteredClaims}, tools)
	models, err := runtoken.Verify(filepath.Join(b.keys, "public.pem"), runtoken.ModelGateway, c.ModelToken)
	require.NoError(t, err)
	require.Empty(t, models.Tools)

	key, err := runtoken.ReadSigningKey(b.SigningKey)
	require.NoError(t, err)
	elsewhere, err := runtoken.Sign(key, "another-service", time.Hour, claims)
	require.NoError(t, err)
	require.Equal(t, 401, b.ask(elsewhere))
	short, err := b.Renew(t.Context(), claims, 2*time.Second)
	require.NoError(t, err)
	require.Equal(t, 200, b.ask(short.ModelToken))
	time.Sleep(2500 * time.Millisecond)
	require.Equal(t, 401, b.ask(short.ModelToken))
	_, err = b.Renew(t.Context(), claims, runtoken.MaxLifetime+time.Second)
	require.Error(t, err)

	// At once, and not only after 10 seconds. Nobody has called End.
	b.finish(claims.RunID, "succeeded")
	require.Equal(t, 403, b.ask(c.ModelToken))
	_, err = b.Renew(t.Context(), claims, time.Hour)
	require.ErrorIs(t, err, ErrNotActive)
	_, err = b.Issue(t.Context(), claims, time.Hour)
	require.ErrorIs(t, err, ErrNotActive)
}

// TestEnd is criterion 3 for a normal end and for a failure where nobody calls End.
func TestEnd(t *testing.T) {
	b := newBench(t)
	done, failed, going := b.start(), b.start(), b.start()
	c, left, active := b.issue(done), b.issue(failed), b.issue(going)
	w, leftClone, activeClone := b.clone(c), b.clone(left), b.clone(active)
	b.works(c, w)
	b.works(left, leftClone)

	b.finish(done.RunID, "succeeded")
	require.NoError(t, b.End(t.Context(), done.RunID))
	b.ended(c, w)
	require.NoError(t, b.End(t.Context(), done.RunID), "a second time")
	require.NoError(t, b.End(t.Context(), uuid.New()), "a run without a user")

	b.finish(failed.RunID, "failed")
	require.NoError(t, b.Sweep(t.Context()))
	b.ended(left, leftClone)
	b.works(active, activeClone)
}

// TestKilledWorker is criterion 3 for a worker that is killed. The worker is
// this test binary, see TestMain.
func TestKilledWorker(t *testing.T) {
	b := newBench(t)
	claims := b.start()
	encoded, err := json.Marshal(claims)
	require.NoError(t, err)
	worker := exec.Command(os.Args[0])
	worker.Env = append(os.Environ(), "TADA_TEST_WORKER="+string(encoded), "TADA_TEST_KEY="+b.SigningKey)
	worker.Stderr = os.Stderr
	out, err := worker.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, worker.Start())
	defer func() { _ = worker.Process.Kill() }()
	// It answers once it has the credentials, and then works on for ever.
	var c Credentials
	var fields [3]string
	require.NoError(t, json.NewDecoder(out).Decode(&fields))
	c.ForgejoUser, c.ForgejoToken, c.Branch = fields[0], fields[1], fields[2]
	w := b.clone(c)
	b.works(c, w)
	require.NoError(t, worker.Process.Kill())
	_ = worker.Wait()
	b.works(c, w) // a killed process ends nothing by itself

	// Temporal notices the loss, and another worker writes down the failure.
	// The user is ended by the clean-up, which starts with the worker.
	b.finish(claims.RunID, "failed")
	ctx, stop := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() { b.Run(ctx); close(stopped) }()
	defer func() { stop(); <-stopped }()
	u, _ := parseUser(c.ForgejoUser)
	require.Eventually(t, func() bool { return b.state(u) == "blocked" }, SweepInterval, 200*time.Millisecond)
	b.ended(c, w)
}

func TestMain(m *testing.M) {
	encoded := os.Getenv("TADA_TEST_WORKER")
	if encoded == "" {
		os.Exit(m.Run())
	}
	fail := func(err error) {
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	pool, err := pgxpool.New(context.Background(), os.Getenv("DATABASE_URL"))
	fail(err)
	k := Keeper{
		Queries: db.New(pool), Pool: pool, SigningKey: os.Getenv("TADA_TEST_KEY"),
		Admin: Forgejo{URL: os.Getenv("FORGEJO_URL"), Token: os.Getenv("FORGEJO_RUN_ADMIN_TOKEN")},
		Bot:   Forgejo{URL: os.Getenv("FORGEJO_URL"), Token: os.Getenv("FORGEJO_BOT_TOKEN")},
	}
	if encoded == deleter {
		// It says when the rule for all branches is away, and dies there.
		k.window = func() {
			fmt.Println("window")
			time.Sleep(time.Hour)
		}
		fail(k.DeleteBranches(context.Background()))
		os.Exit(1)
	}
	var claims runtoken.Claims
	fail(json.Unmarshal([]byte(encoded), &claims))
	c, err := k.Issue(context.Background(), claims, time.Hour)
	fail(err)
	fail(json.NewEncoder(os.Stdout).Encode([]string{c.ForgejoUser, c.ForgejoToken, c.Branch}))
	time.Sleep(time.Hour)
}

// TestPushUnderWay is criterion 4: a push that has begun does not arrive after
// the end. Blocking alone would let it through.
func TestPushUnderWay(t *testing.T) {
	b := newBench(t)
	for _, test := range []struct {
		name    string
		during  func(user, uuid.UUID) error
		arrives bool
	}{
		{"nothing happens", func(user, uuid.UUID) error { return nil }, true},
		{"only blocked", func(u user, _ uuid.UUID) error {
			return b.Admin.call(t.Context(), nil, "PATCH", "/admin/users/"+u.name(), object{"prohibit_login": true}, nil)
		}, true},
		{"ended", func(_ user, run uuid.UUID) error { return b.End(t.Context(), run) }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			claims := b.start()
			c := b.issue(claims)
			w := b.clone(c)
			before := b.head(c.Branch)
			content := make([]byte, 2<<20)
			for i := range content {
				content[i] = byte(i * i >> 7)
			}
			after := w.commit(t, "large.bin", content)
			u, _ := parseUser(c.ForgejoUser)
			b.slowPush(t, c, w, before, after, func() { require.NoError(t, test.during(u, claims.RunID)) })
			if test.arrives {
				require.Equal(t, after, b.head(c.Branch))
			} else {
				require.Equal(t, before, b.head(c.Branch))
			}
		})
	}
}

// slowPush sends half of a push, calls during, and sends the rest.
func (b *bench) slowPush(t *testing.T, c Credentials, w clone, before, after string, during func()) {
	t.Helper()
	pack := exec.Command("git", "pack-objects", "--quiet", "--stdout", "--revs")
	pack.Dir, pack.Env = w.dir, w.env
	pack.Stdin = strings.NewReader(after + "\n^" + before + "\n")
	objects, err := pack.Output()
	require.NoError(t, err)
	command := before + " " + after + " refs/heads/" + c.Branch + "\x00report-status"
	body := append([]byte(fmt.Sprintf("%04x%s0000", len(command)+4, command)), objects...)

	reader, writer := io.Pipe()
	req, err := http.NewRequestWithContext(t.Context(), "POST", b.Admin.URL+"/"+repository+".git/git-receive-pack", reader)
	require.NoError(t, err)
	req.SetBasicAuth(c.ForgejoUser, c.ForgejoToken)
	req.Header.Set("Content-Type", "application/x-git-receive-pack-request")
	answered := make(chan error, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			_, err = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		answered <- err
	}()
	_, err = io.Copy(writer, bytes.NewReader(body[:len(body)/2]))
	require.NoError(t, err)
	time.Sleep(time.Second) // until Forgejo has started git
	during()
	_, _ = io.Copy(writer, bytes.NewReader(body[len(body)/2:])) // Forgejo may have hung up
	_ = writer.Close()
	require.NoError(t, <-answered)
}

// TestChangeOfTheKey is criterion 6, with the commands of the runbook.
func TestChangeOfTheKey(t *testing.T) {
	document, err := os.ReadFile("../../docs/runbooks/change-run-token-key.md")
	require.NoError(t, err)
	commands := map[string]string{}
	for _, found := range regexp.MustCompile("(?s)<!-- commands: ([a-z-]+) -->\n```bash\n(.*?)```").FindAllStringSubmatch(string(document), -1) {
		commands[found[1]] = found[2]
	}
	require.Len(t, commands, 3)

	b := newBench(t)
	claims := b.start()
	renew := func() string {
		t.Helper()
		c, err := b.Renew(t.Context(), claims, time.Hour)
		require.NoError(t, err)
		return c.ModelToken
	}
	old := b.issue(claims).ModelToken
	require.Equal(t, 200, b.ask(old))
	b.shell(commands["add"])
	require.Equal(t, 200, b.ask(old))
	require.Equal(t, 200, b.ask(renew()))
	b.shell(commands["switch"])
	require.Equal(t, 200, b.ask(old))
	renewed := renew()
	require.Equal(t, 200, b.ask(renewed))
	b.shell(commands["forget"])
	require.Equal(t, 401, b.ask(old), "the old key still counts, or the new one was not used")
	require.Equal(t, 200, b.ask(renewed))
}

// TestHundredUsers is criterion 7.
func TestHundredUsers(t *testing.T) {
	b := newBench(t)
	start := time.Now()
	var all []Credentials
	for range 100 {
		claims := b.start()
		c := b.issue(claims)
		b.finish(claims.RunID, "succeeded")
		require.NoError(t, b.End(t.Context(), claims.RunID))
		require.Equal(t, 403, b.api(c, "GET", "/repos/"+repository, nil))
		all = append(all, c)
	}
	t.Logf("100 users made and blocked in %s", time.Since(start).Round(time.Second))

	// Those whose run is still there stay. One of the others has a fork.
	forker := b.start()
	c := b.issue(forker)
	require.Equal(t, 200, b.api(c, "POST", "/repos/"+repository+"/forks", object{"name": "fork"}))
	b.finish(forker.RunID, "failed")
	all = append(all, c)
	for _, c := range all[1:] {
		u, _ := parseUser(c.ForgejoUser)
		for _, statement := range []string{
			"DELETE FROM model_calls WHERE step_id = $1", "DELETE FROM steps WHERE id = $1", "DELETE FROM runs WHERE id = $1", // the work item stays
		} {
			b.sql(statement, u.run)
		}
	}
	require.NoError(t, b.Sweep(t.Context())) // blocks the last one, which was active
	last, _ := parseUser(c.ForgejoUser)
	require.Equal(t, "blocked", b.state(last))
	require.NoError(t, b.Sweep(t.Context()))
	for i, c := range all {
		u, _ := parseUser(c.ForgejoUser)
		require.Equal(t, map[bool]string{true: "blocked", false: "deleted"}[i == 0], b.state(u))
	}
}

// TestWaitForAPerson is criterion 8.
func TestWaitForAPerson(t *testing.T) {
	b := newBench(t)
	claims := b.start()
	first := b.issue(claims)
	w := b.clone(first)
	b.works(first, w)

	b.sql("UPDATE steps SET status = 'stopped', ended_at = now() WHERE id = $1", claims.StepID)
	b.sql("UPDATE runs SET status = 'waiting' WHERE id = $1", claims.RunID)
	require.NoError(t, b.End(t.Context(), claims.RunID))
	b.ended(first, w)
	require.Equal(t, 403, b.ask(first.ModelToken))

	b.sql("UPDATE runs SET status = 'running' WHERE id = $1", claims.RunID)
	next := claims
	next.StepID = uuid.New()
	b.sql("INSERT INTO steps (id, run_id, name, attempt) VALUES ($1, $2, 'implement', 2)", next.StepID, next.RunID)
	second := b.issue(next)
	require.NotEqual(t, first.ForgejoUser, second.ForgejoUser)
	require.Equal(t, first.Branch, second.Branch)
	again := b.clone(second)
	_, err := os.Stat(filepath.Join(again.dir, "allowed.txt"))
	require.NoError(t, err, "the work of the first part is gone")
	b.works(second, again)
	require.Equal(t, 200, b.ask(second.ModelToken))
	b.ended(first, w)
	require.Equal(t, 403, b.ask(first.ModelToken))

	// A crash after Issue: the next call gives working credentials and ends the
	// others, also when only the clean-up gets to it.
	u, _ := parseUser(second.ForgejoUser)
	third := b.issue(next)
	require.Equal(t, "blocked", b.state(u))
	require.NoError(t, b.Admin.call(t.Context(), nil, "PATCH", "/admin/users/"+u.name(), object{"prohibit_login": false}, nil))
	require.NoError(t, b.Sweep(t.Context()))
	b.ended(second, again)
	b.works(third, b.clone(third))
}
