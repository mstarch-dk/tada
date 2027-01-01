package backlog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"tada/internal/auth"
	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/rpc"
)

// API implements tada.v1.BacklogService. It only translates: internal/auth
// checks the role before it is called, and Backlog has the rules.
type API struct {
	Backlog Backlog
	// who says who sent a request, from what they have proven. nil: the person
	// of the session, or the assistant of the token. Only tests set it.
	who func(context.Context) (Actor, error)
}

func whoeverLoggedIn(ctx context.Context) (Actor, error) {
	caller, ok := auth.CallerFrom(ctx)
	if !ok {
		return Actor{}, connect.NewError(connect.CodeUnauthenticated, errors.New("who are you?"))
	}
	return Person(caller), nil
}

// in returns who asks, and the repository that they name.
func (a API) actor(ctx context.Context) (Actor, error) {
	if a.who == nil {
		return whoeverLoggedIn(ctx)
	}
	return a.who(ctx)
}

func (a API) in(ctx context.Context, repository string) (Actor, uuid.UUID, error) {
	actor, err := a.actor(ctx)
	if err != nil {
		return Actor{}, uuid.Nil, err
	}
	found, err := a.Backlog.Repository(ctx, actor, repository)
	return actor, found.ID, err
}

var codes = map[error]connect.Code{
	ErrNotFound: connect.CodeNotFound, ErrInvalid: connect.CodeInvalidArgument, ErrForbidden: connect.CodePermissionDenied,
	ErrChanged: connect.CodeAborted, ErrRefused: connect.CodeFailedPrecondition,
}

// answer makes the response, or the error for the client. What went wrong
// inside stays in the log: it can have a part of a query in it.
func answer[T any](message *T, err error) (*connect.Response[T], error) {
	if err == nil {
		return connect.NewResponse(message), nil
	}
	if r := (refusal{}); errors.As(err, &r) {
		return nil, connect.NewError(codes[r.reason], errors.New(r.message))
	}
	if refused := (*pgconn.PgError)(nil); errors.As(err, &refused) && refused.Code == "22021" { // such as a zero byte
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("a text has a character that cannot be stored"))
	}
	return nil, rpc.Internal("backlog", err)
}

// ListItems implements tadav1connect.BacklogServiceHandler.
func (a API) ListItems(ctx context.Context, req *connect.Request[tadav1.ListItemsRequest]) (*connect.Response[tadav1.ListItemsResponse], error) {
	m := req.Msg
	actor, repository, err := a.in(ctx, m.Repository)
	if err != nil {
		return answer[tadav1.ListItemsResponse](nil, err)
	}
	found, err := a.Backlog.List(ctx, actor, repository, Filter{
		States: m.States, Types: m.Types, Priorities: m.Priorities, Labels: m.Labels, Milestone: m.Milestone, Parent: m.Parent, Assignee: m.Assignee, TakenBy: m.TakenBy, Mine: m.OnlyMine,
		Search: m.Search, OnlyReady: m.OnlyReady, OnlyBlocked: m.OnlyBlocked, OnlyWithQuestions: m.OnlyWithQuestions, ForPerson: m.ForPerson,
	})
	total := len(found)
	if m.Limit > 0 {
		found = found[:min(total, int(m.Limit))]
	}
	return answer(&tadav1.ListItemsResponse{Items: each(found, itemMessage), Total: int32(total)}, err) //nolint:gosec // items of one repository
}

// GetItem implements tadav1connect.BacklogServiceHandler.
func (a API) GetItem(ctx context.Context, req *connect.Request[tadav1.GetItemRequest]) (*connect.Response[tadav1.GetItemResponse], error) {
	_, _, d, err := a.item(ctx, req.Msg.Repository, req.Msg.Number)
	if err != nil {
		return answer[tadav1.GetItemResponse](nil, err)
	}
	return answer(&tadav1.GetItemResponse{Details: detailsMessage(d)}, nil)
}

func (a API) item(ctx context.Context, repository, number string) (actor Actor, id uuid.UUID, d Details, err error) {
	actor, in, err := a.in(ctx, repository)
	if err != nil {
		return actor, id, d, err
	}
	if id, err = a.Backlog.Find(ctx, actor, in, number); err != nil {
		return actor, id, d, err
	}
	d, err = a.Backlog.Get(ctx, actor, id)
	return actor, id, d, err
}

// GetItemHistory implements tadav1connect.BacklogServiceHandler.
func (a API) GetItemHistory(ctx context.Context, req *connect.Request[tadav1.GetItemHistoryRequest]) (*connect.Response[tadav1.GetItemHistoryResponse], error) {
	actor, id, _, err := a.item(ctx, req.Msg.Repository, req.Msg.Number)
	if err != nil {
		return answer[tadav1.GetItemHistoryResponse](nil, err)
	}
	history, err := a.Backlog.History(ctx, actor, id)
	message := &tadav1.GetItemHistoryResponse{}
	for _, h := range history {
		before, wrong := value(h.Before)
		after, alsoWrong := value(h.After)
		if err = errors.Join(err, wrong, alsoWrong); err != nil {
			break
		}
		message.Entries = append(message.Entries, &tadav1.HistoryEntry{Field: h.Field, Before: before, After: after, ChangedBy: h.By, ChangedAt: at(h.At), Imported: h.Imported})
	}
	return answer(message, err)
}

func value(raw json.RawMessage) (*structpb.Value, error) {
	if raw == nil {
		return nil, nil
	}
	v := new(structpb.Value)
	return v, v.UnmarshalJSON(raw)
}

// GetFlow implements tadav1connect.BacklogServiceHandler.
func (a API) GetFlow(ctx context.Context, req *connect.Request[tadav1.GetFlowRequest]) (*connect.Response[tadav1.GetFlowResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.GetFlowResponse](nil, err)
	}
	flow, err := a.Backlog.Flow(ctx, actor, repository, req.Msg.Milestone)
	message := &tadav1.GetFlowResponse{Stuck: each(flow.Stuck, itemMessage)}
	for _, step := range flow.Steps {
		message.Steps = append(message.Steps, &tadav1.FlowStep{Items: each(step, itemMessage)})
	}
	return answer(message, err)
}

// CreateItem implements tadav1connect.BacklogServiceHandler.
func (a API) CreateItem(ctx context.Context, req *connect.Request[tadav1.CreateItemRequest]) (*connect.Response[tadav1.CreateItemResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.CreateItemResponse](nil, err)
	}
	id, err := a.Backlog.Create(ctx, actor, repository, changeOf(req.Msg.Change))
	if err != nil {
		return answer[tadav1.CreateItemResponse](nil, err)
	}
	item, err := a.after(ctx, actor, id)
	return answer(&tadav1.CreateItemResponse{Item: item}, err)
}

// after is the item as it is once it was written.
func (a API) after(ctx context.Context, actor Actor, id uuid.UUID) (*tadav1.BacklogItem, error) {
	d, err := a.Backlog.Get(ctx, actor, id)
	return itemMessage(d.Item), err
}

// EditItems implements tadav1connect.BacklogServiceHandler.
func (a API) EditItems(ctx context.Context, req *connect.Request[tadav1.EditItemsRequest]) (*connect.Response[tadav1.EditItemsResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.EditItemsResponse](nil, err)
	}
	versions := each(req.Msg.Items, func(v *tadav1.ItemVersion) Version { return Version{Number: v.Number, Version: v.Version} })
	ids, err := a.Backlog.EditAll(ctx, actor, repository, versions, changeOf(req.Msg.Change))
	message := &tadav1.EditItemsResponse{}
	for _, id := range ids {
		item, failed := a.after(ctx, actor, id)
		if failed != nil {
			err = failed
			break
		}
		message.Items = append(message.Items, item)
	}
	return answer(message, err)
}

// TakeItem implements tadav1connect.BacklogServiceHandler.
func (a API) TakeItem(ctx context.Context, req *connect.Request[tadav1.TakeItemRequest]) (*connect.Response[tadav1.TakeItemResponse], error) {
	actor, id, _, err := a.item(ctx, req.Msg.Repository, req.Msg.Number)
	if err != nil {
		return answer[tadav1.TakeItemResponse](nil, err)
	}
	if err := a.Backlog.Take(ctx, actor, id, req.Msg.Version, req.Msg.TakeOver); err != nil {
		return answer[tadav1.TakeItemResponse](nil, err)
	}
	item, err := a.after(ctx, actor, id)
	return answer(&tadav1.TakeItemResponse{Item: item}, err)
}

// DeleteItem implements tadav1connect.BacklogServiceHandler.
func (a API) DeleteItem(ctx context.Context, req *connect.Request[tadav1.DeleteItemRequest]) (*connect.Response[tadav1.DeleteItemResponse], error) {
	actor, id, _, err := a.item(ctx, req.Msg.Repository, req.Msg.Number)
	if err == nil {
		err = a.Backlog.Delete(ctx, actor, id, req.Msg.Version)
	}
	return answer(&tadav1.DeleteItemResponse{}, err)
}

// ListMilestones implements tadav1connect.BacklogServiceHandler.
func (a API) ListMilestones(ctx context.Context, req *connect.Request[tadav1.ListMilestonesRequest]) (*connect.Response[tadav1.ListMilestonesResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.ListMilestonesResponse](nil, err)
	}
	found, err := a.Backlog.Milestones(ctx, actor, repository)
	return answer(&tadav1.ListMilestonesResponse{Milestones: each(found, func(m Milestone) *tadav1.Milestone {
		return &tadav1.Milestone{
			Key: m.Key, Version: m.Version, Title: m.Title, Description: m.Body, DueDate: m.Due, Archived: m.Archived, ItemCount: m.Items, DoneCount: m.Done,
		}
	})}, err)
}

func milestoneChange(m *tadav1.MilestoneChange) MilestoneChange {
	if m == nil {
		return MilestoneChange{}
	}
	return MilestoneChange{Title: m.Title, Body: m.Description, Due: m.DueDate, Archived: m.Archived}
}

// CreateMilestone implements tadav1connect.BacklogServiceHandler.
func (a API) CreateMilestone(ctx context.Context, req *connect.Request[tadav1.CreateMilestoneRequest]) (*connect.Response[tadav1.CreateMilestoneResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.CreateMilestoneResponse](nil, err)
	}
	key, err := a.Backlog.CreateMilestone(ctx, actor, repository, milestoneChange(req.Msg.Change))
	return answer(&tadav1.CreateMilestoneResponse{Key: key}, err)
}

// EditMilestone implements tadav1connect.BacklogServiceHandler.
func (a API) EditMilestone(ctx context.Context, req *connect.Request[tadav1.EditMilestoneRequest]) (*connect.Response[tadav1.EditMilestoneResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.EditMilestoneResponse](nil, err)
	}
	all, err := a.Backlog.Milestones(ctx, actor, repository)
	if err != nil {
		return answer[tadav1.EditMilestoneResponse](nil, err)
	}
	i := slices.IndexFunc(all, func(m Milestone) bool { return m.Key == req.Msg.Key })
	if i < 0 {
		return answer[tadav1.EditMilestoneResponse](nil, refuse(ErrNotFound, "there is no such milestone"))
	}
	return answer(&tadav1.EditMilestoneResponse{}, a.Backlog.EditMilestone(ctx, actor, all[i].ID, req.Msg.Version, milestoneChange(req.Msg.Change)))
}

// ListNotes implements tadav1connect.BacklogServiceHandler.
func (a API) ListNotes(ctx context.Context, req *connect.Request[tadav1.ListNotesRequest]) (*connect.Response[tadav1.ListNotesResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.ListNotesResponse](nil, err)
	}
	notes, total, err := a.Backlog.Notes(ctx, actor, repository)
	return answer(&tadav1.ListNotesResponse{Total: small(total), Notes: each(notes, func(n ListedNote) *tadav1.PassedNote {
		return &tadav1.PassedNote{Note: noteMessage(n.PassedNote), ItemNumber: n.Number, ItemTitle: n.Title, PullRequestNumber: n.Pull, HiddenBecause: n.HiddenBecause}
	})}, err)
}

// HideNote implements tadav1connect.BacklogServiceHandler.
func (a API) HideNote(ctx context.Context, req *connect.Request[tadav1.HideNoteRequest]) (*connect.Response[tadav1.HideNoteResponse], error) {
	run, err := uuid.Parse(req.Msg.RunId)
	if err != nil {
		return answer[tadav1.HideNoteResponse](nil, refuse(ErrInvalid, "this is not the id of a run"))
	}
	actor, err := a.actor(ctx)
	if err != nil {
		return answer[tadav1.HideNoteResponse](nil, err)
	}
	return answer(&tadav1.HideNoteResponse{}, a.Backlog.HideNote(ctx, actor, run, req.Msg.Show))
}

// ListRequests implements tadav1connect.BacklogServiceHandler.
func (a API) ListRequests(ctx context.Context, req *connect.Request[tadav1.ListRequestsRequest]) (*connect.Response[tadav1.ListRequestsResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.ListRequestsResponse](nil, err)
	}
	found, err := a.Backlog.Requests(ctx, actor, repository, req.Msg.OnlyOpen)
	return answer(&tadav1.ListRequestsResponse{Requests: each(found, RequestMessage)}, err)
}

// RaiseRequest implements tadav1connect.BacklogServiceHandler.
func (a API) RaiseRequest(ctx context.Context, req *connect.Request[tadav1.RaiseRequestRequest]) (*connect.Response[tadav1.RaiseRequestResponse], error) {
	m := req.Msg
	actor, repository, err := a.in(ctx, m.Repository)
	if err != nil {
		return answer[tadav1.RaiseRequestResponse](nil, err)
	}
	number, err := a.Backlog.Raise(ctx, actor, repository, NewRequest{Question: m.Question, Reason: m.Reason, Item: m.Item, NotWidening: m.NotWidening, Waiting: m.Waiting})
	return answer(&tadav1.RaiseRequestResponse{Number: number}, err)
}

func (a API) request(ctx context.Context, repository string, number int32) (Actor, uuid.UUID, error) {
	actor, in, err := a.in(ctx, repository)
	if err != nil {
		return actor, uuid.Nil, err
	}
	all, err := a.Backlog.Requests(ctx, actor, in, false)
	if err != nil {
		return actor, uuid.Nil, err
	}
	i := slices.IndexFunc(all, func(r Request) bool { return r.Number == number })
	if i < 0 {
		return actor, uuid.Nil, refuse(ErrNotFound, "there is no such request")
	}
	return actor, all[i].ID, nil
}

// AnswerRequest implements tadav1connect.BacklogServiceHandler.
func (a API) AnswerRequest(ctx context.Context, req *connect.Request[tadav1.AnswerRequestRequest]) (*connect.Response[tadav1.AnswerRequestResponse], error) {
	actor, id, err := a.request(ctx, req.Msg.Repository, req.Msg.Number)
	if err == nil {
		err = a.Backlog.Answer(ctx, actor, id, req.Msg.Version, req.Msg.Answer, req.Msg.Reason)
	}
	return answer(&tadav1.AnswerRequestResponse{}, err)
}

// WithdrawAnswer implements tadav1connect.BacklogServiceHandler.
func (a API) WithdrawAnswer(ctx context.Context, req *connect.Request[tadav1.WithdrawAnswerRequest]) (*connect.Response[tadav1.WithdrawAnswerResponse], error) {
	actor, id, err := a.request(ctx, req.Msg.Repository, req.Msg.Number)
	if err == nil {
		err = a.Backlog.Withdraw(ctx, actor, id, req.Msg.Version, req.Msg.Reason)
	}
	return answer(&tadav1.WithdrawAnswerResponse{}, err)
}

// GetBacklogSettings implements tadav1connect.BacklogServiceHandler.
func (a API) GetBacklogSettings(ctx context.Context, req *connect.Request[tadav1.GetBacklogSettingsRequest]) (*connect.Response[tadav1.GetBacklogSettingsResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err != nil {
		return answer[tadav1.GetBacklogSettingsResponse](nil, err)
	}
	s, err := a.Backlog.Settings(ctx, actor, repository)
	return answer(&tadav1.GetBacklogSettingsResponse{Settings: &tadav1.BacklogSettings{Prefix: s.Prefix, DoneDefaults: s.DoneDefaults, DefaultMode: s.DefaultMode, Version: s.Version, ReviewPolicy: s.ReviewPolicy,
		ReviewRules: each(s.ReviewRules, func(r ReviewRule) *tadav1.ReviewRule {
			return &tadav1.ReviewRule{Type: r.Type, Label: r.Label, Policy: r.Policy}
		}),
		ReviewAskers: s.Askers, InstallationReviewAskers: s.InstallationAskers, ReviewAskerRules: each(s.AskerRules, func(r AskerRule) *tadav1.ReviewAskerRule {
			return &tadav1.ReviewAskerRule{Type: r.Type, Askers: r.Askers}
		}),
	}}, err)
}

// ChangeBacklogSettings implements tadav1connect.BacklogServiceHandler.
func (a API) ChangeBacklogSettings(ctx context.Context, req *connect.Request[tadav1.ChangeBacklogSettingsRequest]) (*connect.Response[tadav1.ChangeBacklogSettingsResponse], error) {
	actor, repository, err := a.in(ctx, req.Msg.Repository)
	if err == nil {
		s := req.Msg.Settings
		err = a.Backlog.ChangeSettings(ctx, actor, repository, Settings{Prefix: s.GetPrefix(), DoneDefaults: s.GetDoneDefaults(), DefaultMode: s.GetDefaultMode(), Version: s.GetVersion(), ReviewPolicy: s.GetReviewPolicy(),
			ReviewRules: each(s.GetReviewRules(), func(r *tadav1.ReviewRule) ReviewRule {
				return ReviewRule{Type: r.Type, Label: r.Label, Policy: r.Policy}
			}),
			Askers: s.GetReviewAskers(), AskerRules: each(s.GetReviewAskerRules(), func(r *tadav1.ReviewAskerRule) AskerRule {
				return AskerRule{Type: r.GetType(), Askers: r.GetAskers()}
			}),
		})
	}
	return answer(&tadav1.ChangeBacklogSettingsResponse{}, err)
}

// changeOf translates a change. The getters allow parts that are not set.
func changeOf(m *tadav1.ItemChange) Change {
	if m == nil {
		return Change{}
	}
	list := func(l *tadav1.ListChange) List {
		return List{Replace: l.GetReplace(), Add: l.GetAdd(), Remove: l.GetRemove()}
	}
	text := func(t *tadav1.TextChange) Text {
		if t == nil {
			return Text{}
		}
		return Text{Set: t.Set, Append: t.Append}
	}
	checks := func(c *tadav1.ChecklistChange) Checklist {
		return Checklist{Replace: c.GetReplace(), Set: c.GetSet(), Add: c.GetAdd(), Remove: c.GetRemove(), Check: c.GetCheck(), Uncheck: c.GetUncheck()}
	}
	return Change{
		Title: m.Title, Body: m.Description, Type: m.Type, Priority: m.Priority, Rank: m.Rank, NoRank: m.ClearRank, Due: m.DueDate, ForPerson: m.ForPerson, Public: m.Public,
		Milestone: m.Milestone, Labels: list(m.Labels), State: m.State, DeclineReason: m.DeclineReason, Force: m.Force, TakeOver: m.TakeOver,
		Parent: m.Parent, BlockedBy: list(m.BlockedBy), Related: list(m.Related), DiscoveredFrom: list(m.DiscoveredFrom),
		WaitsFor: Numbers{Add: m.WaitFor, Remove: m.StopWaitingFor}, Assignees: list(m.Assignees),
		References: list(m.References), Documentation: list(m.Documentation), Decisions: list(m.Decisions), ChangedFiles: list(m.ChangedFiles),
		Plan: text(m.Plan), Notes: text(m.Notes), FinalSummary: text(m.FinalSummary),
		Criteria: checks(m.AcceptanceCriteria), DoneList: checks(m.DefinitionOfDone), Comments: m.Comments, Questions: m.Questions, Answers: m.Answers,
	}
}

func each[A, B any](from []A, f func(A) B) []B {
	to := make([]B, len(from))
	for i, a := range from {
		to[i] = f(a)
	}
	return to
}

func at(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func itemMessage(i Item) *tadav1.BacklogItem {
	return &tadav1.BacklogItem{
		Id: i.ID.String(), Number: i.Number, Version: i.Version, Title: i.Title, State: i.State, Type: i.Type, Priority: i.Priority, Rank: i.Rank,
		DueDate: i.Due, ForPerson: i.ForPerson, Public: i.Public, Labels: i.Labels, Assignees: i.Assignees, Milestone: i.Milestone, Parent: i.Parent, Children: i.Children,
		Blocked: i.Blocked, Ready: i.Ready, OpenBlockers: i.Blockers, FinishedBlockers: i.Finished, OpenRequests: i.WaitsFor,
		AcceptanceCriteriaCount: i.Criteria, AcceptanceCriteriaMet: i.CriteriaMet, OpenQuestionCount: i.OpenQuestions,
		TakenBy: i.TakenBy, TakenAt: at(i.TakenAt), Released: i.Released, ReleaseType: i.ReleaseType, ReleaseMode: i.ReleaseMode, ReviewPolicy: i.ReviewPolicy, ReviewAskers: i.ReviewAskers, Review: reviewMessage(i.Review), Startable: i.Startable,
		DeclineReason: i.DeclineReason, CreatedAt: at(i.CreatedAt), UpdatedAt: at(i.UpdatedAt),
	}
}

// theOther names a link that points to the item.
var theOther = map[string]string{"parent": "child", "blocked_by": "blocks", "discovered_from": "led_to"}

func detailsMessage(d Details) *tadav1.BacklogItemDetails {
	criterion := func(c Criterion) *tadav1.Criterion {
		return &tadav1.Criterion{Number: c.Number, Text: c.Text, Met: c.Met}
	}
	return &tadav1.BacklogItemDetails{
		Item: itemMessage(d.Item), Description: d.Body, AcceptanceCriteria: each(d.AcceptanceCriteria, criterion), DefinitionOfDone: each(d.DoneList, criterion),
		Plan: d.Plan, Notes: d.Notes, FinalSummary: d.FinalSummary, Requests: each(d.Requests, RequestMessage),
		Links: each(d.Links, func(l Link) *tadav1.ItemLink {
			kind := l.Kind
			if l.From {
				kind = cmp.Or(theOther[kind], kind)
			}
			return &tadav1.ItemLink{Kind: kind, Number: l.Number, Title: l.Title, State: l.State}
		}),
		Questions: each(d.Questions, func(q Question) *tadav1.ItemQuestion {
			return &tadav1.ItemQuestion{Number: q.Number, Text: q.Text, AskedBy: q.AskedBy, AskedAt: at(q.AskedAt), Answer: q.Answer, AnsweredBy: q.AnsweredBy, AnsweredAt: at(q.AnsweredAt)}
		}),
		Comments: each(d.Comments, func(c Comment) *tadav1.ItemComment {
			return &tadav1.ItemComment{Number: c.Number, Text: c.Text, Author: c.Author, CreatedAt: at(c.At)}
		}),
		References: d.References, Documentation: d.Documentation, Decisions: d.Decisions, ChangedFiles: d.ChangedFiles, SourceUrl: d.Source, Work: workMessage(d.Work),
		ClosingNotes: each(d.ClosingNotes, noteMessage),
		Similar: each(d.Similar, func(s Similar) *tadav1.SimilarItem {
			return &tadav1.SimilarItem{Number: s.Number, Title: s.Title, State: s.State}
		}),
	}
}

func noteMessage(n PassedNote) *tadav1.ApprovedNote {
	return &tadav1.ApprovedNote{RunId: n.Run.String(), Done: n.Done, Decided: n.Decided, NotChecked: n.NotChecked, ApprovedBy: n.ApprovedBy, ApprovedAt: at(n.At)}
}

// RequestMessage is also for internal/overview.
func RequestMessage(r Request) *tadav1.BacklogRequest {
	return &tadav1.BacklogRequest{
		Number: r.Number, Version: r.Version, Question: r.Question, Reason: r.Reason, Item: r.Item, Widens: r.Widens, AskedBy: r.AskedBy, AskedAt: at(r.AskedAt),
		Answer: r.Answer, AnsweredBy: r.AnsweredBy, AnsweredAt: at(r.AnsweredAt), AnswerReason: r.AnswerReason, Waiting: r.Waiting,
	}
}
