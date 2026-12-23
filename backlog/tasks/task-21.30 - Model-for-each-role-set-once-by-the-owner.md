---
id: TASK-21.30
title: Model for each role, set once by the owner
status: To Do
assignee: []
created_date: '2026-12-23T20:38:47Z'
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
