package pipeline

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"tada/definitions"
	"tada/internal/agentrun"
	"tada/internal/definition"
	"tada/internal/environment"
	"tada/internal/executor"
	"tada/internal/executor/fake"
	"tada/internal/gen/db"
	"tada/internal/sandbox"
)

// proven is a server on which a sandbox may start. Any other call is a mistake of
// the test: fit must make no sandbox.
type proven struct{ sandbox.Provider }

func (proven) Ready(context.Context) error { return nil }

type shelf struct {
	Snapshots
	snapshot environment.Snapshot
	missing  []environment.Service
}

func (s shelf) Latest(context.Context, string) (environment.Snapshot, error) { return s.snapshot, nil }

func (s shelf) Missing(context.Context, []environment.Service) ([]environment.Service, error) {
	return s.missing, nil
}

// TestImageOfAService: a run whose sandboxes could not start goes to a person
// before an agent or a gate works, and the text says what to do.
func TestImageOfAService(t *testing.T) {
	set, err := definition.Load(definitions.Files, definition.Known)
	require.NoError(t, err)
	spec, err := environment.Load("sharpquill")
	require.NoError(t, err)
	settings, err := json.Marshal(Settings{Executor: "fake:fix", GatewayMode: "fake", FakeScript: "s"})
	require.NoError(t, err)
	row := db.GetRunRow{ProductName: "mstarch-dk/sharpquill", Settings: settings}
	images := shelf{snapshot: environment.Snapshot{Specification: spec, Image: "sha256:x"}}
	a := Activities{Runner: &agentrun.Runner{Sandboxes: proven{}, Executors: []executor.Executor{fake.New(nil, "fix", nil)}}, Images: images}

	_, snapshot, err := a.fit(t.Context(), row, set)
	require.NoError(t, err)
	require.Equal(t, "sha256:x", snapshot.Image)

	images.missing = spec.Services
	a.Images = images
	_, _, err = a.fit(t.Context(), row, set)
	require.True(t, isPerson(err), "%v", err)
	require.ErrorContains(t, err, "postgres ("+spec.Services[0].Image+")")
	require.ErrorContains(t, err, "`pilot ship "+spec.Services[0].Image+"`")
}
