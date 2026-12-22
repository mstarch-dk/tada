package sidebyside

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
)

// host is the product: what GitHub does, and what a person does there.
type host interface {
	// remote is a branch, with the login of tada.
	remote(branch string) gitclone.Remote
	// open makes the pull request of the branch tada/<id>, as tada.
	open(t *testing.T, id string)
	// pass reports that CI passed for a commit.
	pass(t *testing.T, commit string)
	// merge approves the pull request and merges it, as a person who saw head.
	merge(t *testing.T, id, head string, how string) error
	close(t *testing.T, id string)
	// commit is the work of a person: on main, or on the branch of a pull request.
	commit(t *testing.T, branch string, edits ...edit) string
	// upToDate is the rule that a branch must contain main before its merge.
	upToDate(t *testing.T, on bool)
}

// edit replaces old by new in a file. Without old, it makes the file.
type edit struct{ file, old, new string }

const stock = "../fixtures/go-stockroom/repo"

// Five independent changes of the fixture, each with a test of its own.
var five = []string{"pages", "total", "restock", "blank", "reasons"}

var work = map[string][]edit{
	"pages": {
		{"internal/page/page.go", "return total / size", "return (total + size - 1) / size"},
		test("page", "last", "if Count(5, 2) != 3 { t.Error(Count(5, 2)) }"),
	},
	"total": {
		{"internal/inventory/total.go", "", "package inventory\n\n// Total returns how many pieces are in stock.\nfunc (inv *Inventory) Total() int {\n\tsum := 0\n\tfor _, item := range inv.items {\n\t\tsum += item.Quantity\n\t}\n\treturn sum\n}\n"},
		test("inventory", "total", `inv, _ := New([]Item{{"a", "A", 1}, {"b", "B", 2}}); if inv.Total() != 3 { t.Error(inv.Total()) }`),
	},
	"restock": {
		{"internal/inventory/restock.go", "", "package inventory\n\n// Add puts n of a known sku in stock.\nfunc (inv *Inventory) Add(sku string, n int) {\n\titem := inv.items[sku]\n\titem.Quantity += n\n\tinv.items[sku] = item\n}\n"},
		test("inventory", "restock", `inv, _ := New([]Item{{"a", "A", 1}}); inv.Add("a", 2); if inv.Quantity("a") != 3 { t.Error(inv) }`),
	},
	"blank": {
		{"internal/inventory/inventory.go", "\t\tif item.Quantity < 0 {", "\t\tif item.SKU == \"\" {\n\t\t\treturn nil, errors.New(\"an item has no SKU\")\n\t\t}\n\t\tif item.Quantity < 0 {"},
		test("inventory", "blank", `if _, err := New([]Item{{"", "A", 1}}); err == nil { t.Error("accepted") }`),
	},
	"reasons": {
		{"internal/supplier/supplier.go", "const MaxAttempts = 3", "const MaxAttempts = 4"},
		test("supplier", "reasons", "if MaxAttempts != 4 { t.Error(MaxAttempts) }"),
	},
	// Changes the same line as pages.
	"guard": {
		{"internal/page/page.go", "return total / size", "return max(0, total) / size"},
		test("page", "guard", "if Count(-4, 2) != 0 { t.Error(Count(-4, 2)) }"),
	},
	// Each passes alone. Together they do not compile, and git sees no conflict.
	"rename": {
		{"internal/inventory/inventory.go", "func (inv *Inventory) Low(", "func (inv *Inventory) AtMost("},
		{"internal/inventory/inventory.go", "// Low returns", "// AtMost returns"},
		{"cmd/stockroom/main.go", "inv.Low(", "inv.AtMost("},
		{"internal/inventory/inventory_test.go", ".Low(", ".AtMost("},
	},
	"empty": {
		{"internal/inventory/empty.go", "", "package inventory\n\n// Empty returns the items that are out of stock.\nfunc (inv *Inventory) Empty() []Item { return inv.Low(0) }\n"},
	},
	"person": {{"NOTES.md", "", "By a person.\n"}},
}

func init() {
	for _, name := range []string{"pages", "guard"} {
		work[name+" test"] = work[name][1:]
	}
}

func test(pkg, name, body string) edit {
	return edit{"internal/" + pkg + "/" + name + "_test.go", "",
		"package " + pkg + "\n\nimport \"testing\"\n\nfunc Test_" + name + "(t *testing.T) {\n\t" + body + "\n}\n"}
}

func try(dir string, args ...string) (string, error) {
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	if args[0] == "git" {
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"), "HOME=/nonexistent", "LC_ALL=C",
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0",
			"GIT_AUTHOR_NAME=Person", "GIT_AUTHOR_EMAIL=person@example.com",
			"GIT_COMMITTER_NAME=Person", "GIT_COMMITTER_EMAIL=person@example.com",
			"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=maintenance.auto", "GIT_CONFIG_VALUE_0=false",
		}
	} else {
		cmd.Env = append(os.Environ(), "GOFLAGS=-trimpath", "GOWORK=off", "GOPROXY=off")
	}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := try(dir, args...)
	require.NoError(t, err, "%v: %s", args, out)
	return out
}

// write commits edits in a working tree.
func write(t *testing.T, dir, message string, edits ...edit) string {
	t.Helper()
	for _, e := range edits {
		path := filepath.Join(dir, e.file)
		text := e.new
		if e.old != "" {
			before, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Contains(t, string(before), e.old)
			text = strings.ReplaceAll(string(before), e.old, e.new)
		}
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
	}
	run(t, dir, "git", "add", "--all")
	run(t, dir, "git", "commit", "--quiet", "--message", message)
	return run(t, dir, "git", "rev-parse", "HEAD")
}

// local is a bare repository that has the rules of the product: a merge needs
// the check on the head, and a branch that contains main.
type local struct {
	bare, dir string
	passed    map[string]bool
	strict    bool
}

func newLocal(t *testing.T) host {
	root := t.TempDir()
	l := &local{bare: filepath.Join(root, "product"), dir: filepath.Join(root, "person"), passed: map[string]bool{}, strict: true}
	run(t, root, "git", "init", "--quiet", "--bare", "--initial-branch=main", l.bare)
	run(t, l.bare, "git", "config", "receive.denyNonFastForwards", "true")
	firstCommit(t, l.dir, l.bare)
	return l
}

// firstCommit makes a clone in dir with the fixture and pushes it.
func firstCommit(t *testing.T, dir, url string) {
	t.Helper()
	require.NoError(t, os.CopyFS(dir, os.DirFS(stock)))
	run(t, dir, "git", "init", "--quiet", "--initial-branch=main")
	run(t, dir, "git", "remote", "add", "origin", url)
	write(t, dir, "first")
	run(t, dir, "git", "push", "--quiet", "origin", "main")
}

func (l *local) remote(branch string) gitclone.Remote {
	return gitclone.Remote{URL: l.bare, Branch: branch}
}
func (l *local) open(*testing.T, string)            {}
func (l *local) close(*testing.T, string)           {}
func (l *local) pass(_ *testing.T, commit string)   { l.passed[commit] = true }
func (l *local) upToDate(_ *testing.T, strict bool) { l.strict = strict }

func (l *local) commit(t *testing.T, branch string, edits ...edit) string {
	t.Helper()
	run(t, l.dir, "git", "fetch", "--quiet", "origin")
	run(t, l.dir, "git", "checkout", "--quiet", "-B", "person", "origin/"+branch)
	hash := write(t, l.dir, "a person's commit", edits...)
	run(t, l.dir, "git", "push", "--quiet", "origin", "HEAD:"+branch)
	return hash
}

func (l *local) merge(t *testing.T, id, head, how string) error {
	t.Helper()
	run(t, l.dir, "git", "fetch", "--quiet", "origin")
	run(t, l.dir, "git", "checkout", "--quiet", "-B", "main", "origin/main")
	branch := "origin/tada/" + id
	if now := run(t, l.dir, "git", "rev-parse", branch); now != head {
		return errors.New("the head moved")
	}
	if !l.passed[head] {
		return errors.New("not all required status checks successful")
	}
	if _, err := try(l.dir, "git", "merge-base", "--is-ancestor", "main", branch); err != nil && l.strict {
		return errors.New("the head branch is behind the base branch")
	}
	args := []string{"git", "merge", "--quiet", "--no-ff", "-m", "Merge " + id, branch}
	if how == "squash" {
		args = []string{"git", "merge", "--quiet", "--squash", branch}
	}
	if out, err := try(l.dir, args...); err != nil {
		run(t, l.dir, "git", "reset", "--quiet", "--hard")
		return errors.New(out)
	}
	if how == "squash" {
		run(t, l.dir, "git", "commit", "--quiet", "-m", "Squash "+id)
	}
	run(t, l.dir, "git", "push", "--quiet", "origin", "main")
	return nil
}

// verdicts are the results of the gates by tree. All tests share them, because
// a result belongs to the tree.
var verdicts sync.Map

type verdict struct {
	once sync.Once
	ok   bool
}

// judge builds and tests a tree. It stands for the gates; how long they take on
// a real product, the clock of the sitting says.
func judge(t *testing.T, git *gitclone.Clone, commit, tree string) bool {
	t.Helper()
	found, _ := verdicts.LoadOrStore(tree, &verdict{})
	v := found.(*verdict)
	v.once.Do(func() {
		var files bytes.Buffer
		require.NoError(t, git.Archive(t.Context(), commit, &files))
		dir := t.TempDir()
		unpack := exec.Command("tar", "-x", "-C", dir)
		unpack.Stdin = &files
		require.NoError(t, unpack.Run())
		_, err := try(dir, "go", "test", "./...")
		v.ok = err == nil
	})
	return v.ok
}
