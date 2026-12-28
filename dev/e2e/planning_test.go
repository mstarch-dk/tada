//go:build e2e

package e2e

import (
	"context"
	"net/http"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	tadav1 "tada/internal/gen/proto/tada/v1"
	"tada/internal/gen/proto/tada/v1/tadav1connect"
)

// TestProposedCriteria asks for acceptance criteria of an item as the pages do.
// The worker of the stack asks model-gateway without a run, and a script answers.
// It is not parallel, because it changes the settings of the repository.
func TestProposedCriteria(t *testing.T) {
	ctx := t.Context()
	tada := newClient(t)
	conn, err := pgx.Connect(ctx, env(t, "ADMIN_DATABASE_URL"))
	require.NoError(t, err)
	defer func() { _ = conn.Close(context.Background()) }()
	_, err = tada("login", "--dev", "admin")
	require.NoError(t, err)
	const repository, model = "acme/go-stockroom", "mistral-5-flash"

	// The stack is for people too, so everything is put back as it was.
	var settings, before *string
	require.NoError(t, conn.QueryRow(ctx, `SELECT p.start_settings::text, (SELECT m.model FROM role_models m WHERE m.repository_id = p.id AND m.role = 'criteria')
		FROM repositories p WHERE p.staging_name = $1`, repository).Scan(&settings, &before))
	defer func() {
		_, err := conn.Exec(context.Background(), "UPDATE repositories SET start_settings = $2::jsonb WHERE staging_name = $1", repository, settings)
		assert.NoError(t, err)
		if before == nil {
			_, err = tada("models", "unset", "criteria", repository)
		} else {
			_, err = tada("models", "set", "criteria", *before, repository)
		}
		assert.NoError(t, err)
	}()
	_, err = conn.Exec(ctx, `UPDATE repositories SET start_settings = '{"gateway_mode": "fake"}' WHERE staging_name = $1`, repository)
	require.NoError(t, err)
	_, err = tada("models", "set", "criteria", model, repository)
	require.NoError(t, err)

	items := tadav1connect.NewBacklogServiceClient(http.DefaultClient, env(t, "API_URL"))
	planning := tadav1connect.NewPlanningServiceClient(http.DefaultClient, env(t, "API_URL"))
	offer, err := planning.GetCriteriaOffer(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.GetCriteriaOfferRequest{Repository: repository})))
	require.NoError(t, err)
	require.Empty(t, offer.Msg.Obstacle)
	require.Equal(t, model, offer.Msg.Model)

	// The item is stored after the question.
	title, own := "E2E: export the invoices of a month", "It has a header"
	asked, err := planning.ProposeCriteria(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.ProposeCriteriaRequest{Repository: repository, Title: title, Criteria: []string{own}})))
	require.NoError(t, err)
	var got *tadav1.GetCriteriaProposalsResponse
	look := devLogin(t, "operator", connect.NewRequest(&tadav1.GetCriteriaProposalsRequest{Id: asked.Msg.Id}))
	require.Eventually(t, func() bool {
		answer, err := planning.GetCriteriaProposals(ctx, look)
		if err != nil || !answer.Msg.Done {
			return false
		}
		got = answer.Msg
		return true
	}, time.Minute, time.Second)
	require.Empty(t, got.Problem)
	require.Len(t, got.Proposals, 2)
	assert.Equal(t, "The export has one line for each invoice of the month.", got.Proposals[0].Criterion)
	assert.NotEmpty(t, got.Proposals[0].Check)
	assert.Equal(t, []string{"Which format should the file have?"}, got.Questions)
	assert.Positive(t, got.CostMicroeuro, "what it would have cost")

	made, err := items.CreateItem(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.CreateItemRequest{
		Repository: repository, Change: &tadav1.ItemChange{Title: &title, AcceptanceCriteria: &tadav1.ChecklistChange{Add: []string{own}}},
	})))
	require.NoError(t, err)
	number := made.Msg.Item.Number
	_, err = planning.TiePlanningToItem(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.TiePlanningToItemRequest{Repository: repository, Number: number, Ids: []string{asked.Msg.Id}})))
	require.NoError(t, err)
	item, err := items.GetItem(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.GetItemRequest{Repository: repository, Number: number})))
	require.NoError(t, err)
	assert.Equal(t, got.CostMicroeuro, item.Msg.Details.Work.PlanningCostMicroeuro)
	if assert.Len(t, item.Msg.Details.AcceptanceCriteria, 1, "only that of the person") {
		assert.Equal(t, own, item.Msg.Details.AcceptanceCriteria[0].Text)
	}
	declined, reason := "declined", "only a test"
	_, err = items.EditItems(ctx, devLogin(t, "operator", connect.NewRequest(&tadav1.EditItemsRequest{
		Repository: repository, Items: []*tadav1.ItemVersion{{Number: number, Version: item.Msg.Details.Item.Version}}, Change: &tadav1.ItemChange{State: &declined, DeclineReason: reason},
	})))
	assert.NoError(t, err)

	var calls string
	require.NoError(t, conn.QueryRow(ctx, `SELECT string_agg(provider || ' ' || status || ' ' || model, ',') FROM model_calls WHERE planning_id = $1`, asked.Msg.Id).Scan(&calls))
	assert.Equal(t, "fake succeeded "+model, calls)
}
