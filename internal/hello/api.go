package hello

import (
	"context"
	"errors"
	"regexp"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"go.temporal.io/sdk/client"

	tadav1 "tada/internal/gen/proto/tada/v1"
)

// The parts cannot start with a dot, so the path of a Forgejo request cannot
// leave the repository.
var repositoryName = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]*/[A-Za-z0-9_-][A-Za-z0-9._-]*$`)

// API implements tada.v1.HelloService.
type API struct {
	Temporal client.Client
}

// StartHello starts the workflow.
func (a *API) StartHello(ctx context.Context, req *connect.Request[tadav1.StartHelloRequest]) (*connect.Response[tadav1.StartHelloResponse], error) {
	if req.Msg.Name == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("name is required"))
	}
	if !repositoryName.MatchString(req.Msg.Repository) {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("repository must be owner/name"))
	}
	run, err := a.Temporal.ExecuteWorkflow(ctx, client.StartWorkflowOptions{
		ID:        "hello-" + uuid.NewString(),
		TaskQueue: TaskQueue,
	}, Workflow, Input{Name: req.Msg.Name, Repository: req.Msg.Repository})
	if err != nil {
		return nil, connect.NewError(connect.CodeUnavailable, err)
	}
	return connect.NewResponse(&tadav1.StartHelloResponse{WorkflowId: run.GetID()}), nil
}
