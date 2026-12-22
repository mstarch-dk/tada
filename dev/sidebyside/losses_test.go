package sidebyside

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/gitclone"
)

// losses are the cases in which a change or a commit could get lost.
func losses(t *testing.T, newHost func(*testing.T) host) {
	t.Helper()
	for name, test := range map[string]func(*testing.T, host){
		"a conflict":                         conflict,
		"two that break only together":       together,
		"the same two without the rule":      togetherWithoutTheRule,
		"a commit on main before the merge":  lateCommit,
		"a commit on the branch of a change": commitOnBranch,
		"the candidate":                      candidate,
	} {
		t.Run(name, func(t *testing.T) { t.Parallel(); test(t, newHost(t)) })
	}
}

// conflict: pages and guard change the same line.
func conflict(t *testing.T, h host) {
	s := night(t, h, row, example, "pages", "total", "guard", "blank")
	require.Len(t, s.left, 1, "known before the morning")
	require.Equal(t, "guard", s.left[0].ID)
	require.Equal(t, []string{"internal/page/page.go"}, s.left[0].Files)

	for _, id := range []string{"pages", "total", "blank"} {
		s.reads(1)
		s.merges(id)
	}
	require.Zero(t, s.measure.Gates, "the others go on, with the results of the night")
	require.Error(t, h.merge(t, "guard", s.first["guard"], "squash"), "the product refuses it")
	s.nothingLost()

	// The agent repairs it: main comes into its branch, and it decides the line.
	dir := t.TempDir()
	run(t, dir, "git", "clone", "--quiet", "--branch", "tada/guard", login(h.remote("tada/guard")), ".")
	_, err := try(dir, "git", "merge", "--quiet", "origin/main")
	require.Error(t, err)
	file := filepath.Join(dir, "internal/page/page.go")
	require.NoError(t, os.WriteFile(file, []byte(run(t, dir, "git", "show", "origin/main:internal/page/page.go")+"\n"), 0o644))
	write(t, dir, "Repair the conflict", edit{"internal/page/page.go", "return (total + size - 1) / size", "return max(0, total+size-1) / size"})
	run(t, dir, "git", "push", "--quiet", "origin", "HEAD")
	s.happened()
	s.merges("guard")
	require.Equal(t, 1, s.measure.Gates)

	main := s.fetch("main")
	for _, id := range []string{"total", "blank"} {
		s.contains(main, id)
	}
	for _, id := range []string{"pages", "guard"} {
		s.contains(main, id+" test")
	}
	require.True(t, judge(t, s.git, main, s.tree(main)), "with the tests of both")
}

// together: git merges both, and the result does not compile.
func together(t *testing.T, h host) {
	s := night(t, h, row, example, "rename", "empty", "pages")
	require.Len(t, s.left, 1, "known before the morning")
	require.Equal(t, "empty", s.left[0].ID)
	require.Empty(t, s.left[0].Files, "git sees no conflict")
	s.merges("rename")
	s.merges("pages")
	s.nothingLost()
}

func togetherWithoutTheRule(t *testing.T, h host) {
	s := night(t, h, free, example, "rename", "empty")
	s.merges("rename")
	s.merges("empty")
	require.Equal(t, 1, s.measure.Unseen)
	main := s.fetch("main")
	require.False(t, judge(t, s.git, main, s.tree(main)), "main is broken, although each change had passed")
}

// lateCommit: a person commits when a change is ready, and tada has not seen it.
func lateCommit(t *testing.T, h host) {
	s := night(t, h, row, example, five...)
	s.merges(five[0])
	for {
		if _, ok := s.ready(five[1]); ok {
			break
		}
		s.step()
	}
	s.commits(work["person"]...)
	require.ErrorContains(t, h.merge(t, five[1], s.waiting[0].Head, "squash"), "behind", "the product refuses it, not tada")
	for _, id := range five[1:] {
		s.merges(id)
	}
	require.Zero(t, s.measure.Unseen)
	s.nothingLost()
	s.contains(s.fetch("main"), "person")
}

// commitOnBranch: a person improves a change while tada brings it up to date.
func commitOnBranch(t *testing.T, h host) {
	s := night(t, h, row, example, five...)
	s.merges(five[0])
	steps, _, err := Row(t.Context(), s.git, s.fetch("main"), s.waiting, func(string) bool { return false })
	require.NoError(t, err)
	theirs := h.commit(t, "tada/"+five[1], work["person"]...)
	require.ErrorIs(t, Update(t.Context(), s.git, h.remote("tada/"+five[1]), steps[0]), gitclone.ErrMoved, "never over the commit of a person")

	s.merges(five[1])
	kept, err := s.git.IsAncestor(t.Context(), theirs, s.fetch("tada/"+five[1]))
	require.NoError(t, err)
	require.True(t, kept)
	for _, id := range five[2:] {
		s.merges(id)
	}
	require.Equal(t, 4, s.measure.Gates, "the results of the night were for the change without that commit")
	require.Zero(t, s.measure.Unseen)
	s.nothingLost()
	s.contains(s.fetch("main"), "person")
}
