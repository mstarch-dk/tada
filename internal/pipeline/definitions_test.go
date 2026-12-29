package pipeline

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/backlog"
	"tada/internal/definition"
	"tada/internal/gen/db"
	"tada/internal/platformconfig"
	"tada/internal/platformconfig/platformconfigtest"
)

// failing are versions that nobody can follow.
type failing struct{ error }

func (f failing) Follow(context.Context, int) (platformconfig.Loaded, error) {
	return platformconfig.Loaded{}, f.error
}

// TestDefinitionsNeedAPerson: trying again does not repair a version that somebody
// changed in Postgres, and another error can pass.
func TestDefinitionsNeedAPerson(t *testing.T) {
	for _, problem := range []error{platformconfig.ErrNobodySigns, platformconfig.ErrNone, platformconfig.ErrChanged, platformconfig.ErrUnusable} {
		versions := failing{fmt.Errorf("%w: version 2", problem)}
		_, err := (&Activities{Definitions: versions}).version(t.Context(), 0)
		require.True(t, isPerson(err))
		require.ErrorContains(t, err, "version 2")
		_, err = newestSet(t.Context(), versions)
		require.ErrorAs(t, err, new(unusable))
	}
	other := failing{errors.New("no connection")}
	_, err := (&Activities{Definitions: other}).version(t.Context(), 0)
	require.ErrorContains(t, err, "no connection")
	require.False(t, isPerson(err))
	_, err = newestSet(t.Context(), other)
	require.False(t, errors.As(err, new(unusable)))
}

// TestKeepsItsVersion: a run follows the version in its plan, and not the newest.
func TestKeepsItsVersion(t *testing.T) {
	first, second := shipped(t), shipped(t)
	delete(second.Agents, "implementer")
	a := &Activities{Definitions: platformconfigtest.Versions{first, second}}
	for number, want := range map[int]int{0: 2, 1: 1, 2: 2} {
		found, err := a.version(t.Context(), number)
		require.NoError(t, err)
		require.Equal(t, want, found.Number)
		_, _, err = agentOf(found.Set, StepInput{Definition: "implementer"})
		require.Equal(t, want == 2, err != nil)
	}
}

func TestSupported(t *testing.T) {
	require.NoError(t, Supported(shipped(t)))
	set := shipped(t)
	delete(set.Pipelines, backlog.Planner)
	require.ErrorContains(t, Supported(set), "no pipeline planner")
	set = shipped(t)
	work := set.Pipelines[workName]
	work.Steps = work.Steps[:1]
	set.Pipelines[workName] = work
	require.ErrorContains(t, Supported(set), "the pipeline work cannot run: its last step must be promote")
}

// TestStillFits: what a person and the promotion relied on when the run was made
// also holds for a newer version.
func TestStillFits(t *testing.T) {
	set := shipped(t)
	work := set.Pipelines[workName]
	row := db.GetRunRow{WorkType: work.TaskTypes[0]}
	require.NoError(t, stillFits(set, work, row))
	require.NoError(t, stillFits(set, work, db.GetRunRow{}), "an old run has no type")
	row.WorkType = "gardening"
	require.ErrorContains(t, stillFits(set, work, row), "not for the type of work gardening any more")

	row.WorkType = work.TaskTypes[0]
	definition.Known.Tools["mail/read"] = definition.Tool{PrivateData: true}
	defer delete(definition.Known.Tools, "mail/read")
	for name := range set.Agents {
		a := set.Agents[name]
		a.Tools = []string{"mail/read"}
		set.Agents[name] = a
	}
	require.ErrorContains(t, stillFits(set, work, row), "mail/read")
	row.ReadsElsewhere = true
	require.NoError(t, stillFits(set, work, row))
}
