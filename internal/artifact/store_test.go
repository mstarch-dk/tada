//go:build artifacts

// Tests on a real Postgres and MinIO, with the rights of orchestrator-worker,
// and with tokens that internal/runcreds signed. Run them with
// `make artifacts-test`, which starts throwaway ones.
package artifact

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/definition"
	"tada/internal/gen/db"
	"tada/internal/runcreds"
	"tada/internal/runtoken"
)

type world struct {
	*testing.T
	*Store
	service *pgxpool.Pool
	keeper  *runcreds.Keeper
	api     *httptest.Server
}

func newWorld(t *testing.T) *world {
	t.Helper()
	env := func(name string) string {
		require.NotEmpty(t, os.Getenv(name), "%s; run this with `make artifacts-test`", name)
		return os.Getenv(name)
	}
	pool, err := pgxpool.New(t.Context(), env("DATABASE_URL"))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	private, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	keys := t.TempDir()
	for name, block := range map[string]*pem.Block{"private.pem": {Type: "PRIVATE KEY", Bytes: private}, "public.pem": {Type: "PUBLIC KEY", Bytes: public}} {
		require.NoError(t, os.WriteFile(filepath.Join(keys, name), pem.EncodeToMemory(block), 0o600))
	}
	store := &Store{Pool: pool, Objects: s3.New(s3.Options{
		BaseEndpoint: aws.String(env("S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider("orchestrator-worker", env("S3_SECRET_KEY"), ""),
	})}
	w := &world{T: t, Store: store, service: pool, keeper: &runcreds.Keeper{Queries: db.New(pool), SigningKey: filepath.Join(keys, "private.pem")}}
	w.api = httptest.NewServer(&Handler{Store: store, RunTokens: filepath.Join(keys, "public.pem")})
	t.Cleanup(w.api.Close)
	return w
}

func (w *world) exec(sql string, args ...any) {
	w.Helper()
	_, err := w.service.Exec(w.Context(), sql, args...)
	require.NoError(w, err, sql)
}

func (w *world) run() uuid.UUID {
	w.Helper()
	id := uuid.New()
	w.exec("INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $1::uuid::text, 'test')", id)
	w.exec("INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)", id)
	w.exec("INSERT INTO work_items (id, repository_id, type, title, body, created_by) VALUES ($1, $1, 'bug_fix', 't', 'b', $1)", id)
	w.exec(`INSERT INTO runs (id, work_item_id, status, title, body, base_commit, cost_limit_microeuro, started_by)
		VALUES ($1, $1, 'running', 't', 'b', repeat('a', 40), 1, $1)`, id)
	return id
}

func (w *world) step(run uuid.UUID) uuid.UUID {
	w.Helper()
	id := uuid.New()
	w.exec("INSERT INTO steps (id, run_id, name) VALUES ($1, $2, $1::uuid::text)", id, run)
	return id
}

func (w *world) begin(step uuid.UUID, inputs definition.Inputs, untrusted bool) []Ref {
	w.Helper()
	refs, err := w.Begin(w.Context(), step, inputs, untrusted)
	require.NoError(w, err)
	return refs
}

func (w *world) write(step uuid.UUID, content Content) Ref {
	w.Helper()
	ref, err := w.Write(w.Context(), step, content)
	require.NoError(w, err)
	return ref
}

// made is an artifact of a new step.
func (w *world) made(run uuid.UUID, content Content, untrusted bool) Ref {
	w.Helper()
	step := w.step(run)
	w.begin(step, nil, untrusted)
	return w.write(step, content)
}

func (w *world) token(run, step uuid.UUID) string {
	w.Helper()
	c, err := w.keeper.Renew(w.Context(), runtoken.Claims{RunID: run, StepID: step, Models: []string{"m"}}, time.Hour)
	require.NoError(w, err)
	return c.ArtifactToken
}

func (w *world) get(token, path string) (int, map[string]json.RawMessage) {
	w.Helper()
	req, err := http.NewRequestWithContext(w.Context(), "GET", w.api.URL+path, nil)
	require.NoError(w, err)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(w, err)
	defer func() { _ = resp.Body.Close() }()
	var body map[string]json.RawMessage
	require.NoError(w, json.NewDecoder(resp.Body).Decode(&body))
	return resp.StatusCode, body
}

var readsPlan = definition.Inputs{definition.Plan: definition.Required}

func plan(summary string) Plan {
	p := UnusablePlan("")
	p.Summary, p.Types = summary, []string{"bug_fix"}
	return p
}

// TestWrite is criterion 1: every kind can be stored and read again, and what
// does not match leaves nothing behind.
func TestWrite(t *testing.T) {
	w := newWorld(t)
	run := w.run()
	inputs := definition.Inputs{}
	maker := w.step(run)
	w.begin(maker, nil, false)
	for _, content := range examples() {
		ref := w.write(maker, content)
		require.Equal(t, content.kind(), ref.Kind)
		require.Equal(t, versions[content.kind()], ref.Version)
		inputs[content.kind()] = definition.Required
	}
	reader := w.step(run)
	refs := w.begin(reader, inputs, false)
	require.Len(t, refs, len(examples()))
	for _, ref := range refs {
		_, content, err := w.Read(t.Context(), run, reader, ref.ID)
		require.NoError(t, err)
		again, err := check(ref.Kind, content)
		require.NoError(t, err)
		require.Equal(t, again, []byte(content))
	}

	other := w.step(run)
	w.begin(other, nil, false)
	var invalid *InvalidError
	_, err := w.Write(t.Context(), other, Plan{Summary: "without an end"})
	require.ErrorAs(t, err, &invalid)
	_, err = w.WriteJSON(t.Context(), other, definition.Plan, []byte(`{"schema": 1, "summary": "s", "steps": [{"description": "d"}]}`))
	require.ErrorAs(t, err, &invalid)
	var count int
	require.NoError(t, w.service.QueryRow(t.Context(), "SELECT count(*) FROM artifacts WHERE step_id = $1", other).Scan(&count))
	require.Zero(t, count)
}

// TestNoChange is criterion 2, for the package, the database and the object.
func TestNoChange(t *testing.T) {
	w := newWorld(t)
	run := w.run()
	maker := w.step(run)
	w.begin(maker, nil, false)
	first := w.write(maker, plan("first"))
	require.Equal(t, first, w.write(maker, plan("first")), "a repeated activity")
	_, err := w.Write(t.Context(), maker, plan("second"))
	require.ErrorIs(t, err, ErrWritten)

	for _, sql := range []string{
		"UPDATE artifacts SET sha256 = repeat('a', 64) WHERE id = $1", "UPDATE artifacts SET untrusted = false WHERE id = $1",
		"DELETE FROM artifacts WHERE id = $1", "UPDATE step_inputs SET artifact_id = NULL WHERE artifact_id = $1", "DELETE FROM step_inputs WHERE artifact_id = $1",
	} {
		_, err := w.service.Exec(t.Context(), sql, first.ID)
		var refused *pgconn.PgError
		require.ErrorAs(t, err, &refused, sql)
		require.Equal(t, "42501", refused.Code, sql)
	}

	// The worker may write to the bucket, so somebody could replace the object.
	reader := w.step(run)
	w.begin(reader, readsPlan, false)
	_, _, err = w.Read(t.Context(), run, reader, first.ID)
	require.NoError(t, err)
	var key string
	require.NoError(t, w.service.QueryRow(t.Context(), "SELECT object_key FROM artifacts WHERE id = $1", first.ID).Scan(&key))
	_, err = w.Objects.PutObject(t.Context(), &s3.PutObjectInput{Bucket: aws.String(Bucket), Key: aws.String(key), Body: strings.NewReader("{}")})
	require.NoError(t, err)
	_, _, err = w.Read(t.Context(), run, reader, first.ID)
	require.ErrorContains(t, err, "not the one that was stored")
}

// TestInputs is criterion 3.
func TestInputs(t *testing.T) {
	w := newWorld(t)
	run := w.run()
	old, newest := w.made(run, plan("old"), false), w.made(run, plan("new"), false)
	undeclared := w.made(run, diff("x"), false)

	step := w.step(run)
	_, err := w.Inputs(t.Context(), run, step)
	require.ErrorIs(t, err, ErrNotBegun)
	_, err = w.Write(t.Context(), step, plan("p"))
	require.ErrorIs(t, err, ErrNotBegun)

	inputs := definition.Inputs{definition.Plan: definition.Required, definition.GateResults: definition.Optional, definition.WorkItem: definition.Required}
	refs := w.begin(step, inputs, false)
	require.Equal(t, []Ref{newest}, refs)
	for _, id := range []uuid.UUID{old.ID, undeclared.ID, uuid.New()} {
		_, _, err := w.Read(t.Context(), run, step, id)
		require.ErrorIs(t, err, ErrRefused)
	}

	// What comes later is not an input, also not after a crash of the worker.
	late := w.made(run, plan("late"), false)
	results := w.made(run, examples()[4], false)
	require.Equal(t, refs, w.begin(step, inputs, false))
	for _, id := range []uuid.UUID{late.ID, results.ID} {
		_, _, err := w.Read(t.Context(), run, step, id)
		require.ErrorIs(t, err, ErrRefused)
	}
	_, err = w.Begin(t.Context(), step, definition.Inputs{definition.Diff: definition.Required}, false)
	require.ErrorContains(t, err, "has begun with the inputs")

	missing := w.step(run)
	_, err = w.Begin(t.Context(), missing, definition.Inputs{definition.Questions: definition.Required}, false)
	require.ErrorContains(t, err, "needs the artifact questions")
	_, err = w.Inputs(t.Context(), run, missing)
	require.ErrorIs(t, err, ErrNotBegun, "a refused step got a part of its inputs")
}

// TestBeginOnce: two workers with the same step get the same inputs.
func TestBeginOnce(t *testing.T) {
	w := newWorld(t)
	run := w.run()
	w.made(run, plan("p"), false)
	step := w.step(run)
	var group sync.WaitGroup
	refs := make([][]Ref, 8)
	errs := make([]error, len(refs))
	for i := range refs {
		group.Go(func() { refs[i], errs[i] = w.Begin(t.Context(), step, readsPlan, false) })
	}
	group.Wait()
	for i := range refs {
		require.NoError(t, errs[i])
		require.Equal(t, refs[0], refs[i])
	}
}

// TestTaint is criterion 4.
func TestTaint(t *testing.T) {
	w := newWorld(t)
	run := w.run()
	require.False(t, w.made(run, plan("clean"), false).Untrusted)
	clean := w.step(run)
	w.begin(clean, readsPlan, false)
	require.False(t, w.write(clean, diff("x")).Untrusted)

	// Over two steps that say nothing about it themselves.
	require.True(t, w.made(run, plan("read a strange repository"), true).Untrusted)
	second := w.step(run)
	require.True(t, w.begin(second, readsPlan, false)[0].Untrusted)
	require.True(t, w.write(second, diff("y")).Untrusted)
	third := w.step(run)
	w.begin(third, definition.Inputs{definition.Diff: definition.Required}, false)
	require.True(t, w.write(third, examples()[4]).Untrusted)

	people := w.step(run)
	w.begin(people, definition.Inputs{definition.WorkItem: definition.Required}, false)
	require.True(t, w.write(people, plan("from an issue")).Untrusted)

	// The writers of phase 1 say nothing, so theirs counts as untrusted.
	id := uuid.New()
	w.exec("INSERT INTO artifacts (id, step_id, type, object_key, sha256, size_bytes) VALUES ($1, $2, 'patch', $1::uuid::text, repeat('a', 64), 1)", id, people)
	var untrusted bool
	require.NoError(t, w.service.QueryRow(t.Context(), "SELECT untrusted FROM artifacts WHERE id = $1", id).Scan(&untrusted))
	require.True(t, untrusted)
}

// TestOneRunCannotReadAnother is criterion 5, and criterion 1 of TASK-10 for
// artifacts, with the tokens that a sandbox would get.
func TestOneRunCannotReadAnother(t *testing.T) {
	w := newWorld(t)
	runA, runB := w.run(), w.run()
	ofA, ofB := w.made(runA, plan("A"), true), w.made(runB, plan("B"), true)
	a, b := w.step(runA), w.step(runB)
	require.Equal(t, []Ref{ofA}, w.begin(a, readsPlan, true))
	require.Equal(t, []Ref{ofB}, w.begin(b, readsPlan, true))
	tokenA, tokenB := w.token(runA, a), w.token(runB, b)
	const list = "/v1/artifacts"
	at := func(ref Ref) string { return list + "/" + ref.ID.String() }

	status, body := w.get(tokenA, list)
	require.Equal(t, 200, status)
	var refs []Ref
	require.NoError(t, json.Unmarshal(body["artifacts"], &refs))
	require.Equal(t, []Ref{ofA}, refs)
	status, body = w.get(tokenA, at(ofA))
	require.Equal(t, 200, status)
	stored, err := Marshal(plan("A"))
	require.NoError(t, err)
	require.JSONEq(t, string(stored), string(body["content"]))
	status, _ = w.get(tokenB, at(ofB))
	require.Equal(t, 200, status)

	// The same answer as for one that does not exist.
	status, refusal := w.get(tokenA, at(ofB))
	require.Equal(t, 403, status)
	require.NotContains(t, refusal, "content")
	status, unknown := w.get(tokenA, list+"/"+uuid.NewString())
	require.Equal(t, 403, status)
	require.Equal(t, unknown, refusal)
	for _, path := range []string{list + "/plan", list + "/" + ofB.ID.String() + "/x", list + "/../" + ofB.ID.String()} {
		status, _ := w.get(tokenA, path)
		require.GreaterOrEqual(t, status, 400, path)
	}

	key, err := runtoken.ReadSigningKey(w.keeper.SigningKey)
	require.NoError(t, err)
	sign := func(audience string, lifetime time.Duration, run, step uuid.UUID) string {
		token, err := runtoken.Sign(key, audience, lifetime, runtoken.Claims{RunID: run, StepID: step})
		require.NoError(t, err)
		return token
	}
	for name, test := range map[string]struct {
		token  string
		status int
	}{
		"for models":               {sign(runtoken.ModelGateway, time.Hour, runB, b), 401},
		"expired":                  {sign(runtoken.Artifacts, -time.Second, runB, b), 401},
		"none":                     {"", 401},
		"run A with a step of B":   {sign(runtoken.Artifacts, time.Hour, runA, b), 403},
		"run B with a step of A":   {sign(runtoken.Artifacts, time.Hour, runB, a), 403},
		"a step that is not begun": {w.token(runB, w.step(runB)), 403},
	} {
		status, _ := w.get(test.token, at(ofB))
		require.Equal(t, test.status, status, name)
	}

	// Also if a row wrongly gives the step of A an artifact of B.
	wrong := w.step(runA)
	w.begin(wrong, nil, true)
	w.exec("INSERT INTO step_inputs (step_id, type, artifact_id) VALUES ($1, 'plan', $2)", wrong, ofB.ID)
	status, _ = w.get(w.token(runA, wrong), at(ofB))
	require.Equal(t, 403, status)

	// The end of the step and of the run count at once.
	w.exec("UPDATE steps SET status = 'succeeded', ended_at = now() WHERE id = $1", a)
	status, _ = w.get(tokenA, at(ofA))
	require.Equal(t, 403, status)
	_, err = w.Write(t.Context(), a, diff("late"))
	require.ErrorIs(t, err, ErrNotActive)
	w.exec("UPDATE runs SET status = 'stopped', ended_at = now() WHERE id = $1", runB)
	status, _ = w.get(tokenB, at(ofB))
	require.Equal(t, 403, status)
}
