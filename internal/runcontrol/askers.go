package runcontrol

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	"tada/internal/auth"
	"tada/internal/gen/db"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// Who may ask for a review where neither an item nor its repository says it
// (ADR-0039). internal/backlog has the rest of this setting, and the question
// whether somebody may ask.

// GetReviewAskers implements tadav1connect.ControlServiceHandler.
func (a API) GetReviewAskers(ctx context.Context, _ *connect.Request[tadav1.GetReviewAskersRequest]) (*connect.Response[tadav1.GetReviewAskersResponse], error) {
	c, err := db.New(a.Pool).GetControls(ctx)
	if err != nil {
		return nil, failure(err)
	}
	return connect.NewResponse(&tadav1.GetReviewAskersResponse{Askers: c.ReviewAskers}), nil
}

// SetReviewAskers implements tadav1connect.ControlServiceHandler. internal/auth has
// refused an assistant.
func (a API) SetReviewAskers(ctx context.Context, req *connect.Request[tadav1.SetReviewAskersRequest]) (*connect.Response[tadav1.SetReviewAskersResponse], error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	askers := req.Msg.Askers
	if askers != "person" && askers != "assistant" {
		return nil, invalid("who may ask for a review? Use person or assistant")
	}
	err := ChangeEverything(ctx, a.Pool, "review_askers.changed", By{Service: "api", Person: caller.ID}, func(q *db.Queries) (map[string]any, error) {
		now, err := q.GetControls(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"from": now.ReviewAskers, "to": askers}, q.SetAskers(ctx, askers)
	})
	if err != nil {
		return nil, failure(err)
	}
	return connect.NewResponse(&tadav1.SetReviewAskersResponse{}), nil
}
