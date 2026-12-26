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
// decides about the change sees it, and other agents only after the approval of
// exactly this text: the view agent_items compares it.
type ClosingNote struct {
	Step       uuid.UUID `json:"step"` // of the agent that wrote it
	Done       string    `json:"done"`
	Decided    string    `json:"decided"`
	NotChecked string    `json:"not_checked"`
}

// ApprovedNote is a closing note that a person approved with its change.
type ApprovedNote struct {
	ClosingNote
	Run        uuid.UUID
	ApprovedBy string
	ApprovedAt time.Time
}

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

func approvedNotes(ctx context.Context, q *db.Queries, item pgtype.UUID) ([]ApprovedNote, error) {
	rows, err := q.ListApprovedNotes(ctx, item)
	if err != nil {
		return nil, err
	}
	var notes []ApprovedNote
	for _, r := range rows {
		notes = append(notes, ApprovedNote{
			ClosingNote: ClosingNote{Step: r.StepID.Bytes, Done: r.Done, Decided: r.Decided, NotChecked: r.NotChecked},
			Run:         r.RunID.Bytes, ApprovedBy: r.Login, ApprovedAt: r.ApprovedAt.Time,
		})
	}
	return notes, nil
}
