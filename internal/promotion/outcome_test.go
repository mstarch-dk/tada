package promotion

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
	"tada/internal/producthost"
	"tada/internal/producthost/forgejo"
)

func TestPatterns(t *testing.T) {
	host := forgejo.StandIn("http://forgejo/api/v1", "http://forgejo", "t")
	a, b := strings.Repeat("a", 40), strings.Repeat("b", 40)
	// What git revert writes, also for a merge commit, and a squash of two.
	require.Equal(t, []string{a}, revertedCommits("Revert \"x\"\n\nThis reverts commit "+a+"."))
	require.Equal(t, []string{a}, revertedCommits("Revert \"x\"\n\nThis reverts commit "+a+", reversing\nchanges made to "+b+"."))
	require.Equal(t, []string{a, b}, revertedCommits("Revert two (#3)\r\n\r\nThis reverts commit "+a+".\r\nThis reverts commit "+b+".\r\nThis reverts commit "+a+"."))
	require.Empty(t, revertedCommits("Explain\n\n  This reverts commit "+a+"."), "only at the start of a line")
	require.Empty(t, revertedCommits("This reverts commit "+a[:12]+"."), "only a whole hash")

	require.Equal(t, []int32{12}, revertedPulls(host, "Reverts acme/shop#12", "acme/shop"))
	require.Equal(t, []int32{12}, revertedPulls(host, "Reverts ACME/Shop#12\r\n", "acme/shop"))
	require.Equal(t, []int32{12, 7}, revertedPulls(host, "Reverts #12\nReverts #7  \nReverts #12", "acme/shop"))
	require.Empty(t, revertedPulls(host, "Reverts other/shop#12", "acme/shop"), "another repository")
	require.Empty(t, revertedPulls(host, "This Reverts #12", "acme/shop"))
	require.Empty(t, revertedPulls(host, "Reverts #12 and more", "acme/shop"))

	require.Equal(t, []int32{4}, blamedPulls(host, "Fix the total\n\nCaused-by: #4\n"))
	require.Equal(t, []int32{4, 5}, blamedPulls(host, "Caused-by: #4\r\nCaused-by: #5\r\n"))
	require.Empty(t, blamedPulls(host, "Caused-by: #4, I think"))
	require.Empty(t, blamedPulls(host, "caused-by: #4"), "a fixed pattern")
	require.Empty(t, blamedPulls(host, "Caused-by: #0"))
	require.Empty(t, blamedPulls(host, "Caused-by: #99999999999"))
	require.Empty(t, blamedPulls(host, strings.Repeat("x", maxText)+"\nCaused-by: #4"), "a long text is cut")
}

// TestLinks is about the rules of ADR-0018 on links, without GitHub.
func TestLinks(t *testing.T) {
	day := func(n int) time.Time {
		return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(n) * 24 * time.Hour)
	}
	hash := func(c byte) string { return strings.Repeat(string(c), 40) }
	first, second := uuid.New(), uuid.New()
	promotions := []promoted{
		{ID: first, Number: 10, Commits: []string{hash('1')}, Merged: day(0)},
		// A rebase of two commits.
		{ID: second, Number: 11, Commits: []string{hash('2'), hash('3')}, Merged: day(0)},
	}
	revertCommit := func(id int64, at int, commit string, targets ...string) signal {
		return signal{ID: id, Kind: "revert", Commit: commit, Commits: []string{commit}, TargetCommits: targets, At: day(at)}
	}
	revertPull := func(id int64, at int, number int32, commits []string, writes bool, targets ...int32) signal {
		return signal{ID: id, Kind: "revert", Pull: number, Commits: commits, TargetPulls: targets, CanWrite: writes, At: day(at)}
	}
	blame := func(id int64, at int, number int32, writes bool, targets ...int32) signal {
		return signal{ID: id, Kind: "blame", Pull: number, TargetPulls: targets, CanWrite: writes, At: day(at)}
	}

	t.Run("git revert of one commit of a rebase", func(t *testing.T) {
		got := links(promotions, []signal{revertCommit(1, 3, hash('a'), hash('2'))}, nil)
		require.Equal(t, Link{exact, revertsMerged, second}, got.Signals[1])
		require.Equal(t, map[uuid.UUID]Mark{second: {day(3), 1}}, got.Reverted)
	})
	t.Run("the revert button: a pull request and its commit are one revert", func(t *testing.T) {
		got := links(promotions, []signal{
			revertCommit(1, 3, hash('a'), hash('1')),
			revertPull(2, 3, 20, []string{hash('a')}, true, 10),
		}, nil)
		require.Equal(t, exact, got.Signals[1].Link)
		require.Equal(t, exact, got.Signals[2].Link)
		require.Equal(t, map[uuid.UUID]Mark{first: {day(3), 1}}, got.Reverted)
	})
	t.Run("a revert of a revert cancels it, and a third revert counts again", func(t *testing.T) {
		signals := []signal{
			revertCommit(1, 3, hash('a'), hash('1')),
			revertPull(2, 3, 20, []string{hash('a')}, true, 10),
			// The button on #20: its pull request and its commit.
			revertCommit(3, 5, hash('b'), hash('a')),
			revertPull(4, 5, 21, []string{hash('b')}, true, 20),
		}
		got := links(promotions, signals, nil)
		require.Equal(t, cancelled, got.Signals[1].Link)
		require.Equal(t, cancelled, got.Signals[2].Link)
		require.Equal(t, Link{exact, "reverts a revert of the merged change", first}, got.Signals[3])
		require.Empty(t, got.Reverted)

		got = links(promotions, append(signals, revertCommit(5, 7, hash('c'), hash('b'))), nil)
		require.Equal(t, exact, got.Signals[1].Link)
		require.Equal(t, cancelled, got.Signals[3].Link)
		require.Equal(t, map[uuid.UUID]Mark{first: {day(3), 1}}, got.Reverted)
	})
	t.Run("only a pull request with Reverts", func(t *testing.T) {
		// A squash that a person wrote another message for.
		got := links(promotions, []signal{revertPull(1, 3, 20, []string{hash('a')}, true, 10)}, nil)
		require.Equal(t, exact, got.Signals[1].Link)
		require.Contains(t, got.Reverted, first)
	})
	t.Run("Reverts from an author who may not write", func(t *testing.T) {
		got := links(promotions, []signal{revertPull(1, 3, 20, []string{hash('a')}, false, 10)}, nil)
		require.Equal(t, uncertain, got.Signals[1].Link)
		require.Empty(t, got.Reverted)
	})
	t.Run("a text names a pull request that was merged later", func(t *testing.T) {
		got := links(promotions, []signal{revertPull(1, -3, 20, []string{hash('a')}, true, 10)}, nil)
		require.Equal(t, none, got.Signals[1].Link)
	})
	t.Run("a revert of a change of a person", func(t *testing.T) {
		got := links(promotions, []signal{revertCommit(1, 3, hash('a'), hash('9'))}, nil)
		require.Equal(t, none, got.Signals[1].Link)
	})
	t.Run("a commit of tada that tada did not record", func(t *testing.T) {
		got := links(promotions, []signal{revertCommit(1, 3, hash('a'), hash('9'))}, map[string]string{hash('9'): "some-run"})
		require.Equal(t, uncertain, got.Signals[1].Link)
		require.Contains(t, got.Signals[1].Reason, "some-run")
		require.Empty(t, got.Reverted)
	})
	t.Run("Caused-by", func(t *testing.T) {
		got := links(promotions, []signal{
			blame(1, 4, 30, false, 10), // shown, not counted
			blame(2, 6, 31, true, 11, 99),
			blame(3, 2, 32, true, 77), // not a change of tada
		}, nil)
		require.Equal(t, uncertain, got.Signals[1].Link)
		require.Equal(t, first, got.Signals[1].Promotion)
		require.Equal(t, exact, got.Signals[2].Link)
		require.Equal(t, none, got.Signals[3].Link)
		require.Equal(t, map[uuid.UUID]Mark{second: {day(6), 2}}, got.Blamed)
	})
}

// TestRebased tells a rebase from a squash by the commits of the pull request.
func TestRebased(t *testing.T) {
	ctx, dir := t.Context(), t.TempDir()
	run := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(cmd.Environ(), "GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.invalid", "GIT_COMMITTER_NAME=c",
			"GIT_COMMITTER_EMAIL=c@example.invalid", "GIT_AUTHOR_DATE=2027-01-01T10:00:00Z")
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, string(out))
		return strings.TrimSpace(string(out))
	}
	run("init", "--quiet", "--bare")
	tree := run("mktree")
	base := run("commit-tree", tree, "-m", "base")
	one := run("commit-tree", tree, "-p", base, "-m", "one")
	two := run("commit-tree", tree, "-p", one, "-m", "two")
	clone, err := gitclone.Open(ctx, dir)
	require.NoError(t, err)
	last, err := clone.Read(ctx, two)
	require.NoError(t, err)

	commit := func(message string) producthost.PullCommit {
		return producthost.PullCommit{Message: message, Authored: time.Date(2027, 1, 1, 11, 0, 0, 0, time.FixedZone("", 3600))}
	}
	require.Equal(t, []string{one, two}, rebased(ctx, clone, last, []producthost.PullCommit{commit("one"), commit("two\n")}))
	require.Equal(t, []string{two}, rebased(ctx, clone, last, []producthost.PullCommit{commit("first"), commit("two")}), "a squash")
	require.Equal(t, []string{two}, rebased(ctx, clone, last, []producthost.PullCommit{commit("two")}))
	other := commit("one")
	other.Authored = time.Now()
	require.Equal(t, []string{two}, rebased(ctx, clone, last, []producthost.PullCommit{other, commit("two")}))
}
