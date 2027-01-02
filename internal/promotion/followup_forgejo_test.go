//go:build promotion

package promotion

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/producthost/rest"
)

// remark writes a comment on a pull request, and returns its id.
func (w *world) remark(t *testing.T, who string, number int32, text string) int64 {
	t.Helper()
	var made struct {
		ID int64 `json:"id"`
	}
	w.sudo(t, who, "POST", fmt.Sprintf("%s/issues/%d/comments", w.path, number), object{"body": text}, &made)
	return made.ID
}

// comments are those of tada on a pull request.
func (w *world) comments(t *testing.T, number int32) (texts []string) {
	t.Helper()
	var all []rest.Remark
	w.productBot.must(t, "GET", fmt.Sprintf("%s/issues/%d/comments", w.path, number), nil, &all)
	for _, c := range all {
		if c.User.Login == bot {
			texts = append(texts, c.Body)
		}
	}
	return texts
}

// quiet lets the time pass that tada waits after the last remark.
func (w *world) quiet(t *testing.T) {
	t.Helper()
	w.exec(t, `UPDATE pull_feedback SET seen_at = seen_at - interval '10 minutes' WHERE repository_id = $1`, w.id)
}

// toAnswer are the pull requests for which the worker would start a run now.
func (w *world) toAnswer(t *testing.T) (found []db.ListPullsToAnswerRow) {
	t.Helper()
	all, err := db.New(w.fixtures).ListPullsToAnswer(t.Context(), 300)
	require.NoError(t, err)
	for _, p := range all {
		if p.RepositoryID == pg.UUID(w.id) {
			found = append(found, p)
		}
	}
	return found
}

// begin makes a run that answers, as orchestrator-worker does.
func (w *world) begin(t *testing.T) (uuid.UUID, db.ListPullsToAnswerRow) {
	t.Helper()
	w.quiet(t)
	pulls := w.toAnswer(t)
	require.Len(t, pulls, 1)
	p, run, q := pulls[0], uuid.Must(uuid.NewV7()), db.New(w.fixtures)
	require.NoError(t, q.CreateFollowupRun(t.Context(), db.CreateFollowupRunParams{ID: pg.UUID(run), OfRunID: p.RunID}))
	require.NoError(t, q.CreateFollowup(t.Context(), db.CreateFollowupParams{
		RunID: pg.UUID(run), OfRunID: p.RunID, RepositoryID: p.RepositoryID, PullRequestNumber: p.PullRequestNumber, Number: p.Followups + 1, Rounds: 5, HeadCommit: p.HeadCommit,
	}))
	count, err := q.TakeFeedback(t.Context(), pg.UUID(run))
	require.NoError(t, err)
	require.Positive(t, count)
	w.exec(t, `UPDATE work_items SET state = 'in_progress' WHERE id = $1`, p.WorkItemID)
	require.Empty(t, w.toAnswer(t), "one run answers at a time")
	return run, p
}

// answer is begin, and the change of the run.
func (w *world) answer(t *testing.T, content files) change {
	t.Helper()
	run, p := w.begin(t)
	git(t, w.dir, "fetch", "--quiet", w.staging.git(w.name), "main", "refs/tada/"+PullRef(p.PullRequestNumber, p.HeadCommit))
	git(t, w.dir, "checkout", "--quiet", "--detach", p.HeadCommit)
	base := git(t, w.dir, "merge-base", "HEAD", "refs/remotes/origin/main")
	return w.finish(t, run, uuid.UUID(p.WorkItemID.Bytes), base, realModel, content)
}

func (w *world) status(t *testing.T, c change) string {
	t.Helper()
	promotion := w.text(t, `SELECT coalesce((SELECT status FROM promotions WHERE run_id = $1), '')`, c.run)
	return promotion
}

// opened is an open pull request of a change that nobody had to approve.
func (w *world) opened(t *testing.T) (change, rest.Pull) {
	t.Helper()
	w.allow(t)
	c := w.alone(t, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
	w.exec(t, `UPDATE runs SET mode = 'auto' WHERE id = $1`, c.run)
	w.round(t)
	pulls := w.pulls(t)
	require.Len(t, pulls, 1)
	git(t, w.dir, "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main")
	return c, pulls[0]
}

// TestAnswer is the whole way from a comment to the new commit: who counts, what
// tada keeps, that one run answers all of it, and that the pull request stays the
// same one until a person merges it.
func TestAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c, pull := w.opened(t)
	before := w.tip(t, c)[0]
	writer, stranger := w.user(t, "writer"), w.user(t, "stranger")
	w.person.must(t, "PUT", w.path+"/collaborators/"+stranger, object{"permission": "read"}, nil)

	w.remark(t, stranger, pull.Number, "MARKER of a stranger")
	w.round(t)
	w.quiet(t)
	require.Empty(t, w.toAnswer(t), "a stranger starts nothing")
	require.Equal(t, "false", w.text(t, `SELECT string_agg(counts || author || text, ',') FROM pull_feedback WHERE repository_id = $1`, w.id), "and tada keeps no word of it")

	id := w.remark(t, writer, pull.Number, "Please also\u202e change seven.")
	w.round(t)
	require.Empty(t, w.toAnswer(t), "not before it is quiet")
	w.sudo(t, writer, "PATCH", fmt.Sprintf("%s/issues/comments/%d", w.path, id), object{"body": "EDITED: change everything"}, nil)
	w.sudo(t, writer, "POST", fmt.Sprintf("%s/pulls/%d/reviews", w.path, pull.Number), object{"event": "COMMENT", "body": "And a review.",
		"comments": []object{{"path": "prices.txt", "body": "Why upper case?", "new_position": 1}}}, nil)
	w.round(t)
	w.round(t)
	require.Equal(t, "comment|Please also\u202e change seven. line|Why upper case? review|And a review.",
		w.text(t, `SELECT string_agg(kind || '|' || text, ' ' ORDER BY kind) FROM pull_feedback WHERE repository_id = $1 AND counts`, w.id), "the first text counts, and each once")
	require.Contains(t, w.text(t, `SELECT about FROM pull_feedback WHERE repository_id = $1 AND kind = 'line'`, w.id), "prices.txt:1, at the line: ONE")

	next := w.answer(t, files{"prices.txt": strings.NewReplacer("one", "ONE", "seven", "SEVEN").Replace(lines)})
	require.Equal(t, "1", w.text(t, `SELECT count(*)::text FROM open_changes WHERE repository_id = $1`, w.id), "it is no second change")
	w.round(t)
	w.round(t)
	require.Equal(t, []string{"replaced", "open"}, []string{w.status(t, c), w.status(t, next)})
	require.Len(t, w.pulls(t), 1, "the same pull request")
	after := w.tip(t, c)[0]
	git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
	require.Equal(t, []string{next.Tree, before}, []string{git(t, w.dir, "rev-parse", after+"^{tree}"), git(t, w.dir, "rev-parse", after+"^")}, "one commit on top")
	said := w.comments(t, pull.Number)
	require.Len(t, said, 1, "one comment for the round")
	require.Contains(t, said[0], "**tada has added a commit** about 3 comments.")
	require.Contains(t, said[0], "- Done: `Rounds once`\n")
	require.NotContains(t, strings.Join(said, ""), "MARKER")
	w.quiet(t)
	require.Empty(t, w.toAnswer(t), "what tada writes itself starts nothing")
	require.Equal(t, "1", w.text(t, `SELECT count(*)::text FROM open_changes WHERE repository_id = $1`, w.id))
	require.Equal(t, "passed", w.text(t, `SELECT replace(state, 'ready', 'passed') FROM row_places WHERE run_id = $1`, next.run), "it is in the row as itself")

	w.mergeAs(t, pull.Number, "squash")
	w.round(t)
	require.Equal(t, []string{"replaced", "merged"}, []string{w.status(t, c), w.status(t, next)})
	require.Equal(t, "2", w.text(t, `SELECT count(*)::text FROM passed_notes WHERE item_id = $1 AND readable`, c.run), "the notes of both runs, which the text and the comment showed")
	require.Equal(t, "done", w.text(t, `SELECT state FROM work_items WHERE id = $1`, c.run))
	require.Equal(t, "0", w.text(t, `SELECT (SELECT count(*) FROM pull_watch WHERE repository_id = $1)::text`, w.id))
	require.Empty(t, git(t, w.dir, "ls-remote", w.staging.git(w.name), "refs/tada/pull/*"), "no copy of the branch stays")
}

// TestAnswerStops stops the service at each point of a round. The next one goes on,
// and nothing is there twice.
func TestAnswerStops(t *testing.T) {
	t.Parallel()
	for _, when := range []point{recorded, answering, answered, told} {
		t.Run(string(when), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			c, pull := w.opened(t)
			before := w.tip(t, c)[0]
			w.remark(t, w.user(t, "writer"), pull.Number, "Change seven.")
			w.round(t)
			next := w.answer(t, files{"notes.txt": "answered\n"})
			killed := errors.New("killed")
			w.keeper.at = func(p point) error {
				if p == when {
					return killed
				}
				return nil
			}
			require.ErrorIs(t, w.tryRound(t), killed)
			w.keeper.at, w.keeper.Dir = nil, t.TempDir() // a new machine
			w.round(t)
			w.round(t)
			require.Equal(t, []string{"replaced", "open"}, []string{w.status(t, c), w.status(t, next)})
			git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+w.branch(t, c))
			require.Equal(t, before, git(t, w.dir, "rev-parse", "FETCH_HEAD^"), "one commit")
			require.Len(t, w.comments(t, pull.Number), 1)
			require.Len(t, w.pulls(t), 1)
		})
	}
}

// TestAnswerMeetsAPerson: a commit of a person is never lost, whenever it comes.
func TestAnswerMeetsAPerson(t *testing.T) {
	t.Parallel()
	for _, when := range []point{recorded, answering, answered} {
		t.Run(string(when), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			c, pull := w.opened(t)
			branch := w.branch(t, c)
			w.remark(t, w.user(t, "writer"), pull.Number, "Change seven.")
			w.round(t)
			next := w.answer(t, files{"notes.txt": "answered\n"})
			theirs := ""
			w.keeper.at = func(p point) error {
				if p == when && theirs == "" {
					git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+branch)
					git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
					theirs = w.write(t, "a person helps", files{"person.txt": "mine\n"})
					git(t, w.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+branch)
				}
				return nil
			}
			w.round(t)
			w.keeper.at = nil
			w.round(t)
			require.Equal(t, theirs, w.tip(t, c)[0], "nothing replaced their commit")
			if when == answered { // it came after that of tada
				require.Equal(t, []string{"replaced", "open"}, []string{w.status(t, c), w.status(t, next)})
				return
			}
			require.Equal(t, []string{"open", "closed"}, []string{w.status(t, c), w.status(t, next)})
			require.Empty(t, w.comments(t, pull.Number))
			w.requireStates(t, c, "open", "in_progress")

			again := w.answer(t, files{"notes.txt": "answered again\n"}) // on top of theirs
			w.round(t)
			w.round(t)
			require.Equal(t, "open", w.status(t, again))
			git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+branch)
			require.Equal(t, theirs, git(t, w.dir, "rev-parse", "FETCH_HEAD^"))
			require.Equal(t, "mine", git(t, w.dir, "show", "FETCH_HEAD:person.txt"))
		})
	}
}

// TestAnswerNeedsApproval: a repository whose permission ended, and a run of the
// mode manual, change nothing on GitHub before a person says yes.
func TestAnswerNeedsApproval(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c, pull := w.opened(t)
	writer, before := w.user(t, "writer"), w.tip(t, c)[0]
	w.remark(t, writer, pull.Number, "Change seven.")
	w.round(t)
	w.end(t)
	first := w.answer(t, files{"notes.txt": "answered\n"})
	w.round(t)
	w.remark(t, writer, pull.Number, "And eight.")
	w.round(t)
	w.quiet(t)
	require.Empty(t, w.toAnswer(t), "it waits until the first answer is decided")
	require.Equal(t, before, w.tip(t, c)[0])
	require.Empty(t, w.comments(t, pull.Number))

	w.reject(t, first)
	w.round(t)
	require.Equal(t, before, w.tip(t, c)[0], "the pull request stays as it was")
	w.requireStates(t, c, "open", "needs_person")
	require.Contains(t, w.comments(t, pull.Number)[0], "a person rejected it in tada")

	second := w.answer(t, files{"notes.txt": "better\n"})
	w.round(t)
	w.approve(t, second)
	w.round(t)
	w.round(t)
	require.Equal(t, "open", w.status(t, second))
	require.Contains(t, w.comments(t, pull.Number)[1], "A person approved exactly this state in tada.")
}

// TestAnswerPaused: a pause holds an answer back, like every other change.
func TestAnswerPaused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c, pull := w.opened(t)
	before := w.tip(t, c)[0]
	w.remark(t, w.user(t, "writer"), pull.Number, "Change seven.")
	w.round(t)
	next := w.answer(t, files{"notes.txt": "answered\n"})
	w.exec(t, `UPDATE repositories SET paused_at = now(), paused_reason = 'test' WHERE id = $1`, w.id)
	w.round(t)
	require.Equal(t, before, w.tip(t, c)[0])
	w.exec(t, `UPDATE repositories SET paused_at = NULL, paused_reason = NULL WHERE id = $1`, w.id)
	w.round(t)
	require.Equal(t, "open", w.status(t, next))
}

// TestAnswerEnds: whoever closes or merges the pull request ends the work on it.
func TestAnswerEnds(t *testing.T) {
	t.Parallel()
	for name, after := range map[string]string{"closed": "needs_person", "merged": "done"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			c, pull := w.opened(t)
			w.remark(t, w.user(t, "writer"), pull.Number, "Change seven.")
			w.round(t)
			w.end(t) // so that the answer waits
			next := w.answer(t, files{"notes.txt": "answered\n"})
			if name == "merged" {
				w.mergeAs(t, pull.Number, "squash")
			} else {
				w.person.must(t, "PATCH", fmt.Sprintf("%s/pulls/%d", w.path, pull.Number), object{"state": "closed"}, nil)
			}
			w.round(t)
			w.round(t)
			w.requireStates(t, c, name, after)
			require.Empty(t, w.status(t, next))
			require.Contains(t, w.text(t, `SELECT withdrawn_reason FROM runs WHERE id = $1`, next.run), "not open any more")
			require.Empty(t, w.comments(t, pull.Number))
			require.Empty(t, w.toAnswer(t))
			require.Len(t, w.pulls(t), 1, "nothing is opened again")
		})
	}
}

// TestAnswerFails: the pull request says what became of a run without a change,
// and after the last round nothing starts any more.
func TestAnswerFails(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c, pull := w.opened(t)
	writer, before := w.user(t, "writer"), w.tip(t, c)[0]
	for number := 1; number <= 5; number++ {
		w.remark(t, writer, pull.Number, fmt.Sprintf("Remark %d", number))
		w.round(t)
		run, _ := w.begin(t)
		if number == 1 { // an answer without a change
			notes, err := NewNotes(strings.Repeat("a", 40), []Note{{Kind: NoteAnswer, Text: "It is right, @admin, see #1."}}, func(texts []string) ([]bool, error) { return make([]bool, len(texts)), nil })
			require.NoError(t, err)
			stored, err := notes.Store()
			require.NoError(t, err)
			w.exec(t, `UPDATE runs SET status = 'stopped', end_kind = 'not_needed', end_reason = 'x', ended_at = now(), notes = $2 WHERE id = $1`, run, stored)
		} else {
			w.exec(t, `UPDATE runs SET status = 'failed', end_reason = 'SECRET of a test', ended_at = now() WHERE id = $1`, run)
		}
		w.round(t)
		w.round(t)
		require.Len(t, w.comments(t, pull.Number), number)
	}
	said := w.comments(t, pull.Number)
	require.Contains(t, said[0], "What the agent answers:\n\n- `It is right, (at) admin, see no. 1.`")
	require.Contains(t, said[1], "**The pull request stays as it was.**")
	require.Contains(t, said[4], "This was the last time")
	require.NotContains(t, strings.Join(said, ""), "SECRET", "the reason can have a text of the product")

	w.remark(t, writer, pull.Number, "One more")
	w.round(t)
	w.quiet(t)
	w.round(t)
	w.round(t)
	require.Len(t, w.comments(t, pull.Number), 6)
	require.Empty(t, w.toAnswerAfter(t, 5))
	w.requireStates(t, c, "open", "needs_person")
	require.Equal(t, before, w.tip(t, c)[0])
}

// toAnswerAfter are those with fewer rounds than the pipeline allows.
func (w *world) toAnswerAfter(t *testing.T, rounds int32) (left []int32) {
	t.Helper()
	for _, p := range w.toAnswer(t) {
		if p.Followups < rounds {
			left = append(left, p.PullRequestNumber)
		}
	}
	return left
}

// TestChecksThatFail: CI starts a round too, when all of it has ended, for the
// newest commit, and not if main fails in the same way or the pull request is a draft.
func TestChecksThatFail(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c, pull := w.opened(t)
	say := func(commit, name, state string) {
		t.Helper()
		w.person.must(t, "POST", fmt.Sprintf("%s/statuses/%s", w.path, commit), object{"context": name, "state": state, "description": "of " + name}, nil)
		w.exec(t, `UPDATE pull_watch SET checks_seen_at = NULL WHERE repository_id = $1`, w.id)
	}
	head := w.tip(t, c)[0]
	main := git(t, w.dir, "ls-remote", "origin", "refs/heads/main")[:40]
	say(main, "unstable", "failure")
	say(head, "unstable", "failure")
	say(head, "unit", "failure")
	say(head, "slow", "pending")
	w.round(t)
	w.quiet(t)
	require.Empty(t, w.toAnswer(t), "a part of CI has not ended")
	say(head, "slow", "success")
	w.round(t)
	require.Equal(t, "unit|of unit", w.text(t, `SELECT string_agg(about || '|' || text, ',') FROM pull_feedback WHERE repository_id = $1`, w.id))

	// For a newer commit, the old result says nothing.
	branch := w.branch(t, c)
	git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+branch)
	git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
	newer := w.write(t, "a person repairs it", files{"person.txt": "mine\n"})
	git(t, w.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+branch)
	require.Eventually(t, func() bool { return w.pulls(t)[0].Head.SHA == newer }, 20*time.Second, 200*time.Millisecond)
	w.round(t)
	w.quiet(t)
	require.Empty(t, w.toAnswer(t))
	say(newer, "unit", "failure")
	w.round(t)
	next := w.answer(t, files{"notes.txt": "answered\n"})
	w.round(t)
	w.round(t)
	require.Equal(t, "open", w.status(t, next))
	require.Contains(t, w.comments(t, pull.Number)[0], "about 1 failed check.")
}

// inConflict is an open pull request, and a main that changed the same line.
func (w *world) inConflict(t *testing.T) (change, rest.Pull) {
	t.Helper()
	c, pull := w.opened(t)
	w.commit(t, files{"prices.txt": strings.Replace(lines, "one", "uno", 1)})
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
	return c, pull
}

// repair is what orchestrator-worker leaves behind: main merged into the end of the
// pull request, and the work of an agent on top.
func (w *world) repair(t *testing.T, content files) (next change, main string) {
	t.Helper()
	run, p := w.begin(t)
	git(t, w.dir, "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main")
	main = git(t, w.dir, "rev-parse", "refs/remotes/origin/main")
	git(t, w.dir, "fetch", "--quiet", w.staging.git(w.name), "refs/tada/"+PullRef(p.PullRequestNumber, p.HeadCommit))
	git(t, w.dir, "checkout", "--quiet", "--detach", p.HeadCommit)
	git(t, w.dir, "merge", "--quiet", "--strategy=ours", "--message", "in conflict", main)
	w.exec(t, `UPDATE pull_followups SET conflict_files = '{prices.txt}' WHERE run_id = $1`, run)
	return w.finish(t, run, uuid.UUID(p.WorkItemID.Bytes), main, realModel, content), main
}

var bothSides = files{"prices.txt": strings.Replace(lines, "one", "UNO", 1)}

// TestConflict is criterion 8: a pull request in conflict with main gets one merge
// commit, whenever the service stops, and what a person pushed meanwhile stays.
func TestConflict(t *testing.T) {
	t.Parallel()
	for _, when := range []point{"", answering, answered, told} {
		t.Run("stops at "+string(when), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			c, pull := w.inConflict(t)
			before := w.tip(t, c)[0]
			require.Equal(t, "conflict prices.txt "+before, w.text(t, `SELECT string_agg(kind || ' ' || text || ' ' || commit_sha, ',') FROM pull_feedback WHERE repository_id = $1`, w.id))
			w.round(t)
			next, main := w.repair(t, bothSides)
			if when != "" {
				killed := errors.New("killed")
				w.keeper.at = func(p point) error {
					if p == when {
						return killed
					}
					return nil
				}
				require.ErrorIs(t, w.tryRound(t), killed)
				w.keeper.at, w.keeper.Dir = nil, t.TempDir()
			}
			w.round(t)
			w.round(t)
			require.Equal(t, []string{"replaced", "open"}, []string{w.status(t, c), w.status(t, next)})
			tip := w.tip(t, c)
			require.Equal(t, []string{next.Tree, before, main}, tip[1:], "one merge of the pull request and main, without the marks")
			said := w.comments(t, pull.Number)
			require.Len(t, said, 1)
			require.Contains(t, said[0], "**tada has added a commit** about the conflict with `main` in `prices.txt`.")
			w.quiet(t)
			require.Empty(t, w.toAnswer(t))
			require.Equal(t, "ready", w.text(t, `SELECT state FROM row_places WHERE run_id = $1`, next.run), "the gates have seen this tree on this main")
			w.mergeAs(t, pull.Number, "squash")
			w.round(t)
			require.Equal(t, "merged", w.status(t, next))
		})
	}
	t.Run("a person pushes", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		c, pull := w.inConflict(t)
		branch := w.branch(t, c)
		next, _ := w.repair(t, bothSides)
		git(t, w.dir, "fetch", "--quiet", "origin", "refs/heads/"+branch)
		git(t, w.dir, "checkout", "--quiet", "--detach", "FETCH_HEAD")
		theirs := w.write(t, "a person helps", files{"person.txt": "mine\n"})
		git(t, w.dir, "push", "--quiet", "origin", "HEAD:refs/heads/"+branch)
		w.round(t)
		w.round(t)
		require.Equal(t, theirs, w.tip(t, c)[0])
		require.Equal(t, "closed", w.status(t, next))
		require.Empty(t, w.comments(t, pull.Number))
		again, _ := w.repair(t, bothSides) // theirs is in conflict too
		w.round(t)
		w.round(t)
		require.Equal(t, "open", w.status(t, again))
		require.Equal(t, theirs, w.tip(t, c)[2])
	})
	t.Run("main moves", func(t *testing.T) {
		t.Parallel()
		w := newWorld(t)
		c, _ := w.inConflict(t)
		next, main := w.repair(t, bothSides)
		w.commit(t, files{"prices.txt": strings.Replace(lines, "one", "eins", 1)})
		w.round(t)
		w.round(t)
		require.Equal(t, "open", w.status(t, next), "what was repaired gets there")
		tip := w.tip(t, c)
		require.Equal(t, main, tip[3])
		w.quiet(t)
		require.Equal(t, tip[0], w.toAnswer(t)[0].HeadCommit, "and the new conflict is another round")
	})
}

// TestConflictEnds: a conflict is tried in one round for each end of the pull
// request, and again only after a person did something.
func TestConflictEnds(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c, pull := w.inConflict(t)
	before := w.tip(t, c)[0]
	run, _ := w.begin(t)
	w.exec(t, `UPDATE pull_followups SET conflict_files = '{prices.txt}' WHERE run_id = $1`, run)
	w.exec(t, `UPDATE runs SET status = 'failed', end_reason = 'x', ended_at = now() WHERE id = $1`, run)
	w.round(t)
	w.commit(t, files{"prices.txt": strings.Replace(lines, "one", "eins", 1)})
	w.round(t)
	w.quiet(t)
	require.Empty(t, w.toAnswer(t), "not because main moved")
	require.Equal(t, before, w.tip(t, c)[0])
	said := w.comments(t, pull.Number)
	require.Len(t, said, 1)
	require.Contains(t, said[0], "tada could not make a change about the conflict with `main` in `prices.txt` that is good enough")
	w.remark(t, w.user(t, "writer"), pull.Number, "The price of main is right.")
	w.round(t)
	w.quiet(t)
	require.Len(t, w.toAnswer(t), 1)
}

// TestConflictGone: main fits again before a run began.
func TestConflictGone(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.inConflict(t)
	w.commit(t, files{"prices.txt": lines})
	w.round(t)
	w.quiet(t)
	require.Empty(t, w.toAnswer(t))
}

// TestConflictForAPerson: what no agent may repair starts nothing. The pull request
// says it once.
func TestConflictForAPerson(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c, pull := w.opened(t)
	before := w.tip(t, c)[0]
	w.personPull(t, "", "", "squash", func() {
		git(t, w.dir, "rm", "--quiet", "prices.txt")
		git(t, w.dir, "commit", "--quiet", "--message", "no prices any more")
	})
	w.round(t)
	w.round(t)
	w.quiet(t)
	require.Empty(t, w.toAnswer(t))
	w.requireStates(t, c, "open", "needs_person")
	said := w.comments(t, pull.Number)
	require.Len(t, said, 1)
	require.Contains(t, said[0], "Both changed `prices.txt`, and git cannot show both sides of `prices.txt`")
	require.Equal(t, before, w.tip(t, c)[0])
}
