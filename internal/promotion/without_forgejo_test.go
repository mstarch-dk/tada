//go:build promotion

package promotion

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/gates"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/producthost/rest"
)

// recorder sees every call that this package makes to the stand-in for GitHub, in
// all tests of it.
type recorder struct {
	sync.Mutex
	wrong  []string
	writes int
}

// writes are the calls that change something at GitHub. No merge, no review and no
// auto-merge is among them, and also not another branch than those of tada. A
// token of the app is what every call needs.
var writes = regexp.MustCompile(`^(POST /pulls|POST /issues/[0-9]+/comments|PATCH /pulls/[0-9]+|POST /git/commits|PATCH /git/refs/heads/tada/\S+|POST /app/installations/[0-9]+/access_tokens)$`)

func (r *recorder) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet {
		call := req.Method + " " + req.URL.Path
		if _, path, found := strings.Cut(req.URL.Path, "/repos/"); found {
			parts := strings.SplitN(path, "/", 3) // the owner, the repository, and the rest
			call = req.Method + " /" + parts[len(parts)-1]
		}
		r.Lock()
		if r.writes++; !writes.MatchString(call) {
			r.wrong = append(r.wrong, call)
		}
		r.Unlock()
	} else if strings.Contains(req.URL.Path, "/collaborators/") {
		// GitHub lets the app read what another person may do. The stand-in lets only
		// its admin.
		req = req.Clone(req.Context())
		req.Header.Set("Authorization", "token "+os.Getenv("GITHUB_STANDIN_ADMIN_TOKEN"))
	}
	return http.DefaultTransport.RoundTrip(req)
}

// TestMain: criterion 3 of TASK-30.2. Whatever a test does with a change, tada
// never merges, approves, or lets GitHub merge by itself.
func TestMain(m *testing.M) {
	seen := &recorder{}
	rest.Client.Transport = seen
	code := m.Run()
	if len(seen.wrong) > 0 {
		fmt.Printf("tada changed something at GitHub that it must not: %q\n", seen.wrong)
		code = 1
	}
	fmt.Printf("tada changed something at the product %d times, and only its own branches and pull requests\n", seen.writes)
	os.Exit(code)
}

// allow lets the repository work without an approval, on a public product. The
// stand-in for GitHub always has an obstacle, so this writes what a look at a good
// product would.
func (w *world) allow(t *testing.T) {
	t.Helper()
	w.look(t)
	w.exec(t, `INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) VALUES ($1, $2, 'nights', false)`, w.id, w.startedBy)
}

func (w *world) look(t *testing.T, obstacles ...string) {
	t.Helper()
	w.exec(t, `INSERT INTO product_looks (repository_id, looked_at, private, obstacles) VALUES ($1, now(), false, $2)
		ON CONFLICT (repository_id) DO UPDATE SET looked_at = now(), private = false, obstacles = $2, rules_changed_at = NULL`, w.id, append([]string{}, obstacles...))
}

func (w *world) end(t *testing.T) {
	t.Helper()
	w.exec(t, `UPDATE unattended_permissions SET ended_at = now() WHERE repository_id = $1 AND ended_at IS NULL`, w.id)
}

// alone delivers a change whose run was started for a pull request without an
// approval, on a public item.
func (w *world) alone(t *testing.T, content files) change {
	t.Helper()
	c := w.deliver(t, realModel, content)
	w.exec(t, `UPDATE runs SET mode = 'auto' WHERE id = $1`, c.run)
	w.exec(t, `UPDATE work_items SET public = true WHERE id = $1`, c.run)
	return c
}

func (w *world) see(t *testing.T, c change) *tadav1.GetChangeResponse {
	t.Helper()
	seen, err := w.approver.GetChange(t.Context(), connect.NewRequest(&tadav1.GetChangeRequest{RunId: c.run.String()}))
	require.NoError(t, err)
	return seen.Msg
}

// TestWithoutApproval is the way of a night: the pull requests open by themselves,
// stand in the row in their order, and a person merges the first one.
func TestWithoutApproval(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.allow(t)
	first := w.alone(t, files{"prices.txt": strings.Replace(lines, "one", "ONE", 1)})
	waits := w.deliver(t, realModel, files{"notes.txt": "for a person\n"}) // as every run without the choice
	second := w.alone(t, files{"prices.txt": strings.Replace(lines, "seven", "SEVEN", 1)})
	require.Empty(t, w.see(t, first).WithoutApproval.NeedsPerson)
	require.Nil(t, w.see(t, waits).WithoutApproval)
	_, err := w.approver.ApproveChange(t.Context(), connect.NewRequest(&tadav1.ApproveChangeRequest{RunId: first.run.String(), Tree: first.Tree}))
	require.ErrorContains(t, err, "without an approval", "there is nothing to approve")

	w.round(t)
	w.requireStates(t, first, "open", "in_progress")
	w.requireStates(t, second, "open", "in_progress")
	w.requireStates(t, waits, "", "in_progress")
	require.Equal(t, "promotion.opened", w.events(t, first))
	require.Equal(t, "0", w.text(t, `SELECT count(approval_id)::text FROM promotions WHERE repository_id = $1`, w.id))
	pulls := w.pulls(t)
	require.Len(t, pulls, 2)
	for _, pull := range pulls {
		require.Contains(t, pull.Body, "Nobody has looked at it in tada")
		require.NotContains(t, pull.Body, "person approved")
		require.Contains(t, pull.Body, "- Done: `Rounds once`\n- Decided, and why: `Late, for the cents`\n- Not checked: `Other currencies`\n")
	}
	require.Equal(t, first.Tree, w.tip(t, first)[1])
	require.Equal(t, rowOf([]string{w.itemNumber(t, first), w.itemNumber(t, second), w.itemNumber(t, waits)}, "testing", "testing", "testing"), strings.Replace(w.inRow(t), " passed", " testing", 1),
		"the pull requests come first, although the other change is older than one of them")
	require.Empty(t, w.noteForAgents(t, first), "nobody has merged it")

	// The permission ends. What is open stays, and a person decides on GitHub.
	w.end(t)
	require.Empty(t, w.see(t, first).WithoutApproval.NeedsPerson)
	w.round(t)
	w.requireStates(t, first, "open", "in_progress")
	w.merge(t, w.see(t, first).Promotion.PullRequestNumber)
	w.round(t)
	w.requireStates(t, first, "merged", "done")
	require.Contains(t, w.noteForAgents(t, first), "Nobody has checked what it claims.]\n\nDone: Rounds once\n", "the merge passes on what the pull request showed")
	w.reject(t, second)
	w.round(t)
	w.requireStates(t, second, "closed", "needs_person")
	require.Empty(t, w.noteForAgents(t, second))
}

// TestNeedsPerson: whatever is missing, the change waits, and an approval still
// works.
func TestNeedsPerson(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.allow(t)
	c := w.alone(t, files{"notes.txt": "second\n"})
	gate := func(outcome string, forPerson bool) {
		w.exec(t, `UPDATE gate_results SET outcome = $2, for_person = $3 WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1) AND gate = 'lint'`, c.run, outcome, forPerson)
	}
	for why, change := range map[string][2]func(){
		"the owner has not allowed work without an approval": {
			func() { w.exec(t, `UPDATE unattended_permissions SET ended_at = now() WHERE repository_id = $1`, w.id) },
			func() { w.exec(t, `UPDATE unattended_permissions SET ended_at = NULL WHERE repository_id = $1`, w.id) }},
		"started before the owner allowed it": {
			func() { w.exec(t, `UPDATE runs SET created_at = created_at - interval '1 day' WHERE id = $1`, c.run) },
			func() { w.exec(t, `UPDATE runs SET created_at = created_at + interval '1 day' WHERE id = $1`, c.run) }},
		"not marked as public any more": {
			func() { w.exec(t, `UPDATE work_items SET public = false WHERE id = $1`, c.run) },
			func() { w.exec(t, `UPDATE work_items SET public = true WHERE id = $1`, c.run) }},
		"a rule is gone": {func() { w.look(t, "a rule is gone") }, func() { w.look(t) }},
		"changed the rules of GitHub": {
			func() {
				w.exec(t, `UPDATE product_looks SET rules_changed_at = now() WHERE repository_id = $1`, w.id)
			}, func() { w.look(t) }},
		"lint": {func() { gate("failed", true) }, func() { gate("passed", false) }},
		"cannot show as text": {func() {
			w.exec(t, `UPDATE artifacts SET type = 'change_partly' WHERE type = 'change' AND step_id IN (SELECT id FROM steps WHERE run_id = $1)`, c.run)
		}, func() {
			w.exec(t, `UPDATE artifacts SET type = 'change' WHERE type = 'change_partly' AND step_id IN (SELECT id FROM steps WHERE run_id = $1)`, c.run)
		}},
		"never changes its own code": {
			func() {
				w.exec(t, `UPDATE repositories SET product_name = 'acme/tada' WHERE id = $1`, w.id)
			}, func() {
				w.exec(t, `UPDATE repositories SET product_name = staging_name WHERE id = $1`, w.id)
			}},
	} {
		change[0]()
		w.round(t)
		require.Contains(t, strings.Join(w.see(t, c).WithoutApproval.NeedsPerson, "; "), why)
		w.requireStates(t, c, "", "in_progress")
		require.Empty(t, w.branches(t), "nothing of it is on the product")
		if why != "the owner has not allowed work without an approval" {
			change[1]()
			require.Empty(t, w.see(t, c).WithoutApproval.NeedsPerson, why)
			continue
		}
		change[1]()
	}
	// Work of no model is refused as before, and nobody is asked.
	w.exec(t, `UPDATE run_manifests SET gateway_mode = 'fake' WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1)`, c.run)
	w.round(t)
	require.Contains(t, w.see(t, c).Problems[0], "only a test")
	w.requireStates(t, c, "", "in_progress")
	w.exec(t, `UPDATE run_manifests SET gateway_mode = 'live' WHERE step_id IN (SELECT id FROM steps WHERE run_id = $1)`, c.run)

	w.end(t)
	w.approve(t, c)
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
	require.Contains(t, w.pulls(t)[0].Body, "a person approved exactly this tree")
	require.NotEmpty(t, w.noteForAgents(t, c))
}

// TestPermissionEnds: it ends while a pull request is on its way. Before that is
// open, the change comes back and waits for a person. Afterwards it stays.
func TestPermissionEnds(t *testing.T) {
	t.Parallel()
	for _, when := range []point{recorded, pushed, opened} {
		t.Run(string(when), func(t *testing.T) {
			t.Parallel()
			w := newWorld(t)
			w.allow(t)
			c := w.alone(t, files{"notes.txt": "second\n"})
			killed := fmt.Errorf("killed")
			w.keeper.at = func(p point) error {
				if p == when {
					w.end(t)
					return killed
				}
				return nil
			}
			require.ErrorIs(t, w.tryRound(t), killed)
			w.requireStates(t, c, "opening", "in_progress")
			w.keeper.at = nil
			w.round(t)
			if when == opened {
				w.requireStates(t, c, "open", "in_progress")
				require.Len(t, w.pulls(t), 1)
				return
			}
			w.requireStates(t, c, "", "in_progress")
			require.Empty(t, w.pulls(t))
			require.Empty(t, w.branches(t))
			require.Equal(t, "promotion.needs_approval", w.events(t, c))
			require.Equal(t, []string{c.run.String()}, w.waiting(t))
			w.approve(t, c)
			w.round(t)
			w.requireStates(t, c, "open", "in_progress")
		})
	}
}

// TestPermissionEndsAtTheLastMoment: without a stop in between.
func TestPermissionEndsAtTheLastMoment(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.allow(t)
	c := w.alone(t, files{"notes.txt": "second\n"})
	w.keeper.at = func(p point) error {
		if p == pushed {
			w.end(t)
		}
		return nil
	}
	w.round(t)
	w.requireStates(t, c, "", "in_progress")
	require.Empty(t, w.branches(t))
	require.Empty(t, w.pulls(t))
}

// TestGroundOfAPromotion: Postgres refuses a promotion that names neither an
// approval nor a permission that counts for this run, whoever writes it.
func TestGroundOfAPromotion(t *testing.T) {
	t.Parallel()
	w, other := newWorld(t), newWorld(t)
	w.allow(t)
	other.allow(t)
	chosen, not := w.alone(t, files{"notes.txt": "second\n"}), w.deliver(t, realModel, files{"notes.txt": "third\n"})
	permission := func(w *world) *uuid.UUID {
		id := uuid.MustParse(w.text(t, `SELECT id::text FROM unattended_permissions WHERE repository_id = $1`, w.id))
		return &id
	}
	insert := func(c change, tree string, permission *uuid.UUID) error {
		tx, err := w.fixtures.Begin(t.Context())
		require.NoError(t, err)
		defer func() { _ = tx.Rollback(t.Context()) }()
		_, err = tx.Exec(t.Context(), `INSERT INTO promotions (run_id, permission_id, tree_hash, staging_commit, repository_id) VALUES ($1, $2, $3, $4, $5)`,
			c.run, permission, tree, c.Commit, w.id)
		return err
	}
	require.NoError(t, insert(chosen, chosen.Tree, permission(w)))
	require.ErrorContains(t, insert(chosen, chosen.Tree, nil), "approval_or_permission")
	require.ErrorContains(t, insert(chosen, strings.Repeat("a", 40), permission(w)), "promotes_the_delivered_tree")
	require.ErrorContains(t, insert(not, not.Tree, permission(w)), "promotes_the_delivered_tree", "nobody chose it for this run")
	require.ErrorContains(t, insert(chosen, chosen.Tree, permission(other)), "permission_of_the_repository")
}

// TestNotReviewed: without a review, by the policy of the run, a person looks at
// what a reviewer would have judged. Everything else goes on as with a review.
func TestNotReviewed(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.allow(t)
	c := w.alone(t, files{"notes.txt": "second\n"})
	store := func(policy string, change func(*Requirements)) {
		r := &Requirements{Tree: c.Tree, Reviewer: true, NotDue: true}
		for _, name := range gates.All {
			r.Gates = append(r.Gates, RequiredGate{string(name), string(name)})
		}
		change(r)
		data, err := r.Store()
		require.NoError(t, err)
		w.exec(t, `UPDATE runs SET review = NULL, review_policy = $2, review_from = 'item', requirements = $3 WHERE id = $1`, c.run, policy, data)
	}
	nothing := func(*Requirements) {}
	for why, one := range map[string]struct {
		policy string
		change func(*Requirements)
	}{
		"a person chose to review it by hand":                                      {"by_hand", nothing},
		"it changes tests that were there before, and no reviewer has judged that": {"never", func(r *Requirements) { r.ChangedTests = 1 }},
		"these gates warned, and no reviewer has judged that: size":                {"never", func(r *Requirements) { r.Unaccepted = []string{"size"} }},
	} {
		store(one.policy, one.change)
		w.round(t)
		require.Equal(t, []string{why}, w.see(t, c).WithoutApproval.NeedsPerson)
		w.requireStates(t, c, "", "in_progress")
		require.Empty(t, w.branches(t), "nothing of it is on the product")
	}
	// Only a person can judge these files, also when a reviewer has passed them.
	store("always", func(r *Requirements) { r.UnreadTests, r.NotDue, r.Reviews, r.Reviewed = 1, false, 1, 1 })
	w.exec(t, `UPDATE runs SET review = 'passed' WHERE id = $1`, c.run)
	w.round(t)
	require.Equal(t, []string{"it changes test files in which tada cannot tell tests apart, and a person must look at them"}, w.see(t, c).WithoutApproval.NeedsPerson)
	w.requireStates(t, c, "", "in_progress")
	require.Empty(t, w.branches(t), "nothing of it is on the product")

	store("never", nothing)
	require.Empty(t, w.see(t, c).WithoutApproval.NeedsPerson)
	w.round(t)
	w.requireStates(t, c, "open", "in_progress")
	require.Contains(t, w.pulls(t)[0].Body, "No reviewer of tada has looked at this change")
}
