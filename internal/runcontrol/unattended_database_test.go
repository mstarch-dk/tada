//go:build postgres

package runcontrol

import (
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// TestUnattended: criteria 1 and 5 of TASK-30.2. The permission needs the
// conditions and two words of the owner, and counts only while they hold.
func TestUnattended(t *testing.T) {
	w := newWorld(t)
	api := API{Pool: w.pool}
	ctx := auth.WithCaller(t.Context(), auth.Caller{ID: owner, Login: "owner", Roles: []auth.Role{auth.Admin}, Fresh: true})
	repository := func(name string) uuid.UUID {
		id := uuid.New()
		w.exec("INSERT INTO repositories (id, staging_name, product_name) VALUES ($1, $2::text, $2::text)", id, name)
		return id
	}
	allow := func(change func(*tadav1.AllowUnattendedRequest)) error {
		m := &tadav1.AllowUnattendedRequest{Repository: "acme/a", Reason: "nights", ConfirmExceptions: true, ConfirmToken: true}
		if change != nil {
			change(m)
		}
		answer, err := api.AllowUnattended(ctx, connect.NewRequest(m))
		if err == nil {
			require.True(t, answer.Msg.Unattended.Allowed)
			require.Empty(t, answer.Msg.Unattended.Missing)
		}
		return err
	}
	state := func(name string) *tadav1.Unattended {
		t.Helper()
		answer, err := api.GetStatus(ctx, connect.NewRequest(&tadav1.GetStatusRequest{}))
		require.NoError(t, err)
		for _, u := range answer.Msg.Unattended {
			if u.Repository == name {
				return u
			}
		}
		t.Fatal("no such repository")
		return nil
	}
	refused := func(err error, code connect.Code, why string) {
		t.Helper()
		require.ErrorContains(t, err, why)
		require.Equal(t, code, connect.CodeOf(err))
		require.False(t, state("acme/a").Allowed)
	}
	id := repository("acme/a")

	refused(allow(nil), connect.CodeFailedPrecondition, "has not looked")
	w.exec("INSERT INTO product_looks (repository_id, failure, failed_at) VALUES ($1, 'GitHub answered with the status 403', now())", id)
	refused(allow(nil), connect.CodeFailedPrecondition, "status 403")
	look := func(ago time.Duration, private bool, obstacles ...string) {
		if obstacles == nil {
			obstacles = []string{}
		}
		w.exec("UPDATE product_looks SET looked_at = now() - $2::interval, private = $3, obstacles = $4 WHERE repository_id = $1", id, ago, private, obstacles)
	}
	look(0, false, "the workflow x reaches KEY", "no rules")
	refused(allow(nil), connect.CodeFailedPrecondition, "the workflow x reaches KEY; no rules")
	look(time.Hour, false)
	refused(allow(nil), connect.CodeFailedPrecondition, "has not seen the repository on GitHub since")
	look(0, false)
	refused(allow(func(m *tadav1.AllowUnattendedRequest) { m.ConfirmExceptions = false }), connect.CodeInvalidArgument, "Rulesets")
	refused(allow(func(m *tadav1.AllowUnattendedRequest) { m.ConfirmToken = false }), connect.CodeInvalidArgument, "Workflow permissions")
	refused(allow(func(m *tadav1.AllowUnattendedRequest) { m.Reason = " " }), connect.CodeInvalidArgument, "reason")
	refused(allow(func(m *tadav1.AllowUnattendedRequest) { m.Repository = "acme/none" }), connect.CodeNotFound, "")

	require.NoError(t, allow(nil))
	require.Equal(t, "owner", state("acme/a").AllowedBy)
	require.True(t, state("acme/a").OnlyPublicItems)
	require.Equal(t, "1", w.text("SELECT count(*) FROM events WHERE type = 'unattended.allowed' AND person_id = $1 AND repository_id = $2", owner, id))

	// Released before, and not public.
	w.exec("INSERT INTO work_items (repository_id, type, title, body, created_by, state, released_at, released_by, release_type, release_mode) VALUES ($1, 'bug', 't', 'b', $2, 'ready', now(), $2, 'bug_fix', 'manual')", id, owner)
	require.EqualValues(t, 1, state("acme/a").ReleasedWithoutMark)

	missing := func(want string) {
		t.Helper()
		u := state("acme/a")
		require.True(t, u.Allowed, "the permission stays")
		if want == "" {
			require.Empty(t, u.Missing)
			return
		}
		require.Len(t, u.Missing, 1)
		require.Contains(t, u.Missing[0], want)
	}
	missing("")
	look(0, false, "a condition is lost")
	missing("a condition is lost")
	look(0, false)
	missing("")
	look(31*time.Minute, false)
	missing("GitHub since")
	look(0, false)
	w.exec("UPDATE product_looks SET rules_changed_at = now() + interval '1 second' WHERE repository_id = $1", id)
	missing("changed the rules")
	w.exec("UPDATE product_looks SET rules_changed_at = now() - interval '1 day' WHERE repository_id = $1", id)
	missing("")
	look(0, true)
	require.NoError(t, allow(nil), "again")
	require.False(t, state("acme/a").OnlyPublicItems)
	require.Equal(t, "2 1", w.text("SELECT count(*) || ' ' || count(ended_at) FROM unattended_permissions WHERE repository_id = $1", id), "the first one ended, and stays in the history")
	look(0, false)
	missing("was private")
	require.True(t, state("acme/a").OnlyPublicItems, "at once")

	end := func() error {
		_, err := api.EndUnattended(ctx, connect.NewRequest(&tadav1.EndUnattendedRequest{Repository: "acme/a", Reason: "enough"}))
		return err
	}
	require.NoError(t, end())
	require.False(t, state("acme/a").Allowed)
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(end()))
	require.Equal(t, "1", w.text("SELECT count(*) FROM events WHERE type = 'unattended.ended'"))

	// tada itself, also with everything in place and a row by hand.
	own := repository("mstarch-dk/tada")
	w.exec("INSERT INTO product_looks (repository_id, looked_at, private) VALUES ($1, now(), false)", own)
	err := allow(func(m *tadav1.AllowUnattendedRequest) { m.Repository = "mstarch-dk/tada" })
	require.ErrorContains(t, err, "never changes its own code")
	w.exec("INSERT INTO unattended_permissions (repository_id, allowed_by, reason, private) VALUES ($1, $2, 'r', false)", own, owner)
	require.Contains(t, state("mstarch-dk/tada").Missing[0], "never changes its own code")
	now, err := db.New(w.pool).GetUnattended(t.Context(), pgtype.UUID{Bytes: own, Valid: true})
	require.NoError(t, err)
	now.AllowedAt = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	require.Contains(t, strings.Join(Unattended(now).Without(time.Now()), " "), "never changes its own code")
}
