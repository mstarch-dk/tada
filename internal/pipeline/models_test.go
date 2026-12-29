package pipeline

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tada/internal/backlog"
	"tada/internal/definition"
)

// withReviewer are the shipped definitions with a reviewer after the implementer.
// No worker can run them yet, but the choice of the models has to know the rule.
func withReviewer(t *testing.T, model definition.Model) *definition.Set {
	t.Helper()
	set := shipped(t)
	reviewer := set.Agents["reviewer"]
	reviewer.Model = model
	set.Agents["reviewer"] = reviewer
	p := set.Pipelines[pipelineName]
	p.Steps = append([]definition.Step{p.Steps[0], {ID: "review", Kind: definition.AgentStep, Agent: "reviewer"}}, p.Steps[1:]...)
	set.Pipelines[pipelineName] = p
	return set
}

// TestModelOfStep: each step has the model of the role of its agent, for its
// token and its manifest. A run from before Models has one for all.
func TestModelOfStep(t *testing.T) {
	s := Settings{Model: "mistral-5-flash", Models: map[string]string{"implementer": "mistral-5-flash", "reviewer": "claude-sonnet-5-5"}, GatewayMode: "live"}
	for role, want := range s.Models {
		step := s
		var err error
		step.Model, err = s.model(role)
		require.NoError(t, err)
		require.Equal(t, []string{want}, step.claims(uuid.New(), uuid.New()).Models)
	}
	_, err := s.model("test-writer")
	require.True(t, isPerson(err))
	old, err := parseSettings([]byte(`{"executor":"openhands","model":"mistral-5-flash","gateway_mode":"live"}`))
	require.NoError(t, err)
	model, err := old.model("reviewer")
	require.NoError(t, err)
	require.Equal(t, "mistral-5-flash", model)
}

// TestFits: a worker with other definitions than those of the start does not
// begin a run whose models may not work together.
func TestFits(t *testing.T) {
	set := withReviewer(t, definition.Model{ChosenAtStart: true})
	agents := set.AgentsOf(set.Pipelines[pipelineName])
	require.Len(t, agents, 2, "also the one in the loop")
	require.NoError(t, Settings{Models: map[string]string{"implementer": "mistral-5-flash", "reviewer": "claude-sonnet-5-5"}}.fits(agents, nil))
	alone := Settings{Models: map[string]string{"implementer": "mistral-5-flash"}}
	require.NoError(t, alone.fits(agents, []string{"reviewer"}), "a run that began without a reviewer")
	require.ErrorContains(t, Settings{Models: map[string]string{"reviewer": "claude-sonnet-5-5"}}.fits(agents, []string{"reviewer"}), "implementer")
	for want, s := range map[string]Settings{
		"both of the family claude":      {Models: map[string]string{"implementer": "claude-sonnet-5-5", "reviewer": "claude-sonnet-5-5"}},
		"both of the family mistral":     {Model: "mistral-5-flash"},
		"no model for the role reviewer": {Models: map[string]string{"implementer": "mistral-5-flash"}},
	} {
		err := s.fits(agents, nil)
		require.ErrorContains(t, err, want)
		require.True(t, isPerson(err))
	}
}

func TestMainRole(t *testing.T) {
	set := withReviewer(t, definition.Model{ChosenAtStart: true})
	agents := set.AgentsOf(set.Pipelines[pipelineName])
	require.Equal(t, "implementer", mainRole([]definition.Agent{agents[1], agents[0]}), "also if another agent comes first")
	require.Equal(t, "planner", mainRole(set.AgentsOf(set.Pipelines[backlog.Rework])))
}
