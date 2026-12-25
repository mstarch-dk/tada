---
id: TASK-21.23
title: General pipeline for all supported types, as a definition
status: To Do
assignee: []
created_date: '2026-12-22T07:39:42Z'
updated_date: '2026-12-25T11:36:23Z'
field_updated_at:
  content: '2026-12-25T11:36:23.853Z'
labels:
  - phase-2
  - definitions
  - gates
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-21.8
  - TASK-21.10
  - TASK-21.16
  - TASK-21.27
  - TASK-21.29
  - TASK-21.30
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
The parts of phase 2 are built one by one. This task puts them together in one pipeline, work, for bug fixes, small features, test additions and refactorings (ADR-0039): the agent works freely and leaves a plan, tada selects the gates, and the reviewer follows. What is specific to a type becomes a guide that the agent can read. It runs beside the bug-fix flow until TASK-21.28 has compared them.

The plan and the other ways for a run to end are 21.29 [Plan with the change]; the models of implementer and reviewer come from 21.30 [Model for each role]. Until 30.4 [Modes] is built, every item is manual, with the approval in tada. The gate for dependencies (21.12), the risk tiers (21.13) and coverage (21.11) join later without a change of the pipeline; until then the approver sees them as not checked.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 One definition runs all four types: agent with a plan, the selected gates, reviewer, approval, and promotion
- [ ] #2 Items of all four types can be released, and the start by itself uses this pipeline where the owner has chosen it
- [ ] #3 The reviewer gets the criteria and the plan too, and a finding that blocks counts as a failed try
- [ ] #4 Promotion asks for the gates that applied to the change and for the reviewer, and no longer for the fixed seven, and shows which did not apply and why
- [ ] #5 Guides per type are texts that the agent can read, and no gate depends on them
- [ ] #6 The scenarios of plan v3 section 17 that apply are green with the fake model on compose and on kind
- [ ] #7 The cost of a run with all steps is estimated from replays and compared with the limits of ADR-0026
- [ ] #8 docs/architecture/pipeline.md shows the new flow
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 21.11, 21.12 and 21.13 no longer hold it up, because ADR-0039 does not need them at the start. The plan and the ends of a run moved to 21.29.

2026-12-25, from 21.27 [Checks by type]: the gates changed_lines and only_tests only warn (outcome warned). In the mode auto, the reviewer has to answer each warning; build that here (ADR-0039).

2026-12-25, from 21.16 [Acceptance traceability]: gate-results version 4 has the criteria with their tests, and review-findings version 2 the judgement of the reviewer. The delivery already reads that judgement if a reviewer looked at the same tree. The pull request knows only the result of the gate criteria: add the judgement there when a reviewer joins the pipeline.
<!-- SECTION:NOTES:END -->
