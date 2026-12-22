//go:build sidebyside

package sidebyside

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
)

// TestPlumbing measures what tada itself needs around each merge, without the
// gates, CI and reading of a project. It runs alone, not beside the sittings.
func TestPlumbing(t *testing.T) {
	t.Run("small, 5 open", func(t *testing.T) { plumbing(t, 0, 5) })
	t.Run("10000 files, 10 open", func(t *testing.T) { plumbing(t, 10_000, 10) })
}

func plumbing(t *testing.T, files, open int) {
	ctx := t.Context()
	h := newForgejo(t).(*forgejo)
	h.upToDate(t, true)
	if files > 0 {
		var more []edit
		for i := range files {
			more = append(more, edit{fmt.Sprintf("data/%03d/%05d.txt", i/100, i), "", fmt.Sprintf("line %d\n", i)})
		}
		h.commit(t, "main", more...)
	}
	git, err := gitclone.Open(ctx, filepath.Join(t.TempDir(), "clone"), h.remote("main"))
	require.NoError(t, err)
	took := map[string][]time.Duration{}
	timed := func(what string, do func()) {
		t.Helper()
		began := time.Now()
		do()
		took[what] = append(took[what], time.Since(began))
	}
	fetch := func(branch string) string {
		hash, err := git.Fetch(ctx, h.remote(branch), "refs/side/"+branch)
		require.NoError(t, err)
		return hash
	}
	main := fetch("main")

	dir := t.TempDir()
	run(t, dir, "git", "clone", "--quiet", "--branch", "main", login(h.remote("main")), ".")
	var waiting []Change
	for i := range open {
		id := fmt.Sprintf("change-%d", i)
		run(t, dir, "git", "checkout", "--quiet", "-B", id, "origin/main")
		head := write(t, dir, id, edit{id + ".txt", "", id + "\n"})
		timed("open a pull request", func() {
			run(t, dir, "git", "push", "--quiet", "origin", "HEAD:refs/heads/tada/"+id)
			h.open(t, id)
		})
		h.pass(t, head)
		waiting = append(waiting, Change{ID: id, Head: head})
	}
	calculate := func() []Step {
		var steps []Step
		timed("calculate the row", func() {
			var left []Left
			steps, left, err = Row(ctx, git, main, waiting, func(string) bool { return false })
			require.NoError(t, err)
			require.Empty(t, left)
		})
		return steps
	}
	for _, change := range waiting {
		fetch("tada/" + change.ID)
	}
	calculate()
	for {
		next := waiting[0]
		timed("approve and merge (a person)", func() { require.NoError(t, h.merge(t, next.ID, next.Head, "squash")) })
		if waiting = waiting[1:]; len(waiting) == 0 {
			break
		}
		began := time.Now()
		timed("read main and all branches", func() {
			main = fetch("main")
			for i, change := range waiting {
				waiting[i].Head = fetch("tada/" + change.ID)
			}
		})
		step := calculate()[0]
		timed("push the update", func() { require.NoError(t, Update(ctx, git, h.remote("tada/"+step.ID), step)) })
		waiting[0].Head = step.Commit
		took["TOTAL after a merge"] = append(took["TOTAL after a merge"], time.Since(began))
		h.pass(t, step.Commit)
	}
	names := make([]string, 0, len(took))
	for name := range took {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		all := slices.Sorted(slices.Values(took[name]))
		t.Logf("%-30s median %6v, most %6v, of %d", name, all[len(all)/2].Round(time.Millisecond), all[len(all)-1].Round(time.Millisecond), len(all))
	}
	load, _ := os.ReadFile("/proc/loadavg")
	t.Logf("load of the machine: %s", load)
}
