//go:build bugfix

package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tada/internal/agentrun"
	"tada/internal/backlog"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/promotion"
	"tada/internal/review"
)

// startWork starts a run of the pipeline work, with an agent that is a script and
// another one that reviews it.
func (w *world) startWork(t *testing.T, agent, reviewer, work string) uuid.UUID {
	t.Helper()
	return w.startPolicy(t, agent, reviewer, work, backlog.ReviewAlways)
}

func (w *world) startPolicy(t *testing.T, agent, reviewer, work, policy string) uuid.UUID {
	t.Helper()
	req := request(w.item(t, issue), agent)
	s := req.Msg.Settings
	req.Msg.Review = policy
	req.Msg.WorkType, s.Pipeline, s.Model = work, "work", "mistral-5-flash" // the reviewer has another family
	s.Executors = map[string]string{"reviewer": "fake:" + reviewer}
	answer, err := w.runs.StartRun(t.Context(), req)
	require.NoError(t, err)
	return uuid.MustParse(answer.Msg.RunId)
}

// change is what the approver sees of a run, as cmd/api serves it.
func (w *world) change(t *testing.T, run uuid.UUID) *tadav1.GetChangeResponse {
	t.Helper()
	storage := s3.New(s3.Options{BaseEndpoint: aws.String(os.Getenv("S3_ENDPOINT")), Region: "us-east-1", UsePathStyle: true, Credentials: credentials.NewStaticCredentialsProvider("api", "api-minio", "")})
	api := review.ChangeAPI{
		ChangeServiceHandler: promotion.API{Pool: w.pool, Objects: promotion.Objects{Client: storage, Bucket: agentrun.Bucket}},
		Pool:                 w.pool, Objects: storage, Bucket: agentrun.Bucket,
	}
	change, err := api.GetChange(t.Context(), connect.NewRequest(&tadav1.GetChangeRequest{RunId: run.String()}))
	require.NoError(t, err)
	return change.Msg
}

// TestWork leads each type of work through its own gates and a review to the
// approval, with the real gates. Only the model that is a script then keeps the
// change from the product: internal/promotion has the test of the way from here.
func TestWork(t *testing.T) {
	w := newWorld(t)
	w.worker(t)
	always := []string{"build", "changed_files", "dependencies", "existing_tests", "lint", "secrets", "test_integrity", "tests"}
	for work, c := range map[string]struct {
		agent string
		gates []string // those that are only for this type
		tier  string   // with the rule that set it
	}{
		"bug_fix":       {"fixes-after-a-review", []string{"reproduction"}, "low some_code"},
		"small_feature": {"adds-a-feature", []string{"changed_lines"}, "low some_code"},
		"test_addition": {"adds-a-test", []string{"only_tests"}, "docs_test_only only_docs_or_tests"},
		"refactoring":   {"refactors", []string{"unchanged_tests"}, "low some_code"},
	} {
		t.Run(work, func(t *testing.T) {
			w.reset(t)
			run := w.startWork(t, c.agent, "review-passes", work)
			state := w.delivered(t, run)
			assert.Equal(t, []string{
				"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "review 1 succeeded", "deliver 1 succeeded",
			}, names(state))
			assert.Equal(t, "in_progress", state.WorkItemState, "a person must still approve")
			assert.Equal(t, work+" passed", w.text(t, "SELECT work_type || ' ' || review FROM runs WHERE id = $1", run))
			assert.Equal(t, strings.Join(slices.Sorted(slices.Values(append(c.gates, always...))), ","), w.text(t, `SELECT string_agg(g.gate, ',' ORDER BY g.gate COLLATE "C")
				FROM gate_results g JOIN steps s ON s.id = g.step_id WHERE s.run_id = $1 AND s.name = 'gates' AND g.outcome <> 'not_applicable'`, run))
			change := w.change(t, run)
			assert.Equal(t, []string{"A script or a recording did a part of this work, and not a model. Such a run is only a test."}, change.Problems)
			assert.Equal(t, "passed", change.Review.GetResult())
			assert.Equal(t, w.text(t, "SELECT staging_tree FROM runs WHERE id = $1", run), change.Review.GetTree(), "the findings are stored")
			assert.Empty(t, change.Review.GetInSpiteOf())
			require.Len(t, change.Tier.GetRules(), 1)
			assert.Equal(t, c.tier, change.Tier.Tier+" "+change.Tier.Rules[0].Name)
			assert.Contains(t, change.PullRequestBody, "**Risk tier: ")
			assert.Contains(t, change.PullRequestBody, "Set by the rule `"+change.Tier.Rules[0].Name+"`")
			var not []string
			for _, g := range change.NotApplied {
				not = append(not, g.Gate)
				assert.Contains(t, g.Why, "The item is a "+work)
				assert.Contains(t, change.PullRequestBody, "`"+g.Gate+"`")
			}
			var others []string
			for _, gate := range []string{"changed_lines", "criteria", "only_tests", "reproduction", "unchanged_tests"} {
				if !slices.Contains(c.gates, gate) {
					others = append(others, gate)
				}
			}
			assert.ElementsMatch(t, others, not)
			// Each agent has its own model, and the manifest names both.
			assert.Equal(t, "implement mistral-5-flash fake:"+c.agent+", review claude-sonnet-5-5 fake:review-passes", w.text(t, `SELECT string_agg(s.name || ' ' || m.model || ' ' || m.executor, ', ' ORDER BY s.name)
				FROM run_manifests m JOIN steps s ON s.id = m.step_id WHERE s.run_id = $1 AND m.definitions @> '[{"kind": "pipeline", "name": "work"}, {"kind": "agent", "name": "reviewer"}]'`, run))
			handed := w.handed(t, run)
			assert.Subset(t, handed, []string{"review 1 reads diff of implement 1", "review 1 reads gate-results of gates 1", "review 1 reads plan of implement 1", "deliver 1 reads review-findings of review 1"})
			w.onlyReferences(t, run, issue, "I found nothing wrong")
		})
	}
}

// TestHighTier: a change of the highest tier gets a second review, whatever its
// agent says about the risk, and every check like any other change.
func TestHighTier(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t)
	run := w.startWork(t, "adds-a-sensitive-file", "review-passes", "small_feature")
	state := w.delivered(t, run)
	assert.Equal(t, []string{
		"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "review 1 succeeded", "review 2 succeeded", "deliver 1 succeeded",
	}, names(state))
	change := w.change(t, run)
	require.Len(t, change.Tier.GetRules(), 1)
	assert.Equal(t, []any{"high", "sensitive_names", true}, []any{change.Tier.Tier, change.Tier.Rules[0].Name, change.Tier.AnotherReview})
	assert.Contains(t, change.PullRequestBody, "**Risk tier: high.** Set by the rule `sensitive_names`")
	assert.Equal(t, []any{"passed", "", int32(2), int32(2)}, []any{change.Review.Result, change.Review.InSpiteOf, change.Review.Wanted, change.Review.Done})
	assert.Equal(t, "First reviewer: I found nothing wrong.\n\nSecond reviewer: I found nothing wrong.", change.Review.Summary)
	assert.Equal(t, w.text(t, "SELECT staging_tree FROM runs WHERE id = $1", run), w.text(t, "SELECT tier->>'tree' FROM runs WHERE id = $1", run))
	assert.NotContains(t, w.handed(t, run), "review 2 reads review-findings of review 1")
	assert.Equal(t, 9, w.count(t, "SELECT count(*) FROM gate_results g JOIN steps s ON s.id = g.step_id WHERE s.run_id = $1 AND g.outcome = 'passed'", run), "the same gates as for a small feature")
}

// TestWithoutReview: by its policy nobody has to look at the change. It says so, and
// a high tier or an altered test is no pass either.
func TestWithoutReview(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t)
	for name, c := range map[string]struct {
		agent, work, policy string
		reviewed            bool
	}{
		"never":                   {"adds-a-feature", "small_feature", backlog.ReviewNever, false},
		"by hand":                 {"adds-a-feature", "small_feature", backlog.ReviewByHand, false},
		"high_risk, low tier":     {"adds-a-feature", "small_feature", backlog.ReviewHighRisk, false},
		"high_risk, highest tier": {"adds-a-sensitive-file", "small_feature", backlog.ReviewHighRisk, true},
		"never, highest tier":     {"adds-a-sensitive-file", "small_feature", backlog.ReviewNever, false},
	} {
		t.Run(name, func(t *testing.T) {
			run := w.startPolicy(t, c.agent, "review-passes", c.work, c.policy)
			state := w.delivered(t, run)
			change := w.change(t, run)
			assert.Equal(t, []string{"A script or a recording did a part of this work, and not a model. Such a run is only a test."}, change.Problems)
			assert.Equal(t, c.policy, change.Review.GetPolicy().GetPolicy())
			assert.Empty(t, change.Review.GetInSpiteOf())
			if c.reviewed {
				assert.Contains(t, names(state), "review 2 succeeded")
				assert.Equal(t, "passed", change.Review.GetResult())
				return
			}
			assert.Equal(t, []string{"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "deliver 1 succeeded"}, names(state))
			assert.Equal(t, "not_due", change.Review.GetResult())
			assert.Equal(t, "true", w.text(t, "SELECT (review IS NULL AND review_skipped_at IS NOT NULL)::text FROM runs WHERE id = $1", run))
			assert.Contains(t, change.PullRequestBody, "No reviewer of tada has looked at this change")
			assert.Equal(t, change.Tier.GetTier() == "high", change.Review.GetAdvice() != "", "a risky change comes with advice")
		})
	}
}

// TestReview is what a reviewer can do to a run.
func TestReview(t *testing.T) {
	w := newWorld(t)
	w.worker(t, "TEST_GATES=quick")
	verdict := func(run uuid.UUID) string { return w.text(t, "SELECT review FROM runs WHERE id = $1", run) }

	t.Run("the next try repairs a finding", func(t *testing.T) {
		w.reset(t)
		run := w.startWork(t, "fixes-after-a-review", "review-blocks-once", "bug_fix")
		state := w.delivered(t, run)
		assert.Equal(t, []string{
			"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "review 1 succeeded",
			"implement 2 succeeded", "commit 2 succeeded", "gates 2 succeeded", "review 2 succeeded", "deliver 1 succeeded",
		}, names(state))
		assert.Equal(t, "passed", verdict(run))
		assert.Contains(t, w.handed(t, run), "implement 2 reads review-findings of review 1")
		assert.Contains(t, w.task(t, run, 2), "Slice(entries, 2, 2) of three entries has no test.")
		assert.NotContains(t, w.task(t, run, 2), "before its last change")
		w.onlyReferences(t, run, "of three entries has no test")
	})
	t.Run("a finding that the agent does not accept stands", func(t *testing.T) {
		w.reset(t)
		run := w.startWork(t, "keeps-its-change", "review-blocks", "bug_fix")
		state := w.delivered(t, run)
		assert.Equal(t, []string{
			"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "review 1 succeeded",
			"implement 2 succeeded", "gates 2 succeeded", "review 2 succeeded", "implement 3 succeeded", "gates 3 succeeded", "review 3 succeeded", "deliver 1 succeeded",
		}, names(state))
		assert.Equal(t, "blocked", verdict(run))
		change := w.change(t, run)
		assert.Equal(t, "reviewer:blocked", change.Review.InSpiteOf)
		require.NotEmpty(t, change.Review.Findings)
		assert.True(t, change.Review.Findings[0].Blocks)
		assert.Contains(t, change.PullRequestBody, "still has findings that block")
		assert.Contains(t, change.PullRequestBody, "What the reviewer found:\n\n- **Blocks:** `")
		assert.Len(t, w.own(t, run), 1)
	})
	t.Run("no usable review is never a pass", func(t *testing.T) {
		w.reset(t)
		run := w.startWork(t, "fixes-after-a-review", "review-writes-nothing", "bug_fix")
		state := w.delivered(t, run)
		assert.Equal(t, []string{
			"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "review 1 failed", "review 2 failed", "deliver 1 succeeded",
		}, names(state))
		assert.Equal(t, "none", verdict(run))
		change := w.change(t, run)
		assert.Equal(t, []string{"none", "reviewer:missing"}, []string{change.Review.Result, change.Review.InSpiteOf})
		assert.Contains(t, change.PullRequestBody, "No reviewer has looked at this change")
	})
	t.Run("only with a type of work", func(t *testing.T) {
		req := request(w.item(t, issue), "fix")
		req.Msg.Settings.Pipeline, req.Msg.Settings.Model = "work", "mistral-5-flash"
		_, err := w.runs.StartRun(t.Context(), req)
		require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
		require.ErrorContains(t, err, "say which one it is")
		req.Msg.Review = backlog.ReviewAlways
		req.Msg.WorkType, req.Msg.Settings.Model = "refactoring", "claude-sonnet-5-5"
		_, err = w.runs.StartRun(t.Context(), req)
		require.ErrorContains(t, err, "claude", "the reviewer would be of the same family")
	})
}

// TestHang: the tests of a gate only reach their time limit, and the next agent
// rightly changes nothing. The run of 2026-12-30 on market-radar was lost like that
// (TASK-21.40).
func TestHang(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t, "TEST_GATES=quick", "QUICK_GATES_HANG=2")
	run := w.startPolicy(t, "keeps-its-change", "review-passes", "bug_fix", backlog.ReviewNever)
	state := w.end(t, run)
	assert.Equal(t, "succeeded", state.Status, state.EndReason)
	assert.Equal(t, []string{
		"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 failed", "gates 2 failed",
		"implement 2 succeeded", "gates 3 succeeded", "deliver 1 succeeded",
	}, names(state))
	assert.Contains(t, w.handed(t, run), "implement 2 reads gate-results of gates 2")
	assert.Len(t, w.own(t, run), 1)
}

// TestDrafts: criteria 1 to 4 of TASK-30.3, with the real gates and the real scan
// of what agents write. After its last try, a change of a night is either a draft
// that says what is missing, or stays in tada. Neither pauses the repository.
func TestDrafts(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t)
	repo := w.text(t, "SELECT id::text FROM repositories WHERE staging_name = $1", repository)
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := w.fixtures.Exec(t.Context(), sql, args...)
		require.NoError(t, err)
	}
	const end = "UPDATE unattended_permissions SET ended_at = now() WHERE repository_id = $1 AND ended_at IS NULL"
	exec(end, repo)
	exec("INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) SELECT $1, id, 'nights', false FROM people LIMIT 1", repo)
	t.Cleanup(func() { _, _ = w.fixtures.Exec(context.Background(), end, repo) })
	exec("INSERT INTO product_looks (repository_id, looked_at, private, obstacles) VALUES ($1, now(), false, '{}') ON CONFLICT (repository_id) DO UPDATE SET looked_at = now(), private = false, obstacles = '{}', rules_changed_at = NULL", repo)
	canary := func(of string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(of+"\n")))[:36] }

	type want struct {
		agent, reviewer, end string
		says                 []string // of the pull request
		reason               string   // of a run that left nothing
	}
	runs := map[string]uuid.UUID{}
	tests := map[string]want{
		"finished": {"fixes-after-a-review", "review-passes", "", []string{"its gates let it pass"}, ""},
		"a test fails": {"breaks-a-test", "review-passes", "draft", []string{
			"**This is a draft, because tada could not finish it.**", "These gates failed: `", "`existing_tests`", "No reviewer has looked at it.",
			"- `(at) mona (look)(https: evil.example/x) fixes no. 1 (img src=x)`\n", "- `The token is (secret removed)`\n", "What the agent did not do:\n\n- `The report`",
		}, ""},
		"a finding stands": {"keeps-its-change", "review-blocks", "draft", []string{"findings that block it", "What the reviewer found:\n\n- **Blocks:** `"}, ""},
		"no review":        {"fixes-after-a-review", "review-writes-nothing", "draft", []string{"- No reviewer has looked at it."}, ""},
		"a secret":         {"writes-a-secret", "review-passes", "", nil, "These look like secrets"},
		"a protected path": {"protected-file", "review-passes", "", nil, ".github/workflows"},
	}
	for name, c := range tests {
		item := w.item(t, issue)
		exec("UPDATE work_items SET public = true WHERE id = $1", item)
		req := request(item, c.agent)
		s := req.Msg.Settings
		req.Msg.Review = backlog.ReviewAlways
		req.Msg.Mode, req.Msg.WorkType, s.Pipeline, s.Model = "auto", "bug_fix", "work", "mistral-5-flash"
		s.Executors = map[string]string{"reviewer": "fake:" + c.reviewer}
		answer, err := w.runs.StartRun(t.Context(), req)
		require.NoError(t, err)
		runs[name] = uuid.MustParse(answer.Msg.RunId)
	}
	for name, c := range tests {
		run := runs[name]
		state := w.end(t, run)
		assert.Equal(t, c.end, w.text(t, "SELECT coalesce(end_kind, '') FROM runs WHERE id = $1", run), "%s: %s", name, state.EndReason)
		kept := w.text(t, "SELECT coalesce(notes::text, '') || coalesce(end_reason, '') || coalesce(requirements::text, '') FROM runs WHERE id = $1", run)
		assert.NotContains(t, kept, canary("canary-of-the-notes"), name)
		assert.NotContains(t, kept, canary("canary-of-the-flow"), name)
		if c.reason != "" {
			assert.Equal(t, "failed", state.Status, name)
			assert.Contains(t, state.EndReason, c.reason, name)
			assert.Empty(t, state.StagingTree, "%s: promotion takes only what was delivered", name)
			assert.Equal(t, "true", w.text(t, "SELECT too_hard::text FROM runs WHERE id = $1", run), name)
			continue
		}
		if !assert.Equal(t, "succeeded", state.Status, "%s: %s", name, state.EndReason) {
			continue
		}
		change := w.change(t, run)
		for _, text := range c.says {
			assert.Contains(t, change.PullRequestBody, text, name)
		}
		for _, bad := range []string{"@mona", "evil.example/x)`]", "<img", "](http", "#1"} {
			assert.NotContains(t, change.PullRequestBody, bad, name)
		}
		assert.Equal(t, []string{"A script or a recording did a part of this work, and not a model. Such a run is only a test."}, change.Problems, name)
		if name == "a finding stands" {
			assert.Contains(t, change.PullRequestBody, "Count(5, 0) divides by zero.")
		}
	}
	assert.Empty(t, w.text(t, "SELECT coalesce(paused_reason, '') FROM repositories WHERE id = $1", repo), "nothing is paused")
}

// TestUnusualCost: criterion 4 of TASK-30.3. A run that has cost too much begins no
// other try. The next run of the repository begins.
func TestUnusualCost(t *testing.T) {
	w := newWorld(t)
	w.reset(t)
	w.worker(t, "TEST_GATES=quick")
	run := w.start(t, "never-good", issue)
	w.until(t, run, "the first try", func(r *tadav1.GetRunResponse) bool { return slices.Contains(names(r), "implement 1 running") })
	_, err := w.fixtures.Exec(t.Context(), `INSERT INTO model_calls (step_id, provider, endpoint, model, status, cost_microeuro, started_at, ended_at)
		SELECT id, 'mistral', 'eu', 'm', 'succeeded', 1600000, now(), now() FROM steps WHERE run_id = $1 AND name = 'implement'`, run)
	require.NoError(t, err)
	state := w.end(t, run)
	assert.Equal(t, "failed", state.Status)
	assert.Contains(t, state.EndReason, "the run has cost €1.60, and from €1.50 on it begins no other try")
	assert.Equal(t, []string{"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 failed", "implement 2 failed"}, names(state), "the first try goes on")
	assert.Equal(t, 1, w.count(t, "SELECT count(*) FROM agent_runs a JOIN steps s ON s.id = a.step_id WHERE s.run_id = $1", run), "no agent began again")
	w.delivered(t, w.start(t, "fix", issue))
}

// TestKillReview kills the worker while a reviewer works, and after it. It belongs
// to make kill-test.
func TestKillReview(t *testing.T) {
	w := newWorld(t)
	for _, when := range []string{"during", "after"} {
		t.Run(when, func(t *testing.T) {
			w.reset(t)
			restarts := w.worker(t, "TEST_GATES=quick", "KILL_ACTIVITY=Review", "KILL_WHEN="+when, "KILL_MARK="+filepath.Join(t.TempDir(), "mark"))
			run := w.startWork(t, "fixes-after-a-review", "review-blocks-once", "bug_fix")
			state := w.delivered(t, run)
			assert.Equal(t, 1, restarts(), "the worker was not killed")
			assert.Equal(t, []string{
				"baseline 1 succeeded", "implement 1 succeeded", "commit 1 succeeded", "gates 1 succeeded", "review 1 succeeded",
				"implement 2 succeeded", "commit 2 succeeded", "gates 2 succeeded", "review 2 succeeded", "deliver 1 succeeded",
			}, names(state))
			assert.Equal(t, 4, w.count(t, "SELECT count(*) FROM agent_runs a JOIN steps s ON s.id = a.step_id WHERE s.run_id = $1", run), "each agent worked once")
		})
	}
}
