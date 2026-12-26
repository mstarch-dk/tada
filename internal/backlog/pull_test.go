//go:build postgres

package backlog

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// TestMergedPulls is about what a line of a merged pull request does to an item
// in each state. internal/promotion finds the lines.
func TestMergedPulls(t *testing.T) {
	w := newWorld(t)
	pulls := int32(0)
	record := func(id uuid.UUID, completes bool) MergedPull {
		t.Helper()
		pulls++
		p := MergedPull{Number: pulls, Address: "https://github.com/acme/x/pull/1", Author: "dev", CanWrite: true, MergedAt: time.Now(), Item: w.get(id).Number, Completes: completes}
		require.NoError(t, w.RecordPull(t.Context(), Tada(), w.repository, p))
		return p
	}
	result := func(p MergedPull) (result string) {
		t.Helper()
		require.NoError(t, w.Pool.QueryRow(t.Context(), "SELECT result FROM item_pulls WHERE repository_id = $1 AND pull_request_number = $2", w.repository, p.Number).Scan(&result))
		return result
	}

	t.Run("taken by a person, with an open criterion", func(t *testing.T) {
		id := w.item("a", Change{Criteria: Checklist{Add: []string{"c"}}})
		require.NoError(t, w.Take(t.Context(), w.robot, id, w.get(id).Version, false))
		p := record(id, true)
		require.Equal(t, "completed", result(p))
		require.Equal(t, Done, w.get(id).State)
		version := w.get(id).Version
		require.NoError(t, w.RecordPull(t.Context(), Tada(), w.repository, p))
		require.Equal(t, version, w.get(id).Version, "the second time changes nothing")
	})
	t.Run("released", func(t *testing.T) {
		id := w.item("b", Change{})
		require.NoError(t, w.release(id))
		record(id, false)
		require.True(t, w.get(id).Released, "a link is no change of the text")
		record(id, true)
		require.Equal(t, Done, w.get(id).State)
		require.False(t, w.get(id).Released)
	})
	t.Run("declined", func(t *testing.T) {
		id := w.item("c", Change{})
		require.NoError(t, w.edit(w.operator, id, Change{State: ptr(Declined), DeclineReason: "no"}))
		require.Equal(t, "declined", result(record(id, true)))
		require.Equal(t, Declined, w.get(id).State)
		require.Len(t, w.get(id).References, 1)
	})
	t.Run("tada works on it", func(t *testing.T) {
		id := w.item("d", Change{})
		require.NoError(t, w.release(id))
		run := w.run(id)
		p := record(id, true)
		require.NoError(t, w.CompleteWaiting(t.Context(), Tada(), w.repository))
		require.Equal(t, "waits", result(p))
		require.Equal(t, InProgress, w.get(id).State)
		// The run fails, and the item goes to a person.
		w.exec("UPDATE runs SET status = 'failed', ended_at = now(), end_reason = 'x' WHERE id = $1", run)
		w.exec("UPDATE work_items SET state = 'needs_person' WHERE id = $1", id)
		require.NoError(t, w.CompleteWaiting(t.Context(), Tada(), w.repository))
		require.Equal(t, "completed", result(p))
		require.Equal(t, Done, w.get(id).State)
	})
	t.Run("nobody else may, and other repositories stay apart", func(t *testing.T) {
		id := w.item("e", Change{})
		p := MergedPull{Number: 100, Address: "a", Author: "dev", CanWrite: true, MergedAt: time.Now(), Item: w.get(id).Number, Completes: true}
		for _, a := range []Actor{w.admin, w.robot, Run(uuid.New())} {
			require.ErrorIs(t, w.RecordPull(t.Context(), a, w.repository, p), ErrForbidden)
			require.ErrorIs(t, w.CompleteWaiting(t.Context(), a, w.repository), ErrForbidden)
		}
		require.NoError(t, w.RecordPull(t.Context(), Tada(), w.other, p))
		p.CanWrite = false
		require.NoError(t, w.RecordPull(t.Context(), Tada(), w.repository, p))
		require.Equal(t, "no_write_access", result(p))
		require.Equal(t, Ready, w.get(id).State)
		known, err := db.New(w.Pool).ListItemPulls(t.Context(), db.ListItemPullsParams{RepositoryID: pg.UUID(w.other), PullRequestNumber: 100})
		require.NoError(t, err)
		require.Len(t, known, 1)
	})
}
