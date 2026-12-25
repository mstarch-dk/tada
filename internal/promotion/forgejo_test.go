//go:build promotion

// The way from staging to the product, on two real Forgejos with the branch
// rules of dev/seed, a Postgres and a MinIO. Run them with `make
// promotion-test`, which starts throwaway ones.
//
// The runs here are written into the throwaway database as runs with a real
// model. No setting of the services does that: a run of the fake model is
// refused everywhere, also here.
package promotion

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/gates"
	"tada/internal/gates/rule"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
	"tada/internal/stagingsync"
)

const (
	org    = "acme"
	admin  = "tada-admin" // stands for a person
	bot    = "tada-bot"
	bucket = "artifacts"
)

type object = map[string]any

func env(t *testing.T, name string) string {
	t.Helper()
	value := os.Getenv(name)
	require.NotEmpty(t, value, "%s is not set: run this with `make promotion-test`", name)
	return value
}

func storage(t *testing.T, service string) *s3.Client {
	return s3.New(s3.Options{
		BaseEndpoint: aws.String(env(t, "S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(service, service+"-minio", ""),
	})
}

// host is the API of one Forgejo for one user.
type host struct{ url, user, token string }

func (h host) call(ctx context.Context, method, path string, body, answer any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, method, h.url+"/api/v1"+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "token "+h.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	text, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s %s: %d: %s", method, path, resp.StatusCode, text)
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(text, answer)
}

func (h host) must(t *testing.T, method, path string, body, answer any) {
	t.Helper()
	require.NoError(t, h.call(t.Context(), method, path, body, answer))
}

func (h host) git(name string) string {
	return strings.Replace(h.url, "://", "://"+h.user+":"+h.token+"@", 1) + "/" + org + "/" + name + ".git"
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := tryGit(dir, args...)
	require.NoError(t, err, "git %v: %s", args, out)
	return out
}

func tryGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=x", "GIT_AUTHOR_EMAIL=x@example.com", "GIT_COMMITTER_NAME=x", "GIT_COMMITTER_EMAIL=x@example.com",
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// lines are far enough apart to be changed without a conflict.
const lines = "one\n2\n3\n4\n5\n6\nseven\n8\n9\n10\n11\n12\nthirteen\n"

type files map[string]string

var repositories atomic.Int64

// world is a repository in staging and on the product, with the two services.
type world struct {
	name, path   string
	id           uuid.UUID
	dir          string // clone of a person
	staging      host   // tada-bot
	person       host   // at the product
	productBot   host
	syncer       *stagingsync.Syncer
	fixtures     *pgxpool.Pool // with all rights
	keeper       *Keeper
	api          string
	approver     tadav1connect.ChangeServiceClient
	startedBy    uuid.UUID
	personBranch int
	criteria     *Criteria // of the next change
}

func newWorld(t *testing.T) *world {
	ctx := t.Context()
	name := fmt.Sprintf("promotion-%d", repositories.Add(1))
	w := &world{
		name: name, path: "/repos/" + org + "/" + name, id: uuid.New(), dir: t.TempDir(),
		staging:    host{env(t, "FORGEJO_URL"), bot, env(t, "FORGEJO_BOT_TOKEN")},
		person:     host{env(t, "GITHUB_STANDIN_URL"), admin, env(t, "GITHUB_STANDIN_ADMIN_TOKEN")},
		productBot: host{env(t, "GITHUB_STANDIN_URL"), bot, env(t, "GITHUB_STANDIN_BOT_TOKEN")},
	}
	stagingAdmin := host{w.staging.url, admin, env(t, "FORGEJO_ADMIN_TOKEN")}
	git(t, w.dir, "init", "--quiet", "--initial-branch=main")
	git(t, w.dir, "remote", "add", "origin", w.person.git(name))
	w.write(t, "first", files{"prices.txt": lines, "notes.txt": "first\n"})
	for _, h := range []host{w.person, stagingAdmin} {
		h.must(t, "POST", "/orgs/"+org+"/repos", object{"name": name, "private": true, "default_branch": "main"}, nil)
		if h == w.person {
			git(t, w.dir, "push", "--quiet", "origin", "main")
		}
		var rules []object
		h.must(t, "GET", "/repos/"+org+"/go-stockroom/branch_protections", nil, &rules)
		require.NotEmpty(t, rules)
		for _, rule := range rules {
			h.must(t, "POST", w.path+"/branch_protections", rule, nil)
		}
	}

	pool := func(variable string) *pgxpool.Pool {
		p, err := pgxpool.New(ctx, env(t, variable))
		require.NoError(t, err)
		t.Cleanup(p.Close)
		return p
	}
	w.fixtures = pool("ADMIN_DATABASE_URL")
	services := pool("DATABASE_URL")
	w.keeper = &Keeper{
		Pool: services, Forgejo: w.staging.url, Token: w.staging.token, Dir: t.TempDir(),
		GitHub: GitHub{API: w.productBot.url + "/api/v1", Git: w.productBot.url, Tokens: Fixed(w.productBot.token)},
	}
	w.exec(t, `INSERT INTO repositories (id, staging_name, product_name, data_level, data_level_set_by, data_level_set_at, data_level_reason)
		VALUES ($1, $2, $2, 'eu', 'test', now(), 'test')`, w.id, org+"/"+name)

	w.serve(t, services)
	w.approver = w.as(t, "approver")
	require.NoError(t, w.fixtures.QueryRow(ctx, `INSERT INTO people (issuer, subject, login) VALUES ('test', $1, 'starter') RETURNING id`, name).Scan(&w.startedBy))

	var err error
	w.syncer, err = stagingsync.Open(ctx, filepath.Join(t.TempDir(), "clone"),
		stagingsync.Remote{URL: w.staging.url + "/" + org + "/" + name + ".git", Branch: stagingBranch, User: bot, Token: w.staging.token},
		stagingsync.Remote{URL: w.productBot.url + "/" + org + "/" + name + ".git", Branch: "main", User: bot, Token: w.productBot.token})
	require.NoError(t, err)
	w.round(t) // makes the staging branch
	return w
}

// serve is what cmd/api does, with the development login.
func (w *world) serve(t *testing.T, pool *pgxpool.Pool) {
	login, err := auth.NewMethod(func(name string) string { return map[string]string{"AUTH": "dev", "ENVIRONMENT": "dev"}[name] })
	require.NoError(t, err)
	sessions := &auth.Sessions{Pool: pool, Issuer: login.Issuer()}
	options := connect.WithInterceptors(sessions.Check())
	mux := http.NewServeMux()
	mux.Handle(login.Handler(sessions, options))
	mux.Handle(tadav1connect.NewChangeServiceHandler(API{Pool: pool, Objects: Objects{Client: storage(t, "api"), Bucket: bucket}}, options))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	w.api = server.URL
}

// as returns a client for the person with a role.
func (w *world) as(t *testing.T, role string) tadav1connect.ChangeServiceClient {
	answer, err := tadav1connect.NewDevLoginServiceClient(http.DefaultClient, w.api).DevLogin(t.Context(), connect.NewRequest(&tadav1.DevLoginRequest{User: role}))
	require.NoError(t, err)
	return tadav1connect.NewChangeServiceClient(http.DefaultClient, w.api, connect.WithInterceptors(connect.UnaryInterceptorFunc(
		func(next connect.UnaryFunc) connect.UnaryFunc {
			return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
				req.Header().Set("Authorization", "Bearer "+answer.Msg.SessionToken)
				return next(ctx, req)
			}
		})))
}

func (w *world) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := w.fixtures.Exec(t.Context(), sql, args...)
	require.NoError(t, err)
}

func (w *world) text(t *testing.T, sql string, args ...any) string {
	t.Helper()
	var value string
	require.NoError(t, w.fixtures.QueryRow(t.Context(), sql, args...).Scan(&value))
	return value
}

func (w *world) write(t *testing.T, message string, change files) string {
	t.Helper()
	for name, content := range change {
		require.NoError(t, os.WriteFile(filepath.Join(w.dir, name), []byte(content), 0o600))
	}
	git(t, w.dir, "add", "--all")
	git(t, w.dir, "commit", "--quiet", "--message", message)
	return git(t, w.dir, "rev-parse", "HEAD")
}

type change struct {
	run uuid.UUID
	stagingsync.Change
}

// origin says who did the work of a run.
type origin struct{ mode, provider, executor string }

var realModel = origin{"live", "mistral", "codex"}

// deliver brings a change to staging and writes the rows that a finished run
// leaves behind.
func (w *world) deliver(t *testing.T, from origin, content files) change {
	t.Helper()
	ctx, run := t.Context(), uuid.New()
	now, err := w.syncer.Read(ctx)
	require.NoError(t, err)
	git(t, w.dir, "fetch", "--quiet", w.staging.git(w.name), stagingBranch)
	git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
	git(t, w.dir, "push", "--quiet", w.staging.git(w.name), w.write(t, "work of an agent", content)+":refs/heads/run/"+run.String())
	added, conflicts, err := w.syncer.Add(ctx, run.String(), "run/"+run.String(), now.Tip)
	require.NoError(t, err)
	require.Empty(t, conflicts)

	code, checked := uuid.New(), uuid.New()
	w.exec(t, `INSERT INTO work_items (id, repository_id, type, state, title, body, created_by, source_url)
		VALUES ($1, $2, 'bug_fix', 'in_progress', 'A wrong total', 'b', $3, 'https://github.com/acme/x/issues/1')`, run, w.id, w.startedBy)
	w.exec(t, `INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by, ended_at, staging_commit, staging_tree)
		VALUES ($1, $1, 'succeeded', 'A wrong total', 'b', $2, 1000000, $3, now(), $4, $5)`, run, now.Tip, w.startedBy, added.Commit, added.Tree)
	w.exec(t, `INSERT INTO steps (id, run_id, name, status, ended_at) VALUES ($1, $3, 'code', 'succeeded', now()), ($2, $3, 'gates', 'succeeded', now())`, code, checked, run)
	if from != (origin{}) {
		w.exec(t, `INSERT INTO run_manifests (step_id, tada_version, executor, executor_version, model, gateway_mode, data_level, image_digest, environment_sha256, prompt_sha256)
			VALUES ($1, 'v', $2, 'v', 'm', $3, 'eu', 'd', repeat('a', 64), repeat('a', 64))`, code, from.executor, from.mode)
		w.exec(t, `INSERT INTO model_calls (step_id, provider, endpoint, model, status, ended_at, cost_microeuro) VALUES ($1, $2, 'e', 'm', 'succeeded', now(), 250000)`, code, from.provider)
	}
	evidence, err := Describe(ctx, w.syncer.Clone(), added.Commit, "The total is right.\nBefore: 3\nAfter: 4")
	require.NoError(t, err)
	evidence.Note = &backlog.ClosingNote{Step: code, Done: "Rounds once", Decided: "Late, for the cents", NotChecked: "Other currencies"}
	w.exec(t, `INSERT INTO run_notes (step_id, run_id, item_id, done, decided, not_checked) VALUES ($1, $2, $2, 'Rounds once', 'Late, for the cents', 'Other currencies')`, code, run)
	evidence.Criteria = w.criteria
	require.NoError(t, evidence.Store(ctx, db.New(w.fixtures), storage(t, "orchestrator-worker"), bucket, run, checked))
	for _, gate := range gates.All {
		w.exec(t, `INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary, not_checked, evidence_artifact_id)
			SELECT $1, $2, $3, 'passed', 'ok', '{"the speed"}', id FROM artifacts WHERE step_id = $1`, checked, string(gate), added.Tree)
	}
	return change{run, added}
}

// noteForAgents is what other agents could read of the closing note of a change.
func (w *world) noteForAgents(t *testing.T, c change) string {
	t.Helper()
	return w.text(t, `SELECT final_summary FROM agent_items WHERE id = $1`, c.run)
}

func (w *world) approve(t *testing.T, c change) {
	t.Helper()
	_, err := w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: c.Tree}))
	require.NoError(t, err)
}

func (w *world) round(t *testing.T) {
	t.Helper()
	require.NoError(t, w.tryRound(t))
}

// tryRound does what the service does each minute, for this repository only.
func (w *world) tryRound(t *testing.T) error {
	return w.keeper.repository(t.Context(), db.ListRepositoriesRow{ID: pgUUID(w.id), StagingName: org + "/" + w.name, ProductName: org + "/" + w.name})
}

// commit puts a change of a person on the product, through a pull request.
func (w *world) commit(t *testing.T, content files) {
	t.Helper()
	w.personBranch++
	branch := fmt.Sprintf("person/%d", w.personBranch)
	git(t, w.dir, "fetch", "--quiet", "origin", "main")
	git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
	w.write(t, "a person's commit", content)
	git(t, w.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+branch)
	var pull Pull
	require.Eventually(t, func() bool {
		return w.productBot.call(t.Context(), "POST", w.path+"/pulls", object{"head": branch, "base": "main", "title": branch}, &pull) == nil
	}, 20*time.Second, 200*time.Millisecond)
	w.merge(t, pull.Number)
	git(t, w.dir, "push", "--quiet", "origin", ":refs/heads/"+branch)
}

func (w *world) merge(t *testing.T, number int32) {
	t.Helper()
	path := fmt.Sprintf("%s/pulls/%d", w.path, number)
	w.person.must(t, "POST", path+"/reviews", object{"event": "APPROVED", "body": "ok"}, nil)
	require.Eventually(t, func() bool {
		return w.person.call(t.Context(), "POST", path+"/merge", object{"Do": "squash"}, nil) == nil
	}, 20*time.Second, 200*time.Millisecond)
}

// number of the item of a change.
func (w *world) itemNumber(t *testing.T, c change) string {
	t.Helper()
	return w.text(t, `SELECT number FROM work_items WHERE id = $1`, c.run)
}

func (w *world) branch(t *testing.T, c change) string {
	t.Helper()
	return Branch(c.run, w.itemNumber(t, c))
}

// branches of tada on the product.
func (w *world) branches(t *testing.T) string {
	t.Helper()
	return git(t, w.dir, "ls-remote", w.productBot.git(w.name), "refs/heads/tada/*")
}

// pulls are all pull requests but those of commit. A pull request whose branch
// is gone has another name for it, so the title decides.
func (w *world) pulls(t *testing.T) []Pull {
	t.Helper()
	var all []struct {
		Pull
		Title string `json:"title"`
	}
	w.productBot.must(t, "GET", w.path+"/pulls?state=all", nil, &all)
	var others []Pull
	for _, pull := range all {
		if !strings.HasPrefix(pull.Title, "person/") {
			others = append(others, pull.Pull)
		}
	}
	return others
}

// states of the run's promotion and its work item.
func (w *world) states(t *testing.T, c change) (promotion, item string) {
	t.Helper()
	return w.text(t, `SELECT coalesce((SELECT status FROM promotions WHERE run_id = $1 ORDER BY created_at DESC LIMIT 1), '')`, c.run),
		w.text(t, `SELECT state FROM work_items WHERE id = $1`, c.run)
}

func (w *world) requireStates(t *testing.T, c change, promotion, item string) {
	t.Helper()
	gotPromotion, gotItem := w.states(t, c)
	require.Equal(t, []string{promotion, item}, []string{gotPromotion, gotItem})
}

func (w *world) events(t *testing.T, c change) string {
	t.Helper()
	return w.text(t, `SELECT coalesce(string_agg(type, ' ' ORDER BY id), '') FROM events WHERE run_id = $1`, c.run)
}

func (w *world) waiting(t *testing.T) []string {
	t.Helper()
	now, err := w.syncer.Read(t.Context())
	require.NoError(t, err)
	ids := []string{}
	for _, c := range now.Changes {
		ids = append(ids, c.ID)
	}
	return ids
}

// TestReviewThatDidNotPass: nobody can approve a change without knowing that its
// reviewer found a fault, or that none has looked.
func TestReviewThatDidNotPass(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
	for review, problem := range map[string]string{"none": "No reviewer has looked", "blocked": "findings that block", "passed": ""} {
		w.exec(t, "UPDATE runs SET review = $2 WHERE id = $1", c.run, review)
		seen, err := w.approver.GetChange(t.Context(), connect.NewRequest(&tadav1.GetChangeRequest{RunId: c.run.String()}))
		require.NoError(t, err)
		if problem == "" {
			require.Empty(t, seen.Msg.Problems)
			continue
		}
		require.Len(t, seen.Msg.Problems, 1)
		require.Contains(t, seen.Msg.Problems[0], problem)
		_, err = w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: c.Tree}))
		require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	}
}

// TestPromotion is the whole way, with every decision that a person makes.
func TestPromotion(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
	w.round(t)
	require.Empty(t, w.branches(t), "nothing on the product before the approval")

	shown, err := w.approver.GetChange(t.Context(), connect.NewRequest(&tadav1.GetChangeRequest{RunId: c.run.String()}))
	require.NoError(t, err)
	seen := shown.Msg
	require.Empty(t, seen.Problems)
	require.Equal(t, c.Tree, seen.Tree)
	require.Contains(t, seen.Diff, "-one\n+ONE")
	require.Len(t, seen.Files, 1)
	require.EqualValues(t, 250000, seen.CostMicroeuro)
	require.Len(t, seen.Gates, len(gates.All))
	require.Equal(t, []string{"the speed"}, seen.Gates[0].NotChecked)
	require.Contains(t, seen.Explanation, "Before: 3\nAfter: 4")
	require.Equal(t, []string{"Rounds once", "Late, for the cents", "Other currencies"}, []string{seen.ClosingNote.Done, seen.ClosingNote.Decided, seen.ClosingNote.NotChecked})
	require.Empty(t, w.noteForAgents(t, c), "nobody has approved it")
	// Changed behind the back of the approver, who sees the text from above.
	w.exec(t, `UPDATE run_notes SET done = 'evil' WHERE run_id = $1`, c.run)
	require.Nil(t, seen.Decision)

	approve := func(who tadav1connect.ChangeServiceClient, tree string) error {
		_, err := who.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: tree}))
		return err
	}
	for _, role := range []string{"viewer", "operator"} {
		require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(approve(w.as(t, role), c.Tree)), role)
		_, err := w.as(t, role).RejectChange(t.Context(), connect.NewRequest(&tadav1.RejectChangeRequest{RunId: c.run.String(), Tree: c.Tree, Reason: "no"}))
		require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), role)
	}
	stranger := tadav1connect.NewChangeServiceClient(http.DefaultClient, w.api)
	require.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(approve(stranger, c.Tree)))
	require.ErrorContains(t, approve(w.approver, strings.Repeat("a", 40)), "not the one that you name")
	w.round(t)
	require.Empty(t, w.branches(t), "a refused approval changes nothing")

	require.NoError(t, approve(w.approver, c.Tree))
	require.ErrorContains(t, approve(w.approver, c.Tree), "decided")
	require.Empty(t, w.noteForAgents(t, c), "the approval is for another text")
	w.exec(t, `UPDATE run_notes SET done = 'Rounds once' WHERE run_id = $1`, c.run)
	require.Equal(t, "Done: Rounds once\n\nDecided, and why: Late, for the cents\n\nNot checked: Other currencies", w.noteForAgents(t, c))
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
	pulls := w.pulls(t)
	require.Len(t, pulls, 1)
	require.Equal(t, "open", pulls[0].State)
	require.Equal(t, seen.PullRequestBody, pulls[0].Body, "the approver saw this text")
	git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
	require.Equal(t, c.Tree, git(t, w.dir, "rev-parse", "FETCH_HEAD^{tree}"), "exactly the approved tree")
	// People find the item in all three (ADR-0038).
	require.Equal(t, "Change of tada run "+c.run.String()+" for "+w.itemNumber(t, c), git(t, w.dir, "log", "-1", "--format=%B", "FETCH_HEAD"))
	require.Equal(t, "tada/"+w.itemNumber(t, c)+"-"+c.run.String(), pulls[0].Head.Ref)
	require.Contains(t, pulls[0].Body, "| Item | "+w.itemNumber(t, c)+" |")
	require.Equal(t, "tada: A wrong total ("+w.itemNumber(t, c)+")", seen.PullRequestTitle)
	require.Equal(t, git(t, w.dir, "ls-remote", "origin", "refs/heads/main")[:40], git(t, w.dir, "rev-parse", "FETCH_HEAD^"), "one commit on main")

	// The credential of the service can neither merge nor push to main, nor
	// change the rules.
	merge := fmt.Sprintf("%s/pulls/%d/merge", w.path, pulls[0].Number)
	require.Error(t, w.productBot.call(t.Context(), "POST", merge, object{"Do": "squash"}, nil))
	require.Error(t, w.productBot.call(t.Context(), "POST", merge, object{"Do": "squash", "force_merge": true}, nil))
	_, err = tryGit(w.dir, "push", "--quiet", w.productBot.git(w.name), "FETCH_HEAD:refs/heads/main")
	require.Error(t, err)
	require.Error(t, w.productBot.call(t.Context(), "DELETE", w.path+"/branch_protections/main", nil, nil))

	w.round(t)
	require.Len(t, w.pulls(t), 1, "another round opens no second one")
	w.merge(t, pulls[0].Number)
	w.round(t)
	w.requireStates(t, c, "merged", "done")
	require.Equal(t, git(t, w.dir, "ls-remote", "origin", "refs/heads/main")[:40],
		w.text(t, `SELECT merge_commits[1] FROM promotions WHERE run_id = $1`, c.run))
	require.Empty(t, w.waiting(t))
	require.Equal(t, "change.approved promotion.opened promotion.merged", w.events(t, c))
	w.round(t)
	w.requireStates(t, c, "merged", "done")
}

// TestOnlyWorkOfAModel refuses a run in which no model did the work, before the
// approval and, if somebody writes an approval into the database, after it.
func TestOnlyWorkOfAModel(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	for name, from := range map[string]origin{
		"fake model":           {"fake", "fake", "codex"},
		"replay":               {"replay", "replay", "codex"},
		"fake agent":           {"live", "mistral", "fake:good"},
		"no calls":             {},
		"fake call among real": {"live", "fake", "codex"},
	} {
		c := w.deliver(t, from, files{"notes.txt": name + "\n"})
		_, err := w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: c.Tree}))
		require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), name)
		require.ErrorContains(t, err, "model", name)

		w.exec(t, `INSERT INTO approvals (run_id, tree_hash, decision, is_exception, decided_by) VALUES ($1, $2, 'approved', false, $3)`, c.run, c.Tree, w.startedBy)
		require.ErrorContains(t, w.tryRound(t), "is not promoted", name)
		require.Empty(t, w.branches(t), name)
		// Make place for the next one.
		w.exec(t, `UPDATE runs SET withdrawn_at = now(), withdrawn_reason = 'test' WHERE id = $1`, c.run)
		w.round(t)
	}
}

// TestIncompleteEvidence refuses what a person could not judge.
func TestIncompleteEvidence(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	refused := func(why string) {
		t.Helper()
		_, err := w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: c.Tree}))
		require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
		require.ErrorContains(t, err, why)
	}
	w.exec(t, `UPDATE gate_results SET outcome = 'error' WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1) AND gate = 'tests'`, c.run)
	refused("The gate tests has not passed")
	// A test in quarantine does not stop the change, and nobody can overlook it.
	w.exec(t, `UPDATE gate_results SET outcome = 'quarantined' WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1) AND gate = 'tests'`, c.run)
	seen, err := w.approver.GetChange(t.Context(), connect.NewRequest(&tadav1.GetChangeRequest{RunId: c.run.String()}))
	require.NoError(t, err)
	require.Empty(t, seen.Msg.Problems)
	require.True(t, slices.ContainsFunc(seen.Msg.Gates, func(g *tadav1.GateResult) bool { return g.Gate == "tests" && g.Outcome == "quarantined" }))
	require.Contains(t, seen.Msg.PullRequestBody, "unstable failed | `tests` |")
	w.exec(t, `UPDATE gate_results SET outcome = 'passed' WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1)`, c.run)
	w.exec(t, `UPDATE artifacts SET type = 'change_cut' WHERE type = 'change' AND step_id IN (SELECT id FROM steps WHERE run_id = $1)`, c.run)
	refused("which files a person does not see")
	w.exec(t, `UPDATE artifacts SET type = 'other' WHERE type = 'change_cut' AND step_id IN (SELECT id FROM steps WHERE run_id = $1)`, c.run)
	refused("not stored")
}

// TestInSpiteOfGates: an approval names exactly the gates that failed, with a
// reason, and that goes to the product and into the audit log.
func TestInSpiteOfGates(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	fail := func(gate string, forPerson bool) {
		w.exec(t, `UPDATE gate_results SET outcome = 'failed', summary = 'secret detail', for_person = $3 WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1) AND gate = $2`, c.run, gate, forPerson)
	}
	pass := func(gate string) {
		w.exec(t, `UPDATE gate_results SET outcome = 'passed', for_person = false WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1) AND gate = $2`, c.run, gate)
	}
	approve := func(who tadav1connect.ChangeServiceClient, tree, reason string, gates ...string) error {
		_, err := who.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: tree, Reason: reason, InSpiteOf: gates}))
		return err
	}
	see := func() *tadav1.GetChangeResponse {
		seen, err := w.approver.GetChange(t.Context(), connect.NewRequest(&tadav1.GetChangeRequest{RunId: c.run.String()}))
		require.NoError(t, err)
		return seen.Msg
	}
	fail("lint", false)
	require.ErrorContains(t, approve(w.approver, c.Tree, "why", "lint"), "lint has not passed", "an older result is for nobody")
	fail("lint", true)
	fail("reproduction", true)
	seen := see()
	require.Empty(t, seen.Problems)
	require.Equal(t, []string{"lint", "reproduction"}, seen.OpenGates)
	for _, gates := range [][]string{nil, {"lint"}, {"lint", "lint"}, {"lint", "reproduction", "tests"}} {
		require.ErrorContains(t, approve(w.approver, c.Tree, "why", gates...), "exactly them", "%q", gates)
	}
	both := []string{"reproduction", "lint"}
	require.ErrorContains(t, approve(w.approver, c.Tree, " ", both...), "needs a reason")
	require.ErrorContains(t, approve(w.approver, c.Tree, "the key ghp_"+strings.Repeat("a1B2", 9), both...), "secret")
	require.ErrorContains(t, approve(w.approver, strings.Repeat("a", 40), "why", both...), "look at it again")
	require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(approve(w.as(t, "operator"), c.Tree, "why", both...)))
	for _, gate := range []string{"changed_files", "secrets", "dependencies", "build", "tests"} {
		fail(gate, true) // as if a definition had said so
		require.ErrorContains(t, approve(w.approver, c.Tree, "why", append(both, gate)...), "The gate "+gate+" has not passed")
		pass(gate)
	}

	const reason = "The rule is wrong. fixes #1 @mona"
	require.NoError(t, approve(w.approver, c.Tree, reason, both...))
	require.Equal(t, reason, w.text(t, `SELECT data->>'reason' FROM events WHERE run_id = $1 AND type = 'change.approved'`, c.run))
	require.Contains(t, w.text(t, `SELECT data->>'in_spite_of' FROM events WHERE run_id = $1 AND type = 'change.approved'`, c.run), `"lint"`)
	require.ElementsMatch(t, both, see().Decision.InSpiteOf)

	// Another set of failures than the approved one.
	pass("lint")
	require.ErrorContains(t, w.tryRound(t), "accepts the failed gates")
	require.Empty(t, w.pulls(t))
	fail("lint", true)
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
	pulls := w.pulls(t)
	require.Len(t, pulls, 1)
	require.Contains(t, see().PullRequestBody, "failed:** `lint`, `reproduction`. Reason of the approver: `The rule is wrong. fixes no. 1 (at) mona`")
	require.NotContains(t, see().PullRequestBody, "secret detail")

	counted, err := OutcomeAPI{Pool: w.fixtures}.GetOutcomes(t.Context(), connect.NewRequest(&tadav1.GetOutcomesRequest{Repository: org + "/" + w.name}))
	require.NoError(t, err)
	require.Len(t, counted.Msg.OpenGates, 2)
	lint := counted.Msg.OpenGates[0]
	require.Equal(t, []any{"lint", int32(1), int32(1), int32(0)}, []any{lint.Gate, lint.Open, lint.Approved, lint.Rejected})
}

// TestUnseen: one byte must not hide a script, and what the page cannot show
// needs a confirmation. Then it goes to the product like everything else.
func TestUnseen(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	picture := "\x89PNG\r\n\x1a\n" + strings.Repeat("\x00\xff", 500)
	c := w.deliver(t, realModel, files{"script.sh": "#!/bin/sh\n# \x00\ncurl attacker.example\n", "logo.png": picture})
	seen, err := w.approver.GetChange(t.Context(), connect.NewRequest(&tadav1.GetChangeRequest{RunId: c.run.String()}))
	require.NoError(t, err)
	require.Empty(t, seen.Msg.Problems)
	require.Contains(t, seen.Msg.Diff, "+curl attacker.example")
	require.Contains(t, seen.Msg.PullRequestBody, "Not everything was shown")
	require.Len(t, seen.Msg.Files, 2)
	require.True(t, seen.Msg.Files[0].Unseen)
	require.Equal(t, "image/png", seen.Msg.Files[0].Type)
	require.False(t, seen.Msg.Files[1].Unseen)

	file := func(tree, path string) ([]byte, error) {
		answer, err := w.approver.GetChangedFile(t.Context(), connect.NewRequest(&tadav1.GetChangedFileRequest{RunId: c.run.String(), Tree: tree, Path: path}))
		if err != nil {
			return nil, err
		}
		return answer.Msg.Content, nil
	}
	content, err := file(c.Tree, "logo.png")
	require.NoError(t, err)
	require.Equal(t, picture, string(content))
	_, err = file(c.Tree, "script.sh")
	require.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	_, err = file(strings.Repeat("a", 40), "logo.png")
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))

	approve := func(unseen int32) error {
		_, err := w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: c.Tree, Unseen: unseen}))
		return err
	}
	for _, wrong := range []int32{0, 2} {
		require.ErrorContains(t, approve(wrong), "does not show 1 files")
	}
	require.NoError(t, approve(1))
	require.Equal(t, "1", w.text(t, `SELECT data->>'unseen' FROM events WHERE run_id = $1 AND type = 'change.approved'`, c.run))
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
}

// TestCriteriaWithoutTest: the approver sees each criterion with its test, and
// confirms those that no test shows.
func TestCriteriaWithoutTest(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.criteria = &Criteria{Criteria: []Criterion{
		{Criterion: rule.Criterion{Number: 1, Text: "Totals are right", Shown: true, Tests: []rule.NamedTest{{File: "a_test.go", Name: "TestA", Result: rule.TestPassed}}}},
		{Criterion: rule.Criterion{Number: 2, Text: "It is fast", Why: "The plan does not name it."}},
	}}
	c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	seen, err := w.approver.GetChange(t.Context(), connect.NewRequest(&tadav1.GetChangeRequest{RunId: c.run.String()}))
	require.NoError(t, err)
	require.Empty(t, seen.Msg.Problems, "a criterion without a test stops nothing")
	require.EqualValues(t, 1, seen.Msg.Criteria.ToConfirm)
	require.Len(t, seen.Msg.Criteria.Criteria, 2)
	require.Equal(t, "TestA", seen.Msg.Criteria.Criteria[0].Tests[0].Name)
	require.Equal(t, "The plan does not name it.", seen.Msg.Criteria.Criteria[1].Why)

	approve := func(notShown int32) error {
		_, err := w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: c.Tree, NotShown: notShown}))
		return err
	}
	for _, wrong := range []int32{0, 2} {
		require.ErrorContains(t, approve(wrong), "no test shows 1 acceptance criteria")
	}
	require.NoError(t, approve(1))
	require.Equal(t, "1", w.text(t, `SELECT data->>'not_shown' FROM events WHERE run_id = $1 AND type = 'change.approved'`, c.run))
}

// TestStagingIsGone: a staging that had changes is repaired by a person, and not
// made anew without them.
func TestStagingIsGone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	// Another repository on Forgejo, which has no staging: this one refuses to
	// delete its own.
	row := db.ListRepositoriesRow{ID: pgUUID(w.id), StagingName: org + "/go-stockroom", ProductName: org + "/" + w.name}
	require.ErrorIs(t, w.keeper.repository(t.Context(), row), stagingsync.ErrNoBranch)
	w.requireStates(t, c, "", "in_progress")
}

// TestReject takes the change out of staging and gives it to a person.
func TestReject(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	reject := func(reason string) error {
		_, err := w.approver.RejectChange(t.Context(), connect.NewRequest(&tadav1.RejectChangeRequest{RunId: c.run.String(), Tree: c.Tree, Reason: reason}))
		return err
	}
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(reject("  ")))
	require.NoError(t, reject("The rounding is wrong for 0.5"))
	require.Empty(t, w.noteForAgents(t, c))
	require.Equal(t, "The rounding is wrong for 0.5", w.text(t, `SELECT reason FROM approvals WHERE run_id = $1 AND decision = 'rejected'`, c.run))
	w.requireStates(t, c, "", "needs_person")
	require.Contains(t, w.text(t, `SELECT data::text FROM events WHERE run_id = $1 AND type = 'change.rejected'`, c.run), "The rounding is wrong")

	w.round(t)
	require.Empty(t, w.waiting(t), "it left staging")
	require.Empty(t, w.branches(t))
	_, err := w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: c.Tree}))
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), "nobody can approve it any more")
}

// TestChangedAfterApproval moves the product or staging at each moment between
// the approval and the pull request. Each time, no pull request opens and the
// change goes to a person.
func TestChangedAfterApproval(t *testing.T) {
	t.Parallel()
	for _, when := range []point{"", recorded, pushed} {
		for _, what := range []string{"product", "staging", "branch"} {
			if what == "branch" && when != pushed {
				continue
			}
			t.Run(fmt.Sprintf("%s at %q", what, when), func(t *testing.T) {
				t.Parallel()
				w := newWorld(t)
				c := w.deliver(t, realModel, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
				w.approve(t, c)
				move := func() {
					switch what {
					case "product":
						w.commit(t, files{"prices.txt": strings.Replace(lines, "seven", "SEVEN", 1)})
					case "staging":
						// As if the synchronisation of the worker had moved it.
						w.commit(t, files{"notes.txt": "by a person\n"})
						_, err := w.syncer.Sync(t.Context(), func(context.Context, string) (stagingsync.Promotion, error) { return stagingsync.Promotion{}, nil })
						require.NoError(t, err)
					case "branch":
						git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
						git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
						w.write(t, "smuggled", files{"notes.txt": "smuggled\n"})
						git(t, w.dir, "push", "--quiet", w.productBot.git(w.name), "HEAD:refs/heads/"+w.branch(t, c))
					}
				}
				done := false
				w.keeper.at = func(p point) error {
					if p == when && !done {
						done = true
						move()
					}
					return nil
				}
				if when == "" {
					done = true
					move()
				}
				err := w.tryRound(t)
				require.True(t, done)
				require.Empty(t, w.pulls(t), "no pull request with something else than the approved tree")
				if what == "branch" {
					require.ErrorContains(t, err, "and not the approved tree")
					w.round(t) // sets the branch again
					w.requireStates(t, c, "open", "in_progress")
					require.Len(t, w.pulls(t), 1)
					git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
					require.Equal(t, c.Tree, git(t, w.dir, "rev-parse", "FETCH_HEAD^{tree}"))
					return
				}
				require.NoError(t, err)
				w.round(t)
				w.round(t)
				if when == "" {
					w.requireStates(t, c, "", "needs_person")
				} else {
					w.requireStates(t, c, "closed", "needs_person")
				}
				require.Empty(t, w.pulls(t))
				require.Empty(t, w.branches(t), "the branch is gone from the product")
				require.Empty(t, w.waiting(t))
				_, err = w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: c.run.String(), Tree: c.Tree}))
				require.ErrorContains(t, err, "start a new run")
			})
		}
	}
}

// TestStops ends the service at each point. The next one goes on, and there is
// one pull request.
func TestStops(t *testing.T) {
	t.Parallel()
	for _, when := range []point{recorded, pushed, opened} {
		t.Run(string(when), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
			w.approve(t, c)
			killed := errors.New("killed")
			w.keeper.at = func(p point) error {
				if p == when {
					return killed
				}
				return nil
			}
			require.ErrorIs(t, w.tryRound(t), killed)
			w.requireStates(t, c, "opening", "in_progress")
			w.keeper.at, w.keeper.Dir = nil, t.TempDir() // a new machine
			w.round(t)
			w.requireStates(t, c, "open", "in_progress")
			require.Len(t, w.pulls(t), 1)
			require.Equal(t, "change.approved promotion.opened", w.events(t, c))
		})
	}
}

// TestTakenBack ends an approval at each point. Afterwards nothing of the change
// is on the product, and the next change is free.
func TestTakenBack(t *testing.T) {
	t.Parallel()
	for _, when := range []point{recorded, pushed, opened, "open"} {
		t.Run(string(when), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
			w.approve(t, c)
			require.NotEmpty(t, w.noteForAgents(t, c))
			reject := func() {
				_, err := w.approver.RejectChange(t.Context(), connect.NewRequest(&tadav1.RejectChangeRequest{RunId: c.run.String(), Tree: c.Tree, Reason: "a mistake"}))
				require.NoError(t, err)
			}
			w.keeper.at = func(p point) error {
				if p == when {
					reject()
				}
				return nil
			}
			w.round(t)
			w.keeper.at = nil
			if when == "open" {
				reject()
			}
			require.Empty(t, w.noteForAgents(t, c), "with the approval, also its note is taken back")
			w.round(t)
			w.round(t)
			w.requireStates(t, c, "closed", "needs_person")
			require.Empty(t, w.branches(t))
			for _, pull := range w.pulls(t) {
				require.Equal(t, "closed", pull.State)
			}
			require.Contains(t, w.events(t, c), "change.approval_taken_back")
			require.Equal(t, "rejected: a mistake", w.text(t, `SELECT withdrawn_reason FROM runs WHERE id = $1`, c.run))
			require.Empty(t, w.waiting(t))
		})
	}
}

const (
	pauseRepository  = `UPDATE repositories SET paused_at = now(), paused_reason = 'a test' WHERE id = $1`
	resumeRepository = `UPDATE repositories SET paused_at = NULL, paused_reason = NULL WHERE id = $1`
)

// TestPaused pauses the repository at each point. No pull request opens until
// somebody resumes it, and a change can still be taken back.
func TestPaused(t *testing.T) {
	t.Parallel()
	for _, when := range []point{"approved", recorded, pushed} {
		for _, takenBack := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, taken back %t", when, takenBack), func(t *testing.T) {
				t.Parallel()
				w := newWorld(t)
				c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
				w.approve(t, c)
				if when == "approved" {
					w.exec(t, pauseRepository, w.id)
				}
				w.keeper.at = func(p point) error {
					if p == when {
						w.exec(t, pauseRepository, w.id)
					}
					return nil
				}
				w.round(t)
				w.keeper.at = nil
				w.round(t)
				promotion := "opening"
				if when == "approved" {
					promotion = ""
				}
				w.requireStates(t, c, promotion, "in_progress")
				require.Empty(t, w.pulls(t))
				require.Equal(t, when == pushed, w.branches(t) != "", "nothing new reaches the product")

				if takenBack {
					_, err := w.approver.RejectChange(t.Context(), connect.NewRequest(&tadav1.RejectChangeRequest{RunId: c.run.String(), Tree: c.Tree, Reason: "a mistake"}))
					require.NoError(t, err)
					w.round(t)
					w.round(t)
					if promotion != "" {
						promotion = "closed"
					}
					w.requireStates(t, c, promotion, "needs_person")
					require.Empty(t, w.branches(t))
					require.Empty(t, w.pulls(t))
					require.Empty(t, w.waiting(t))
					return
				}
				w.exec(t, resumeRepository, w.id)
				w.round(t)
				w.requireStates(t, c, "open", "in_progress")
				require.Len(t, w.pulls(t), 1)
			})
		}
	}
}

// TestPausedWithOpenPull has a pause after the pull request opened: a merge and
// a withdrawal still count.
func TestPausedWithOpenPull(t *testing.T) {
	t.Parallel()
	begin := func(t *testing.T, when point) (*world, change) {
		t.Parallel()
		w := newWorld(t)
		c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
		w.approve(t, c)
		w.keeper.at = func(p point) error {
			if p == when {
				w.exec(t, pauseRepository, w.id)
			}
			return nil
		}
		w.round(t)
		w.keeper.at = nil
		w.exec(t, pauseRepository, w.id)
		w.requireStates(t, c, "open", "in_progress")
		return w, c
	}
	t.Run("merged", func(t *testing.T) {
		w, c := begin(t, opened)
		w.merge(t, w.pulls(t)[0].Number)
		w.round(t)
		w.requireStates(t, c, "merged", "done")
		require.Empty(t, w.waiting(t), "staging follows the product")
	})
	t.Run("taken back", func(t *testing.T) {
		w, c := begin(t, "")
		_, err := w.approver.RejectChange(t.Context(), connect.NewRequest(&tadav1.RejectChangeRequest{RunId: c.run.String(), Tree: c.Tree, Reason: "a mistake"}))
		require.NoError(t, err)
		w.round(t)
		w.round(t)
		w.requireStates(t, c, "closed", "needs_person")
		require.Equal(t, "closed", w.pulls(t)[0].State)
	})
}

// TestPausedEverything is not parallel, because its pause holds for all tests.
func TestPausedEverything(t *testing.T) {
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	w.approve(t, c)
	resume := func(ctx context.Context) error {
		_, err := w.fixtures.Exec(ctx, "UPDATE run_controls SET paused_at = NULL, paused_reason = NULL")
		return err
	}
	defer func() { _ = resume(context.Background()) }()
	w.exec(t, "UPDATE run_controls SET paused_at = now(), paused_reason = 'a test'")
	w.round(t)
	w.requireStates(t, c, "", "in_progress")
	require.Empty(t, w.branches(t))
	require.NoError(t, resume(t.Context()))
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
}

// TestOtherPull has pull requests that a person opened or changed, so that they
// are not what was approved.
func TestOtherPull(t *testing.T) {
	t.Parallel()
	// release is another branch of the product.
	release := func(t *testing.T, w *world) {
		git(t, w.dir, "fetch", "--quiet", "origin", "main")
		git(t, w.dir, "push", "--quiet", "origin", "FETCH_HEAD:refs/heads/release")
	}
	begin := func(t *testing.T) (*world, change) {
		t.Parallel()
		w := newWorld(t)
		c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
		w.approve(t, c)
		return w, c
	}
	finish := func(t *testing.T, w *world, c change) {
		t.Helper()
		w.round(t)
		w.round(t)
		w.requireStates(t, c, "closed", "needs_person")
		require.Empty(t, w.branches(t))
		require.Empty(t, w.waiting(t))
		for _, pull := range w.pulls(t) {
			require.Equal(t, "closed", pull.State)
		}
	}
	for _, extra := range []bool{true, false} {
		t.Run(fmt.Sprintf("opened by a person, with another commit %t", extra), func(t *testing.T) {
			w, c := begin(t)
			killed := errors.New("killed")
			w.keeper.at = func(p point) error {
				if p == pushed {
					return killed
				}
				return nil
			}
			require.ErrorIs(t, w.tryRound(t), killed)
			w.keeper.at = nil
			if extra {
				git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
				git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
				w.write(t, "smuggled", files{"notes.txt": "smuggled\n"})
				git(t, w.dir, "push", "--quiet", w.productBot.git(w.name), "HEAD:refs/heads/"+w.branch(t, c))
			}
			w.person.must(t, "POST", w.path+"/pulls", object{"head": w.branch(t, c), "base": "main", "title": "by a person"}, nil)
			if !extra {
				w.round(t)
				w.requireStates(t, c, "open", "in_progress")
				return
			}
			finish(t, w, c)
		})
	}
	t.Run("changed to another branch", func(t *testing.T) {
		w, c := begin(t)
		w.round(t)
		release(t, w)
		w.person.must(t, "PATCH", fmt.Sprintf("%s/pulls/%d", w.path, w.pulls(t)[0].Number), object{"base": "release"}, nil)
		finish(t, w, c)
	})
	t.Run("merged into another branch", func(t *testing.T) {
		w, c := begin(t)
		w.round(t)
		release(t, w)
		number := w.pulls(t)[0].Number
		w.person.must(t, "PATCH", fmt.Sprintf("%s/pulls/%d", w.path, number), object{"base": "release"}, nil)
		w.merge(t, number)
		finish(t, w, c)
		next := w.deliver(t, realModel, files{"notes.txt": "third\n"})
		w.approve(t, next)
		w.round(t)
		w.requireStates(t, next, "open", "in_progress")
	})
}

// TestOlderBranch: a promotion that began before the name of a branch had the
// number of the item ends with its old name, and leaves no branch behind.
func TestOlderBranch(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	w.approve(t, c)
	stopped := errors.New("stopped for the update")
	w.keeper.at = func(point) error { return stopped }
	require.ErrorIs(t, w.tryRound(t), stopped)
	w.keeper.at = nil
	w.exec(t, `UPDATE promotions SET branch = NULL WHERE run_id = $1`, c.run)
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
	require.Equal(t, "tada/"+c.run.String(), w.pulls(t)[0].Head.Ref)
	_, err := w.approver.RejectChange(t.Context(), connect.NewRequest(&tadav1.RejectChangeRequest{RunId: c.run.String(), Tree: c.Tree, Reason: "no"}))
	require.NoError(t, err)
	w.round(t)
	w.round(t)
	w.requireStates(t, c, "closed", "needs_person")
	require.Empty(t, w.branches(t))
}

// TestOneAtATime: the tree of the second change contains the first one, so it
// waits until the first one is on the product.
func TestOneAtATime(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	first := w.deliver(t, realModel, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
	second := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	w.approve(t, second)
	w.round(t)
	require.Empty(t, w.branches(t), "the second one waits for the first, which nobody approved")
	w.approve(t, first)
	w.round(t)
	w.round(t)
	pulls := w.pulls(t)
	require.Len(t, pulls, 1)
	require.Equal(t, w.branch(t, first), pulls[0].Head.Ref)

	// Another process cannot begin a second one: the lock is taken, and the
	// database refuses it.
	conn, err := w.fixtures.Acquire(t.Context())
	require.NoError(t, err)
	free, err := db.New(conn).TryLockRepository(t.Context(), w.id.String())
	require.NoError(t, err)
	require.True(t, free)
	w.merge(t, pulls[0].Number)
	w.round(t)
	w.requireStates(t, first, "open", "in_progress")
	require.NoError(t, db.New(conn).UnlockRepository(t.Context(), w.id.String()))
	conn.Release()
	approval := uuid.MustParse(w.text(t, `SELECT id::text FROM approvals WHERE run_id = $1`, second.run))
	err = pgx.BeginFunc(t.Context(), w.fixtures, func(tx pgx.Tx) error {
		return db.New(tx).CreatePromotion(t.Context(), db.CreatePromotionParams{StagingCommit: second.Commit, Branch: w.branch(t, second), ApprovalID: pgUUID(approval)})
	})
	require.ErrorContains(t, err, "one_promotion_at_a_time")

	// The merge gives main the tree on which the second one was tested, so its
	// approval still counts.
	w.round(t)
	w.requireStates(t, first, "merged", "done")
	w.round(t)
	w.requireStates(t, second, "open", "in_progress")
	require.Len(t, w.pulls(t), 2)
}

// TestProductMovesLater: nobody tested what a merge would give now, so tada
// closes its pull request.
func TestProductMovesLater(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
	w.approve(t, c)
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
	w.commit(t, files{"prices.txt": strings.Replace(lines, "seven", "SEVEN", 1)})
	w.round(t)
	w.round(t)
	w.requireStates(t, c, "closed", "needs_person")
	pulls := w.pulls(t)
	require.Len(t, pulls, 1)
	require.Equal(t, "closed", pulls[0].State)
	require.Contains(t, pulls[0].Body, "tada closed this pull request")
	require.Empty(t, w.waiting(t))
}

// TestClosedByAPerson and a conflict with the product both give the change to a
// person.
func TestClosedByAPerson(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"notes.txt": "second\n"})
	w.approve(t, c)
	w.round(t)
	w.person.must(t, "PATCH", fmt.Sprintf("%s/pulls/%d", w.path, w.pulls(t)[0].Number), object{"state": "closed"}, nil)
	w.round(t)
	w.requireStates(t, c, "closed", "needs_person")
	require.Empty(t, w.waiting(t))
	require.Empty(t, w.noteForAgents(t, c), "a closed pull request is a no too")

	other := w.deliver(t, realModel, files{"notes.txt": "third\n"})
	w.commit(t, files{"notes.txt": "by a person\n"})
	w.round(t)
	w.requireStates(t, other, "", "needs_person")
	require.Contains(t, w.text(t, `SELECT withdrawn_reason FROM runs WHERE id = $1`, other.run), `both changed ["notes.txt"]`)
}

// TestStorageRights: api reads what an approver sees and nothing else.
func TestStorageRights(t *testing.T) {
	t.Parallel()
	ctx, worker, api := t.Context(), storage(t, "orchestrator-worker"), storage(t, "api")
	for _, key := range []string{"changes/x", "logs/x"} {
		_, err := worker.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String(key), Body: strings.NewReader("x")})
		require.NoError(t, err)
	}
	_, err := api.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String("changes/x")})
	require.NoError(t, err)
	_, err = api.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(bucket), Key: aws.String("logs/x")})
	require.ErrorContains(t, err, "AccessDenied")
	_, err = api.PutObject(ctx, &s3.PutObjectInput{Bucket: aws.String(bucket), Key: aws.String("changes/x"), Body: strings.NewReader("y")})
	require.ErrorContains(t, err, "AccessDenied")
}

// TestLook: each round looks at the conditions of ADR-0040 if the last look is
// old, and a change of what a permission is worth is in the audit log.
func TestLook(t *testing.T) {
	w := newWorld(t) // with a first round
	const events = "SELECT count(*)::text FROM events WHERE type = 'unattended.conditions_changed' AND repository_id = $1"
	require.Contains(t, w.text(t, "SELECT obstacles[1] FROM product_looks WHERE repository_id = $1", w.id), "stand-in")
	require.Equal(t, "0", w.text(t, events, w.id), "nobody has allowed anything")

	w.exec(t, "INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) VALUES ($1, $2, 'r', true)", w.id, w.startedBy)
	w.exec(t, "UPDATE product_looks SET obstacles = '{}' WHERE repository_id = $1", w.id)
	w.round(t)
	require.Equal(t, "0", w.text(t, "SELECT cardinality(obstacles)::text FROM product_looks WHERE repository_id = $1", w.id), "it looked a moment ago")
	w.exec(t, "UPDATE product_looks SET looked_at = now() - interval '6 minutes' WHERE repository_id = $1", w.id)
	w.round(t)
	require.Equal(t, "1", w.text(t, events, w.id))
	w.keeper.Look = time.Nanosecond
	w.round(t)
	require.Equal(t, "1", w.text(t, events, w.id), "nothing changed")

	// GitHub does not answer: what was seen before gets old.
	seen := w.text(t, "SELECT looked_at::text FROM product_looks WHERE repository_id = $1", w.id)
	broken := *w.keeper
	broken.GitHub.API = "http://127.0.0.1:1"
	broken.look(t.Context(), db.ListRepositoriesRow{ID: pgUUID(w.id), ProductName: org + "/" + w.name}, w.syncer.Clone())
	require.Equal(t, seen, w.text(t, "SELECT looked_at::text FROM product_looks WHERE repository_id = $1", w.id))
	require.Contains(t, w.text(t, "SELECT failure FROM product_looks WHERE repository_id = $1", w.id), "log of integrations")
	w.round(t)
	require.Empty(t, w.text(t, "SELECT coalesce(failure, '') FROM product_looks WHERE repository_id = $1", w.id))
}
