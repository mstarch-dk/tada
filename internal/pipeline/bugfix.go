// Package pipeline leads a work item to a change that a person can approve: a
// person starts a run on the accepted text, an agent works in a sandbox, tada
// commits to the branch of the run, and the gates judge. The order, the gates, the prompt and the
// budgets come from definitions. See README.md.
package pipeline

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"

	"tada/internal/backlog"
	"tada/internal/gates"
	"tada/internal/runtoken"
	"tada/internal/untrusted"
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
	// Executors and FakeScripts are for roles that have another one than the rest.
	Executors   map[string]string `json:"executors,omitempty"`
	FakeScripts map[string]string `json:"fake_scripts,omitempty"`
	RecordedRun *uuid.UUID        `json:"recorded_run,omitempty"`
	// Pipeline is empty for a bug fix.
	Pipeline string `json:"pipeline,omitempty"`
}

// plans says that the agent of a pipeline leaves drafts, and no change.
func plans(pipeline string) bool { return pipeline == backlog.Planner || pipeline == backlog.Rework }

// of returns the settings for the agent of one role: its executor, its model and
// its script.
func (s Settings) of(role string) (Settings, error) {
	model, err := s.model(role)
	s.Model, s.Executor, s.FakeScript = model, cmp.Or(s.Executors[role], s.Executor), cmp.Or(s.FakeScripts[role], s.FakeScript)
	return s, err
}

// pipeline is the name of the definition.
func (s Settings) pipeline() string { return cmp.Or(s.Pipeline, pipelineName) }

var (
	executorName = regexp.MustCompile(`^(openhands|fake:[a-z0-9][a-z0-9-]{0,63})$`)
	scriptName   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

// check refuses settings that cannot work, or that would send the code of a
// repository to a model although nobody has allowed it (ADR-0004). model-gateway
// refuses that too. choose checks the models. The last two are the decisions about
// the repository.
func (s Settings) check(dataLevel string, realModelInWork bool) error {
	switch {
	case !executorName.MatchString(s.Executor):
		return fmt.Errorf("the executor must be openhands or fake:<script>, and not %q", s.Executor)
	case (s.GatewayMode == runtoken.Fake) != (s.FakeScript != "") || s.FakeScript != "" && !scriptName.MatchString(s.FakeScript):
		return errors.New("a script for the model belongs to the mode fake")
	case len(s.FakeScripts) > 0 && s.GatewayMode != runtoken.Fake:
		return errors.New("a script for a role belongs to the mode fake")
	case (s.GatewayMode == runtoken.Replay) != (s.RecordedRun != nil):
		return errors.New("a recorded run belongs to the mode replay")
	case s.Pipeline != "" && s.Pipeline != workName && !plans(s.Pipeline):
		return fmt.Errorf("there is no pipeline %q; there are %s, %s and %s, or none for a bug fix", s.Pipeline, workName, backlog.Planner, backlog.Rework)
	}
	for _, role := range slices.Sorted(maps.Keys(s.Executors)) {
		if name := s.Executors[role]; !executorName.MatchString(name) {
			return fmt.Errorf("the executor of the role %q must be openhands or fake:<script>, and not %q", role, name)
		}
	}
	for _, role := range slices.Sorted(maps.Keys(s.FakeScripts)) {
		if name := s.FakeScripts[role]; !scriptName.MatchString(name) {
			return fmt.Errorf("%q is no name of a script, for the role %q", name, role)
		}
	}
	switch s.GatewayMode {
	case runtoken.Fake, runtoken.Replay:
		return nil
	case runtoken.Live, runtoken.Record:
		return s.realModel(dataLevel, realModelInWork)
	}
	return fmt.Errorf("there is no mode %q; there are live, record, fake and replay", s.GatewayMode)
}

// realModel says what is missing before a real model may work in a repository, or
// nothing. The owner decides about the general pipeline for each repository.
func (s Settings) realModel(dataLevel string, inWork bool) error {
	var missing []string
	if s.Pipeline == workName && !inWork {
		missing = append(missing, "nobody has allowed a real model in the general pipeline (work) for this repository. An administrator can: tada repositories real-model <owner/name> allow <reason>. Until then, fix a bug with the pipeline bugfix")
	}
	if dataLevel == "none" {
		missing = append(missing, "no model may see this repository yet: its data level is none (docs/adr/0004)")
	}
	if len(missing) > 0 {
		return errors.New(strings.Join(missing, "; and "))
	}
	return nil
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

// shorten fits a text into a column, and removes what Postgres or a terminal
// would not like.
func shorten(s string, most int) string {
	s, _ = clean(strings.ToValidUTF8(s, "\uFFFD"))
	return untrusted.Shorten(s, most)
}
