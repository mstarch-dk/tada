//go:build postgres

package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/require"

	"tada/internal/language/languages"
	"tada/internal/language/present"
	"tada/internal/modelgateway"
	"tada/internal/runtoken"
)

func (c *cli) text(sql string, args ...any) (s string) {
	c.Helper()
	require.NoError(c, c.pool.QueryRow(c.Context(), "SELECT coalesce(("+sql+")::text, '')", args...).Scan(&s), sql)
	return s
}

// TestRepositories: criteria 1, 2 and 4 of TASK-36.
func TestRepositories(t *testing.T) {
	c := newCLI(t)
	id := uuid.NewString()
	name, product := "staging/new-"+id, "Owner/New-"+id
	const count = "SELECT count(*) FROM repositories WHERE lower(staging_name) = lower($1) OR lower(product_name) = lower($2)"

	out, err := c.as("admin", "repositories", "add", "--host", "github", "--forgejo", name, product)
	require.NoError(t, err)
	require.Contains(t, out, "none      "+name+" (on github: "+product+")")
	require.Contains(t, out, "no model provider may see its code")
	require.Equal(t, "admin none", c.text(`SELECT concat_ws(' ', p.login, e.data->>'data_level') FROM events e JOIN repositories r ON r.id = e.repository_id
		JOIN people p ON p.id = e.person_id WHERE e.type = 'repository.added' AND r.staging_name = $1 AND r.product_name = $2 AND r.data_level = 'none'`, name, product))

	// Either name, also in other capitals.
	for _, names := range [][2]string{{name, product}, {name, "owner/other-" + id}, {"staging/other-" + id, product}, {strings.ToUpper(name), "owner/other-" + id}, {"staging/other-" + id, strings.ToLower(product)}} {
		_, err := c.as("admin", "repositories", "add", "--host", "github", "--forgejo", names[0], names[1])
		require.ErrorContains(t, err, "already", names)
	}
	require.Equal(t, "1", c.text(count, name, product))
	require.Equal(t, "0", c.text(count, "staging/other-"+id, "owner/other-"+id))
	for _, wrong := range []string{"name", "a/b/c", "https://github.com/a/b", "a/b.git", "a/..", "-a/b", "a/b c", "failures:eu", "a/\u202eb"} {
		_, err := c.as("admin", "repositories", "add", "--host", "github", "--forgejo="+wrong, "owner/other-"+id)
		require.ErrorContains(t, err, "want the name of a repository", wrong)
		_, err = c.as("admin", "repositories", "add", "--host", "github", "--forgejo", "staging/other-"+id, "--", wrong)
		require.ErrorContains(t, err, "want the name of a repository", wrong)
		_, err = c.as("admin", "repositories", "level", wrong, "eu", "why")
		require.ErrorContains(t, err, "want the name of a repository", wrong)
	}

	// The name on the host is enough, and is then the one in Forgejo too.
	out, err = c.as("admin", "repositories", "add", "--host", "github", "Owner/same-"+id)
	require.NoError(t, err)
	require.Contains(t, out, "none      Owner/same-"+id+" (on github)\n")
	require.Equal(t, "Owner/same-"+id, c.text("SELECT staging_name FROM repositories WHERE product_name = $1", "Owner/same-"+id))
	_, err = c.as("admin", "repositories", "add", "--host", "github", "owner/SAME-"+id)
	require.ErrorContains(t, err, "already")
	for _, args := range [][]string{nil, {"owner/a", "owner/b"}} {
		_, err = c.as("admin", append([]string{"repositories", "add", "--host", "github"}, args...)...)
		require.ErrorContains(t, err, "which repository on the product host?")
	}

	out, err = c.as("admin", "repositories", "level", name, "eu", "It", "is", "public")
	require.NoError(t, err)
	require.Contains(t, out, "was none and is now eu")
	require.Contains(t, out, "may see its code: hetzner, mistral\n")
	require.Regexp(t, `set by admin on 20.*: It is public`, out)
	out, err = c.as("admin", "repositories", "level", name, "none", "Closed")
	require.NoError(t, err)
	require.Contains(t, out, "was eu and is now none")
	require.Equal(t, "none>eu It is public,eu>none Closed", c.text(`SELECT string_agg(concat(data->>'before', '>', data->>'data_level', ' ', data->>'reason'), ',' ORDER BY e.id)
		FROM events e JOIN repositories r ON r.id = e.repository_id JOIN people p ON p.id = e.person_id AND p.login = 'admin'
		WHERE e.type = 'repository.data_level_changed' AND r.staging_name = $1`, name))

	_, err = c.as("admin", "repositories", "level", name, "all", "why")
	require.ErrorContains(t, err, "there are none, eu, standard")
	_, err = c.as("admin", "repositories", "level", name, "eu", " ")
	require.ErrorContains(t, err, "a reason is needed")
	_, err = c.as("admin", "repositories", "level", "acme/gone-"+id, "eu", "why")
	require.ErrorContains(t, err, "does not know this repository")

	_, err = c.fixtures.Exec(t.Context(), "INSERT INTO repositories (staging_name, product_name) VALUES ('failures:none', 'failures:none') ON CONFLICT DO NOTHING")
	require.NoError(t, err)
	out, err = c.as("viewer", "repositories")
	require.NoError(t, err)
	require.Contains(t, out, name)
	require.Contains(t, out, "nobody has set the level yet", "that of newCLI")
	require.Contains(t, out, ": Closed")
	require.NotContains(t, out, "failures:")
}

// TestHostOfARepository: criteria 1, 3 and 4 of TASK-68.3.
func TestHostOfARepository(t *testing.T) {
	c := newCLI(t)
	id := uuid.NewString()
	product := "owner/twice-" + id
	_, err := c.as("admin", "repositories", "add", product)
	require.ErrorContains(t, err, "on which product host is it? There are github, git.example")
	for _, unknown := range []string{"gitlab", "https://evil.example", "GitHub"} {
		_, err = c.as("admin", "repositories", "add", "--host", unknown, product)
		require.ErrorContains(t, err, "has no product host", unknown)
	}
	out, err := c.as("admin", "repositories", "add", "--host", "github", product)
	require.NoError(t, err)
	require.Contains(t, out, product+" (on github)")
	_, err = c.as("admin", "repositories", "add", "--host", "git.example", product)
	require.ErrorContains(t, err, "already", "the name in staging is taken")
	out, err = c.as("admin", "repositories", "add", "--host", "git.example", "--forgejo", "staging/twice-"+id, product)
	require.NoError(t, err)
	require.Contains(t, out, "staging/twice-"+id+" (on git.example: "+product+")")
	_, err = c.as("admin", "repositories", "add", "--host", "git.example", "--forgejo", "staging/thrice-"+id, strings.ToUpper(product))
	require.ErrorContains(t, err, "already", "the same one on the same host")
	require.Equal(t, "git.example,github", c.text("SELECT string_agg(product_host, ',' ORDER BY product_host) FROM repositories WHERE product_name = $1", product))
	require.Equal(t, "git.example", c.text("SELECT e.data->>'host' FROM events e JOIN repositories r ON r.id = e.repository_id WHERE e.type = 'repository.added' AND r.staging_name = $1", "staging/twice-"+id))

	// The name in staging counts first, and one on two hosts means neither.
	named := func(name string) string {
		return c.text("SELECT r.product_host FROM repositories r WHERE r.id = (SELECT repository_named($1))", name)
	}
	require.Equal(t, "github", named(product))
	require.Equal(t, "git.example", named("staging/twice-"+id))
	require.Equal(t, "github", named(c.product), "the only one with this name on a host")
	_, err = c.fixtures.Exec(t.Context(), "UPDATE repositories SET staging_name = 'staging/first-' || $1 WHERE staging_name = $2", id, product)
	require.NoError(t, err)
	require.Empty(t, named(product))
	t.Setenv("TADA_REPOSITORY", product)
	_, err = c.as("operator", "item", "comment", "X-1", "x")
	require.ErrorContains(t, err, "on several product hosts")
}

// TestRealModel: criteria 2 and 3 of TASK-21.35.
func TestRealModel(t *testing.T) {
	c := newCLI(t)
	out, err := c.as("viewer", "repositories")
	require.NoError(t, err)
	require.Contains(t, out, "a real model may not work in the general pipeline")
	out, err = c.as("admin", "repositories", "real-model", c.repository, "allow", "The", "canary test")
	require.NoError(t, err)
	require.Contains(t, out, "is allowed in "+c.repository)
	require.Contains(t, out, "The data level is still none")
	out, err = c.as("viewer", "repositories")
	require.NoError(t, err)
	require.Contains(t, out, "a real model may work in the general pipeline")
	require.Regexp(t, `decided by admin on 20.*: The canary test`, out)
	out, err = c.as("admin", "repositories", "real-model", c.repository, "refuse", "It is over")
	require.NoError(t, err)
	require.Contains(t, out, "is refused in "+c.repository)
	require.Contains(t, out, "Runs that were started before go on")
	require.Equal(t, "false>true The canary test,true>false It is over", c.text(`SELECT string_agg(concat(data->>'before', '>', data->>'allowed', ' ', data->>'reason'), ',' ORDER BY e.id)
		FROM events e JOIN repositories r ON r.id = e.repository_id JOIN people p ON p.id = e.person_id AND p.login = 'admin'
		WHERE e.type = 'repository.real_model_changed' AND r.staging_name = $1`, c.repository))

	for want, args := range map[string][]string{
		"want allow or refuse": {c.repository, "yes", "why"}, "a reason is needed": {c.repository, "allow", " "},
		"does not know this repository": {"acme/gone-" + uuid.NewString(), "allow", "why"}, "want the name of a repository": {"failures:eu", "allow", "why"},
	} {
		_, err := c.as("admin", append([]string{"repositories", "real-model"}, args...)...)
		require.ErrorContains(t, err, want)
	}
	require.Equal(t, "false", c.text("SELECT real_model_in_work FROM repositories WHERE staging_name = $1", c.repository))
}

// TestRepositoriesOnlyAdmin: criterion 3 of TASK-36. An agent has only the token
// of its run.
func TestRepositoriesOnlyAdmin(t *testing.T) {
	c := newCLI(t)
	c.assistantOf("admin", "claude")
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	c.tokens["agent"], err = runtoken.Sign(key, runtoken.ModelGateway, time.Hour, runtoken.Claims{RunID: uuid.New(), StepID: uuid.New()})
	require.NoError(t, err)
	for who, why := range map[string]string{
		"viewer": "you need the role admin", "operator": "you need the role admin", "approver": "you need the role admin",
		"claude": "an assistant may not change repositories", "agent": "log in",
	} {
		_, err := c.as(who, "repositories", "add", "--host", "github", "staging/"+who+c.repository[5:])
		require.ErrorContains(t, err, why, who)
		_, err = c.as(who, "repositories", "level", c.repository, "standard", "why")
		require.ErrorContains(t, err, why, who)
		_, err = c.as(who, "repositories", "real-model", c.repository, "allow", "why")
		require.ErrorContains(t, err, why, who)
	}
	require.Equal(t, "none false", c.text("SELECT concat_ws(' ', data_level, real_model_in_work::text) FROM repositories WHERE staging_name = $1", c.repository))
	require.Equal(t, "0", c.text("SELECT count(*) FROM repositories WHERE staging_name LIKE 'staging/%' || $1", c.repository[5:]))
	require.Equal(t, "0", c.text("SELECT count(*) FROM events WHERE type LIKE 'repository.%' AND repository_id = (SELECT id FROM repositories WHERE staging_name = $1)", c.repository))
}

// TestRepositoriesNeedTheirEntry: criterion 4 of TASK-36. Nothing changes when the
// audit log takes no entry.
func TestRepositoriesNeedTheirEntry(t *testing.T) {
	c := newCLI(t)
	admin, err := pgx.Connect(t.Context(), os.Getenv("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	mark := "refuse-" + uuid.NewString()
	// Other packages use the database at the same time, so only for this mark.
	_, err = admin.Exec(t.Context(), `CREATE FUNCTION refuse_entry() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE 'no entry today'; END $$;
		CREATE TRIGGER refuse_entry BEFORE INSERT ON events FOR EACH ROW WHEN (NEW.data::text LIKE '%`+mark+`%') EXECUTE FUNCTION refuse_entry()`)
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx := context.Background() // that of the test has ended
		_, err := admin.Exec(ctx, "DROP TRIGGER refuse_entry ON events; DROP FUNCTION refuse_entry")
		require.NoError(t, err)
		require.NoError(t, admin.Close(ctx))
	})
	_, err = c.as("admin", "repositories", "add", "--host", "github", "staging/"+mark)
	require.ErrorContains(t, err, "the server has a problem")
	require.Equal(t, "0", c.text("SELECT count(*) FROM repositories WHERE staging_name = $1", "staging/"+mark))
	_, err = c.as("admin", "repositories", "level", c.repository, "standard", mark)
	require.ErrorContains(t, err, "the server has a problem")
	_, err = c.as("admin", "repositories", "real-model", c.repository, "allow", mark)
	require.ErrorContains(t, err, "the server has a problem")
	require.Equal(t, "none false", c.text("SELECT concat_ws(' ', data_level, real_model_in_work::text) FROM repositories WHERE staging_name = $1", c.repository))
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestStricterLevelInAnActiveRun: criterion 6 of TASK-36, with the command and
// model-gateway. Only the provider is made up.
func TestStricterLevelInAnActiveRun(t *testing.T) {
	c := newCLI(t)
	run := uuid.New()
	for _, sql := range []string{
		"INSERT INTO work_items (id, repository_id, type, title, body, state) SELECT $1, id, 'bug', 't', 'b', 'in_progress' FROM repositories WHERE staging_name = '" + c.repository + "'",
		"INSERT INTO runs (id, work_item_id, title, body, started_by, base_commit, cost_limit_microeuro, status) SELECT $1, $1, 't', 'b', id, repeat('a', 40), 1000000, 'running' FROM people LIMIT 1",
		"INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'implement')",
	} {
		_, err := c.fixtures.Exec(t.Context(), sql, run)
		require.NoError(t, err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "public.pem"), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "mistral.key"), []byte("made-up"), 0o600))
	token, err := runtoken.Sign(key, runtoken.ModelGateway, time.Hour, runtoken.Claims{RunID: run, StepID: run, Models: []string{"mistral-5-flash"}})
	require.NoError(t, err)
	sent := 0
	client := modelgateway.NewClient()
	client.Transport = transport(func(r *http.Request) (*http.Response, error) {
		sent++
		return &http.Response{StatusCode: http.StatusBadRequest, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}, Request: r}, nil
	})
	gateway := &modelgateway.Gateway{Store: modelgateway.Postgres{Pool: c.pool}, RunTokens: filepath.Join(dir, "public.pem"), Keys: dir, Client: client}
	call := func(text string) (int, string) {
		r := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(`{"model":"mistral-5-flash","max_tokens":100,"messages":[{"role":"user","content":"`+text+`"}]}`))
		r.Header.Set("X-Api-Key", token)
		w := httptest.NewRecorder()
		gateway.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	level := func(level string) {
		t.Helper()
		_, err := c.as("admin", "repositories", "level", c.repository, level, "test")
		require.NoError(t, err)
	}
	level("standard")
	_, answer := call("one")
	require.Equal(t, 1, sent, answer)
	level("none")
	code, answer := call("two")
	require.Equal(t, http.StatusForbidden, code)
	require.Contains(t, answer, "the data level none of the repository does not allow the provider mistral")
	require.Equal(t, 1, sent, "nothing more reached the provider")
	require.Equal(t, "running", c.text("SELECT status FROM runs WHERE id = $1", run))
}

// TestRepositoryChecks: every role sees what tada can check. The levels come from the
// providers, whatever is stored.
func TestRepositoryChecks(t *testing.T) {
	c := newCLI(t)
	name := "staging/checks-" + uuid.NewString()
	_, err := c.as("admin", "repositories", "add", "--host", "github", "--forgejo", name, strings.Replace(name, "staging", "owner", 1))
	require.NoError(t, err)
	out, err := c.as("viewer", "repositories", "checks", name)
	require.NoError(t, err)
	require.Contains(t, out, "Nobody has counted the files yet")
	require.Contains(t, out, "no environment")

	p := languages.All[len(languages.All)-1]
	files, err := json.Marshal(present.Files{All: 2, Languages: []present.Language{{Name: p.Name, Files: 2}}})
	require.NoError(t, err)
	_, err = c.pool.Exec(t.Context(), "INSERT INTO repository_languages (repository_id, commit_sha, files) SELECT id, $2, $3 FROM repositories WHERE staging_name = $1", name, strings.Repeat("a", 40), files)
	require.NoError(t, err)
	out, err = c.as("viewer", "repositories", "checks", name)
	require.NoError(t, err)
	for _, a := range p.Capabilities() {
		require.Contains(t, out, a.Means)
		require.Contains(t, out, a.Work)
	}
	_, err = c.as("viewer", "repositories", "checks", "staging/nobody")
	require.ErrorContains(t, err, "does not know this repository")
}
