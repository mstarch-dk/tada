package auth

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/gen/db"
)

// The types of the events that make a person part of a run. Whoever lets a
// person steer or take over a run must write one, with the person and the run:
// Decide looks for them.
const (
	RunSteered   = "run.steered"
	RunTakenOver = "run.taken_over"
)

// Decision is what a person decides about one tree of a run.
type Decision struct {
	RunID    uuid.UUID
	TreeHash string
	Approved bool
	Reason   string // required for a rejection, and with InSpiteOf
	// InSpiteOf are the gates that failed and the review that did not pass, which
	// the person accepts. The caller has checked that they are those of the tree.
	InSpiteOf []string
}

// Decide records a decision, if the caller may make it. Call it in the
// transaction that acts on it.
//
// Nobody approves a run that they steered or took over. While nobody else could
// approve it, they may, and the approval is marked as an exception. Having
// started the run also makes it an exception, but is never refused.
func Decide(ctx context.Context, tx pgx.Tx, caller Caller, d Decision) (approval uuid.UUID, exception bool, err error) {
	if err := caller.May(Approve); err != nil {
		return uuid.Nil, false, err
	}
	if !d.Approved && d.Reason == "" {
		return uuid.Nil, false, connect.NewError(connect.CodeInvalidArgument, errors.New("a rejection needs a reason"))
	}
	if len(d.InSpiteOf) > 0 && (!d.Approved || d.Reason == "") {
		return uuid.Nil, false, connect.NewError(connect.CodeInvalidArgument, errors.New("an approval in spite of a gate or the reviewer needs a reason"))
	}
	q := db.New(tx)
	ties, err := q.GetTiesToRun(ctx, db.GetTiesToRunParams{
		PersonID: pgUUID(caller.ID), RunID: pgUUID(d.RunID), Steering: []string{RunSteered, RunTakenOver},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, connect.NewError(connect.CodeNotFound, fmt.Errorf("there is no run %s", d.RunID))
	}
	if err != nil {
		return uuid.Nil, false, internal("read the run", err)
	}
	if d.Approved && ties.Steered && ties.Others {
		return uuid.Nil, false, connect.NewError(connect.CodePermissionDenied,
			errors.New("you steered or took over this run, so somebody else must approve it"))
	}
	exception = ties.Started || ties.Steered
	decision := "rejected"
	if d.Approved {
		decision = "approved"
	}
	id, err := q.CreateApproval(ctx, db.CreateApprovalParams{
		RunID: pgUUID(d.RunID), TreeHash: d.TreeHash, Decision: decision,
		Reason: pgtype.Text{String: d.Reason, Valid: d.Reason != ""}, IsException: exception, DecidedBy: pgUUID(caller.ID), InSpiteOf: append([]string{}, d.InSpiteOf...),
	})
	if err != nil {
		return uuid.Nil, false, internal("record the decision", err)
	}
	return id.Bytes, exception, nil
}
