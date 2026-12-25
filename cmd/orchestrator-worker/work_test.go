//go:build bugfix

package main

import (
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
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/promotion"
	"tada/internal/review"
)

// startWork starts a run of the pipeline work, with an agent that is a script and
// another one that reviews it.
func (w *world) startWork(t *testing.T, agent, reviewer, work string) uuid.UUID {
	t.Helper()
	req := request(w.item(t, issue), agent)
	s := req.Msg.Settings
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
	}{
		"bug_fix":       {"fixes-after-a-review", []string{"reproduction"}},
		"small_feature": {"adds-a-feature", []string{"changed_lines"}},
		"test_addition": {"adds-a-test", []string{"only_tests"}},
		"refactoring":   {"refactors", []string{"unchanged_tests"}},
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
		assert.NotContains(t, change.PullRequestBody, change.Review.Findings[0].Title)
		assert.NotContains(t, change.PullRequestBody, change.Review.Findings[0].Explanation)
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
		req.Msg.WorkType, req.Msg.Settings.Model = "refactoring", "claude-sonnet-5-5"
		_, err = w.runs.StartRun(t.Context(), req)
		require.ErrorContains(t, err, "claude", "the reviewer would be of the same family")
	})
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
