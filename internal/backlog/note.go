package backlog

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/auth"
	"tada/internal/gen/db"
	"tada/internal/pg"
	"tada/internal/redact"
)

// mostNote is the longest text of each part of a closing note.
const mostNote = 4000

// ClosingNote is what an agent leaves at the end of its step. The person who
// decides about the change sees it. Other agents get it after the approval of
// exactly this text, or after the merge of a pull request that showed it: the
// view passed_notes decides which.
type ClosingNote struct {
	Step       uuid.UUID `json:"step"` // of the agent that wrote it
	Done       string    `json:"done"`
	Decided    string    `json:"decided"`
	NotChecked string    `json:"not_checked"`
}

// PassedNote is a closing note that a person let go on, by an approval in tada or
// by the merge of a pull request that showed it. The text is the one that they
// could see.
type PassedNote struct {
	Run                       uuid.UUID
	Done, Decided, NotChecked string
	ApprovedBy                string // empty: only merged
	At                        time.Time
}

// ListedNote is one for the person who decides whether agents get it.
type ListedNote struct {
	PassedNote
	Number, Title string // of the item
	Pull          int32  // 0: none
	HiddenBecause string // empty: agents get it
}

// mostNotes is how many notes one list has.
const mostNotes = 100

// NoteAsAgent keeps the closing note of a step that works. Another call replaces
// it. Every part is needed, so that "nothing was left unchecked" is a statement
// and not a gap. After the end of the step nobody can change it.
func (b Backlog) NoteAsAgent(ctx context.Context, a Actor, repository uuid.UUID, note ClosingNote) error {
	for _, part := range []struct {
		what string
		text *string
	}{{"text about what was done", &note.Done}, {"text about what was decided", &note.Decided}, {"text about what was not checked", &note.NotChecked}} {
		// First, because it can make a text longer. Other agents and an export
		// will have it.
		*part.text = strings.TrimSpace(redact.Text(*part.text, nil))
		if err := text(part.what, *part.text, mostNote, true); err != nil {
			return err
		}
		if !strings.ContainsFunc(*part.text, unicode.IsLetter) {
			return refuse(ErrInvalid, "the %s has no words", part.what)
		}
	}
	if _, err := itemOfRun(ctx, db.New(b.Pool), a, repository); err != nil {
		return err
	}
	written, err := db.New(b.Pool).WriteNote(ctx, db.WriteNoteParams{
		StepID: pg.UUID(note.Step), RunID: pg.UUID(a.run), Done: note.Done, Decided: note.Decided, NotChecked: note.NotChecked,
	})
	if err != nil {
		return explain(err)
	}
	if written == 0 {
		return refuse(ErrForbidden, "the step has ended")
	}
	return nil
}

// NoteOf returns the note of a step, or nil if its agent left none.
func NoteOf(ctx context.Context, q *db.Queries, step uuid.UUID) (*ClosingNote, error) {
	row, err := q.GetNote(ctx, pg.UUID(step))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // none is an answer
	}
	if err != nil {
		return nil, err
	}
	return &ClosingNote{Step: step, Done: row.Done, Decided: row.Decided, NotChecked: row.NotChecked}, nil
}

// ApproveNote belongs to the approval of a change, in the same transaction. seen
// is the note as the approver saw it: if the stored one has another text, or gets
// one later, agents do not see it. The database takes the approval back when the
// change leaves staging.
func ApproveNote(ctx context.Context, q *db.Queries, a Actor, run uuid.UUID, seen ClosingNote) error {
	if err := a.decides(auth.Approve); err != nil {
		return err
	}
	return q.ApproveNote(ctx, db.ApproveNoteParams{
		StepID: pg.UUID(seen.Step), RunID: pg.UUID(run), PersonID: pg.UUID(a.caller.ID), Done: seen.Done, Decided: seen.Decided, NotChecked: seen.NotChecked,
	})
}

func passedNotes(ctx context.Context, q *db.Queries, item pgtype.UUID) ([]PassedNote, error) {
	rows, err := q.ListPassedNotes(ctx, item)
	if err != nil {
		return nil, err
	}
	var notes []PassedNote
	for _, r := range rows {
		notes = append(notes, PassedNote{Run: r.RunID.Bytes, Done: r.Done, Decided: r.Decided, NotChecked: r.NotChecked, ApprovedBy: r.ApprovedBy, At: r.PassedAt.Time})
	}
	return notes, nil
}

// Notes returns the closing notes of a repository that were passed on, the newest
// first, and how many there are. Those that agents do not get any more are there
// too, so it is only for a person who may hide them.
func (b Backlog) Notes(ctx context.Context, a Actor, repository uuid.UUID) (notes []ListedNote, total int, err error) {
	if err := a.decides(auth.HideNote); err != nil {
		return nil, 0, err
	}
	rows, err := db.New(b.Pool).ListNotesOfRepository(ctx, db.ListNotesOfRepositoryParams{RepositoryID: pg.UUID(repository), Most: mostNotes})
	if err != nil {
		return nil, 0, err
	}
	for _, r := range rows {
		n := ListedNote{
			Run: r.RunID.Bytes, Done: r.Done, Decided: r.Decided, NotChecked: r.NotChecked, ApprovedBy: r.ApprovedBy, At: r.PassedAt.Time,
			Number: r.ItemNumber, Title: r.Title, Pull: r.PullRequestNumber,
		}
		switch {
		case r.HiddenAt.Valid:
			n.HiddenBecause = r.HiddenBy + " hid it"
		case r.Reverted:
			n.HiddenBecause = "its change was reverted"
		case r.Unmarked:
			n.HiddenBecause = "everybody can read the repository, and the item is not marked as public"
		}
		notes, total = append(notes, n), int(r.Total)
	}
	return notes, total, nil
}

// HideNote hides the closing notes of a run from other agents, also before its
// change is merged, or shows them again. A run that has begun keeps what it has.
func (b Backlog) HideNote(ctx context.Context, a Actor, run uuid.UUID, show bool) error {
	if err := a.decides(auth.HideNote); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, b.Pool, func(tx pgx.Tx) error {
		q := db.New(tx)
		of, err := q.FindNotesOfRun(ctx, pg.UUID(run))
		if errors.Is(err, pgx.ErrNoRows) {
			return refuse(ErrNotFound, "there is no closing note of the run %s", run)
		}
		if err != nil {
			return err
		}
		var count int64
		what := "note.hidden"
		if show {
			what = "note.shown"
			count, err = q.UnhideNotes(ctx, pg.UUID(run))
		} else {
			count, err = q.HideNotes(ctx, db.HideNotesParams{RunID: pg.UUID(run), PersonID: pg.UUID(a.caller.ID)})
		}
		if err != nil {
			return err
		}
		if count == 0 && show {
			return refuse(ErrRefused, "nobody has hidden the closing note of this run")
		}
		if count == 0 {
			return refuse(ErrRefused, "the closing note of this run is hidden already")
		}
		return b.audit(ctx, q, a, what, of.RepositoryID, of.ItemID, map[string]any{"of_run": run})
	})
}
