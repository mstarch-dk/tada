package bugfix

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/internal/agentrun"
	"tada/internal/platformconfig"
)

// TestChangedDefinitionsNeedAPerson: trying again does not repair a version that
// somebody changed in Postgres, and another error can pass.
func TestChangedDefinitionsNeedAPerson(t *testing.T) {
	var fails error
	a := &Activities{Used: func(context.Context, string) ([]agentrun.Definition, error) { return nil, fails }}
	_, err := a.used(t.Context(), pipelineName)
	require.NoError(t, err)
	fails = fmt.Errorf("%w: version 2", platformconfig.ErrChanged)
	_, err = a.used(t.Context(), pipelineName)
	require.True(t, isPerson(err))
	require.ErrorContains(t, err, "version 2")
	fails = errors.New("no connection")
	_, err = a.used(t.Context(), pipelineName)
	require.Error(t, err)
	require.False(t, isPerson(err))
}
