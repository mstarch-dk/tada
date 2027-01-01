package backlog

import (
	"context"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// ReleaseAPI implements tada.v1.ReleaseService. Like API, it only translates.
type ReleaseAPI struct{ API API }

// PreviewRelease implements tadav1connect.ReleaseServiceHandler.
func (r ReleaseAPI) PreviewRelease(ctx context.Context, req *connect.Request[tadav1.PreviewReleaseRequest]) (*connect.Response[tadav1.PreviewReleaseResponse], error) {
	actor, repository, err := r.API.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.PreviewReleaseResponse](nil, err)
	}
	p, err := r.API.Backlog.PreviewRelease(ctx, actor, repository, req.Msg.Numbers)
	return answer(&tadav1.PreviewReleaseResponse{
		Items: each(p.Items, func(i PreviewItem) *tadav1.ReleasePreview {
			return &tadav1.ReleasePreview{
				Details: detailsMessage(i.Details), Refused: i.Refused, Type: i.Type, OverruledReason: i.OverruledReason, EarlierRuns: i.Earlier, Reviews: reviewMessages(i.Reviews),
				RefusedWork: each(i.RefusedWork, func(r Refused) *tadav1.RefusedWork {
					return &tadav1.RefusedWork{Rule: r.Rule, Found: r.Found, Message: r.Message, Overruled: r.Overruled}
				}),
			}
		}),
		Types: p.Types, Requests: each(p.Requests, RequestMessage),
		Foreseen: each(p.Foreseen, func(n NewRequest) *tadav1.ForeseenRequest {
			return &tadav1.ForeseenRequest{Question: n.Question, Reason: n.Reason, Item: n.Item}
		}),
		Obstacles: p.Obstacles, MayPullPackages: p.MayPull, Parents: each(p.Parents, detailsMessage),
		TypesWithCriteria: withCriteria, Cost: costMessage(p.Cost), DefaultMode: p.Mode, NeedsApproval: p.NeedsApproval,
	}, err)
}

func costMessage(c Cost) *tadav1.ReleaseCost {
	return &tadav1.ReleaseCost{
		Model: c.Model, RunLimitMicroeuro: c.RunLimit, DayLimitMicroeuro: c.DayLimit, DayLeftMicroeuro: c.DayLeft, Free: c.Free,
		Estimates: each(c.Estimates, func(e Estimate) *tadav1.CostEstimate {
			return &tadav1.CostEstimate{Type: e.Type, Runs: int32(e.Runs), MedianMicroeuro: e.Median, HighestMicroeuro: e.Highest, Elsewhere: e.Elsewhere} //nolint:gosec // at most mostRuns
		}),
	}
}

// ReleaseItems implements tadav1connect.ReleaseServiceHandler.
func (r ReleaseAPI) ReleaseItems(ctx context.Context, req *connect.Request[tadav1.ReleaseItemsRequest]) (*connect.Response[tadav1.ReleaseItemsResponse], error) {
	actor, repository, err := r.API.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.ReleaseItemsResponse](nil, err)
	}
	ids, err := r.API.Backlog.ReleaseAll(ctx, actor, repository, each(req.Msg.Items, func(i *tadav1.ItemRelease) Choice {
		return Choice{Number: i.Number, Version: i.Version, Type: i.Type, Parent: i.ParentVersion, Mode: i.Mode, Review: i.Review}
	}))
	if err != nil {
		return answer[tadav1.ReleaseItemsResponse](nil, err)
	}
	message := &tadav1.ReleaseItemsResponse{}
	for _, id := range ids {
		item, err := r.API.after(ctx, actor, id)
		if err != nil {
			return answer[tadav1.ReleaseItemsResponse](nil, err)
		}
		message.Items = append(message.Items, item)
	}
	return answer(message, nil)
}

// OverruleRules implements tadav1connect.ReleaseServiceHandler.
func (r ReleaseAPI) OverruleRules(ctx context.Context, req *connect.Request[tadav1.OverruleRulesRequest]) (*connect.Response[tadav1.OverruleRulesResponse], error) {
	actor, id, _, err := r.API.item(ctx, req.Msg.Repository, req.Msg.Number)
	var item *tadav1.BacklogItem
	if err == nil {
		if err = r.API.Backlog.RuleIsWrong(ctx, actor, id, req.Msg.Version, req.Msg.Rules, req.Msg.Reason); err == nil {
			item, err = r.API.after(ctx, actor, id)
		}
	}
	return answer(&tadav1.OverruleRulesResponse{Item: item}, err)
}

// ChangeMode implements tadav1connect.ReleaseServiceHandler.
func (r ReleaseAPI) ChangeMode(ctx context.Context, req *connect.Request[tadav1.ChangeModeRequest]) (*connect.Response[tadav1.ChangeModeResponse], error) {
	actor, repository, err := r.API.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.ChangeModeResponse](nil, err)
	}
	ids, went, err := r.API.Backlog.ChangeMode(ctx, actor, repository, each(req.Msg.Items, func(i *tadav1.ItemMode) Choice {
		return Choice{Number: i.Number, Version: i.Version}
	}), req.Msg.Mode, req.Msg.OnlyMoreStops)
	if err != nil {
		return answer[tadav1.ChangeModeResponse](nil, err)
	}
	message := &tadav1.ChangeModeResponse{WentOn: each(went, uuid.UUID.String)}
	for _, id := range ids {
		item, err := r.API.after(ctx, actor, id)
		if err != nil {
			return answer[tadav1.ChangeModeResponse](nil, err)
		}
		message.Items = append(message.Items, item)
	}
	return answer(message, nil)
}

// ChangeReview implements tadav1connect.ReleaseServiceHandler.
func (r ReleaseAPI) ChangeReview(ctx context.Context, req *connect.Request[tadav1.ChangeReviewRequest]) (*connect.Response[tadav1.ChangeReviewResponse], error) {
	actor, repository, err := r.API.in(ctx, req.Msg.Repository)
	var item *tadav1.BacklogItem
	if err == nil {
		var id uuid.UUID
		one := Choice{Number: req.Msg.Number, Version: req.Msg.Version}
		if id, err = r.API.Backlog.ChangeReview(ctx, actor, repository, one, req.Msg.Policy, Asking{OnlyStricter: req.Msg.OnlyStricter, ForAssistant: req.Msg.ForAssistant}); err == nil {
			item, err = r.API.after(ctx, actor, id)
		}
	}
	return answer(&tadav1.ChangeReviewResponse{Item: item}, err)
}

// ChangeReviewAskers implements tadav1connect.ReleaseServiceHandler.
func (r ReleaseAPI) ChangeReviewAskers(ctx context.Context, req *connect.Request[tadav1.ChangeReviewAskersRequest]) (*connect.Response[tadav1.ChangeReviewAskersResponse], error) {
	actor, repository, err := r.API.in(ctx, req.Msg.Repository)
	var item *tadav1.BacklogItem
	if err == nil {
		var id uuid.UUID
		if id, err = r.API.Backlog.ChangeAskers(ctx, actor, repository, Choice{Number: req.Msg.Number, Version: req.Msg.Version}, req.Msg.Askers); err == nil {
			item, err = r.API.after(ctx, actor, id)
		}
	}
	return answer(&tadav1.ChangeReviewAskersResponse{Item: item}, err)
}

func reviewMessages(all map[string]Review) map[string]*tadav1.ReviewPolicy {
	messages := map[string]*tadav1.ReviewPolicy{}
	for workType, r := range all {
		messages[workType] = reviewMessage(r)
	}
	return messages
}

func reviewMessage(r Review) *tadav1.ReviewPolicy {
	if r.Policy == "" {
		return nil
	}
	return &tadav1.ReviewPolicy{Policy: r.Policy, From: r.From}
}

// EndRelease implements tadav1connect.ReleaseServiceHandler.
func (r ReleaseAPI) EndRelease(ctx context.Context, req *connect.Request[tadav1.EndReleaseRequest]) (*connect.Response[tadav1.EndReleaseResponse], error) {
	actor, id, _, err := r.API.item(ctx, req.Msg.Repository, req.Msg.Number)
	var item *tadav1.BacklogItem
	if err == nil {
		if err = r.API.Backlog.EndRelease(ctx, actor, id, req.Msg.Version); err == nil {
			item, err = r.API.after(ctx, actor, id)
		}
	}
	return answer(&tadav1.EndReleaseResponse{Item: item}, err)
}
