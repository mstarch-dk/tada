package backlog

import (
	"context"
	"math"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/untrusted"
)

// PlanAPI implements tada.v1.PlanService. Like API, it only translates.
type PlanAPI struct{ API API }

// GetPlan implements tadav1connect.PlanServiceHandler.
func (p PlanAPI) GetPlan(ctx context.Context, req *connect.Request[tadav1.GetPlanRequest]) (*connect.Response[tadav1.GetPlanResponse], error) {
	actor, id, _, err := p.API.item(ctx, req.Msg.Repository, req.Msg.Number)
	if err != nil {
		return answer[tadav1.GetPlanResponse](nil, err)
	}
	v, err := p.API.Backlog.Plan(ctx, actor, id)
	return answer(&tadav1.GetPlanResponse{Plan: planMessage(v)}, err)
}

// ApprovePlan implements tadav1connect.PlanServiceHandler.
func (p PlanAPI) ApprovePlan(ctx context.Context, req *connect.Request[tadav1.ApprovePlanRequest]) (*connect.Response[tadav1.ApprovePlanResponse], error) {
	if len(req.Msg.Seen) == 0 {
		return answer[tadav1.ApprovePlanResponse](nil, refuse(ErrInvalid, "which plan?"))
	}
	actor, id, _, err := p.API.item(ctx, req.Msg.Repository, req.Msg.Seen[0].Number)
	if err != nil {
		return answer[tadav1.ApprovePlanResponse](nil, err)
	}
	seen := each(req.Msg.Seen, func(v *tadav1.PlanVersion) Version { return Version{v.Number, v.Version} })
	if err := p.API.Backlog.ApprovePlan(ctx, actor, id, seen); err != nil {
		return answer[tadav1.ApprovePlanResponse](nil, err)
	}
	v, err := p.API.Backlog.Plan(ctx, actor, id)
	return answer(&tadav1.ApprovePlanResponse{Plan: planMessage(v)}, err)
}

func small(n int) int32 { return int32(max(math.MinInt32, min(n, math.MaxInt32))) } //nolint:gosec // it is inside the limits

func planMessage(v PlanView) *tadav1.Plan {
	m := &tadav1.Plan{
		Number: v.Epic.Number, Version: v.Epic.Version, Title: v.Title, State: v.State, Specification: v.Specification, SpecificationChanged: v.NewText,
		About: v.About, Faults: v.Faults, ApprovedBy: v.ApprovedBy,
		Items: each(v.Items, func(i PlanViewItem) *tadav1.PlanItem {
			return &tadav1.PlanItem{
				Number: i.Number, Version: i.Version.Version, Title: i.Title, State: i.State, Description: i.Description, Work: i.Work, Lines: small(i.Lines),
				Covers: each(i.Covers, small), Criteria: i.Criteria, WaitsFor: i.WaitsFor, ForPerson: i.ForPerson, AddedByPerson: i.Own, EditedByPerson: i.Edited,
			}
		}),
		NotCovered: each(v.NotCovered, func(p PlanPart) *tadav1.PlanPart {
			return &tadav1.PlanPart{Number: small(p.Number), Text: p.Text, Reason: p.Reason}
		}),
		Rounds: each(v.Rounds, roundMessage),
	}
	if !v.ApprovedAt.IsZero() {
		m.ApprovedAt = timestamppb.New(v.ApprovedAt)
	}
	return m
}

func roundMessage(r Round) *tadav1.PlanRound {
	// The history of the item has all of a long text.
	short := func(s string) string {
		const most = 10000
		if len([]rune(s)) > most {
			return untrusted.Shorten(s, most) + "\n[tada: the rest is in the history of the item]"
		}
		return s
	}
	m := &tadav1.PlanRound{
		Number: r.Number, RunId: r.Run.String(), Request: r.Request, ChangedParts: r.ChangedParts, StartedBy: r.StartedBy, StartedAt: timestamppb.New(r.StartedAt),
		FaultsBefore: r.FaultsBefore, FaultsAfter: r.FaultsAfter, Outcome: r.Outcome, Reason: r.Reason,
		Changes: each(r.Changes, func(c RoundChange) *tadav1.PlanChange {
			return &tadav1.PlanChange{
				Number: c.Number, Title: c.Title, Added: c.Added, Removed: c.Removed, Reason: c.Reason, Moved: c.Moved, EditedByPerson: c.Edited,
				Fields: each(c.Fields, func(f FieldChange) *tadav1.PlanFieldChange {
					return &tadav1.PlanFieldChange{Name: f.Name, Before: short(f.Before), After: short(f.After)}
				}),
			}
		}),
	}
	if !r.EndedAt.IsZero() {
		m.EndedAt = timestamppb.New(r.EndedAt)
	}
	return m
}
