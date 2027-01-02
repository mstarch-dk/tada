//go:build promotion

package promotion

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/gitclone"
	"tada/internal/pg"
	"tada/internal/producthost"
	"tada/internal/producthost/forgejo"
	"tada/internal/producthost/github"
)

// say is the worker: it gives an answer for every state of the row that has none,
// as often as the gates would try, and returns how many states it looked at. Each
// state must be in the history of candidate, or the worker could not find it.
func (w *world) say(t *testing.T, answer func(item string) (status, reason string)) (looked int) {
	t.Helper()
	places, err := db.New(w.fixtures).ListRowPlacesToTest(t.Context())
	require.NoError(t, err)
	tip, err := w.clone.Fetch(t.Context(), w.keeper.staging(w.row(), candidate), "refs/test/candidate")
	require.NoError(t, err)
	for _, p := range places {
		if p.RepositoryID != pg.UUID(w.id) || w.text(t, `SELECT state FROM row_places WHERE run_id = $1`, p.RunID) != "testing" {
			continue
		}
		looked++
		for _, commit := range []string{p.BaseCommit, p.CommitHash} {
			within, err := w.clone.IsAncestor(t.Context(), commit, tip)
			require.NoError(t, err)
			require.True(t, within, "the worker finds the state through candidate")
		}
		status, reason := answer(w.text(t, `SELECT w.number FROM runs r JOIN work_items w ON w.id = r.work_item_id WHERE r.id = $1`, p.RunID))
		for range map[bool]int{true: 1, false: rowTries}[status == "passed"] {
			w.exec(t, `INSERT INTO row_checks (run_id, number, base_commit, base_tree, commit_hash, tree_hash, image, environment, status, reason, ended_at)
				SELECT $1, 1 + (SELECT count(*) FROM row_checks WHERE run_id = $1), $2, $3, $4, $5, 'i', 'e', $6, $7, now()`,
				p.RunID, p.BaseCommit, p.BaseTree, p.CommitHash, p.TreeHash, status, reason)
		}
	}
	return looked
}

func good(string) (string, string) { return "passed", "" }

// inRow has the state of each change in the row, in its order.
func (w *world) inRow(t *testing.T) string {
	t.Helper()
	return w.text(t, `SELECT coalesce(string_agg(w.number || ' ' || l.state, ', ' ORDER BY l.position), '') FROM row_places l
		JOIN runs r ON r.id = l.run_id JOIN work_items w ON w.id = r.work_item_id WHERE l.repository_id = $1`, w.id)
}

func (w *world) reason(t *testing.T, c change) string {
	t.Helper()
	return w.text(t, `SELECT reason FROM row_places WHERE run_id = $1`, c.run)
}

// tip of the branch of a change on the product: its hash, tree and parents.
func (w *world) tip(t *testing.T, c change) []string {
	t.Helper()
	git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
	return strings.Fields(git(t, w.dir, "log", "-1", "--format=%H %T %P", "FETCH_HEAD"))
}

// shows is a file of candidate.
func (w *world) shows(t *testing.T, file string) string {
	t.Helper()
	git(t, w.dir, "fetch", "--quiet", w.staging.git(w.name), candidate)
	out, err := tryGit(w.dir, "show", "FETCH_HEAD:"+file)
	if err != nil {
		return ""
	}
	return out
}

func rowOf(items []string, states ...string) string {
	var parts []string
	for i, state := range states {
		parts = append(parts, items[len(items)-len(states)+i]+" "+state)
	}
	return strings.Join(parts, ", ")
}

// TestRow is criterion 2 of TASK-30.2 with its part 3: five pull requests are open
// at the same time, and a person merges them one after another. Nobody presses
// "Update branch", and no gate works again after the first merge.
func TestRow(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var changes []change
	var items []string
	for _, line := range []string{"one", "4", "seven", "10", "thirteen"} {
		c := w.deliver(t, realModel, files{"prices.txt": strings.Replace(lines, line+"\n", line+" changed\n", 1)})
		w.approve(t, c)
		changes, items = append(changes, c), append(items, w.itemNumber(t, c))
	}
	w.round(t) // opens them
	w.round(t)
	require.Len(t, w.pulls(t), 5)
	require.Equal(t, rowOf(items, "ready", "testing", "testing", "testing", "testing"), w.inRow(t), "the run itself tested the first one")
	require.Equal(t, 4, w.say(t, good))
	w.round(t)
	require.Equal(t, rowOf(items, "ready", "passed", "passed", "passed", "passed"), w.inRow(t))
	require.Equal(t, 5, strings.Count(w.shows(t, "prices.txt"), "changed"), "candidate has the whole night")
	for _, c := range changes[1:] {
		require.Equal(t, c.Tree, w.tip(t, c)[1], "nothing is updated before its turn")
	}

	for i, c := range changes {
		if i > 0 {
			before := w.tip(t, c)[0]
			main := w.main(t, 1)[0]
			w.round(t)
			require.Equal(t, []string{before, main}, w.tip(t, c)[2:], "a merge commit, so nothing of the branch is lost")
			require.Equal(t, updateMessage(c.run, items[i]), git(t, w.dir, "log", "-1", "--format=%B", "FETCH_HEAD"))
			require.Contains(t, w.events(t, c), "promotion.updated")
			for _, later := range changes[i+1:] {
				require.Equal(t, later.Tree, w.tip(t, later)[1], "only the next one")
			}
			w.approves(t, c)
		}
		require.Zero(t, w.say(t, good), "every tree was tested before the first merge")
		w.mergeAs(t, w.number(t, c), "squash")
		w.round(t)
		w.requireStates(t, c, "merged", "done")
	}
	w.round(t)
	require.Empty(t, w.inRow(t))
	require.Equal(t, 5, strings.Count(git(t, w.dir, "show", w.main(t, 1)[0]+":prices.txt"), "changed"))
	require.Equal(t, "4", w.text(t, `SELECT count(*)::text FROM row_checks c JOIN runs r ON r.id = c.run_id JOIN work_items w ON w.id = r.work_item_id WHERE w.repository_id = $1`, w.id))
}

// approves: the approval in tada is still there after an update.
func (w *world) approves(t *testing.T, c change) {
	t.Helper()
	require.Equal(t, "approved "+c.Tree, w.text(t, `SELECT decision || ' ' || tree_hash FROM approvals WHERE run_id = $1`, c.run))
}

// TestRowLeavesOut: a change that conflicts, or that the gates refuse only together
// with others, stays open as it is, and the others go on. A change that nobody has
// approved is tested too, and nothing of it gets to the product.
func TestRowLeavesOut(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	first := w.deliver(t, realModel, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
	conflicts := w.deliver(t, realModel, files{"prices.txt": strings.Replace(lines, "one", "1", 1)})
	together := w.deliver(t, realModel, files{"together.txt": "x\n"})
	last := w.deliver(t, realModel, files{"last.txt": "x\n"})
	for _, c := range []change{first, conflicts, together, last} {
		w.approve(t, c)
	}
	secret := w.deliver(t, realModel, files{"unapproved.txt": "x\n"})
	w.round(t)
	w.round(t)
	name := func(c change) string { return w.itemNumber(t, c) }
	verdict := func(item string) (string, string) {
		if item == name(together) {
			return "refused", "tests: Failed, but pass on main or are new (1): TestX."
		}
		return "passed", ""
	}
	require.Equal(t, 3, w.say(t, verdict))
	w.round(t)
	// Without the one that is left out, the states after it are new.
	require.Equal(t, 2, w.say(t, verdict))
	w.round(t)
	row := name(first) + " ready, " + name(conflicts) + " conflict, " + name(together) + " refused, " + name(last) + " passed, " + name(secret) + " passed"
	require.Equal(t, row, w.inRow(t))
	require.Contains(t, w.reason(t, conflicts), "the changes before it in the row, "+name(first)+`; both changed ["prices.txt"]`)
	require.Equal(t, "0", w.text(t, `SELECT count(*)::text FROM pull_feedback WHERE repository_id = $1`, w.id), "nobody repairs a conflict with a change that may never be merged")
	require.Contains(t, w.reason(t, together), "the gates refuse it together with "+name(first)+": tests: Failed")
	require.Empty(t, w.shows(t, "together.txt"))
	require.NotEmpty(t, w.shows(t, "last.txt"))
	require.NotEmpty(t, w.shows(t, "unapproved.txt"))

	was := map[change][]string{conflicts: w.tip(t, conflicts), together: w.tip(t, together)}
	w.mergeAs(t, w.number(t, first), "squash")
	w.round(t)
	w.round(t)
	require.Equal(t, w.main(t, 1)[0], w.tip(t, last)[3], "the next one of the row, and not the next one that is open")
	for c, tip := range was {
		w.requireStates(t, c, "open", "in_progress")
		require.Equal(t, tip, w.tip(t, c), "its branch stays as it was")
	}
	require.Contains(t, w.reason(t, conflicts), "together with main;")
	require.Equal(t, "conflict", w.text(t, `SELECT string_agg(kind, ',') FROM pull_feedback WHERE repository_id = $1`, w.id), "now it is one with main")
	for _, c := range []change{conflicts, together, last} {
		w.tip(t, c)
		_, err := tryGit(w.dir, "cat-file", "-e", "FETCH_HEAD:unapproved.txt")
		require.Error(t, err, "nothing that nobody approved is on the product")
	}

	// A rejected change leaves the row, and the row is made anew.
	w.reject(t, last)
	w.round(t)
	w.round(t)
	require.NotContains(t, w.inRow(t), name(last))
	require.Empty(t, w.shows(t, "last.txt"))
}

// TestRowBroken: when main itself does not pass, no change is blamed or updated.
func TestRowBroken(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"a.txt": "x\n"})
	w.approve(t, c)
	w.round(t)
	w.commit(t, files{"broken.txt": "x\n"})
	w.round(t)
	before := w.tip(t, c)
	require.Equal(t, 1, w.say(t, func(string) (string, string) { return "broken", "it does not build" }))
	w.round(t)
	require.Equal(t, w.itemNumber(t, c)+" broken", w.inRow(t))
	require.Contains(t, w.reason(t, c), "does not pass its own checks: it does not build")
	require.Equal(t, before, w.tip(t, c))
	w.commit(t, files{"broken.txt": "repaired\n"})
	w.round(t)
	require.Equal(t, 1, w.say(t, good))
	w.round(t)
	require.NotEqual(t, before, w.tip(t, c), "after the repair, it goes on")
}

// TestRowMeetsAPerson: somebody pushes to the pull request at the last moment. Their
// commit is never lost, and it is tested before the update.
func TestRowMeetsAPerson(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"a.txt": "x\n"})
	w.approve(t, c)
	w.round(t)
	w.commit(t, files{"b.txt": "x\n"})
	w.round(t)
	require.Equal(t, 1, w.say(t, good))
	own := ""
	w.keeper.at = func(p point) error {
		if p == updating && own == "" {
			git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
			git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
			own = w.write(t, "by a person", files{"person.txt": "x\n"})
			git(t, w.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+w.branch(t, c))
		}
		return nil
	}
	w.round(t)
	require.Equal(t, own, w.tip(t, c)[0], "tada did not push over it")
	// The stand-in says a moment after a push which commit a pull request has.
	require.Eventually(t, func() bool { w.round(t); return strings.HasSuffix(w.inRow(t), "testing") }, 20*time.Second, 200*time.Millisecond)
	require.Equal(t, 1, w.say(t, good), "with the commit of the person")
	w.round(t)
	tip := w.tip(t, c)
	require.Equal(t, []string{own, w.main(t, 1)[0]}, tip[2:])
	require.Equal(t, "x", git(t, w.dir, "show", tip[0]+":person.txt"))
}

// TestRowStops: a pause, a rejection at the last moment, and a service that died
// just before or after the update.
func TestRowStops(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"a.txt": "x\n"})
	w.approve(t, c)
	w.round(t)
	w.commit(t, files{"b.txt": "x\n"})
	w.round(t)
	require.Equal(t, 1, w.say(t, good))
	before := w.tip(t, c)

	w.exec(t, `UPDATE repositories SET paused_at = now(), paused_reason = 'test' WHERE id = $1`, w.id)
	w.round(t)
	require.Equal(t, before, w.tip(t, c), "paused")
	w.exec(t, `UPDATE repositories SET paused_at = NULL, paused_reason = NULL WHERE id = $1`, w.id)

	killed := errors.New("killed")
	w.keeper.at = func(p point) error { return map[point]error{updating: killed}[p] }
	require.ErrorIs(t, w.tryRound(t), killed)
	require.Equal(t, before, w.tip(t, c))
	w.keeper.at = nil
	w.round(t)
	after := w.tip(t, c)
	require.Equal(t, before[0], after[2])
	w.round(t)
	require.Equal(t, after, w.tip(t, c), "once is enough")
	require.Equal(t, 1, strings.Count(w.events(t, c), "promotion.updated"))

	w.commit(t, files{"c.txt": "x\n"})
	w.round(t)
	w.say(t, good)
	w.keeper.at = func(p point) error {
		if p == updating {
			w.reject(t, c)
		}
		return nil
	}
	w.round(t)
	require.Equal(t, after, w.tip(t, c), "taken back")
	w.round(t)
	w.requireStates(t, c, "closed", "needs_person")
}

// TestRowSigned: GitHub makes the commit, so that it is signed. A front before the
// stand-in answers the two calls that a Forgejo does not know, with git itself. What
// GitHub really does is in contract_test.go.
func TestRowSigned(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c := w.deliver(t, realModel, files{"a.txt": "x\n"})
	w.approve(t, c)
	w.round(t)
	w.commit(t, files{"b.txt": "x\n"})
	w.round(t)
	require.Equal(t, 1, w.say(t, good))

	target, err := url.Parse(w.productBot.url)
	require.NoError(t, err)
	proxy := httputil.NewSingleHostReverseProxy(target)
	remote := w.productBot.git(w.name)
	dir := filepath.Join(t.TempDir(), "github")
	git(t, ".", "init", "--quiet", "--bare", dir)
	var forced []bool
	front := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/git/commits"):
			var in struct {
				Message, Tree string
				Parents       []string
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			_, _ = tryGit(dir, "fetch", "--quiet", remote, "+refs/*:refs/*")
			args := []string{"commit-tree", in.Tree, "-m", in.Message}
			for _, p := range in.Parents {
				args = append(args, "-p", p)
			}
			hash, err := tryGit(dir, args...)
			if err != nil { // GitHub has no such tree
				http.Error(rw, hash, http.StatusUnprocessableEntity)
				return
			}
			_ = json.NewEncoder(rw).Encode(object{"sha": hash, "tree": object{"sha": in.Tree}, "verification": object{"verified": true}})
		case r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/git/refs/heads/"):
			var in struct {
				SHA   string
				Force bool
			}
			_ = json.NewDecoder(r.Body).Decode(&in)
			forced = append(forced, in.Force)
			_, branch, _ := strings.Cut(r.URL.Path, "/git/refs/heads/")
			if out, err := tryGit(dir, "push", "--quiet", remote, in.SHA+":refs/heads/"+branch); err != nil {
				http.Error(rw, "Update is not a fast forward: "+out, http.StatusUnprocessableEntity)
				return
			}
			_, _ = rw.Write([]byte("{}"))
		default:
			proxy.ServeHTTP(rw, r)
		}
	}))
	t.Cleanup(front.Close)
	host := signing{forgejo.StandIn(front.URL+"/api/v1", w.productBot.url, w.productBot.token), github.New(front.URL+"/api/v1", w.productBot.url, anyToken(w.productBot.token))}
	w.keeper.Host = host

	before := w.tip(t, c)[0]
	w.round(t)
	after := w.tip(t, c)
	require.Equal(t, []string{before, w.main(t, 1)[0]}, after[2:])
	require.Equal(t, "x x@example.com", git(t, w.dir, "log", "-1", "--format=%cn %ce", after[0]), "the commit that the front made")
	require.Equal(t, []bool{false}, forced)
	require.Empty(t, git(t, w.dir, "ls-remote", remote, "refs/tada/*"), "the ref for the files is gone")

	// Somebody was faster: GitHub refuses it, and that is no error.
	err = host.MoveBranch(t.Context(), org+"/"+w.name, w.branch(t, c), before)
	require.ErrorIs(t, err, gitclone.ErrMoved)
	require.Equal(t, after, w.tip(t, c))
}

// signing is a Forgejo that signs as GitHub does.
type signing struct {
	producthost.Host
	producthost.Signer
}

// anyToken is a token of any account, for a server of a test.
type anyToken string

func (a anyToken) Token(context.Context, string) (string, error)  { return string(a), nil }
func (a anyToken) Reader(context.Context, string) (string, error) { return string(a), nil }

// TestRowOtherHistory: somebody replaces the branch of a pull request by one that
// has nothing in common with main. Only that pull request waits for a person.
func TestRowOtherHistory(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	odd, good := w.deliver(t, realModel, files{"odd.txt": "x\n"}), w.deliver(t, realModel, files{"good.txt": "x\n"})
	w.approve(t, odd)
	w.approve(t, good)
	w.round(t)
	w.tip(t, odd)
	alone := git(t, w.dir, "commit-tree", "-m", "without a parent", "FETCH_HEAD^{tree}")
	git(t, w.dir, "push", "--quiet", "--force", "origin", alone+":refs/heads/"+w.branch(t, odd))
	w.requireHead(t, w.number(t, odd), func(now string) bool { return now == alone })
	w.round(t)
	require.Equal(t, w.itemNumber(t, odd)+" conflict, "+w.itemNumber(t, good)+" ready", w.inRow(t))
	require.Contains(t, w.reason(t, odd), "no commit in common with main")
}
