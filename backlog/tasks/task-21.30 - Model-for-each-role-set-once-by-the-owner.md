---
id: TASK-21.30
title: Model for each role, set once by the owner
status: In Progress
assignee: []
created_date: '2026-12-23T20:38:47Z'
updated_date: '2026-12-23T21:02:32Z'
field_updated_at:
  status: '2026-12-23T21:02:32.540Z'
  content: '2026-12-23T21:02:32.540Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Every run needs its model at the start, and supportedStart in internal/bugfix/pipeline.go refuses an agent with a fixed one. The independent reviewer needs the opposite: the validator can only compare the model families if the model of the implementer is known (ADR-0030, ADR-0037, ADR-0039). It is also story 15 [Not choose a model] of the user stories. The results that help the owner to choose come from 21.25 [Scoreboard of models].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner sets a model for each role once, and for a single repository if needed; a start needs no --model, and an operator can choose another one
- [ ] #2 The rule about model families is checked against the models that the run will really use, before anything costs money
- [ ] #3 The data level of the repository and the price of the model are checked as today, and the manifest names the model of each step
- [ ] #4 The start by itself (repositories.start_settings) uses the same setting
- [ ] #5 A change of a model is recorded with person and time, and runs under way keep theirs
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
