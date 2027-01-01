package auth

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"

	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// TestAssistantMay has every RPC that changes something and that an assistant
// can use. An RPC that is not here must be refused, or only read. So a new one,
// such as the release of an item, is refused until somebody adds it knowingly.
func TestAssistantMay(t *testing.T) {
	writes := map[string]bool{
		tadav1connect.BacklogServiceCreateItemProcedure: true, tadav1connect.BacklogServiceEditItemsProcedure: true, tadav1connect.BacklogServiceTakeItemProcedure: true,
		tadav1connect.BacklogServiceCreateMilestoneProcedure: true, tadav1connect.BacklogServiceEditMilestoneProcedure: true,
		tadav1connect.BacklogServiceRaiseRequestProcedure: true, tadav1connect.ReleaseServiceEndReleaseProcedure: true, tadav1connect.ReleaseServiceChangeModeProcedure: true, tadav1connect.ReleaseServiceChangeReviewProcedure: true, tadav1connect.RunServiceAnswerRunProcedure: true, tadav1connect.RunServiceAskForReviewProcedure: true, tadav1connect.ChangeServiceHandInReviewProcedure: true,
	}
	reads := map[string]bool{
		tadav1connect.SessionServiceGetCallerProcedure: true, tadav1connect.RunServiceGetRunProcedure: true,
		tadav1connect.OverviewServiceListWorkItemsProcedure: true, tadav1connect.OverviewServiceListRunsProcedure: true, tadav1connect.OverviewServiceListWaitingProcedure: true, tadav1connect.OverviewServiceGetGateEvidenceProcedure: true,
		tadav1connect.ChangeServiceGetChangeProcedure: true, tadav1connect.ChangeServiceGetChangedFileProcedure: true, tadav1connect.ControlServiceGetStatusProcedure: true, tadav1connect.ControlServiceGetLimitsProcedure: true, tadav1connect.ControlServiceGetReviewAskersProcedure: true, tadav1connect.RunServicePreviewReviewProcedure: true, tadav1connect.OutcomeServiceGetOutcomesProcedure: true, tadav1connect.ScoreboardServiceGetScoreboardProcedure: true,
		tadav1connect.BacklogServiceListItemsProcedure: true, tadav1connect.BacklogServiceGetItemProcedure: true, tadav1connect.BacklogServiceGetItemHistoryProcedure: true,
		tadav1connect.BacklogServiceGetFlowProcedure: true, tadav1connect.BacklogServiceListMilestonesProcedure: true, tadav1connect.BacklogServiceListRequestsProcedure: true,
		tadav1connect.BacklogServiceGetBacklogSettingsProcedure: true, tadav1connect.ToolServiceListToolsProcedure: true,
		tadav1connect.ReleaseServicePreviewReleaseProcedure: true, tadav1connect.PlanServiceGetPlanProcedure: true,
		tadav1connect.RepositoryServiceListRepositoriesProcedure: true, tadav1connect.RepositoryServiceGetCapabilitiesProcedure: true, tadav1connect.ModelServiceListModelsProcedure: true, tadav1connect.FailureServiceGetFailuresProcedure: true, tadav1connect.FailureServiceListFailuresToCheckProcedure: true,
	}
	person := Caller{Roles: []Role{Admin}}
	assistant := person
	assistant.Assistant = "claude"
	for procedure, action := range rules {
		if action == everybody {
			continue
		}
		require.NoError(t, person.May(action), procedure)
		if err := assistant.May(action); writes[procedure] || reads[procedure] {
			require.NoError(t, err, procedure)
		} else {
			require.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), procedure)
			require.ErrorContains(t, err, "an assistant may not")
		}
	}

	// More tools for assistants are no more rights (T32).
	require.Equal(t, []Action{See, ChangeBacklog, AnswerRun, AskForReview, HandInReview}, assistantMay)
	require.Equal(t, ReadTranscript, rules[tadav1connect.TranscriptServiceGetTranscriptProcedure])
	require.ErrorContains(t, assistant.May(ReadTranscript), "an assistant may not")

	// The release has an RPC, and its action is one that no assistant may do.
	require.Equal(t, ReleaseItem, rules[tadav1connect.ReleaseServiceReleaseItemsProcedure])

	require.Equal(t, ApprovePlan, rules[tadav1connect.PlanServiceApprovePlanProcedure])
	require.Equal(t, StartRun, rules[tadav1connect.RunServiceStartRunProcedure], "a rework is a run")

	// Without an RPC today, and an action that nobody knows yet.
	for _, action := range []Action{PullPackages, TakeOverRun, AnswerGate, WidenRights, ChangeBudgets, ChangeModels, ClassifyFailure, AgreeToEnd, "something new"} {
		require.ErrorContains(t, assistant.May(action), "an assistant may not", action)
	}
	// Never more than the person.
	viewer := Caller{Roles: []Role{Viewer}, Assistant: "claude"}
	require.NoError(t, viewer.May(See))
	require.ErrorContains(t, viewer.May(ChangeBacklog), "you need the role operator")
	require.Error(t, Caller{Assistant: "claude"}.May(See), "a person without a role")
}
