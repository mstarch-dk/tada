package sidebyside

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// candidate: the branch follows a change that is rejected, one that is amended,
// and one that comes back, without a force push.
func candidate(t *testing.T, h host) {
	s := night(t, h, row, example, five...)
	tip := ""
	publish := func() {
		t.Helper()
		steps, left, err := Row(t.Context(), s.git, s.main, s.waiting, func(string) bool { return false })
		require.NoError(t, err)
		require.Empty(t, left)
		next, err := Candidate(t.Context(), s.git, tip, s.main, steps)
		require.NoError(t, err)
		require.NoError(t, s.git.Push(t.Context(), h.remote("candidate"), next), "never by force")
		if tip = next; len(steps) > 0 {
			require.Equal(t, steps[len(steps)-1].Tree, s.tree(tip), "what the gates of the row test")
		}
		require.True(t, judge(t, s.git, tip, s.tree(tip)))
		again, err := Candidate(t.Context(), s.git, tip, s.main, steps)
		require.NoError(t, err)
		require.Equal(t, tip, again, "nothing to do the second time")
	}
	publish()
	for _, id := range five {
		s.contains(tip, id)
	}

	s.closes("total")
	publish()
	_, err := s.git.Run(t.Context(), "cat-file", "-e", tip+":internal/inventory/total.go")
	require.Error(t, err, "rejected, so it is gone")
	for _, id := range []string{"pages", "restock", "blank", "reasons"} {
		s.contains(tip, id)
	}

	amend := func(id string, edits ...edit) Change {
		h.commit(t, "tada/"+id, edits...)
		return Change{ID: id, Head: s.fetch("tada/" + id)}
	}
	s.waiting[len(s.waiting)-1] = amend("reasons",
		edit{"internal/supplier/supplier.go", "MaxAttempts = 4", "MaxAttempts = 5"},
		edit{"internal/supplier/reasons_test.go", "MaxAttempts != 4", "MaxAttempts != 5"})
	publish()
	content, err := s.git.Run(t.Context(), "cat-file", "blob", tip+":internal/supplier/supplier.go")
	require.NoError(t, err)
	require.Contains(t, content, "MaxAttempts = 5")

	s.waiting = append(s.waiting, amend("total", edit{"NOTES.md", "", "By a person.\n"}))
	publish()
	s.contains(tip, "total")
	s.contains(tip, "person")

	s.waiting = nil
	publish()
	require.Equal(t, s.tree(s.main), s.tree(tip), "without open changes it is main")
}

// TestRevertLosesAChange is why the candidate is not repaired with reverts: git
// takes a change that comes back for merged already, and brings only what is new.
func TestRevertLosesAChange(t *testing.T) {
	l := newLocal(t).(*local)
	git := func(args ...string) string { return run(t, l.dir, append([]string{"git"}, args...)...) }
	git("checkout", "--quiet", "-b", "total")
	write(t, l.dir, "Change total", work["total"]...)
	git("checkout", "--quiet", "-b", "candidate", "main")
	git("merge", "--quiet", "--no-ff", "-m", "with total", "total")
	git("revert", "--no-edit", "--mainline", "1", "HEAD") // rejected

	git("checkout", "--quiet", "total")
	write(t, l.dir, "Amend total", work["person"]...)
	git("checkout", "--quiet", "candidate")
	git("merge", "--quiet", "--no-ff", "-m", "with total again", "total")
	require.FileExists(t, l.dir+"/NOTES.md", "the amendment arrived")
	require.NoFileExists(t, l.dir+"/internal/inventory/total.go", "the change itself did not, and git said nothing")
}
