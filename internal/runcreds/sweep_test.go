package runcreds

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/db"
	"tada/internal/pg"
)

// standIn answers like Forgejo about users, and like the database about runs.
type standIn struct {
	db.DBTX
	runs    []db.ListRunsForCredentialsRow
	blocked map[string]bool // every user, by its name
	access  map[string]bool // who is a collaborator
	broken  bool            // it cannot take access away
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	switch {
	case r.Method == http.MethodGet && name == "users":
		list := []map[string]any{{"login": "tada-bot"}}
		for user, blocked := range s.blocked {
			list = append(list, map[string]any{"login": user, "prohibit_login": blocked})
		}
		_ = json.NewEncoder(w).Encode(list)
	case r.Method == http.MethodDelete && strings.Contains(r.URL.Path, "/collaborators/"):
		if s.broken {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		delete(s.access, name)
	case r.Method == http.MethodPatch:
		s.blocked[name] = true
	case r.Method == http.MethodDelete:
		delete(s.blocked, name)
		delete(s.access, name)
	}
}

type runRows struct {
	pgx.Rows
	left []db.ListRunsForCredentialsRow
}

func (r *runRows) Next() bool { return len(r.left) > 0 }
func (r *runRows) Close()     {}
func (r *runRows) Err() error { return nil }
func (r *runRows) Scan(to ...any) error {
	*to[0].(*pgtype.UUID), *to[1].(*bool), *to[2].(*string) = r.left[0].ID, r.left[0].Active, r.left[0].StagingName
	r.left = r.left[1:]
	return nil
}

func (s *standIn) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return &runRows{left: s.runs}, nil
}

func (s *standIn) keeper(t *testing.T) *Keeper {
	server := httptest.NewServer(s)
	t.Cleanup(server.Close)
	return &Keeper{Queries: db.New(s), Admin: Forgejo{URL: server.URL}}
}

// add makes a user with access.
func (s *standIn) add(run uuid.UUID, number int) string {
	name := user{run: run, number: number}.name()
	s.blocked[name], s.access[name] = false, true
	return name
}

func newStandIn() *standIn {
	return &standIn{blocked: map[string]bool{}, access: map[string]bool{}}
}

func TestSweep(t *testing.T) {
	s := newStandIn()
	works, ended, unknown := uuid.New(), uuid.New(), uuid.New()
	s.runs = []db.ListRunsForCredentialsRow{
		{ID: pg.UUID(works), Active: true, StagingName: "acme/shop"}, {ID: pg.UUID(ended), StagingName: "acme/shop"},
	}
	before, now, over, lost := s.add(works, 1), s.add(works, 2), s.add(ended, 1), s.add(unknown, 1)
	k := s.keeper(t)
	require.NoError(t, k.Sweep(t.Context()))
	require.Equal(t, map[string]bool{before: true, now: false, over: true, lost: true}, s.blocked)
	require.NotContains(t, s.access, before)
	require.NotContains(t, s.access, over)
	require.Contains(t, s.access, now, "the user of a run that works")

	require.NoError(t, k.Sweep(t.Context()))
	require.Equal(t, map[string]bool{before: true, now: false, over: true}, s.blocked, "the user of a run that no longer exists is deleted")
}

// TestAccessThatCouldNotBeTaken: blocking the user is only half of the work, so the
// clean-up comes back for the other half.
func TestAccessThatCouldNotBeTaken(t *testing.T) {
	for name, end := range map[string]func(*Keeper, uuid.UUID) error{
		"by the end of the run": func(k *Keeper, run uuid.UUID) error { return k.End(t.Context(), run) },
		"by the clean-up":       func(k *Keeper, _ uuid.UUID) error { return k.Sweep(t.Context()) },
	} {
		t.Run(name, func(t *testing.T) {
			s, run := newStandIn(), uuid.New()
			s.runs = []db.ListRunsForCredentialsRow{{ID: pg.UUID(run), StagingName: "acme/shop"}}
			who := s.add(run, 1)
			k := s.keeper(t)
			s.broken = true
			require.ErrorContains(t, end(k, run), "status 500")
			require.True(t, s.blocked[who], "blocked at once all the same")
			require.Error(t, k.Sweep(t.Context()), "still not possible")

			s.broken = false
			require.NoError(t, k.Sweep(t.Context()))
			require.NotContains(t, s.access, who)
			require.Contains(t, s.blocked, who, "the user stays as long as its run")
		})
	}
}
