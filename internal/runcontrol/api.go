package runcontrol

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/rpc"
	"tada/internal/untrusted"
)

// MaxReason of a stop, in characters. The columns also hold who gave it.
const MaxReason = 1800

// Reason checks what a person wrote.
func Reason(text string) (string, error) {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return "", errors.New("a reason is needed")
	case !utf8.ValidString(text) || strings.ContainsFunc(text, unicode.IsControl):
		return "", errors.New("the reason must be one line of text")
	case utf8.RuneCountInString(text) > MaxReason:
		return "", errors.New("the reason is too long")
	}
	return text, nil
}

// API implements tada.v1.ControlService. internal/auth refuses people without
// the right before it is called.
type API struct{ Pool *pgxpool.Pool }

func failure(err error) error {
	switch {
	case errors.Is(err, ErrNoRepository), errors.Is(err, ErrNoRun):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.Is(err, ErrEnded), errors.Is(err, ErrNotPaused):
		return connect.NewError(connect.CodeFailedPrecondition, err)
	}
	return rpc.Internal("control", err)
}

func invalid(message string) error {
	return connect.NewError(connect.CodeInvalidArgument, errors.New(message))
}

// command checks what every change has.
func command(ctx context.Context, name, reason string) (by By, text string, err error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return By{}, "", connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	if text, err = Reason(reason); err != nil {
		return By{}, "", invalid(err.Error())
	}
	return By{Service: "api", Person: caller.ID, Command: name}, "by " + untrusted.Shorten(caller.Login, 100) + ": " + text, nil
}

// GetStatus implements tadav1connect.ControlServiceHandler.
func (a API) GetStatus(ctx context.Context, _ *connect.Request[tadav1.GetStatusRequest]) (*connect.Response[tadav1.GetStatusResponse], error) {
	s, err := GetStatus(ctx, a.Pool)
	if err != nil {
		return nil, failure(err)
	}
	answer := &tadav1.GetStatusResponse{
		RunsAtOnce: s.RunsAtOnce, SpentMicroeuro: s.Spent, ReservedMicroeuro: s.Reserved, DayLimitMicroeuro: s.DayLimit,
		PlanningSpentMicroeuro: s.PlanningSpent, PlanningLimitMicroeuro: s.PlanningLimit,
	}
	for _, p := range s.Pauses {
		answer.Pauses = append(answer.Pauses, &tadav1.Pause{Repository: p.Repository, Since: timestamppb.New(p.Since), Reason: p.Reason})
	}
	for _, r := range s.Active {
		answer.Active = append(answer.Active, &tadav1.ActiveRun{RunId: r.Run.String(), Repository: r.Repository, Since: timestamppb.New(r.Since)})
	}
	for _, h := range s.Held {
		answer.Held = append(answer.Held, &tadav1.HeldRepository{Repository: h.Repository, Reason: h.Reason})
	}
	for _, r := range s.Row {
		answer.Row = append(answer.Row, &tadav1.RowPlace{Repository: r.Repository, Position: r.Position, Item: r.Item, RunId: r.Run.String(), PullRequest: r.Pull, State: r.State, Reason: r.Reason})
	}
	for _, r := range s.Waiting {
		answer.Waiting = append(answer.Waiting, &tadav1.WaitingRun{RunId: r.Run.String(), Repository: r.Repository, Reason: r.Reason})
	}
	for _, r := range s.Asking {
		answer.Asking = append(answer.Asking, &tadav1.AskingRun{RunId: r.Run.String(), Repository: r.Repository, Item: r.Item, Kind: r.Kind, Since: timestamppb.New(r.Since)})
	}
	for _, u := range s.Unattended {
		answer.Unattended = append(answer.Unattended, u.message(time.Now()))
	}
	answer.MoreEnded = s.MoreEnded
	for _, e := range s.Ended {
		answer.Ended = append(answer.Ended, &tadav1.EndedRun{
			RunId: e.Run.String(), Repository: e.Repository, Item: e.Item, Title: e.Title, Result: tadav1.EndedRun_Result(e.Result), PullRequest: e.Pull, //nolint:gosec // five values
			Reason: e.Reason, EndedAt: timestamppb.New(e.At), CostMicroeuro: e.Cost, MadeUp: e.MadeUp,
		})
	}
	return connect.NewResponse(answer), nil
}

// Stop implements tadav1connect.ControlServiceHandler. An empty name must never
// mean everything, so everything has a field of its own.
func (a API) Stop(ctx context.Context, req *connect.Request[tadav1.StopRequest]) (*connect.Response[tadav1.StopResponse], error) {
	var target Target
	switch t := req.Msg.Target.(type) {
	case *tadav1.StopRequest_RunId:
		id, err := uuid.Parse(t.RunId)
		if err != nil || id == uuid.Nil {
			return nil, invalid("the id of the run is not valid")
		}
		target.Run = id
	case *tadav1.StopRequest_Repository:
		if target.Repository = t.Repository; target.Repository == "" {
			return nil, invalid("which repository?")
		}
	case *tadav1.StopRequest_Everything:
	default:
		return nil, invalid("stop what?")
	}
	by, reason, err := command(ctx, "tada stop", req.Msg.Reason)
	if err != nil {
		return nil, err
	}
	ids, err := Stop(ctx, a.Pool, target, by, "stopped "+reason)
	if err != nil {
		return nil, failure(err)
	}
	answer := &tadav1.StopResponse{}
	for _, id := range ids {
		answer.RunIds = append(answer.RunIds, id.String())
	}
	return connect.NewResponse(answer), nil
}

// Resume implements tadav1connect.ControlServiceHandler.
func (a API) Resume(ctx context.Context, req *connect.Request[tadav1.ResumeRequest]) (*connect.Response[tadav1.ResumeResponse], error) {
	var target Target
	switch t := req.Msg.Target.(type) {
	case *tadav1.ResumeRequest_Repository:
		if target.Repository = t.Repository; target.Repository == "" {
			return nil, invalid("which repository?")
		}
	case *tadav1.ResumeRequest_Everything:
	default:
		return nil, invalid("resume what?")
	}
	by, reason, err := command(ctx, "tada resume", req.Msg.Reason)
	if err != nil {
		return nil, err
	}
	if err := Resume(ctx, a.Pool, target, by, reason); err != nil {
		return nil, failure(err)
	}
	return connect.NewResponse(&tadav1.ResumeResponse{}), nil
}
