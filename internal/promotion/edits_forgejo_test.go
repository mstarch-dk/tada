//go:build promotion

package promotion

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"tada/internal/producthost/rest"
)

// edited is what is recorded about the code of a merged change: true, false or
// unknown.
func (w *world) edited(t *testing.T, c change) string {
	t.Helper()
	return w.text(t, `SELECT coalesce(m.code_edited::text, 'unknown') FROM outcome_metrics m JOIN promotions p ON p.id = m.promotion_id WHERE p.run_id = $1`, c.run)
}

// personCommits pushes a commit of a person to the pull request of a change.
func (w *world) personCommits(t *testing.T, c change, number int32, content files) {
	t.Helper()
	git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
	git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
	head := w.write(t, "a person's commit", content)
	git(t, w.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+w.branch(t, c))
	w.requireHead(t, number, func(now string) bool { return now == head })
}

// requireHead waits until the stand-in, which reads a push in the background,
// knows the new end of a pull request.
func (w *world) requireHead(t *testing.T, number int32, is func(string) bool) {
	t.Helper()
	require.Eventually(t, func() bool {
		var pull rest.Pull
		return w.person.call(t.Context(), "GET", fmt.Sprintf("%s/pulls/%d", w.path, number), nil, &pull) == nil && is(pull.Head.SHA)
	}, 20*time.Second, 100*time.Millisecond, "the pull request has the new commit")
}

// TestEdited: criterion 6 of TASK-21.25. Only a change of the code by a person
// counts as one, however the pull request was brought up to date and merged.
func TestEdited(t *testing.T) {
	t.Parallel()
	for _, style := range []string{"merge", "squash", "rebase"} {
		t.Run(style, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.keeper.Watch = time.Nanosecond
			for i, test := range []struct {
				name                   string
				moved, updated, person bool
				want                   string
			}{
				{"as approved", false, false, false, "false"},
				{"after Update branch", true, true, false, "false"},
				{"a commit of a person", false, false, true, "true"},
				{"a commit of a person, then Update branch", true, true, true, "true"},
			} {
				// Its own files, because deliver writes whole files.
				c, pull := w.promoted(t, files{fmt.Sprintf("change-%d.txt", i): "a\nb\n"})
				if test.person {
					w.personCommits(t, c, pull.Number, files{fmt.Sprintf("change-%d.txt", i): "a\nB\n"})
				}
				if test.moved {
					w.commit(t, files{fmt.Sprintf("other-%d.txt", i): "x\n"})
				}
				if test.updated {
					var before rest.Pull
					w.person.must(t, "GET", fmt.Sprintf("%s/pulls/%d", w.path, pull.Number), nil, &before)
					w.updateBranch(t, pull.Number)
					w.requireHead(t, pull.Number, func(now string) bool { return now != before.Head.SHA })
				}
				w.mergeAs(t, pull.Number, style)
				w.round(t)
				w.requireStates(t, c, "merged", "done")
				require.Equal(t, test.want, w.edited(t, c), test.name)
				require.Contains(t, w.events(t, c), "promotion.merged promotion.compared", test.name)
			}
		})
	}
}

// TestEditedConflict: main changed the same line, so a person had to say what the
// code is.
func TestEditedConflict(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.keeper.Watch = time.Nanosecond
	c, pull := w.promoted(t, files{"notes.txt": "of tada\n"})
	w.commit(t, files{"notes.txt": "of a person\n"})
	git(t, w.dir, "fetch", "--quiet", "origin", "main", "refs/heads/"+w.branch(t, c))
	main := w.main(t, 1)[0]
	git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
	git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
	_, err := tryGit(w.dir, "merge", "--quiet", main)
	require.Error(t, err, "it conflicts")
	head := w.write(t, "solved", files{"notes.txt": "of tada\n"}) // exactly what tada wrote
	git(t, w.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+w.branch(t, c))
	w.requireHead(t, pull.Number, func(now string) bool { return now == head })
	w.mergeAs(t, pull.Number, "squash")
	w.round(t)
	w.requireStates(t, c, "merged", "done")
	require.Equal(t, "true", w.edited(t, c))
}

// TestEditedUnknown: what cannot be compared stays unknown and holds nothing
// back, and a later look fills it in, as for merges from before this existed.
func TestEditedUnknown(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.keeper.Watch = time.Nanosecond
	c, pull := w.promoted(t, files{"a.txt": "a\n"})
	base := w.text(t, `SELECT base_commit FROM runs WHERE id = $1`, c.run)
	w.exec(t, `UPDATE runs SET base_commit = repeat('0', 40) WHERE id = $1`, c.run)
	w.mergeAs(t, pull.Number, "squash")
	w.round(t)
	w.requireStates(t, c, "merged", "done")
	require.Equal(t, "unknown", w.edited(t, c))
	w.exec(t, `UPDATE runs SET base_commit = $2 WHERE id = $1`, c.run, base)
	w.round(t)
	require.Equal(t, "false", w.edited(t, c))
}
