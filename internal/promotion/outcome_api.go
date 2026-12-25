package promotion

import (
	"context"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// OutcomeAPI implements tada.v1.OutcomeService. It only reads.
type OutcomeAPI struct {
	Pool *pgxpool.Pool
	now  func() time.Time // for tests
}

// within says whether a mark is in the 30 days after the merge.
func within(merged, mark pgtype.Timestamptz) bool {
	return merged.Valid && mark.Valid && !mark.Time.After(merged.Time.Add(Window))
}

// GetOutcomes implements tadav1connect.OutcomeServiceHandler.
func (a OutcomeAPI) GetOutcomes(ctx context.Context, req *connect.Request[tadav1.GetOutcomesRequest]) (*connect.Response[tadav1.GetOutcomesResponse], error) {
	now := time.Now()
	if a.now != nil {
		now = a.now()
	}
	q := db.New(a.Pool)
	merges, err := q.ListOutcomes(ctx, req.Msg.Repository)
	if err != nil {
		return nil, internal(err)
	}
	answer := &tadav1.GetOutcomesResponse{}
	for _, m := range merges {
		// A change whose 30 days are not over could still be reverted.
		if now.Before(m.MergedAt.Time.Add(Window)) {
			answer.Waiting++
			continue
		}
		answer.Merges++
		if within(m.MergedAt, m.RevertedAt) || within(m.MergedAt, m.BlamedAt) {
			answer.Reverted++
		}
	}
	open, err := q.ListOpenGates(ctx, req.Msg.Repository)
	if err != nil {
		return nil, internal(err)
	}
	for _, g := range open {
		answer.OpenGates = append(answer.OpenGates, &tadav1.OpenGate{Gate: g.Gate, Open: int32(g.Open), Approved: int32(g.Approved), Rejected: int32(g.Rejected)}) //nolint:gosec // numbers of changes
	}
	signals, err := q.ListShownSignals(ctx, req.Msg.Repository)
	if err != nil {
		return nil, internal(err)
	}
	for _, s := range signals {
		shown := &tadav1.OutcomeSignal{
			Repository: s.ProductName, Kind: s.Kind, Commit: s.CommitSha, PullRequestNumber: s.PullRequestNumber,
			OccurredAt: timestamppb.New(s.OccurredAt.Time), Link: s.Link, Reason: s.LinkReason, Author: s.Author,
			PromotedPullRequestNumber: s.PromotedPull,
		}
		if s.RunID.Valid {
			shown.RunId = uuid.UUID(s.RunID.Bytes).String()
		}
		// A revert of a revert is linked, but it reverts no change of tada.
		shown.Counted = s.Link == exact && (s.Kind == "blame" || s.LinkReason == revertsMerged) &&
			within(s.MergedAt, s.OccurredAt) && !now.Before(s.MergedAt.Time.Add(Window))
		if s.Link == exact && s.MergedAt.Valid && !within(s.MergedAt, s.OccurredAt) {
			shown.Reason += "; more than 30 days after the merge, so it is not in the rate"
		}
		answer.Signals = append(answer.Signals, shown)
	}
	return connect.NewResponse(answer), nil
}
