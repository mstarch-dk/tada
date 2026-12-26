//go:build credentials

// The branches of deleted runs on a real Forgejo (TASK-18, ADR-0029). Run them
// with `make credentials-test`.
package runcreds

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"tada/internal/pg"
)

// deleter is the value of TADA_TEST_WORKER for a worker that deletes branches.
const deleter = "delete branches"

// TestDeleteBranches is criteria 1 to 3 of TASK-18 without a crash.
func TestDeleteBranches(t *testing.T) {
	b := newBench(t)
	b.quiet(t)
	gone := b.deletedRun(t)
	kept, keptCommit := b.start(), ""
	{
		c := b.issue(kept)
		w := b.clone(c)
		b.works(c, w)
		keptCommit = b.head(c.Branch)
		b.finish(kept.RunID, "failed")
		require.NoError(t, b.End(t.Context(), kept.RunID))
	}
	// A branch whose run the database does not know: perhaps it is the wrong
	// database. TestHundredUsers deletes runs in the same way.
	unknown := Branch(uuid.New())
	require.NoError(t, b.Bot.branch(t.Context(), repository, unknown, "main"))
	keep := []string{Branch(kept.RunID), unknown, "main"}
	// The prepared row can have commits of the deleted run.
	require.NoError(t, b.Bot.branch(t.Context(), repository, candidate, "main"))

	// tada-agent of dev/seed can write to every repository, through a team.
	err := b.DeleteBranches(t.Context())
	require.ErrorIs(t, err, ErrWriters)
	require.Contains(t, err.Error(), "tada-agent")
	b.still(t, append(keep, gone.branches...)...)
	b.withoutAgent(t)

	// An active run can write too.
	active := b.start()
	c := b.issue(active)
	err = b.DeleteBranches(t.Context())
	require.ErrorIs(t, err, ErrWriters)
	require.Contains(t, err.Error(), c.ForgejoUser)
	b.still(t, append(keep, gone.branches...)...)
	b.protected(t, gone.branches...) // without the rule of the run, by the one for all branches
	b.finish(active.RunID, "failed")
	require.NoError(t, b.End(t.Context(), active.RunID))

	// A run that starts while the branches go waits until the rule is back, and
	// then can push to nothing but its own branch.
	next := b.start()
	type result struct {
		c   Credentials
		err error
	}
	issued := make(chan result, 1)
	b.window = func() {
		b.missing(t, everything)
		go func() {
			c, err := b.Issue(t.Context(), next, time.Hour)
			issued <- result{c, err}
		}()
		select {
		case <-issued:
			t.Error("a run got credentials while the rule for all branches was away")
		case <-time.After(3 * time.Second):
		}
	}
	require.NoError(t, b.DeleteBranches(t.Context()))
	b.window = nil
	r := <-issued
	require.NoError(t, r.err)
	n := r.c
	b.rules(t, everything, n.Branch)
	b.still(t, append(keep, n.Branch)...)
	b.absent(t, append(gone.branches, candidate)...)
	b.missing(t, gone.branches[0])
	require.Equal(t, http.StatusNotFound, b.status("GET", fmt.Sprintf("/repos/%s/pulls/%d", repository, gone.pull)))
	require.Equal(t, keptCommit, b.head(Branch(kept.RunID)))
	b.onlyOwn(t, n, Branch(kept.RunID), unknown)
	require.Equal(t, len(gone.branches), b.audit(t, "branch.deleted", gone.run))

	// Criterion 4: nothing keeps the commits, but Forgejo removes them only with
	// git gc (ADR-0029). Here they go at once, which the daily one does after two weeks.
	require.Equal(t, http.StatusOK, b.status("GET", "/repos/"+repository+"/git/commits/"+gone.commit))
	var crons []struct{ Name, Schedule string }
	require.NoError(t, b.owner.call(t.Context(), nil, "GET", "/admin/cron?limit=50", nil, &crons))
	require.Contains(t, crons, struct{ Name, Schedule string }{"git_gc_repos", "@midnight"}, "git gc is not on in dev/compose")
	b.forgejo(t, "git", "-C", "/var/lib/gitea/git/repositories/"+repository+".git", "gc", "--quiet", "--prune=now")
	require.Equal(t, http.StatusNotFound, b.status("GET", "/repos/"+repository+"/git/commits/"+gone.commit))
	require.Equal(t, http.StatusOK, b.status("GET", "/repos/"+repository+"/git/commits/"+keptCommit))

	require.NoError(t, b.DeleteBranches(t.Context()), "a second time")
}

// TestDeleteBranchesAfterCrash: a worker dies while the rule for all branches
// is away. The next run puts it back before it gets access, and the next round
// deletes what is left.
func TestDeleteBranchesAfterCrash(t *testing.T) {
	b := newBench(t)
	b.quiet(t)
	b.withoutAgent(t)
	gone := b.deletedRun(t)

	b.crash(t)
	b.missing(t, everything)
	b.still(t, gone.branches...) // perhaps some, here all
	next := b.start()
	n := b.issue(next)
	b.rules(t, everything, n.Branch)
	b.onlyOwn(t, n, gone.branches[0])
	b.finish(next.RunID, "failed")
	require.NoError(t, b.End(t.Context(), next.RunID))

	b.crash(t)
	require.NoError(t, b.DeleteBranches(t.Context()), "puts the rule back and deletes")
	b.rules(t, everything, n.Branch)
	b.absent(t, gone.branches...)
	require.Equal(t, http.StatusNotFound, b.status("GET", fmt.Sprintf("/repos/%s/pulls/%d", repository, gone.pull)))
}

type deletedRun struct {
	run      uuid.UUID
	branches []string // its own and one of a conflict
	commit   string   // what the agent pushed
	pull     int      // what the agent opened in staging
}

// deletedRun is a run that pushed, opened a pull request and had a conflict,
// and that recordeddata has deleted.
func (b *bench) deletedRun(t *testing.T) deletedRun {
	t.Helper()
	claims := b.start()
	c := b.issue(claims)
	w := b.clone(c)
	b.works(c, w)
	d := deletedRun{run: claims.RunID, commit: b.head(c.Branch)}
	conflict := "conflict/" + claims.RunID.String() + "/" + d.commit[:12]
	require.NoError(t, b.Bot.call(t.Context(), nil, "POST", "/repos/"+repository+"/branches",
		object{"new_branch_name": conflict, "old_ref_name": c.Branch}, nil))
	d.branches = []string{c.Branch, conflict}
	var pull struct{ Number int }
	require.Eventually(t, func() bool {
		return Forgejo{URL: b.Admin.URL, Token: c.ForgejoToken}.call(t.Context(), nil, "POST", "/repos/"+repository+"/pulls",
			object{"head": c.Branch, "base": "main", "title": "t"}, &pull) == nil
	}, 20*time.Second, 200*time.Millisecond)
	d.pull = pull.Number
	b.finish(claims.RunID, "failed")
	require.NoError(t, b.End(t.Context(), claims.RunID))
	b.sql("UPDATE runs SET ended_at = now() - interval '200 days' WHERE id = $1", claims.RunID)
	deleted, err := b.Queries.DeleteExpiredRun(t.Context(), pg.UUID(claims.RunID))
	require.NoError(t, err)
	require.True(t, deleted)
	b.rules(t, c.Branch)
	return d
}

// crash starts a worker that deletes branches, and kills it while the rule for
// all branches is away.
func (b *bench) crash(t *testing.T) {
	t.Helper()
	worker := exec.Command(os.Args[0])
	worker.Env = append(os.Environ(), "TADA_TEST_WORKER="+deleter)
	worker.Stderr = os.Stderr
	out, err := worker.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, worker.Start())
	defer func() { _ = worker.Process.Kill(); _ = worker.Wait() }()
	line, err := bufio.NewReader(out).ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "window\n", line)
}

// quiet ends the runs that other tests left running, since they can write.
func (b *bench) quiet(t *testing.T) {
	t.Helper()
	b.sql("UPDATE runs SET status = 'failed', ended_at = now() WHERE status = 'running'")
	require.NoError(t, b.Sweep(t.Context()))
}

// withoutAgent takes tada-agent out of its team for the test.
func (b *bench) withoutAgent(t *testing.T) {
	t.Helper()
	var teams []struct {
		ID   int
		Name string
	}
	require.NoError(t, b.owner.call(t.Context(), nil, "GET", "/orgs/acme/teams", nil, &teams))
	for _, team := range teams {
		if team.Name == "agents" {
			member := fmt.Sprintf("/teams/%d/members/tada-agent", team.ID)
			require.NoError(t, b.owner.call(t.Context(), nil, "DELETE", member, nil, nil))
			t.Cleanup(func() { require.NoError(t, b.owner.call(context.Background(), nil, "PUT", member, nil, nil)) })
			return
		}
	}
	t.Fatal("dev/seed made no team agents")
}

// onlyOwn shows that the credentials can push to their own branch and to no
// other, and delete none.
func (b *bench) onlyOwn(t *testing.T, c Credentials, others ...string) {
	t.Helper()
	w := b.clone(c)
	b.works(c, w)
	out, err := w.git("fetch", "--quiet", "origin")
	require.NoError(t, err, out)
	for _, other := range append(others, "main") {
		before := b.head(other)
		out, err = w.git("push", "origin", "--force", "HEAD:refs/heads/"+other)
		require.Error(t, err, "pushed to %s: %s", other, out)
		out, err = w.git("push", "origin", ":refs/heads/"+other)
		require.Error(t, err, "deleted %s: %s", other, out)
		require.Equal(t, before, b.head(other))
		require.GreaterOrEqual(t, b.api(c, "DELETE", "/repos/"+repository+"/branches/"+url.PathEscape(other), nil), 400, other)
	}
	out, err = w.git("push", "origin", "HEAD:refs/heads/"+Branch(uuid.New()))
	require.Error(t, err, "made a branch: %s", out)
	out, err = w.git("push", "origin", ":refs/heads/"+c.Branch)
	require.Error(t, err, "deleted its own branch: %s", out)
	b.still(t, c.Branch)
}

// status is the answer of Forgejo to the owner.
func (b *bench) status(method, path string) int {
	b.t.Helper()
	return b.api(Credentials{ForgejoToken: b.owner.Token}, method, path, nil)
}

func (b *bench) still(t *testing.T, branches ...string) {
	t.Helper()
	for _, name := range branches {
		require.Equal(t, http.StatusOK, b.status("GET", "/repos/"+repository+"/branches/"+url.PathEscape(name)), "%s is gone", name)
	}
}

func (b *bench) absent(t *testing.T, branches ...string) {
	t.Helper()
	for _, name := range branches {
		require.Equal(t, http.StatusNotFound, b.status("GET", "/repos/"+repository+"/branches/"+url.PathEscape(name)), "%s is still there", name)
	}
}

// protected: not even tada-bot can delete them.
func (b *bench) protected(t *testing.T, branches ...string) {
	t.Helper()
	for _, name := range branches {
		err := b.Bot.call(t.Context(), nil, "DELETE", "/repos/"+repository+"/branches/"+url.PathEscape(name), nil, nil)
		require.ErrorContains(t, err, "403", name)
	}
}

func (b *bench) rules(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		require.Equal(t, http.StatusOK, b.status("GET", "/repos/"+repository+"/branch_protections/"+url.PathEscape(name)), "no rule %s", name)
	}
}

func (b *bench) missing(t *testing.T, rule string) {
	t.Helper()
	require.Equal(t, http.StatusNotFound, b.status("GET", "/repos/"+repository+"/branch_protections/"+url.PathEscape(rule)), "the rule %s is there", rule)
}

// audit counts entries, as somebody who may read the audit log.
func (b *bench) audit(t *testing.T, kind string, run uuid.UUID) int {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), os.Getenv("ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer pool.Close()
	var n int
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM events WHERE type = $1 AND run_id = $2", kind, run).Scan(&n))
	return n
}

// forgejo runs a command in the container of Forgejo.
func (b *bench) forgejo(t *testing.T, args ...string) {
	t.Helper()
	require.NotEmpty(t, os.Getenv("STACK"), "run this with `make credentials-test`")
	out, err := exec.Command("docker", append([]string{"exec", os.Getenv("STACK") + "-forgejo-1"}, args...)...).CombinedOutput()
	require.NoError(t, err, strings.TrimSpace(string(out)))
}
