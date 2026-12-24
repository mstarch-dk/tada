---
id: TASK-21.30
title: Model for each role, set once by the owner
status: Done
assignee: []
created_date: '2026-12-23T20:38:47Z'
updated_date: '2026-12-24T08:04:09Z'
field_updated_at:
  status: '2026-12-24T08:04:09.901Z'
  content: '2026-12-24T08:03:57.217Z'
labels:
  - phase-2
  - definitions
milestone: m-2
dependencies:
  - TASK-21.26
references:
  - docs/user-stories.md
  - docs/adr/0030-a-small-definition-language-of-four-kinds-and-seven-steps.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
modified_files:
  - Makefile
  - cmd/api/main.go
  - cmd/orchestrator-worker/backlog_test.go
  - cmd/orchestrator-worker/control.go
  - cmd/orchestrator-worker/flow_test.go
  - cmd/orchestrator-worker/main.go
  - cmd/tada/item_database_test.go
  - cmd/tada/main.go
  - cmd/tada/models.go
  - cmd/tada/models_database_test.go
  - cmd/tada/run.go
  - db/migrations/00035_role_models.sql
  - db/queries/role_models.sql
  - definitions/schemas/agent.schema.json
  - dev/affected/rules.go
  - dev/e2e/flow_test.go
  - dev/schema/migrations_test.go
  - dev/seed/repositories.sql
  - docs/admin/README.md
  - docs/admin/models.md
  - docs/admin/repositories.md
  - docs/adr/0030-a-small-definition-language-of-four-kinds-and-seven-steps.md
  - >-
    docs/adr/0037-the-independent-reviewer-is-an-agent-on-the-code-before-the-change.md
  - >-
    docs/adr/0041-steps-hand-over-typed-artifacts-and-budgets-only-lower-limits.md
  - >-
    docs/adr/0043-the-owner-sets-a-model-for-each-role-and-the-start-fixes-them-for-the-run.md
  - docs/adr/README.md
  - docs/architecture/pipeline.md
  - docs/architecture/schema.md
  - docs/capabilities/README.md
  - docs/dev-setup.md
  - docs/guide/README.md
  - docs/guide/backlog.md
  - docs/guide/commands.md
  - docs/guide/getting-started.md
  - docs/guide/runs.md
  - docs/runbooks/stop-runs.md
  - docs/user-stories.md
  - internal/auth/assistants_test.go
  - internal/auth/auth_test.go
  - internal/auth/check.go
  - internal/auth/roles.go
  - internal/backlog/backlog.go
  - internal/backlog/release.go
  - internal/bugfix/README.md
  - internal/bugfix/activities.go
  - internal/bugfix/api.go
  - internal/bugfix/bugfix.go
  - internal/bugfix/models.go
  - internal/bugfix/models_database_test.go
  - internal/bugfix/models_test.go
  - internal/bugfix/pipeline.go
  - internal/bugfix/pipeline_test.go
  - internal/bugfix/planner_database_test.go
  - internal/bugfix/prompt_test.go
  - internal/bugfix/released.go
  - internal/bugfix/released_database_test.go
  - internal/definition/README.md
  - internal/definition/check.go
  - internal/definition/definition.go
  - internal/definition/definition_test.go
  - internal/definition/reviewer_test.go
  - internal/modelgateway/provider.go
  - internal/runcontrol/runcontrol.go
  - proto/tada/v1/model.proto
  - proto/tada/v1/run.proto
  - web/src/planpage.tsx
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 110000
workflow_history:
  - at: '2026-12-23T20:38:47Z'
    status: To Do
  - at: '2026-12-23T21:02:32Z'
    from: To Do
    status: In Progress
  - at: '2026-12-24T08:03:57Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-24T08:04:09Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Every run needs its model at the start, and supportedStart in internal/bugfix/pipeline.go refuses an agent with a fixed one. The independent reviewer needs the opposite: the validator can only compare the model families if the model of the implementer is known (ADR-0030, ADR-0037, ADR-0039). It is also story 15 [Not choose a model] of the user stories. The results that help the owner to choose come from 21.25 [Scoreboard of models].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The owner sets a model for each role once, and for a single repository if needed; a start needs no --model, and an operator can choose another one
- [x] #2 The rule about model families is checked against the models that the run will really use, before anything costs money
- [x] #3 The data level of the repository and the price of the model are checked as today, and the manifest names the model of each step
- [x] #4 The start by itself (repositories.start_settings) uses the same setting
- [x] #5 A change of a model is recorded with person and time, and runs under way keep theirs
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Table role_models: a model for a role, everywhere or for one repository, with person and time. The migration copies the model of start_settings, so that a repository that starts by itself keeps its model.
2. When a run is made (by hand, or by itself), tada chooses the model of each role of the pipeline: the one of this start, else of the repository, else for everywhere, else of the definition. It refuses there, before a run exists: a role without a model, an unknown model, a data level that does not allow it, two models of one family where the definitions forbid it. The models are stored in runs.settings, so a later change does not reach the run.
3. The worker checks the same again before the first step, and each step uses the model of the role of its agent, for its token and its manifest. An agent with a fixed model is allowed; a fallback is not yet.
4. The validator no longer refuses a model chosen at the start beside an independent agent: step 2 checks the real models.
5. ModelService in api, for administrators: tada models, models set, models unset. --model stays for an operator, and --model <role>=<model> for another role. auto-start loses model=.
6. Tests in internal/definition, internal/bugfix (unit and postgres), cmd/tada, and the flow on a throwaway stack.
7. ADR-0043 (0042 is taken by TASK-33.2), diagrams, story 15, dev-setup, runbook.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The owner sets a model for each role with `tada models set`, for all repositories or for one, and a start needs no `--model`. The choice is made and checked when the run is created and is stored with it (ADR-0043).

Evidence: #1 and #4 TestModelsOfStart, TestModelsOfReleased, TestModels and TestFlow without --model; #2 TestModelsOfStart, TestIndependent and TestFits; #3 TestModelsAndDataLevel, and TestOtherPipeline for the model in the manifest; #5 TestModelsAreRecorded and TestModelsOfStart. `make check` passed on c2ed165 with bugfix-test and dev-e2e, and agentrun-test also with gVisor. kill-test was not run.

Limits: no fallback for a model yet. A setting that breaks the rule about families is only refused at the next start. No page for the settings, only the command line. auto-start has no model= any more.
<!-- SECTION:FINAL_SUMMARY:END -->
