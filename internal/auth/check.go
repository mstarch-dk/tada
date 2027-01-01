package auth

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"

	"connectrpc.com/connect"

	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// everybody marks an RPC that needs no session.
const everybody Action = ""

// rules has what a caller must be allowed to do for each RPC. An RPC that is
// not here is refused, so a new one needs a line. An assistant can use only
// those with an action in assistantMay.
var rules = map[string]Action{
	tadav1connect.LoginServiceStartLoginProcedure:  everybody,
	tadav1connect.LoginServiceFinishLoginProcedure: everybody,
	tadav1connect.DevLoginServiceDevLoginProcedure: everybody,
	tadav1connect.SessionServiceLogoutProcedure:    everybody, // ends only the session of its own token

	tadav1connect.SessionServiceGetCallerProcedure: See,
	tadav1connect.PeopleServiceListPeopleProcedure: ChangePeople,
	tadav1connect.PeopleServiceGrantRoleProcedure:  ChangePeople,
	tadav1connect.PeopleServiceRevokeRoleProcedure: ChangePeople,

	tadav1connect.AssistantServiceCreateAssistantTokenProcedure: ManageAssistants,
	tadav1connect.AssistantServiceListAssistantTokensProcedure:  ManageAssistants,
	tadav1connect.AssistantServiceEndAssistantTokenProcedure:    ManageAssistants,

	tadav1connect.RunServiceCreateWorkItemProcedure: StartRun,
	tadav1connect.RunServiceStartRunProcedure:       StartRun,
	tadav1connect.RunServiceGetRunProcedure:         See,
	tadav1connect.RunServiceSendMessageProcedure:    SteerRun,
	tadav1connect.RunServiceInterruptRunProcedure:   StopRun,
	tadav1connect.RunServicePauseRunProcedure:       SteerRun,
	tadav1connect.RunServiceResumeRunProcedure:      SteerRun,
	tadav1connect.RunServiceTakeOverRunProcedure:    TakeOverRun,
	tadav1connect.RunServiceGetTakeoverProcedure:    TakeOverRun,
	tadav1connect.RunServiceHandBackRunProcedure:    TakeOverRun,
	tadav1connect.RunServiceAnswerRunProcedure:      AnswerRun, // and SteerRun for a yes to a plan, in internal/backlog: not for assistants

	tadav1connect.RunServicePreviewReviewProcedure: See,
	tadav1connect.RunServiceAskForReviewProcedure:  AskForReview, // and the setting for assistants, in internal/pipeline

	tadav1connect.TranscriptServiceGetTranscriptProcedure: ReadTranscript,

	tadav1connect.OverviewServiceListWorkItemsProcedure: See,
	tadav1connect.OverviewServiceListWaitingProcedure:   See,
	tadav1connect.OverviewServiceListRunsProcedure:      See,
	// The word of a person: a misled assistant could hide what an agent closed.
	tadav1connect.OverviewServiceAgreeNothingToDoProcedure: AgreeToEnd,
	tadav1connect.OverviewServiceGetGateEvidenceProcedure:  See,

	tadav1connect.ChangeServiceGetChangeProcedure:         See,
	tadav1connect.ChangeServiceGetChangedFileProcedure:    See,
	tadav1connect.ChangeServiceApproveChangeProcedure:     Approve,
	tadav1connect.ChangeServiceRejectChangeProcedure:      Approve,
	tadav1connect.ChangeServiceHandInReviewProcedure:      HandInReview,
	tadav1connect.ControlServiceGetStatusProcedure:        See,
	tadav1connect.OutcomeServiceGetOutcomesProcedure:      See,
	tadav1connect.ScoreboardServiceGetScoreboardProcedure: See,
	tadav1connect.ControlServiceStopProcedure:             StopRun,
	tadav1connect.ControlServiceResumeProcedure:           ChangeRepositories,

	tadav1connect.ControlServiceAllowUnattendedProcedure: AllowUnattended,
	tadav1connect.ControlServiceEndUnattendedProcedure:   StopRun, // back to more stops
	tadav1connect.ControlServiceGetLimitsProcedure:       See,
	tadav1connect.ControlServiceSetLimitsProcedure:       ChangeBudgets,
	tadav1connect.ControlServiceGetReviewAskersProcedure: See,
	tadav1connect.ControlServiceSetReviewAskersProcedure: ChangeRepositories,

	// The word of a person decides whose fault it was, so no assistant says it.
	tadav1connect.FailureServiceGetFailuresProcedure:         See,
	tadav1connect.FailureServiceListFailuresToCheckProcedure: See,
	tadav1connect.FailureServiceClassifyRunProcedure:         ClassifyFailure,

	// internal/backlog checks again, and decides what only a person may do.
	tadav1connect.BacklogServiceListItemsProcedure:             See,
	tadav1connect.BacklogServiceGetItemProcedure:               See,
	tadav1connect.BacklogServiceGetItemHistoryProcedure:        See,
	tadav1connect.BacklogServiceGetFlowProcedure:               See,
	tadav1connect.BacklogServiceCreateItemProcedure:            ChangeBacklog,
	tadav1connect.BacklogServiceEditItemsProcedure:             ChangeBacklog,
	tadav1connect.BacklogServiceTakeItemProcedure:              ChangeBacklog,
	tadav1connect.BacklogServiceDeleteItemProcedure:            DeleteItem,
	tadav1connect.BacklogServiceListMilestonesProcedure:        See,
	tadav1connect.BacklogServiceCreateMilestoneProcedure:       ChangeBacklog,
	tadav1connect.BacklogServiceEditMilestoneProcedure:         ChangeBacklog,
	tadav1connect.BacklogServiceListRequestsProcedure:          See,
	tadav1connect.BacklogServiceRaiseRequestProcedure:          ChangeBacklog,
	tadav1connect.BacklogServiceAnswerRequestProcedure:         AnswerRequest,
	tadav1connect.BacklogServiceWithdrawAnswerProcedure:        AnswerRequest,
	tadav1connect.BacklogServiceListNotesProcedure:             HideNote,
	tadav1connect.BacklogServiceHideNoteProcedure:              HideNote,
	tadav1connect.BacklogServiceGetBacklogSettingsProcedure:    See,
	tadav1connect.BacklogServiceChangeBacklogSettingsProcedure: ChangeRepositories,

	// An assistant can end a release, but not make one: assistantMay.
	tadav1connect.ReleaseServicePreviewReleaseProcedure:     See,
	tadav1connect.ReleaseServiceReleaseItemsProcedure:       ReleaseItem,
	tadav1connect.ReleaseServiceOverruleRulesProcedure:      ReleaseItem,   // who releases also says that a rule is wrong
	tadav1connect.ReleaseServiceChangeModeProcedure:         ChangeBacklog, // and ReleaseItem for fewer stops, in internal/backlog
	tadav1connect.ReleaseServiceChangeReviewProcedure:       ChangeBacklog, // and ReleaseItem to make it less strict, in internal/backlog
	tadav1connect.ReleaseServiceChangeReviewAskersProcedure: ReleaseItem,   // only a person says who may ask
	tadav1connect.ReleaseServiceEndReleaseProcedure:         ChangeBacklog,

	tadav1connect.PlanServiceGetPlanProcedure:     See,
	tadav1connect.PlanServiceApprovePlanProcedure: ApprovePlan,

	tadav1connect.PlanningServiceGetCriteriaOfferProcedure:     AskForPlanning,
	tadav1connect.PlanningServiceProposeCriteriaProcedure:      AskForPlanning,
	tadav1connect.PlanningServiceGetCriteriaProposalsProcedure: AskForPlanning,
	tadav1connect.PlanningServiceTiePlanningToItemProcedure:    AskForPlanning,

	tadav1connect.BacklogFilesServiceExportBacklogProcedure: ExportBacklog,
	tadav1connect.BacklogFilesServiceImportBacklogProcedure: ImportBacklog,

	tadav1connect.RepositoryServiceListRepositoriesProcedure: See,
	tadav1connect.RepositoryServiceGetCapabilitiesProcedure:  See,
	tadav1connect.RepositoryServiceAddRepositoryProcedure:    ChangeRepositories,
	tadav1connect.RepositoryServiceSetDataLevelProcedure:     ChangeRepositories,
	tadav1connect.RepositoryServiceSetRealModelProcedure:     ChangeRepositories,

	tadav1connect.ModelServiceListModelsProcedure: See,
	tadav1connect.ModelServiceSetModelProcedure:   ChangeModels,

	tadav1connect.ToolServiceListToolsProcedure:   See,
	tadav1connect.ToolServiceApproveToolProcedure: ApproveTool,
	tadav1connect.ToolServiceBlockToolProcedure:   BlockTool,
}

// Check returns the interceptor that every handler of the API must have. It
// refuses a request without a session or without the needed role, and one with a
// secret that the person has not confirmed (secrets.go). A stream is checked only
// when it starts, so its handler looks for secrets with ConfirmSecrets.
func (s *Sessions) Check() connect.Interceptor { return check{s} }

type check struct{ sessions *Sessions }

func (c check) authorize(ctx context.Context, procedure string, header http.Header) (context.Context, error) {
	action, known := rules[procedure]
	if !known {
		return nil, connect.NewError(connect.CodePermissionDenied, fmt.Errorf("%s has no rule about who may use it", procedure))
	}
	if action == everybody {
		return ctx, nil
	}
	caller, err := c.sessions.caller(ctx, header)
	if err != nil {
		return nil, err
	}
	if err := caller.May(action); err != nil {
		return nil, err
	}
	return WithCaller(ctx, caller), nil
}

func (c check) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		procedure := req.Spec().Procedure
		ctx, err := c.authorize(ctx, procedure, req.Header())
		if err != nil {
			return nil, err
		}
		if stores(procedure) {
			ctx = c.sessions.withConfirmer(ctx, procedure, req.Header())
			if err := confirmMessage(ctx, req.Any()); err != nil {
				return nil, err
			}
		}
		answer, err := next(ctx, req)
		return answer, withoutSecrets(err)
	}
}

func (c check) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return func(ctx context.Context, conn connect.StreamingHandlerConn) error {
		ctx, err := c.authorize(ctx, conn.Spec().Procedure, conn.RequestHeader())
		if err != nil {
			return err
		}
		return withoutSecrets(next(c.sessions.withConfirmer(ctx, conn.Spec().Procedure, conn.RequestHeader()), conn))
	}
}

func (check) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

// internal logs an error whose details are not for the caller.
func internal(what string, err error) error {
	log.Printf("auth: %s: %v", what, err)
	return connect.NewError(connect.CodeInternal, errors.New("tada could not "+what))
}
