//go:build promotion

package promotion

import (
	"context"
	"errors"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gitclone"
	"tada/internal/producthost"
)

// rules is the stand-in with what a real host would say about its rules.
type rules struct {
	producthost.Host
	found producthost.Conditions
	err   error
}

func (r *rules) Conditions(context.Context, string, *gitclone.Clone) (producthost.Conditions, error) {
	return r.found, r.err
}

// with lets the next rounds see these rules, and look each time.
func (w *world) with(t *testing.T, missing ...producthost.Ability) *rules {
	t.Helper()
	host := &rules{Host: w.keeper.Host}
	host.set(missing...)
	w.keeper.Host, w.keeper.Look = host, time.Nanosecond
	return host
}

func (r *rules) set(missing ...producthost.Ability) {
	r.err, r.found = nil, producthost.Conditions{}
	for _, a := range []producthost.Ability{producthost.NoMerge, producthost.NoPush, producthost.NoTags, producthost.UpToDate, producthost.OwnerFirst,
		producthost.RulesWhole, producthost.Reach, producthost.Results, producthost.Signed, producthost.Drafts} {
		r.found.Findings = append(r.found.Findings, producthost.Finding{Ability: a, State: producthost.Met})
	}
	for _, a := range missing {
		r.found.Findings = append(r.found.Findings, producthost.Finding{Ability: a, State: producthost.Missing})
	}
}

// TestHardMinimum: criteria 1 and 3 of TASK-68.4. Nothing reaches a product where the
// account of tada could merge, push to main or push tags, or where nobody can see
// that, also if the rule was lifted after the approval.
func TestHardMinimum(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	host := w.with(t)
	w.round(t)
	approved := w.deliver(t, realModel, files{"notes.txt": "approved\n"})
	w.approve(t, approved)
	w.exec(t, `INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) VALUES ($1, $2, 'nights', false)`, w.id, w.startedBy)
	alone := w.alone(t, files{"prices.txt": "alone\n"})
	nothing := func(why string) {
		t.Helper()
		w.round(t)
		require.Empty(t, w.branches(t), why)
		require.Empty(t, w.pulls(t), why)
		w.requireStates(t, approved, "", "in_progress")
		w.requireStates(t, alone, "", "in_progress")
	}
	for _, ability := range []producthost.Ability{producthost.NoMerge, producthost.NoPush, producthost.NoTags} {
		host.set(ability)
		nothing(string(ability))
		require.Contains(t, w.text(t, `SELECT data::text FROM events WHERE type = 'repository.minimum_changed' AND repository_id = $1 ORDER BY id DESC LIMIT 1`, w.id), "the account of tada could")
	}
	// The approver sees why, and cannot approve another one.
	seen := w.see(t, alone)
	require.Contains(t, seen.Problems[len(seen.Problems)-1], "could push tags")
	_, err := w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: alone.run.String(), Tree: alone.Tree}))
	require.ErrorContains(t, err, "delivers nothing")

	host.found = producthost.Conditions{} // as a provider that cannot look
	nothing("nobody can see it")
	host.set()
	host.err = errors.New("no answer")
	nothing("the host does not answer")
	host.err = nil
	w.keeper.Look = time.Hour
	w.exec(t, `UPDATE product_looks SET failure = NULL, failed_at = NULL, refusals = '{}', obstacles = '{}', looked_at = now() - interval '31 minutes' WHERE repository_id = $1`, w.id)
	nothing("the last look is too old")

	// A look from before this rule counts as none, so the next round looks.
	host.set(producthost.NoTags)
	w.exec(t, `UPDATE product_looks SET refusals = NULL, looked_at = now() WHERE repository_id = $1`, w.id)
	nothing("nobody has asked for the minimum yet")
	require.Equal(t, "1", w.text(t, `SELECT cardinality(refusals)::text FROM product_looks WHERE repository_id = $1`, w.id))

	// It is repaired, and both go on by themselves.
	host.set()
	w.keeper.Look = time.Nanosecond
	w.round(t)
	w.requireStates(t, approved, "open", "in_progress")
	w.requireStates(t, alone, "open", "in_progress")
}

// TestMinimumLiftedInBetween: the promotion has begun when the rule goes away.
func TestMinimumLiftedInBetween(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.with(t)
	w.round(t)
	c := w.deliver(t, realModel, files{"notes.txt": "x\n"})
	w.approve(t, c)
	killed := errors.New("killed")
	w.keeper.at = func(p point) error {
		if p == recorded {
			w.exec(t, `UPDATE product_looks SET refusals = '{"it could merge"}' WHERE repository_id = $1`, w.id)
		}
		return nil
	}
	w.round(t)
	require.Empty(t, w.branches(t), "no branch")
	w.keeper.at = func(p point) error {
		if p == pushed {
			w.exec(t, `UPDATE product_looks SET refusals = '{"it could merge"}' WHERE repository_id = $1`, w.id)
		}
		return map[point]error{opened: killed}[p]
	}
	w.round(t)
	require.Empty(t, w.pulls(t), "no pull request")
	w.keeper.at = nil
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
}

// TestMinimumOfAnOpenPull: an open pull request stays, and tada puts nothing more on
// it: no answer to a comment, and no main of now.
func TestMinimumOfAnOpenPull(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	c, pull := w.opened(t)
	before := w.tip(t, c)[0]
	host := w.with(t, producthost.NoMerge)
	w.remark(t, w.user(t, "writer"), pull.Number, "Change seven.")
	w.round(t)
	next := w.answer(t, files{"notes.txt": "answered\n"})
	w.round(t)
	require.Equal(t, before, w.tip(t, c)[0], "no answer")
	w.requireStates(t, c, "open", "in_progress")
	host.set()
	w.round(t)
	require.Equal(t, "open", w.status(t, next))

	w.commit(t, files{"b.txt": "x\n"})
	w.round(t)
	w.say(t, good)
	before = w.tip(t, c)[0]
	host.set(producthost.NoPush)
	w.round(t)
	require.Equal(t, before, w.tip(t, c)[0], "not brought up to date")
	host.set()
	w.round(t)
	require.NotEqual(t, before, w.tip(t, c)[0])
}

// TestOtherRulesMissing: criterion 2 of TASK-68.4. Without any other rule that
// protects the product, the change waits for an approval, and goes with one.
func TestOtherRulesMissing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	host := w.with(t)
	w.round(t)
	w.exec(t, `INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) VALUES ($1, $2, 'nights', false)`, w.id, w.startedBy)
	c := w.alone(t, files{"notes.txt": "x\n"})
	for _, mode := range []string{"auto", "plan"} {
		w.exec(t, `UPDATE runs SET mode = $2 WHERE id = $1`, c.run, mode)
		for _, ability := range []producthost.Ability{producthost.UpToDate, producthost.OwnerFirst, producthost.RulesWhole, producthost.Reach} {
			host.set(ability)
			w.round(t)
			w.requireStates(t, c, "", "in_progress")
			require.Len(t, w.see(t, c).WithoutApproval.NeedsPerson, 1, string(ability))
		}
	}
	w.approve(t, c)
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")

	manual := w.deliver(t, realModel, files{"prices.txt": "x\n"})
	host.set()
	w.round(t)
	w.requireStates(t, manual, "", "in_progress")

	// What is only shown changes nothing.
	host.set(producthost.Results, producthost.Signed, producthost.Drafts)
	shown := w.alone(t, files{"b.txt": "x\n"})
	w.round(t)
	w.requireStates(t, shown, "open", "in_progress")
	require.Equal(t, "3", w.text(t, `SELECT cardinality(lacks)::text FROM product_looks WHERE repository_id = $1`, w.id))
}
