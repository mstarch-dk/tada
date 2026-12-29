//go:build postgres

package pipeline

import (
	"errors"
	"fmt"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/backlog"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/platformconfig"
)

// TestReleasedNeedsAVersion: criterion 2 of TASK-21.34. Without a version that a run can
// follow, nothing begins and nothing is lost, and each person who asks sees why.
func TestReleasedNeedsAVersion(t *testing.T) {
	w := newReleased(t)
	none := failing{fmt.Errorf("%w: version 4: it has another content", platformconfig.ErrChanged)}
	const why = "is not what the owner signed: version 4"
	w.release(w.operator, w.item("released", backlog.Change{}))
	queued := w.item("queued", backlog.Change{})
	begin := func(versions Versions, item uuid.UUID) error {
		_, err := API{Pool: w.Pool, Definitions: versions}.StartRun(auth.WithCaller(t.Context(), w.operator), connect.NewRequest(&tadav1.StartRunRequest{
			WorkItemId: item.String(), Settings: &tadav1.RunSettings{Executor: "fake:fix", GatewayMode: "fake", FakeScript: "s"},
		}))
		return err
	}
	require.NoError(t, begin(only(shipped(t)), queued))

	for range 2 {
		runs, failed, err := startNew(t.Context(), w.Pool, none)
		require.NoError(t, err)
		require.Empty(t, runs)
		require.ErrorContains(t, failed, why)
	}
	require.Equal(t, "queued", w.run(w.runOf(queued)).Status)
	err := begin(none, w.item("by hand", backlog.Change{}))
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	require.ErrorContains(t, err, why)
	q, repository := db.New(w.Pool), pgtype.UUID{Bytes: w.repository, Valid: true}
	row, err := q.GetStartSettings(t.Context(), repository)
	require.NoError(t, err)
	require.Contains(t, Obstacle(t.Context(), q, none, repository, row), why)

	runs, failed, err := startNew(t.Context(), w.Pool, only(shipped(t))) // repaired
	require.NoError(t, errors.Join(failed, err))
	require.Len(t, runs, 2)
}
