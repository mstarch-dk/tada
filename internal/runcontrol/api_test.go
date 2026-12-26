package runcontrol

import (
	"context"
	"errors"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/auth"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// refused calls an API without a database, so what is not refused fails the test.
func refused[In, Out any](t *testing.T, ctx context.Context, call func(context.Context, *connect.Request[In]) (*connect.Response[Out], error), in *In, code connect.Code, text string) {
	t.Helper()
	_, err := call(ctx, connect.NewRequest(in))
	require.ErrorContains(t, err, text)
	require.Equal(t, code, connect.CodeOf(err), err.Error())
}

// TestStopNeedsATarget: a name that is empty by mistake never means everything.
func TestStopNeedsATarget(t *testing.T) {
	ctx, a := auth.WithCaller(t.Context(), auth.Caller{ID: uuid.New(), Login: "owner"}), API{}
	for text, target := range map[string]*tadav1.StopRequest{
		"stop what?":       {},
		"which repository": {Target: &tadav1.StopRequest_Repository{}},
		"id of the run":    {Target: &tadav1.StopRequest_RunId{RunId: "run-1"}},
		"is not valid":     {Target: &tadav1.StopRequest_RunId{RunId: uuid.Nil.String()}},
	} {
		target.Reason = "why"
		refused(t, ctx, a.Stop, target, connect.CodeInvalidArgument, text)
	}
	refused(t, ctx, a.Resume, &tadav1.ResumeRequest{Reason: "why"}, connect.CodeInvalidArgument, "resume what?")
	refused(t, ctx, a.Resume, &tadav1.ResumeRequest{Reason: "why", Target: &tadav1.ResumeRequest_Repository{}}, connect.CodeInvalidArgument, "which repository")
}

func TestEveryCommandNeedsAPersonAndAReason(t *testing.T) {
	ctx, a := auth.WithCaller(t.Context(), auth.Caller{ID: uuid.New(), Login: "owner"}), API{}
	everything := &tadav1.StopRequest_Everything{}
	refused(t, t.Context(), a.Stop, &tadav1.StopRequest{Target: everything, Reason: "why"}, connect.CodeUnauthenticated, "who are you?")
	for text, reasons := range map[string][]string{
		"a reason is needed":     {"", " \n "},
		"one line of text":       {"a\nb", "a\x1b[31m", "a\xff"},
		"the reason is too long": {strings.Repeat("ø", MaxReason+1)},
	} {
		for _, reason := range reasons {
			refused(t, ctx, a.Stop, &tadav1.StopRequest{Target: everything, Reason: reason}, connect.CodeInvalidArgument, text)
			refused(t, ctx, a.Resume, &tadav1.ResumeRequest{Target: &tadav1.ResumeRequest_Everything{}, Reason: reason}, connect.CodeInvalidArgument, text)
			refused(t, ctx, a.AllowUnattended, &tadav1.AllowUnattendedRequest{Repository: "acme/shop", ConfirmExceptions: true, ConfirmToken: true, Reason: reason}, connect.CodeInvalidArgument, text)
			refused(t, ctx, a.EndUnattended, &tadav1.EndUnattendedRequest{Repository: "acme/shop", Reason: reason}, connect.CodeInvalidArgument, text)
		}
	}
	_, err := Reason(strings.Repeat("ø", MaxReason))
	require.NoError(t, err)

	// tada cannot see these two, so the owner has to say that they looked.
	refused(t, ctx, a.AllowUnattended, &tadav1.AllowUnattendedRequest{Repository: "acme/shop", Reason: "why", ConfirmToken: true}, connect.CodeInvalidArgument, "exception from the rules")
	refused(t, ctx, a.AllowUnattended, &tadav1.AllowUnattendedRequest{Repository: "acme/shop", Reason: "why", ConfirmExceptions: true}, connect.CodeInvalidArgument, "GitHub Actions")
}

func TestFailure(t *testing.T) {
	for err, code := range map[error]connect.Code{
		ErrNoRepository: connect.CodeNotFound, ErrNoRun: connect.CodeNotFound,
		ErrEnded: connect.CodeFailedPrecondition, ErrNotPaused: connect.CodeFailedPrecondition,
	} {
		require.Equal(t, code, connect.CodeOf(failure(err)))
	}
	hidden := failure(errors.New("password=hunter2"))
	require.Equal(t, connect.CodeInternal, connect.CodeOf(hidden))
	require.NotContains(t, hidden.Error(), "hunter2")
}
