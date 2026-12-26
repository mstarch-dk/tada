package backlog

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/runcontrol"
)

// The modes of an item, from the fewest stops to the most (ADR-0040). A mode says
// where tada waits for a person, and never what the gates check.
const (
	ModeAuto   = "auto"   // nowhere
	ModePlan   = "plan"   // after the plan, before the work
	ModeManual = "manual" // also at each question, and before the change goes to GitHub
)

var modes = []string{ModeAuto, ModePlan, ModeManual}

func knownMode(mode string) error {
	if !slices.Contains(modes, mode) {
		return refuse(ErrInvalid, "there is no mode %q: it is auto, plan or manual", mode)
	}
	return nil
}

// ModeOf returns the mode that somebody chose, or the default of the repository if
// it is empty.
func ModeOf(ctx context.Context, q *db.Queries, repository pgtype.UUID, chosen string) (string, error) {
	if chosen != "" {
		return chosen, knownMode(chosen)
	}
	return q.GetDefaultMode(ctx, repository)
}

// ChangeMode changes the mode of released items, and of the runs that work on
// items or wait. It changes all of them, or none if one refuses it. The mode counts
// from the next point where a run could wait. Only a person who may release items
// changes it towards fewer stops, and with onlyMore nobody does. With ModeAuto, a run
// that waits for a yes to its plan goes on: went has those. A question still needs
// its answer, and a finished change its approval.
func (b Backlog) ChangeMode(ctx context.Context, a Actor, repository uuid.UUID, items []Choice, mode string, onlyMore bool) (ids, went []uuid.UUID, err error) {
	if err := a.may(auth.ChangeBacklog); err != nil {
		return nil, nil, err
	}
	switch err := knownMode(mode); {
	case err != nil:
		return nil, nil, err
	case len(items) == 0:
		return nil, nil, refuse(ErrInvalid, "which item?")
	case len(items) > mostAtOnce:
		return nil, nil, refuse(ErrInvalid, "at most %d items at once", mostAtOnce)
	}
	// The controls before the backlog, as every other change of a run.
	err = runcontrol.Alone(ctx, b.Pool, func(q *db.Queries) error {
		return b.writeIn(ctx, q, a, repository, func(db.Backlog) error {
			for _, one := range items {
				id, err := byNumber(ctx, q, pg.UUID(repository), one.Number)
				if err != nil {
					return err
				}
				goes, run, err := b.changeMode(ctx, q, a, id, one.Version, mode, onlyMore)
				if err = explain(err); len(items) > 1 && errors.As(err, new(refusal)) {
					return refuse(errors.Unwrap(err), "%s: %s. Nothing was changed", one.Number, err)
				}
				if err != nil {
					return err
				}
				if goes {
					went = append(went, run)
				}
				ids = append(ids, id.Bytes)
			}
			return nil
		})
	})
	if err = explain(err); err != nil {
		return nil, nil, err
	}
	return ids, went, nil
}

func (b Backlog) changeMode(ctx context.Context, q *db.Queries, a Actor, id pgtype.UUID, version int32, mode string, onlyMore bool) (goes bool, run uuid.UUID, err error) {
	item, err := lockVersion(ctx, q, id, version)
	if err != nil {
		return false, run, err
	}
	active, err := q.GetActiveRunOfItem(ctx, id)
	works := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, run, err
	}
	now := item.ReleaseMode.String
	switch {
	case works && active.Mode == "":
		return false, run, refuse(ErrRefused, "the run on %s only plans and changes no code, so it has no mode", item.Number)
	case works:
		now = active.Mode
	case item.State == InProgress:
		return false, run, refuse(ErrRefused, "the run on %s has ended, so its mode counts nowhere any more: decide about its change", item.Number)
	case !item.ReleasedAt.Valid:
		return false, run, refuse(ErrRefused, "%s is not released, and no run works on it", item.Number)
	}
	if now == mode {
		return false, run, nil
	}
	if slices.Index(modes, mode) < slices.Index(modes, now) {
		if onlyMore {
			return false, run, refuse(ErrForbidden, "%s has the mode %s, and %s has fewer stops: a person chooses that on the page of the item", item.Number, now, mode)
		}
		if err := a.decides(auth.ReleaseItem); err != nil {
			return false, run, err
		}
	}
	if item.ReleasedAt.Valid {
		if err := q.SetModeOfRelease(ctx, db.SetModeOfReleaseParams{ID: id, Mode: mode}); err != nil {
			return false, run, err
		}
	}
	about := map[string]any{"number": item.Number, "from": now, "to": mode}
	if works {
		run = active.ID.Bytes
		about["run"] = run
		if err := q.SetModeOfRun(ctx, db.SetModeOfRunParams{ID: active.ID, Mode: mode}); err != nil {
			return false, run, err
		}
	}
	if err := b.audit(ctx, q, a, "work_item.mode_changed", item.RepositoryID, id, about); err != nil {
		return false, run, err
	}
	if !works || mode != ModeAuto {
		return false, run, nil
	}
	if goes, err = q.WaitsForPlan(ctx, active.ID); err != nil || !goes {
		return false, run, err
	}
	// The same as a yes on the page of the run, by the same person.
	by := runcontrol.By{Service: b.Service, Person: a.caller.ID, Command: "mode"}
	return true, run, runcontrol.GoOnIn(ctx, q, run, by, func(q *db.Queries, _ db.GetOpenWaitRow) (string, error) {
		return "", q.StartWorkItem(ctx, id)
	})
}
