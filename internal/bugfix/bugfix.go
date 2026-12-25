// Package bugfix leads a work item to a change that a person can approve: a
// person starts a run on the accepted text, an agent works in a sandbox, tada
// commits to the branch of the run, and the gates judge. The order, the gates, the prompt and the
// budgets come from definitions. See README.md.
package bugfix

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"tada/internal/backlog"
	"tada/internal/gates"
	"tada/internal/runtoken"
)

// TaskQueue is where api puts runs and the worker takes them from.
const TaskQueue = "orchestrator"

// Limits on what is done again. Those for cost, time and steps are in the table
// run_controls, and a run keeps the ones that it was started with (ADR-0026).
const (
	maxTries = gates.MaxTries // of the agent: the first one, and those with the results of the gates
	// gateAttempts is how often gates are called that break, or lose their worker.
	gateAttempts = 3
	maxLost      = 2 // sandboxes that were lost without a fault of the agent
	maxUpdates   = 3 // only for old histories: times that another change was faster in staging
)

// mainBranch on Forgejo is a copy of the product's main (internal/promotion).
const mainBranch = "main"

// Settings are what a person chose for a run. They are in runs.settings.
type Settings struct {
	Executor string `json:"executor"`
	// Model is that of the role that does the work, and Models has it for each
	// role. In a run both are full, except in one from before Models.
	Model       string            `json:"model,omitempty"`
	Models      map[string]string `json:"models,omitempty"`
	GatewayMode string            `json:"gateway_mode"`
	FakeScript  string            `json:"fake_script,omitempty"`
	RecordedRun *uuid.UUID        `json:"recorded_run,omitempty"`
	// Pipeline is empty for a bug fix, or one that plans.
	Pipeline string `json:"pipeline,omitempty"`
}

// plans says that the agent of a pipeline leaves drafts, and no change.
func plans(pipeline string) bool { return pipeline == backlog.Planner || pipeline == backlog.Rework }

// pipeline is the name of the definition.
func (s Settings) pipeline() string { return cmp.Or(s.Pipeline, pipelineName) }

var (
	executorName = regexp.MustCompile(`^(openhands|fake:[a-z0-9][a-z0-9-]{0,63})$`)
	scriptName   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

// check refuses settings that cannot work, or that would send the code of a
// repository to a model although nobody has allowed it (ADR-0004). model-gateway
// refuses that too. choose checks the models.
func (s Settings) check(dataLevel string) error {
	switch {
	case !executorName.MatchString(s.Executor):
		return fmt.Errorf("the executor must be openhands or fake:<script>, and not %q", s.Executor)
	case (s.GatewayMode == runtoken.Fake) != (s.FakeScript != "") || s.FakeScript != "" && !scriptName.MatchString(s.FakeScript):
		return errors.New("a script for the model belongs to the mode fake")
	case (s.GatewayMode == runtoken.Replay) != (s.RecordedRun != nil):
		return errors.New("a recorded run belongs to the mode replay")
	case s.Pipeline != "" && !plans(s.Pipeline):
		return fmt.Errorf("there is no pipeline %q; there are %s and %s, or none for a bug fix", s.Pipeline, backlog.Planner, backlog.Rework)
	}
	switch s.GatewayMode {
	case runtoken.Fake, runtoken.Replay:
		return nil
	case runtoken.Live, runtoken.Record:
		if dataLevel == "none" {
			return errors.New("no model may see this repository yet: its data level is none (docs/adr/0004)")
		}
		return nil
	}
	return fmt.Errorf("there is no mode %q; there are live, record, fake and replay", s.GatewayMode)
}

func (s Settings) claims(run, step uuid.UUID) runtoken.Claims {
	claims := runtoken.Claims{RunID: run, StepID: step, Models: []string{s.Model}, Mode: s.GatewayMode, Script: s.FakeScript}
	if s.RecordedRun != nil {
		claims.RecordedRun = *s.RecordedRun
	}
	return claims
}

func parseSettings(data []byte) (Settings, error) {
	var s Settings
	err := json.Unmarshal(data, &s)
	return s, err
}

// WorkflowID of a run. There is never a second workflow for it.
func WorkflowID(run uuid.UUID) string { return "run-" + run.String() }

func pgUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

func pgText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// shorten fits a text into a column, and removes what Postgres or a terminal
// would not like.
func shorten(s string, most int) string {
	s, _ = clean(strings.ToValidUTF8(s, "\uFFFD"))
	if runes := []rune(s); len(runes) > most {
		s = string(runes[:most-1]) + "…"
	}
	return s
}
