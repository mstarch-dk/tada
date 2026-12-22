---
id: TASK-21.23
title: General pipeline for all supported types, as a definition
status: To Do
assignee: []
created_date: '2026-12-22T07:39:42Z'
updated_date: '2026-12-22T21:08:17Z'
field_updated_at:
  content: '2026-12-22T21:08:17.372Z'
labels:
  - phase-2
  - definitions
  - gates
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-21.8
  - TASK-21.10
  - TASK-21.11
  - TASK-21.12
  - TASK-21.13
  - TASK-21.16
  - TASK-21.27
references:
  - plans/01-platform-plan-v3.md
  - docs/architecture/pipeline.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67230
workflow_history:
  - at: '2026-12-22T07:39:43Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The parts of phase 2 are measured one by one. This task puts them together in one pipeline for bug fixes, small features, test additions and refactorings (ADR-0039): the agent works freely and leaves a plan, tada selects the gates, and the reviewer follows. What is specific to a type becomes a guide that the agent can read. It runs beside the bug-fix flow until TASK-21.28 has compared them. It is what 21.25 [Phase 2 decision] measures.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 One definition runs all four types: agent with a plan, the selected gates, reviewer, approval where the mode asks for it, and promotion
- [ ] #2 The agent leaves a plan with types, criteria and assumptions; a run can also end with a question, a proposal to split, or the reason why nothing has to be done
- [ ] #3 Each version of the plan and each assumption is recorded with its time, so that TASK-30.5 can show them later
- [ ] #4 Guides per type are texts that the agent can read, and no gate depends on them
- [ ] #5 The scenarios of plan v3 section 17 that apply are green with the fake model on compose and on kind
- [ ] #6 The cost of a run with all steps is estimated from replays and compared with criterion 7
- [ ] #7 docs/architecture/pipeline.md shows the new flow
<!-- AC:END -->
