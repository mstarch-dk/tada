//go:build definitions

// The way of a version from a signed tag on a real Forgejo to a real Postgres.
// Run it with `make definitions-test`, which starts throwaway ones.
package platformconfig

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/definitions"
	"tada/internal/definition"
	"tada/internal/gitclone"
)

type world struct {
	*testing.T
	sync  *Sync
	admin *pgxpool.Pool // the administrator of the database
	dir   string        // the clone of the owner
	key   string
}

func pool(t *testing.T, variable string) *pgxpool.Pool {
	t.Helper()
	require.NotEmpty(t, os.Getenv(variable), "%s; run this with `make definitions-test`", variable)
	p, err := pgxpool.New(t.Context(), os.Getenv(variable))
	require.NoError(t, err)
	t.Cleanup(p.Close)
	return p
}

// repository makes an empty platform-config. Its rules in Forgejo are the
// subject of `make protection-test`; here it has none, as if somebody had
// lifted them.
func newWorld(t *testing.T, name string) *world {
	t.Helper()
	body, err := json.Marshal(map[string]any{"name": name, "private": true, "default_branch": "main"})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, os.Getenv("FORGEJO_URL")+"/api/v1/orgs/acme/repos", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "token "+os.Getenv("FORGEJO_ADMIN_TOKEN"))
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.Equal(t, http.StatusCreated, resp.StatusCode)

	key, public := newKey(t)
	signers, err := ParseSigners("owner 1-50 " + public)
	require.NoError(t, err)
	address := os.Getenv("FORGEJO_URL") + "/acme/" + name + ".git"
	w := &world{T: t, admin: pool(t, "ADMIN_DATABASE_URL"), dir: t.TempDir(), key: key, sync: &Sync{
		Pool: pool(t, "DATABASE_URL"), Signers: signers,
		Remote: gitclone.Remote{URL: address, Branch: "main", User: "tada-bot", Token: os.Getenv("FORGEJO_BOT_TOKEN")},
	}}
	_, err = w.admin.Exec(t.Context(), "TRUNCATE definition_versions")
	require.NoError(t, err)
	git(t, w.dir, "init", "--quiet", "--initial-branch=main")
	git(t, w.dir, "remote", "add", "origin", strings.Replace(address, "://", "://tada-admin:"+os.Getenv("FORGEJO_ADMIN_TOKEN")+"@", 1))
	files, err := Read(definitions.Files)
	require.NoError(t, err)
	for path, content := range files {
		w.write(path, content)
	}
	w.write("README.md", "Not a definition.\n")
	w.commit("main")
	return w
}

func (w *world) write(path, content string) {
	w.Helper()
	name := filepath.Join(w.dir, path)
	require.NoError(w, os.MkdirAll(filepath.Dir(name), 0o750))
	require.NoError(w, os.WriteFile(name, []byte(content), 0o600))
}

// commit pushes everything to a branch.
func (w *world) commit(branch string) string {
	w.Helper()
	git(w.T, w.dir, "add", "--all")
	git(w.T, w.dir, "commit", "--quiet", "--allow-empty", "--message", "x")
	git(w.T, w.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+branch)
	return strings.TrimSpace(git(w.T, w.dir, "rev-parse", "HEAD"))
}

func (w *world) files() Files {
	w.Helper()
	files, err := Read(os.DirFS(w.dir))
	require.NoError(w, err)
	for name := range files {
		if strings.HasPrefix(name, ".git/") || name == "README.md" {
			delete(files, name)
		}
	}
	return files
}

// tag signs HEAD without the checks of `tada definitions sign`.
func (w *world) tag(key, name, sum string) {
	w.Helper()
	sign(w.T, w.dir, key, name, "HEAD", HashLine(sum))
	git(w.T, w.dir, "push", "--quiet", "origin", "refs/tags/"+name)
}

// refuses wants exactly one refusal in the next round, and removes its tag.
func (w *world) refuses(tag, why string) {
	w.Helper()
	refused, err := w.sync.Round(w.Context())
	require.NoError(w, err)
	require.Len(w, refused, 1, "%v", refused)
	require.Equal(w, tag, refused[0].Tag)
	require.Contains(w, refused[0].Why, why)
	git(w.T, w.dir, "push", "--quiet", "origin", ":refs/tags/"+tag)
	git(w.T, w.dir, "tag", "--delete", tag)
}

func (w *world) accepts() {
	w.Helper()
	refused, err := w.sync.Round(w.Context())
	require.NoError(w, err)
	require.Empty(w, refused)
}

// metrics wants what the alerts of the pilot read, and nothing that a stranger wrote.
func (w *world) metrics(refused, changed, unusable, newest int) {
	w.Helper()
	text, err := w.sync.Metrics(w.Context(), time.Unix(7, 0))
	require.NoError(w, err)
	require.Equal(w, fmt.Sprintf(`# TYPE tada_definitions_refused gauge
tada_definitions_refused %d
# TYPE tada_definitions_changed gauge
tada_definitions_changed %d
# TYPE tada_definitions_unusable gauge
tada_definitions_unusable %d
# TYPE tada_definitions_version gauge
tada_definitions_version %d
# TYPE tada_definitions_checked_seconds gauge
tada_definitions_checked_seconds 7
`, refused, changed, unusable, newest), text)
}

func (w *world) count(sql string) (n int) {
	w.Helper()
	require.NoError(w, w.admin.QueryRow(w.Context(), sql).Scan(&n))
	return n
}

func (w *world) signCommand(answer string) (string, error) {
	command := exec.CommandContext(w.Context(), "go", "run", "../../cmd/tada", "definitions", "sign", "--key", w.key, w.dir)
	command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	command.Stdin = strings.NewReader(answer + "\n")
	out, err := command.CombinedOutput()
	return string(out), err
}

func TestVersions(t *testing.T) {
	w := newWorld(t, "definitions-versions")
	ctx := t.Context()
	_, err := w.sync.Current(ctx)
	require.ErrorIs(t, err, ErrNone)
	w.accepts() // merged, and not signed: nothing happens
	require.Zero(t, w.count("SELECT count(*) FROM definition_versions"))

	// The owner signs with the command.
	out, err := w.signCommand("n")
	require.Error(t, err)
	require.Contains(t, out, "nothing was signed")
	out, err = w.signCommand("y")
	require.NoError(t, err, out)
	require.Contains(t, out, "+name: bugfix", "the owner sees what they sign")
	w.accepts()
	first, err := w.sync.Current(ctx)
	require.NoError(t, err)
	require.Equal(t, Version{Number: 1, Commit: strings.TrimSpace(git(t, w.dir, "rev-parse", "HEAD")), SHA256: w.files().SHA256(), Files: w.files()}, first)
	out, err = w.signCommand("y")
	require.Error(t, err)
	require.Contains(t, out, "nothing to sign")

	// A run that begins now follows it, and its manifest says so.
	follows := func(number, want int) Loaded {
		t.Helper()
		followed, err := w.sync.Follow(ctx, number)
		require.NoError(t, err)
		used, err := followed.Used("bugfix")
		require.NoError(t, err)
		require.NotEmpty(t, used)
		for _, d := range used {
			require.Equal(t, want, d.Version, "%v", d)
		}
		return followed
	}
	follows(0, 1)

	// The next version changes one gate. The old one stays readable.
	const gate = "gates/tests.yaml"
	w.write(gate, first.Files[gate]+"# changed\n")
	w.commit("main")
	out, err = w.signCommand("y")
	require.NoError(t, err, out)
	require.Contains(t, out, "+# changed")
	require.NotContains(t, out, "+name: bugfix", "only what is new")
	w.accepts()
	w.accepts() // again: nothing is new
	require.Equal(t, 2, w.count("SELECT count(*) FROM definition_versions"))
	require.Equal(t, 2, w.count("SELECT count(*) FROM events WHERE type = 'definitions.released' AND data->>'commit' IN (SELECT commit_sha FROM definition_versions)"))
	second, err := w.sync.Current(ctx)
	require.NoError(t, err)
	require.Equal(t, 2, second.Number)
	require.Contains(t, second.Files[gate], "# changed")
	old, err := w.sync.Get(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, first, old)
	_, err = w.sync.Get(ctx, 3)
	require.ErrorIs(t, err, ErrNone)

	// A run that began before keeps version 1, and the next one follows version 2.
	require.NotContains(t, follows(1, 1).Files[gate], "# changed")
	require.Contains(t, follows(0, 2).Files[gate], "# changed")
	_, err = w.sync.Follow(ctx, 3)
	require.ErrorIs(t, err, ErrNone)
	require.True(t, NeedsPerson(err))
}

// TestEitherOrder: a version for a newer tada waits for it, and a newer tada for
// its version. Nothing falls back to an older one that it can follow.
func TestEitherOrder(t *testing.T) {
	w := newWorld(t, "definitions-order")
	ctx := t.Context()
	tada := func(good bool, guide string) func(*definition.Set) error { // one that wants a guide, or knows none of this name
		return func(set *definition.Set) error {
			if _, ok := set.Guides[guide]; ok != good {
				return errors.New("this tada cannot run it")
			}
			return nil
		}
	}
	w.tag(w.key, "v1", w.files().SHA256())
	w.accepts()

	// The version first. The old tada goes on with version 1.
	w.sync.Supported = tada(false, "new")
	w.write("guides/new.yaml", strings.Replace(w.files()["guides/bug_fix.yaml"], "name: bug_fix", "name: new", 1))
	w.commit("main")
	w.tag(w.key, "v2", w.files().SHA256())
	refused, err := w.sync.Round(ctx)
	require.NoError(t, err)
	require.Len(t, refused, 1)
	require.Contains(t, refused[0].Why, "this tada cannot run it")
	w.metrics(1, 0, 0, 1)
	next := &Sync{Pool: w.sync.Pool, Signers: w.sync.Signers, Remote: w.sync.Remote, Supported: tada(true, "new")}

	// Then the update, before anybody looked again: it cannot follow version 1.
	_, err = next.Follow(ctx, 0)
	require.ErrorIs(t, err, ErrUnusable)
	require.ErrorContains(t, err, "version 1: this tada cannot run it")
	require.True(t, NeedsPerson(err))
	w.sync = next
	w.accepts() // the refused one arrives by itself
	followed, err := w.sync.Follow(ctx, 0)
	require.NoError(t, err)
	require.Equal(t, 2, followed.Number)
	w.metrics(0, 0, 0, 2)
	_, err = w.sync.Follow(ctx, 1) // a run that began before
	require.ErrorIs(t, err, ErrUnusable)

	// A tada that needs another one still: no run begins, and nobody takes version 1.
	w.sync = &Sync{Pool: next.Pool, Signers: next.Signers, Remote: next.Remote, Supported: tada(true, "newer")}
	w.metrics(0, 0, 1, 2)
}

func TestRefused(t *testing.T) {
	w := newWorld(t, "definitions-refused")
	good := w.files().SHA256()
	stranger, _ := newKey(t)

	git(t, w.dir, "tag", "v1") // of a commit: nobody can sign it
	git(t, w.dir, "push", "--quiet", "origin", "refs/tags/v1")
	w.refuses("v1", "it has no signature")
	git(t, w.dir, "tag", "--annotate", "--message", HashLine(good), "v1")
	git(t, w.dir, "push", "--quiet", "origin", "refs/tags/v1")
	w.refuses("v1", "no SSH signature")
	w.tag(stranger, "v1", good)
	w.refuses("v1", "may not sign")
	w.tag(w.key, "v51", good)
	w.refuses("v51", "may not sign version 51")
	w.tag(w.key, "v1", strings.Repeat("a", 64))
	w.refuses("v1", "was signed")

	// Signed, and never merged.
	git(t, w.dir, "checkout", "--quiet", "-b", "proposal")
	w.commit("proposal")
	w.tag(w.key, "v1", good)
	w.refuses("v1", "not on main")
	git(t, w.dir, "checkout", "--quiet", "main")

	// Merged and signed, and wrong.
	path := "agents/implementer.yaml"
	before := w.files()[path]
	w.write(path, before+"colour: blue\n")
	w.commit("main")
	w.tag(w.key, "v1", w.files().SHA256())
	w.refuses("v1", `"colour" is not allowed here`)
	w.write(path, before)
	require.NoError(t, os.Symlink("implementer.yaml", filepath.Join(w.dir, "agents/link.yaml")))
	w.commit("main")
	w.tag(w.key, "v1", w.files().SHA256())
	w.refuses("v1", "is not a file")
	require.NoError(t, os.Remove(filepath.Join(w.dir, "agents/link.yaml")))
	w.commit("main")
	require.Zero(t, w.count("SELECT count(*) FROM definition_versions"))

	// A good version beside bad ones.
	w.tag(w.key, "v3", good)
	git(t, w.dir, "push", "--quiet", "origin", "refs/tags/v3:refs/tags/v9") // the signature of 3 under another name
	refused, err := w.sync.Round(t.Context())
	require.NoError(t, err)
	require.Equal(t, []Refusal{{"v9", "the signature is for v3"}}, refused)
	w.metrics(1, 0, 0, 3)
	git(t, w.dir, "push", "--quiet", "origin", ":refs/tags/v9")
	require.Equal(t, 1, w.count("SELECT count(*) FROM definition_versions"))

	// The same number again, also with a good signature.
	git(t, w.dir, "push", "--quiet", "origin", ":refs/tags/v3")
	git(t, w.dir, "tag", "--delete", "v3")
	w.commit("main")
	w.tag(w.key, "v3", good)
	w.refuses("v3", "exists already")
	// Without its tag, the version stays.
	w.accepts()
	w.metrics(0, 0, 0, 3)
	current, err := w.sync.Current(t.Context())
	require.NoError(t, err)
	require.Equal(t, 3, current.Number)
}

// TestChangedInPostgres: what somebody writes there without the key is not used.
func TestChangedInPostgres(t *testing.T) {
	w := newWorld(t, "definitions-changed")
	ctx := t.Context()
	w.tag(w.key, "v1", w.files().SHA256())
	w.accepts()
	exec := func(p *pgxpool.Pool, sql string) error {
		_, err := p.Exec(ctx, sql)
		return err
	}
	const change = `UPDATE definition_versions SET files = jsonb_set(files, '{gates/tests.yaml}', '"no gate"')`
	require.ErrorContains(t, exec(w.sync.Pool, change), "permission denied")
	require.ErrorContains(t, exec(w.sync.Pool, "DELETE FROM definition_versions"), "permission denied")

	refuses := func() {
		t.Helper()
		_, err := w.sync.Current(ctx)
		require.ErrorIs(t, err, ErrChanged)
		_, err = w.sync.Follow(ctx, 0)
		require.ErrorIs(t, err, ErrChanged, "a run does not start")
	}
	// A service can add a version, for which it has no signature.
	require.NoError(t, exec(w.sync.Pool, `INSERT INTO definition_versions (version, sha256, commit_sha, files, signed)
		SELECT 2, sha256, commit_sha, files, signed FROM definition_versions`))
	refuses()
	w.metrics(0, 1, 0, 2)
	require.NoError(t, exec(w.admin, "DELETE FROM definition_versions WHERE version = 2"))
	_, err := w.sync.Current(ctx)
	require.NoError(t, err)

	require.NoError(t, exec(w.admin, change)) // the administrator of the database
	refuses()
	// Not even together with the hash.
	require.NoError(t, exec(w.admin, "UPDATE definition_versions SET sha256 = repeat('a', 64)"))
	refuses()

	// Without a key, no version can be good.
	_, err = (&Store{Pool: w.sync.Pool}).Follow(ctx, 0)
	require.ErrorIs(t, err, ErrNobodySigns)
}
