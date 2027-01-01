package backlog

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
)

// Whole is the backlog of a repository with everything in it, for the way in
// and out of Backlog.md: internal/backlogimport.
type Whole struct {
	Settings   Settings
	Milestones []Milestone
	Items      []WholeItem // in the order of List
	Requests   []Request
}

// WholeItem is an item with its history, the oldest entry first.
type WholeItem struct {
	Details // without Work and Similar
	History []Entry
}

// WhoAsks is the actor of a request to the API: a person, or the assistant of
// one.
func WhoAsks(ctx context.Context) (Actor, error) { return whoeverLoggedIn(ctx) }

// ForClient turns an error of this package into the one for a client.
func ForClient(err error) error {
	_, err = answer(new(struct{}), err)
	return err
}

// Refuse makes an error that a client may see. reason is one of those above,
// such as ErrRefused.
func Refuse(reason error, format string, args ...any) error { return refuse(reason, format, args...) }

// Export gives a person everything, to be written into files. An assistant and
// a run are refused, because the files can publish text of agents (threat T12).
// The audit log says who did it.
func (b Backlog) Export(ctx context.Context, a Actor, repository uuid.UUID) (whole Whole, err error) {
	if err := a.decides(auth.ExportBacklog); err != nil {
		return Whole{}, err
	}
	err = pgx.BeginTxFunc(ctx, b.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
		q := db.New(tx)
		if whole, err = ReadWhole(ctx, q, repository); err != nil {
			return err
		}
		return b.audit(ctx, q, a, "backlog.exported", pg.UUID(repository), pgtype.UUID{}, map[string]any{"items": len(whole.Items)})
	})
	return whole, err
}

// Import lets a person with the role admin store a backlog from elsewhere: it
// sets numbers, times and names, which nobody else can. work stores it with q,
// alone in this backlog, and says how many items it stored. If it stored none,
// nothing happened that the audit log needs.
func (b Backlog) Import(ctx context.Context, a Actor, repository uuid.UUID, work func(q *db.Queries) (stored int, err error)) error {
	if err := a.decides(auth.ImportBacklog); err != nil {
		return err
	}
	return b.write(ctx, a, repository, func(q *db.Queries, _ db.Backlog) error {
		stored, err := work(q)
		if err != nil || stored == 0 {
			return err
		}
		return b.audit(ctx, q, a, "backlog.imported", pg.UUID(repository), pgtype.UUID{}, map[string]any{"items": stored})
	})
}

// ReadWhole reads it in the transaction of q. It does not ask who may.
func ReadWhole(ctx context.Context, q *db.Queries, repository uuid.UUID) (Whole, error) {
	var w Whole
	id := pg.UUID(repository)
	settings, err := q.GetBacklog(ctx, id)
	if err != nil {
		return w, missing(err, "repository")
	}
	w.Settings = Settings{Prefix: settings.ItemPrefix, DoneDefaults: settings.DoneDefaults, DefaultMode: settings.DefaultMode, ReviewPolicy: settings.ReviewPolicy, Version: settings.Version, Askers: settings.ReviewAskers.String}
	if w.Settings.ReviewRules, err = storedRules(settings.ReviewRules); err != nil {
		return w, err
	}
	if w.Milestones, err = milestones(ctx, q, id); err != nil {
		return w, err
	}
	if w.Requests, err = requests(ctx, q, db.ListRequestsParams{RepositoryID: id}); err != nil {
		return w, err
	}
	all, err := items(ctx, q, id, pgtype.UUID{}, Filter{})
	if err != nil {
		return w, err
	}
	for _, i := range all {
		d, err := details(ctx, q, pg.UUID(i.ID))
		if err != nil {
			return w, err
		}
		history, err := entries(ctx, q, db.ListHistoryParams{ItemID: pg.UUID(i.ID)})
		if err != nil {
			return w, err
		}
		w.Items = append(w.Items, WholeItem{d, history})
	}
	return w, nil
}
