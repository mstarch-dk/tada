//go:build staging

// The scenarios on two real Forgejos, with the branch rules of dev/seed, and a
// Postgres with the schema of tada. Run them with `make staging-test`, which
// starts throwaway ones.
package stagingsync

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
)

const (
	org   = "acme"
	admin = "tada-admin" // stands for a person
	bot   = "tada-bot"
	agent = "tada-agent"
)

func TestForgejo(t *testing.T) { scenarios(t, forgejoWorld) }

// host is the API of one Forgejo, for one user.
type host struct {
	url, token string
}

func hostFor(t *testing.T, instance, user string) host {
	t.Helper()
	h := host{url: os.Getenv(instance + "_URL"), token: os.Getenv(instance + "_" + user + "_TOKEN")}
	require.NotEmpty(t, h.token, "run this with `make staging-test`")
	return h
}

func (h host) call(ctx context.Context, method, path string, body, answer any) (int, error) {
	var content io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		content = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, h.url+"/api/v1"+path, content)
	if err != nil {
		return 0, err
	}
	request.Header.Set("Authorization", "token "+h.token)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, err
	}
	defer func() { _ = response.Body.Close() }()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		return 0, err
	}
	if response.StatusCode >= 400 {
		return response.StatusCode, fmt.Errorf("%s %s: %d: %s", method, path, response.StatusCode, text)
	}
	if answer != nil {
		return response.StatusCode, json.Unmarshal(text, answer)
	}
	return response.StatusCode, nil
}

func (h host) must(t *testing.T, method, path string, body, answer any) {
	t.Helper()
	_, err := h.call(t.Context(), method, path, body, answer)
	require.NoError(t, err)
}

type object = map[string]any

var repositories atomic.Int64

// newRepository makes a repository with the same branch rules as the seeded
// ones. The rules come after the first branch, as in dev/seed.
func newRepository(t *testing.T, h host, name string, fill func()) {
	t.Helper()
	h.must(t, "POST", "/orgs/"+org+"/repos", object{"name": name, "private": true, "default_branch": "main"}, nil)
	fill()
	var rules []object
	h.must(t, "GET", "/repos/"+org+"/go-stockroom/branch_protections", nil, &rules)
	require.NotEmpty(t, rules, "the seeded repository has no rules")
	for _, rule := range rules {
		h.must(t, "POST", "/repos/"+org+"/"+name+"/branch_protections", rule, nil)
	}
}

func remote(h host, repository, branch, user string) Remote {
	return Remote{URL: h.url + "/" + org + "/" + repository + ".git", Branch: branch, User: user, Token: h.token}
}

func withLogin(r Remote) string { return (&world{staging: r}).url() }

func forgejoWorld(t *testing.T) *world {
	name := fmt.Sprintf("sync-%d", repositories.Add(1))
	staging, standin := hostFor(t, "FORGEJO", "ADMIN"), hostFor(t, "GITHUB_STANDIN", "ADMIN")
	stagingBot, productBot := hostFor(t, "FORGEJO", "BOT"), hostFor(t, "GITHUB_STANDIN", "BOT")

	host := &forgejoProduct{
		dir: t.TempDir(), path: "/repos/" + org + "/" + name, person: standin, bot: productBot, pulls: map[string]int{},
	}
	gitIn(t, host.dir, "init", "--quiet", "--initial-branch=main")
	gitIn(t, host.dir, "remote", "add", "origin", withLogin(remote(standin, name, "", admin)))
	gitIn(t, host.dir, "remote", "add", "bot", withLogin(remote(productBot, name, "", bot)))
	gitIn(t, host.dir, "remote", "add", "staging", withLogin(remote(stagingBot, name, "", bot)))
	newRepository(t, standin, name, func() {
		writeFiles(t, host.dir, "first", start)
		gitIn(t, host.dir, "push", "--quiet", "origin", "main")
	})
	newRepository(t, staging, name, func() {})

	w := &world{
		staging: remote(stagingBot, name, "staging/main", bot),
		main:    remote(productBot, name, "main", bot),
		product: host,
		agent:   withLogin(remote(hostFor(t, "FORGEJO", "AGENT"), name, "", agent)),
		// Like protect_run in dev/seed/lib.sh, without the protected files.
		admit: func(branch string) {
			staging.must(t, "POST", host.path+"/branch_protections", object{
				"rule_name": branch, "enable_push": true, "enable_push_whitelist": true,
				"push_whitelist_usernames": []string{agent}, "enable_merge_whitelist": true,
			}, nil)
		},
	}
	w.open(t)
	return w
}

// forgejoProduct works only through pull requests, like people and tada on
// GitHub. Nobody can push to main.
type forgejoProduct struct {
	dir    string
	path   string
	person host
	bot    host
	pulls  map[string]int
	count  int

	override bool // merge against the rules, as the owner
}

func (p *forgejoProduct) commit(t *testing.T, change files) string {
	p.count++
	branch := fmt.Sprintf("person/%d", p.count)
	gitIn(t, p.dir, "fetch", "--quiet", "origin")
	gitIn(t, p.dir, "checkout", "--quiet", "-b", branch, "origin/main")
	writeFiles(t, p.dir, "a person's commit", change)
	gitIn(t, p.dir, "push", "--quiet", "origin", branch)
	p.request(t, branch, branch)
	p.person.must(t, "POST", p.pull(branch)+"/reviews", object{"event": "APPROVED", "body": "ok"}, nil)
	// The owner may change protected files, and says so (ADR-0016).
	p.override = true
	require.NoError(t, p.tryMerge(t, p.person, branch, mergeCommit))
	p.override = false
	gitIn(t, p.dir, "fetch", "--quiet", "origin")
	return gitIn(t, p.dir, "rev-parse", "origin/main")
}

func (p *forgejoProduct) request(t *testing.T, id, branch string) {
	t.Helper()
	var pull struct{ Number int }
	// Forgejo knows a pushed branch a moment later.
	require.Eventually(t, func() bool {
		_, err := p.bot.call(t.Context(), "POST", p.path+"/pulls", object{"head": branch, "base": "main", "title": id}, &pull)
		return err == nil
	}, 20*time.Second, 200*time.Millisecond)
	p.pulls[id] = pull.Number
}

func (p *forgejoProduct) open(t *testing.T, id, tree, parent string) {
	gitIn(t, p.dir, "fetch", "--quiet", "origin")
	gitIn(t, p.dir, "fetch", "--quiet", "staging")
	head := gitIn(t, p.dir, "commit-tree", tree, "-p", parent, "-m", "Promote "+id)
	gitIn(t, p.dir, "push", "--quiet", "bot", head+":refs/heads/tada/"+id)
	p.request(t, id, "tada/"+id)
}

func (p *forgejoProduct) edit(t *testing.T, id string, change files) {
	gitIn(t, p.dir, "fetch", "--quiet", "origin")
	gitIn(t, p.dir, "checkout", "--quiet", "-B", "edit", "origin/tada/"+id)
	hash := writeFiles(t, p.dir, "a person's edit", change)
	gitIn(t, p.dir, "push", "--quiet", "origin", "HEAD:tada/"+id)
	// Otherwise the approval that follows could belong to the old commit.
	require.Eventually(t, func() bool {
		var pull struct{ Head struct{ Sha string } }
		_, err := p.person.call(t.Context(), "GET", p.pull(id), nil, &pull)
		return err == nil && pull.Head.Sha == hash
	}, 20*time.Second, 200*time.Millisecond)
}

func (p *forgejoProduct) pull(id string) string {
	return fmt.Sprintf("%s/pulls/%d", p.path, p.pulls[id])
}

func (p *forgejoProduct) merge(t *testing.T, id string, how style) {
	t.Helper()
	p.person.must(t, "POST", p.pull(id)+"/reviews", object{"event": "APPROVED", "body": "ok"}, nil)
	require.NoError(t, p.tryMerge(t, p.person, id, how))
}

// tryMerge waits while Forgejo still looks for conflicts.
func (p *forgejoProduct) tryMerge(t *testing.T, as host, id string, how style) error {
	t.Helper()
	var err error
	for range 100 {
		_, err = as.call(t.Context(), "POST", p.pull(id)+"/merge", object{"Do": string(how), "force_merge": p.override}, nil)
		if err == nil || !strings.Contains(err.Error(), "try again later") {
			return err
		}
		time.Sleep(200 * time.Millisecond)
	}
	return err
}

func (p *forgejoProduct) close(t *testing.T, id string) {
	p.person.must(t, "PATCH", p.pull(id), object{"state": "closed"}, nil)
}

func (p *forgejoProduct) lookup(ctx context.Context, id string) (Promotion, error) {
	if _, opened := p.pulls[id]; !opened {
		return Promotion{}, nil
	}
	var pull struct {
		State  string
		Merged bool
		Commit string `json:"merge_commit_sha"`
	}
	if _, err := p.bot.call(ctx, "GET", p.pull(id), nil, &pull); err != nil {
		return Promotion{}, err
	}
	switch {
	case pull.Merged:
		return Promotion{State: Merged, MergeCommit: pull.Commit}, nil
	case pull.State == "closed":
		return Promotion{State: Closed}, nil
	}
	return Promotion{}, nil
}

// TestResetWithForce records why staging is not reset with a force push.
func TestResetWithForce(t *testing.T) {
	w := forgejoWorld(t)
	w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	path := w.product.(*forgejoProduct).path
	person := hostFor(t, "FORGEJO", "ADMIN")
	name := path[strings.LastIndex(path, "/")+1:]

	dir := t.TempDir()
	gitIn(t, dir, "clone", "--quiet", "--branch", "staging/main", w.url(), ".")
	first := gitIn(t, dir, "rev-parse", "HEAD~1")
	push := func(url string, args ...string) (string, error) {
		return tryGit(dir, append([]string{"push", "--quiet", url}, args...)...)
	}
	asAdmin := withLogin(remote(person, name, "", admin))
	for who, url := range map[string]string{bot: w.url(), admin: asAdmin} {
		out, err := push(url, "--force", first+":refs/heads/staging/main")
		require.Error(t, err, "a force push as %s", who)
		require.Contains(t, out, "protected from force push", who)
		_, err = push(url, "--delete", "staging/main")
		require.Error(t, err, "deleting the branch as %s", who)
	}
	stray := gitIn(t, dir, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "by an agent")
	_, err := push(w.agent, stray+":refs/heads/staging/main")
	require.Error(t, err, "an agent cannot write to staging")

	// Lift the rule for a moment, as the alternative would.
	rule := path + "/branch_protections/" + url.PathEscape("**")
	var saved object
	person.must(t, "GET", rule, nil, &saved)
	person.must(t, "DELETE", rule, nil, nil)
	out, err := push(w.url(), "--force", first+":refs/heads/staging/main")
	require.NoError(t, err, out)
	out, err = push(w.agent, "--force", stray+":refs/heads/staging/main")
	require.NoError(t, err, "in that moment, every agent can write to staging: %s", out)
	person.must(t, "POST", path+"/branch_protections", saved, nil)
	_, err = push(w.agent, "--force", first+":refs/heads/staging/main")
	require.Error(t, err)
	_, err = w.sync.Read(t.Context())
	require.ErrorIs(t, err, ErrDamaged, "the synchronisation notices it")
}

// TestUpToDateRule shows that the product can refuse the merge of a pull
// request whose base moved. GitHub has the same setting for status checks.
func TestUpToDateRule(t *testing.T) {
	w := forgejoWorld(t)
	p := w.product.(*forgejoProduct)
	p.person.must(t, "PATCH", p.path+"/branch_protections/main", object{"block_on_outdated_branch": true}, nil)
	change := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
	w.promote(t, change)
	w.product.commit(t, files{"notes.txt": "second\n"})
	p.person.must(t, "POST", p.pull("a")+"/reviews", object{"event": "APPROVED", "body": "ok"}, nil)
	require.ErrorContains(t, p.tryMerge(t, p.bot, "a", squash), "behind")
}

// TestEvidence uses the real tables: results and approvals belong to a tree.
func TestEvidence(t *testing.T) {
	ctx := t.Context()
	db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = db.Close(context.Background()) }()
	run := uuid.NewString()
	exec := func(sql string, args ...any) error {
		_, err := db.Exec(ctx, sql, args...)
		return err
	}
	for _, sql := range []string{
		`INSERT INTO people (id, issuer, subject, login) VALUES ($1, 'test', $1::uuid::text, 'person')`,
		`INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $1::uuid::text, $1::uuid::text)`,
		`INSERT INTO work_items (id, repository_id, type, title, body, created_by, state) VALUES ($1, $1, 'bug_fix', 't', 'b', $1, 'in_progress')`,
		`INSERT INTO runs (id, work_item_id, title, body, base_commit, cost_limit_microeuro, started_by) VALUES ($1, $1, 't', 'b', repeat('a', 40), 0, $1)`,
		`INSERT INTO steps (id, run_id, name) VALUES ($1, $1, 'gates')`,
		`INSERT INTO artifacts (id, step_id, type, object_key, sha256, size_bytes) VALUES ($1, $1, 'report', $1::uuid::text, repeat('a', 64), 1)`,
	} {
		require.NoError(t, exec(sql, run))
	}
	passed := func(tree string) bool {
		var ok bool
		require.NoError(t, db.QueryRow(ctx, `SELECT EXISTS (SELECT FROM gate_results WHERE tree_hash = $1 AND outcome = 'passed')`, tree).Scan(&ok))
		return ok
	}
	promote := func(change Change) error {
		return exec(`INSERT INTO promotions (run_id, approval_id, tree_hash, staging_commit, repository_id) VALUES ($1, $1, $2, $3, $1)`, run, change.Tree, change.Commit)
	}

	w := forgejoWorld(t)
	tested := w.add(t, run, files{"prices.txt": prices("one", "ONE")})
	require.NoError(t, exec(`INSERT INTO gate_results (step_id, gate, tree_hash, outcome, summary, not_checked, evidence_artifact_id) VALUES ($1, 'tests', $2, 'passed', 's', '{}', $1)`, run, tested.Tree))
	require.NoError(t, exec(`INSERT INTO approvals (id, run_id, tree_hash, decision, is_exception, decided_by) VALUES ($1, $1, $2, 'approved', true, $1)`, run, tested.Tree))
	require.True(t, passed(tested.Tree))

	// The person commits after the gates and the approval.
	w.product.commit(t, files{"prices.txt": prices("seven", "SEVEN")})
	_, err = w.sync.Ready(ctx, run, tested.Tree)
	require.ErrorIs(t, err, ErrStale)
	now := w.resync(t).After.Changes[0]
	require.Equal(t, prices("one", "ONE", "seven", "SEVEN"), w.file(t, now.Commit, "prices.txt"))
	require.False(t, passed(now.Tree), "no result belongs to the new tree")
	var refused *pgconn.PgError
	require.ErrorAs(t, promote(now), &refused)
	require.Equal(t, "promotes_the_approved_tree", refused.ConstraintName)

	// A conflict has everything that a person needs, and fits in the tables.
	w.product.commit(t, files{"prices.txt": prices("one", "eins", "seven", "SEVEN")})
	result := w.resync(t)
	require.Len(t, result.Conflicts, 1)
	require.NoError(t, exec(`UPDATE work_items SET state = 'needs_person' WHERE id = $1`, result.Conflicts[0].ID))
	require.NoError(t, exec(`INSERT INTO events (type, service, run_id, data) VALUES ('staging.conflict', 'test', $1, $2)`, run, result.Conflicts[0]))
}

// TestRunbook follows docs/runbooks/repair-staging.md with the commands that
// are written there.
func TestRunbook(t *testing.T) {
	document, err := os.ReadFile("../../docs/runbooks/repair-staging.md")
	require.NoError(t, err)
	blocks := map[string]string{}
	for _, found := range regexp.MustCompile("(?s)<!-- commands: ([a-z-]+) -->\n```bash\n(.*?)```").FindAllStringSubmatch(string(document), -1) {
		blocks[found[1]] = found[2]
	}
	require.Len(t, blocks, 6)
	follow := func(t *testing.T, w *world, good string, names ...string) string {
		t.Helper()
		script := ""
		for _, name := range names {
			require.Contains(t, blocks, name)
			script += blocks[name]
		}
		cmd := exec.Command("bash", "-euo", "pipefail", "-c", script)
		cmd.Dir = t.TempDir()
		login := w.main
		product := strings.Replace(login.URL, "://", "://"+login.User+":"+login.Token+"@", 1)
		cmd.Env = append(gitEnv(), "PATH="+os.Getenv("PATH"), "STAGING="+w.url(), "PRODUCT="+product, "GOOD="+good)
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s", out)
		return string(out)
	}
	// damage makes a staging with one waiting change and a commit by hand, while
	// the product goes on.
	damage := func(t *testing.T) (*world, Change, string) {
		w := forgejoWorld(t)
		change := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
		dir := t.TempDir()
		gitIn(t, dir, "clone", "--quiet", "--branch", "staging/main", w.url(), ".")
		stray := writeFiles(t, dir, "quick fix by hand", files{"prices.txt": "broken\n"})
		gitIn(t, dir, "push", "--quiet", "origin", "HEAD")
		w.product.commit(t, files{"prices.txt": prices("seven", "SEVEN")})
		_, err := w.sync.Sync(t.Context(), w.product.lookup)
		require.ErrorIs(t, err, ErrDamaged)
		return w, change, stray
	}

	t.Run("A wrong commits", func(t *testing.T) {
		w, change, stray := damage(t)
		shown := strings.Split(follow(t, w, "", "prepare", "look"), "\n")
		require.True(t, strings.HasPrefix(shown[0], stray) && strings.HasSuffix(shown[0], "quick fix by hand"), shown)
		require.True(t, strings.HasPrefix(shown[1], change.Commit) && strings.HasSuffix(shown[1], "Staging: change a"), shown)

		follow(t, w, change.Commit, "prepare", "repair")
		now, err := w.sync.Read(t.Context())
		require.NoError(t, err)
		require.Equal(t, []Change{change}, now.Changes, "the same tree, so its results still count")
		result := w.resync(t)
		require.Equal(t, prices("one", "ONE", "seven", "SEVEN"), w.file(t, result.After.Tip, "prices.txt"))
		kept, err := w.sync.git.IsAncestor(t.Context(), stray, result.After.Tip)
		require.NoError(t, err)
		require.True(t, kept, "the wrong commit is still in the history")
	})
	// withoutRule does something while the rule for all branches is lifted.
	withoutRule := func(t *testing.T, w *world, do func(person host, path string)) {
		t.Helper()
		person := hostFor(t, "FORGEJO", "ADMIN")
		path := w.product.(*forgejoProduct).path
		rule := path + "/branch_protections/" + url.PathEscape("**")
		var saved object
		person.must(t, "GET", rule, nil, &saved)
		person.must(t, "DELETE", rule, nil, nil)
		person.must(t, "DELETE", path+"/branch_protections/"+url.PathEscape("run/a"), nil, nil)
		do(person, path)
		person.must(t, "POST", path+"/branch_protections", saved, nil)
	}
	t.Run("B branch is gone", func(t *testing.T) {
		w := forgejoWorld(t)
		change := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
		withoutRule(t, w, func(person host, path string) {
			dir := t.TempDir()
			gitIn(t, dir, "init", "--quiet")
			// Forgejo never deletes the default branch, so it needs another one.
			writeFiles(t, dir, "other", files{"other.txt": "other\n"})
			gitIn(t, dir, "push", "--quiet", w.url(), "HEAD:refs/heads/other")
			person.must(t, "PATCH", path, object{"default_branch": "other"}, nil)
			// Also the branch of the run, so that only the hash is left.
			gitIn(t, dir, "push", "--quiet", w.url(), "--delete", "run/a", "staging/main")
		})
		_, err := w.sync.Sync(t.Context(), w.product.lookup)
		require.ErrorIs(t, err, ErrNoBranch)

		follow(t, w, change.Commit, "prepare", "find", "restore")
		require.Equal(t, []Change{change}, w.resync(t).After.Changes)
	})
	t.Run("B branch was rewritten", func(t *testing.T) {
		w := forgejoWorld(t)
		change := w.add(t, "a", files{"prices.txt": prices("one", "ONE")})
		withoutRule(t, w, func(host, string) {
			dir := t.TempDir()
			gitIn(t, dir, "init", "--quiet")
			writeFiles(t, dir, "other history", files{"other.txt": "other\n"})
			gitIn(t, dir, "push", "--quiet", "--force", w.url(), "HEAD:refs/heads/staging/main")
		})
		_, err := w.sync.Sync(t.Context(), w.product.lookup)
		require.ErrorIs(t, err, ErrDamaged)

		follow(t, w, change.Commit, "prepare", "find", "repair")
		require.Equal(t, []Change{change}, w.resync(t).After.Changes)
	})
	t.Run("C start over", func(t *testing.T) {
		w, _, _ := damage(t)
		follow(t, w, "", "prepare", "start-over")
		result := w.resync(t)
		require.Empty(t, result.After.Changes)
		require.Equal(t, w.tree(t, result.After.Product), w.tree(t, result.After.Tip))
		require.Equal(t, prices("seven", "SEVEN"), w.file(t, result.After.Tip, "prices.txt"))

		// The waiting change enters again from its branch, which still exists.
		dir := filepath.Join(t.TempDir(), "clone")
		gitIn(t, filepath.Dir(dir), "clone", "--quiet", w.url(), dir)
		base := gitIn(t, dir, "rev-parse", "origin/run/a~1")
		_, conflicts, err := w.sync.Add(t.Context(), "a", "run/a", base)
		require.NoError(t, err)
		require.Empty(t, conflicts)
	})
}
