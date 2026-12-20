package stagingsync

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// style is a way to merge a pull request.
type style string

const (
	mergeCommit style = "merge"
	squash      style = "squash"
	rebase      style = "rebase"
)

// files maps paths to contents; an empty content deletes the file.
type files map[string]string

// product is the git host of the product, with a person who works on it.
type product interface {
	// commit puts a person's change on main.
	commit(t *testing.T, change files) string
	// open makes a pull request with exactly this tree on top of a commit.
	open(t *testing.T, id, tree, parent string)
	// edit adds a person's commit to the pull request.
	edit(t *testing.T, id string, change files)
	merge(t *testing.T, id string, how style)
	close(t *testing.T, id string)
	lookup(ctx context.Context, id string) (Promotion, error)
}

// world is a product, its staging and a Syncer between them.
type world struct {
	sync    *Syncer
	staging Remote
	main    Remote
	product product
	// On Forgejo, tada makes the branch of a run and opens it to the agent.
	agent string // address with the login of the agent
	admit func(branch string)
}

// start is the first commit of the product. The lines are far enough apart to
// be changed without a conflict.
var start = files{
	"prices.txt": "one\n2\n3\n4\n5\n6\nseven\n8\n9\n10\n11\n12\nthirteen\n",
	"notes.txt":  "first\n",
}

// Contents that a change or a person gives to prices.txt.
func prices(replacements ...string) string {
	return strings.NewReplacer(replacements...).Replace(start["prices.txt"])
}

// git runs git in a directory as a person, without the configuration of the
// machine.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := tryGit(dir, args...)
	require.NoError(t, err, "git %v: %s", args, out)
	return out
}

func tryGit(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(gitEnv(), "PATH="+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func gitEnv() []string {
	return []string{
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "HOME=/nonexistent",
		"GIT_AUTHOR_NAME=Person", "GIT_AUTHOR_EMAIL=person@example.com",
		"GIT_COMMITTER_NAME=Person", "GIT_COMMITTER_EMAIL=person@example.com",
		"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=maintenance.auto", "GIT_CONFIG_VALUE_0=false",
	}
}

// writeFiles commits a change in a working tree and returns the commit.
func writeFiles(t *testing.T, dir, message string, change files) string {
	t.Helper()
	for name, content := range change {
		path := filepath.Join(dir, name)
		if content == "" {
			require.NoError(t, os.Remove(path))
			continue
		}
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	gitIn(t, dir, "add", "--all", "--force")
	gitIn(t, dir, "commit", "--quiet", "--message", message)
	return gitIn(t, dir, "rev-parse", "HEAD")
}

// add does what a run does: work on a branch that starts at the tip of staging,
// and then enter staging.
func (w *world) add(t *testing.T, id string, change files) Change {
	t.Helper()
	ctx := t.Context()
	now, err := w.sync.Read(ctx)
	require.NoError(t, err)
	w.branch(t, "run/"+id, now.Tip, change)
	added, conflicts, err := w.sync.Add(ctx, id, "run/"+id, now.Tip)
	require.NoError(t, err)
	require.Empty(t, conflicts)
	return added
}

func (w *world) branch(t *testing.T, name, base string, change files) {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "clone", "--quiet", w.url(), ".")
	gitIn(t, dir, "checkout", "--quiet", "-b", name, base)
	gitIn(t, dir, "push", "--quiet", "origin", name)
	if w.admit != nil {
		w.admit(name)
		gitIn(t, dir, "remote", "set-url", "origin", w.agent)
	}
	writeFiles(t, dir, "work of an agent", change)
	gitIn(t, dir, "push", "--quiet", "origin", name)
}

// url is the address of staging with its login, for git commands of the tests.
func (w *world) url() string {
	if w.staging.User == "" {
		return w.staging.URL
	}
	return strings.Replace(w.staging.URL, "://", "://"+w.staging.User+":"+w.staging.Token+"@", 1)
}

func (w *world) resync(t *testing.T) Result {
	t.Helper()
	result, err := w.sync.Sync(t.Context(), w.product.lookup)
	require.NoError(t, err)
	w.check(t, result.After)
	return result
}

// check compares staging on the host with what Sync said: it starts at the
// product's main, and nothing of an older staging was lost from its history.
func (w *world) check(t *testing.T, want Staging) {
	t.Helper()
	ctx := t.Context()
	now, err := w.sync.Read(ctx)
	require.NoError(t, err)
	require.Equal(t, want, now)
	main, err := w.sync.git.Fetch(ctx, w.main, "refs/test/main")
	require.NoError(t, err)
	require.Equal(t, main, now.Product, "staging is made from the product's main")
}

// promote opens the pull request of a change, after the check that a promotion
// makes.
func (w *world) promote(t *testing.T, change Change) {
	t.Helper()
	ready, err := w.sync.Ready(t.Context(), change.ID, change.Tree)
	require.NoError(t, err)
	now, err := w.sync.Read(t.Context())
	require.NoError(t, err)
	w.product.open(t, change.ID, ready.Tree, now.Product)
}

// file returns a file of a commit that the Syncer has.
func (w *world) file(t *testing.T, commit, name string) string {
	t.Helper()
	out, err := w.sync.git.Run(t.Context(), "cat-file", "blob", commit+":"+name)
	require.NoError(t, err)
	return out
}

func (w *world) tree(t *testing.T, commit string) string {
	t.Helper()
	tree, err := w.sync.git.Resolve(t.Context(), commit+"^{tree}")
	require.NoError(t, err)
	return tree
}

// ids returns the ids of changes, in their order.
func ids(changes []Change) []string {
	var names []string
	for _, change := range changes {
		names = append(names, change.ID)
	}
	return names
}

// localWorld uses two bare repositories instead of git hosts. Like Forgejo,
// staging refuses to rewrite or delete a branch.
func localWorld(t *testing.T) *world {
	root := t.TempDir()
	for _, name := range []string{"staging", "product"} {
		gitIn(t, root, "init", "--quiet", "--bare", "--initial-branch=main", name)
		// Otherwise each push starts a process here that outlives it, and can
		// write while the test removes the directory.
		gitIn(t, filepath.Join(root, name), "config", "maintenance.auto", "false")
		gitIn(t, filepath.Join(root, name), "config", "receive.denyNonFastForwards", "true")
		gitIn(t, filepath.Join(root, name), "config", "receive.denyDeletes", "true")
	}
	host := &localProduct{dir: filepath.Join(root, "person"), pulls: map[string]Promotion{}}
	gitIn(t, root, "init", "--quiet", "--initial-branch=main", "person")
	gitIn(t, host.dir, "remote", "add", "origin", filepath.Join(root, "product"))
	host.commit(t, start)

	w := &world{
		staging: Remote{URL: filepath.Join(root, "staging"), Branch: "staging/main"},
		main:    Remote{URL: filepath.Join(root, "product"), Branch: "main"},
		product: host,
	}
	w.open(t)
	return w
}

// open makes the Syncer and the staging branch.
func (w *world) open(t *testing.T) {
	t.Helper()
	var err error
	w.sync, err = Open(t.Context(), filepath.Join(t.TempDir(), "clone"), w.staging, w.main)
	require.NoError(t, err)
	_, err = w.sync.Create(t.Context())
	require.NoError(t, err)
}

// localProduct does with git what GitHub does with a pull request.
type localProduct struct {
	dir   string
	pulls map[string]Promotion
}

func (p *localProduct) commit(t *testing.T, change files) string {
	hash := writeFiles(t, p.dir, "a person's commit", change)
	gitIn(t, p.dir, "push", "--quiet", "origin", "main")
	return hash
}

func (p *localProduct) open(t *testing.T, id, tree, parent string) {
	// The tree comes from staging, next to the product in the same directory.
	gitIn(t, p.dir, "fetch", "--quiet", "../staging", "staging/main")
	head := gitIn(t, p.dir, "commit-tree", tree, "-p", parent, "-m", "Promote "+id)
	gitIn(t, p.dir, "branch", "tada/"+id, head)
	p.pulls[id] = Promotion{}
}

func (p *localProduct) edit(t *testing.T, id string, change files) {
	gitIn(t, p.dir, "checkout", "--quiet", "tada/"+id)
	writeFiles(t, p.dir, "a person's edit", change)
	gitIn(t, p.dir, "checkout", "--quiet", "main")
}

func (p *localProduct) merge(t *testing.T, id string, how style) {
	branch := "tada/" + id
	switch how {
	case mergeCommit:
		gitIn(t, p.dir, "merge", "--quiet", "--no-ff", "-m", "Merge "+branch, branch)
	case squash:
		gitIn(t, p.dir, "merge", "--quiet", "--squash", branch)
		gitIn(t, p.dir, "commit", "--quiet", "-m", "Squash "+branch)
	case rebase:
		// GitHub makes new commits also when the branch is up to date.
		gitIn(t, p.dir, "rebase", "--quiet", "--force-rebase", "main", branch)
		gitIn(t, p.dir, "commit", "--quiet", "--amend", "-m", "Rebased "+branch)
		gitIn(t, p.dir, "checkout", "--quiet", "main")
		gitIn(t, p.dir, "merge", "--quiet", "--ff-only", branch)
	}
	gitIn(t, p.dir, "push", "--quiet", "origin", "main")
	p.pulls[id] = Promotion{State: Merged, MergeCommit: gitIn(t, p.dir, "rev-parse", "HEAD")}
}

func (p *localProduct) close(_ *testing.T, id string) { p.pulls[id] = Promotion{State: Closed} }

func (p *localProduct) lookup(_ context.Context, id string) (Promotion, error) {
	return p.pulls[id], nil
}
