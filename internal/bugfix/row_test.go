package bugfix

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"go.temporal.io/sdk/temporal"

	"tada/definitions"
	"tada/internal/definition"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

func TestRowGates(t *testing.T) {
	stopped := temporal.NewNonRetryableApplicationError("the row changed", rowChanged, nil)
	for name, test := range map[string]struct {
		baseline, judge RowResult
		failed          error
		judged          bool
		want            RowResult
	}{
		"passed":      {judge: RowResult{Status: rowPassed}, judged: true, want: RowResult{Status: rowPassed}},
		"refused":     {judge: RowResult{rowRefused, "a test fails"}, judged: true, want: RowResult{rowRefused, "a test fails"}},
		"broken main": {baseline: RowResult{rowBroken, "it does not build"}, want: RowResult{rowBroken, "it does not build"}},
		"not wanted":  {failed: stopped, want: RowResult{rowStopped, "the row changed"}},
		"no sandbox":  {failed: person("no sandbox can start"), want: RowResult{rowError, "no sandbox can start"}},
		"an error":    {failed: errors.New("gone"), want: RowResult{Status: rowError}},
	} {
		t.Run(name, func(t *testing.T) {
			env := newEnvironment(t)
			env.RegisterWorkflow(RowGates)
			var a *Activities
			check, judged := uuid.New(), false
			env.OnActivity(a.RowBaseline, mock.Anything, check).Return(test.baseline, test.failed)
			env.OnActivity(a.RowJudge, mock.Anything, check).Return(func(context.Context, uuid.UUID) (RowResult, error) { judged = true; return test.judge, nil }).Maybe()
			var got RowResult
			env.OnActivity(a.EndRow, mock.Anything, check, mock.Anything).Return(func(_ context.Context, _ uuid.UUID, r RowResult) error { got = r; return nil }).Once()
			env.ExecuteWorkflow(RowGates, check)
			require.NoError(t, env.GetWorkflowError())
			assert.Equal(t, test.judged, judged)
			assert.Equal(t, test.want.Status, got.Status)
			assert.Contains(t, got.Reason, test.want.Reason)
		})
	}
}

// TestActivities: the worker registers every exported method, and does not start if
// one of them cannot be an activity.
func TestActivities(t *testing.T) {
	assert.NotPanics(t, func() { newEnvironment(t).RegisterActivity(&Activities{}) })
}

func TestToTest(t *testing.T) {
	now := time.Now()
	mine, other := pg.UUID(uuid.New()), pg.UUID(uuid.New())
	p := db.ListRowPlacesToTestRow{RunID: mine, BaseTree: "base", TreeHash: "tree"}
	check := func(run pgtype.UUID, base, tree, environment, status string, ago time.Duration) db.ListRowChecksRow {
		return db.ListRowChecksRow{RunID: run, BaseTree: base, TreeHash: tree, Environment: environment, Status: status, EndedAt: pgtype.Timestamptz{Time: now.Add(-ago), Valid: true}}
	}
	refusal := check(mine, "base", "tree", "e", rowRefused, 0)
	for name, test := range map[string]struct {
		checks []db.ListRowChecksRow
		want   bool
	}{
		"new":                              {nil, true},
		"passed in another order":          {[]db.ListRowChecksRow{check(other, "x", "tree", "e", rowPassed, 0)}, false},
		"passed with an older environment": {[]db.ListRowChecksRow{check(mine, "base", "tree", "old", rowPassed, 0)}, true},
		"refused once":                     {[]db.ListRowChecksRow{refusal}, true},
		"refused twice":                    {[]db.ListRowChecksRow{refusal, refusal}, false},
		"refused, then passed":             {[]db.ListRowChecksRow{check(mine, "base", "tree", "e", rowPassed, 0), refusal}, false},
		"another change was refused":       {[]db.ListRowChecksRow{check(other, "base", "tree", "e", rowRefused, 0), check(other, "base", "tree", "e", rowRefused, 0)}, true},
		"refused on another main":          {[]db.ListRowChecksRow{check(mine, "x", "tree", "e", rowRefused, 0), check(mine, "x", "tree", "e", rowRefused, 0)}, true},
		"main is broken for everybody":     {[]db.ListRowChecksRow{check(other, "base", "y", "e", rowBroken, 0), check(other, "base", "z", "e", rowBroken, 0)}, false},
		"the gates could not work":         {[]db.ListRowChecksRow{check(mine, "base", "tree", "e", rowError, time.Minute)}, false},
		"and an hour later":                {[]db.ListRowChecksRow{check(mine, "base", "tree", "e", rowError, 2*time.Hour)}, true},
	} {
		t.Run(name, func(t *testing.T) { assert.Equal(t, test.want, toTest(p, test.checks, "e", now)) })
	}
}

func TestGoesOn(t *testing.T) {
	assert.True(t, goesOn(Verdict{Passed: true}, nil))
	assert.False(t, goesOn(Verdict{}, []string{"lint"}), "what failed cannot be accepted")
	assert.True(t, goesOn(Verdict{Open: []string{"lint"}}, []string{"lint", "reviewer:blocked"}))
	assert.False(t, goesOn(Verdict{Open: []string{"lint", "reproduction"}}, []string{"lint"}))
}

// TestRowStages: the row asks for every gate that a run of the pipeline has.
func TestRowStages(t *testing.T) {
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	a := &Activities{Definitions: set}
	for _, name := range []string{pipelineName, workName} {
		flow, err := a.flow(name)
		require.NoError(t, err)
		want := map[string]bool{}
		for _, step := range flat(flow.Steps) {
			for _, stage := range step.Stages {
				for _, gate := range stage {
					want[gate] = true
				}
			}
		}
		got := map[string]bool{}
		for _, stage := range rowStages(flow) {
			for _, gate := range stage {
				assert.False(t, got[gate], "%s twice", gate)
				got[gate] = true
			}
		}
		assert.NotEmpty(t, got)
		assert.Equal(t, want, got, name)
	}
}
