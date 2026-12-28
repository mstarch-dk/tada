package backlogimport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"connectrpc.com/connect"

	"tada/internal/auth"
	"tada/internal/backlog"
	tadav1 "tada/internal/gen/proto/tada/v1"
)

// API implements tada.v1.BacklogFilesService. internal/auth checks the role
// before it is called, and internal/backlog refuses everybody but a person.
type API struct{ Backlog backlog.Backlog }

const (
	partSize    = 512 << 10
	mostProject = 64 << 20
)

// ExportBacklog implements tadav1connect.BacklogFilesServiceHandler.
func (a API) ExportBacklog(ctx context.Context, req *connect.Request[tadav1.ExportBacklogRequest]) (*connect.Response[tadav1.ExportBacklogResponse], error) {
	actor, err := backlog.WhoAsks(ctx)
	if err != nil {
		return nil, err
	}
	repository, err := a.Backlog.Repository(ctx, actor, req.Msg.Repository)
	if err != nil {
		return nil, backlog.ForClient(err)
	}
	whole, err := a.Backlog.Export(ctx, actor, repository.ID)
	if err != nil {
		return nil, backlog.ForClient(err)
	}
	files, missing := Files(Unmap(whole))
	message := &tadav1.ExportBacklogResponse{ItemCount: int32(len(whole.Items))} //nolint:gosec // items of one repository
	for _, f := range files {
		message.Files = append(message.Files, &tadav1.BacklogFile{Path: f.Path, Content: f.Content})
	}
	for _, l := range missing {
		message.Missing = append(message.Missing, l.String())
	}
	return connect.NewResponse(message), nil
}

// ImportBacklog implements tadav1connect.BacklogFilesServiceHandler.
func (a API) ImportBacklog(ctx context.Context, stream *connect.ClientStream[tadav1.ImportBacklogRequest]) (*connect.Response[tadav1.ImportBacklogResponse], error) {
	actor, err := backlog.WhoAsks(ctx)
	if err != nil {
		return nil, err
	}
	var name string
	var accepted int32
	var content bytes.Buffer
	for first := true; stream.Receive(); first = false {
		m := stream.Msg()
		if first {
			name, accepted = m.Repository, m.AcceptedLosses
		}
		if content.Len()+len(m.Part) > mostProject {
			return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("the project is too large"))
		}
		content.Write(m.Part)
	}
	if err := stream.Err(); err != nil {
		return nil, err
	}
	var sent parcel
	if err := decode(content.Bytes(), projectKind, &sent); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	repository, err := a.Backlog.Repository(ctx, actor, name)
	if err != nil {
		return nil, backlog.ForClient(err)
	}
	plan := Map(sent.Project, time.Now())
	there, err := Import(ctx, a.Backlog, actor, repository.ID, plan, int(accepted), func(texts []auth.Typed) error {
		return auth.ConfirmSecrets(ctx, fmt.Appendf(nil, "%s\x00%d\x00%s", repository.ID, accepted, content.Bytes()), texts)
	})
	if err != nil {
		return nil, backlog.ForClient(err)
	}
	//nolint:gosec // a backlog has fewer
	return connect.NewResponse(&tadav1.ImportBacklogResponse{ItemCount: int32(len(plan.Items)), MilestoneCount: int32(len(plan.Milestones)), AlreadyThere: there}), nil
}

// parcel is a project on the way to the server. The version is that of the JSON
// of Backlog.md, so a client that knows another one is refused.
type parcel struct {
	envelope
	Project Project `json:"project"`
}

const projectKind = "tada-project"

// Send gives a project to the server in parts.
func Send(ctx context.Context, open func(context.Context) *connect.ClientStreamForClient[tadav1.ImportBacklogRequest, tadav1.ImportBacklogResponse], repository string, accepted int, p Project) (*tadav1.ImportBacklogResponse, error) {
	content, err := json.Marshal(parcel{envelope{Version, projectKind}, p})
	if err != nil {
		return nil, err
	}
	stream := open(ctx)
	for part := range slices.Chunk(content, partSize) {
		if err := stream.Send(&tadav1.ImportBacklogRequest{Repository: repository, AcceptedLosses: int32(accepted), Part: part}); err != nil { //nolint:gosec // counted from a list
			break // the answer says why
		}
	}
	answer, err := stream.CloseAndReceive()
	if err != nil {
		return nil, err
	}
	return answer.Msg, nil
}
