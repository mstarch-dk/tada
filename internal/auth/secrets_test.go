package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

var ghToken = "ghp_" + strings.Repeat("a1B2", 9)

// asked is what a request gets from the check, and what the answer says.
func asked(t *testing.T, caller Caller, session, procedure, code string, message proto.Message) (*tadav1.TypedSecrets, error) {
	t.Helper()
	header := http.Header{"Authorization": {"Bearer " + session}}
	header.Set(ConfirmHeader, code)
	ctx := (&Sessions{}).withConfirmer(WithCaller(t.Context(), caller), procedure, header)
	err := confirmMessage(ctx, message)
	if err == nil {
		return nil, nil //nolint:nilnil // nothing to confirm
	}
	require.NotContains(t, err.Error(), "a1B2")
	require.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
	refused := new(connect.Error)
	require.ErrorAs(t, err, &refused)
	require.Len(t, refused.Details(), 1)
	value, failed := refused.Details()[0].Value()
	require.NoError(t, failed)
	about := value.(*tadav1.TypedSecrets)
	require.NotContains(t, about.String(), "a1B2")
	return about, err
}

func TestConfirmSecret(t *testing.T) {
	person := Caller{Login: "mona"}
	const edit, create = tadav1connect.BacklogServiceEditItemsProcedure, tadav1connect.BacklogServiceCreateItemProcedure
	change := func(text string) *tadav1.EditItemsRequest {
		return &tadav1.EditItemsRequest{Items: []*tadav1.ItemVersion{{Number: "MR-1", Version: 2}}, Change: &tadav1.ItemChange{Description: &text}}
	}
	about, err := asked(t, person, "s1", edit, "", change("use "+ghToken))
	require.ErrorContains(t, err, "this seems to have a secret in it: description (a GitHub or GitLab token). Nothing was stored. Take it out, or confirm")
	require.NotEmpty(t, about.Confirmation)

	_, err = asked(t, person, "s1", edit, about.Confirmation, change("use "+ghToken))
	require.NoError(t, err, "exactly this was confirmed")
	for name, ask := range map[string]func() (*tadav1.TypedSecrets, error){
		"another text": func() (*tadav1.TypedSecrets, error) {
			return asked(t, person, "s1", edit, about.Confirmation, change("Use "+ghToken))
		},
		"another session": func() (*tadav1.TypedSecrets, error) {
			return asked(t, person, "s2", edit, about.Confirmation, change("use "+ghToken))
		},
		"another call": func() (*tadav1.TypedSecrets, error) {
			return asked(t, person, "s1", create, about.Confirmation, change("use "+ghToken))
		},
	} {
		again, err := ask()
		require.Error(t, err, name)
		require.NotEqual(t, about.Confirmation, again.Confirmation, name)
	}

	_, err = asked(t, person, "s1", edit, "yes", change("use "+ghToken))
	require.Error(t, err, "a word is no code")

	// An assistant gets no code, and none works for it, also not the right one for
	// its own token.
	helper := Caller{Login: "mona", Assistant: "claude"}
	about, err = asked(t, person, AssistantPrefix+"x", edit, "", change("use "+ghToken))
	require.Error(t, err)
	for _, code := range []string{"", about.Confirmation} {
		refused, err := asked(t, helper, AssistantPrefix+"x", edit, code, change("use "+ghToken))
		require.ErrorContains(t, err, "An assistant cannot confirm it")
		require.Empty(t, refused.Confirmation)
	}
	_, err = asked(t, helper, AssistantPrefix+"x", edit, "", change("nothing special"))
	require.NoError(t, err)
}

// TestWhereASecretIs: every text counts, with a name for a person.
func TestWhereASecretIs(t *testing.T) {
	text := &tadav1.TextChange{Set: new("fine"), Append: []string{"fine", ghToken}}
	message := &tadav1.EditItemsRequest{Repository: "acme/shop", Change: &tadav1.ItemChange{
		Title: &ghToken, DeclineReason: "https://mona:a1B2a1B2@example.com", Notes: text, Comments: []string{"fine", ghToken},
		AcceptanceCriteria: &tadav1.ChecklistChange{Add: []string{ghToken + " and AKIA" + strings.Repeat("A", 16)}},
		Labels:             &tadav1.ListChange{Remove: []string{ghToken}}, // a person can take one out
		Answers:            map[int32]string{2: ghToken, 1: "fine", 11: ghToken},
	}}
	about, err := asked(t, Caller{}, "s", tadav1connect.BacklogServiceEditItemsProcedure, "", message)
	require.Error(t, err)
	var found []string
	for _, f := range about.Found {
		found = append(found, f.Field+": "+f.Kind)
	}
	require.ElementsMatch(t, []string{
		"title: a GitHub or GitLab token", "decline reason: a password in an address", "notes, entry 2: a GitHub or GitLab token",
		"acceptance criteria, entry 1: a GitHub or GitLab token", "acceptance criteria, entry 1: an AWS access key",
		"comments, entry 2: a GitHub or GitLab token", "answers, number 2: a GitHub or GitLab token", "answers, number 11: a GitHub or GitLab token",
	}, found)

	many := &tadav1.ItemChange{}
	for range 25 {
		many.Comments = append(many.Comments, ghToken)
	}
	about, err = asked(t, Caller{}, "s", tadav1connect.BacklogServiceCreateItemProcedure, "", &tadav1.CreateItemRequest{Change: many})
	require.ErrorContains(t, err, "; and 5 more. Nothing was stored")
	require.Len(t, about.Found, mostFound)
	require.EqualValues(t, 5, about.More)
}

// TestEveryStoringCallAsks: a new RPC is checked unless it only reads or logs in.
func TestEveryStoringCallAsks(t *testing.T) {
	require.True(t, stores("/tada.v1.New/Thing"))
	for procedure, action := range rules {
		require.Equal(t, action != everybody && action != See && action != ReadTranscript, stores(procedure), procedure)
	}
	for _, procedure := range []string{
		tadav1connect.BacklogServiceEditItemsProcedure, tadav1connect.BacklogServiceAnswerRequestProcedure, tadav1connect.RunServiceAnswerRunProcedure,
		tadav1connect.RunServiceSendMessageProcedure, tadav1connect.RunServiceStartRunProcedure, tadav1connect.PlanningServiceProposeCriteriaProcedure,
	} {
		require.True(t, stores(procedure), procedure)
	}
}

func TestErrorsWithoutSecrets(t *testing.T) {
	require.NoError(t, withoutSecrets(nil))
	plain := connect.NewError(connect.CodeNotFound, errors.New("there is no item"))
	require.Same(t, plain, withoutSecrets(plain))
	err := withoutSecrets(connect.NewError(connect.CodeInvalidArgument, errors.New(ghToken+" is not in the list labels")))
	require.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
	require.ErrorContains(t, err, "[secret removed] is not in the list labels")
	require.NotContains(t, withoutSecrets(errors.New("a "+ghToken)).Error(), "a1B2")
}

// A handler that did not go through the check must not store a secret.
func TestConfirmNeedsTheCheck(t *testing.T) {
	require.NoError(t, ConfirmSecrets(context.Background(), nil, []Typed{{"title", "fine"}}))
	require.Error(t, ConfirmSecrets(context.Background(), nil, []Typed{{"title", ghToken}}))
}
