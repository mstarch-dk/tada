---
id: TASK-21.16
title: Acceptance traceability
status: To Do
assignee: []
created_date: '2026-12-22T07:39:37Z'
updated_date: '2026-12-22T21:08:17Z'
field_updated_at:
  content: '2026-12-22T21:08:17.846Z'
labels:
  - phase-2
  - gates
  - intake
milestone: m-2
dependencies:
  - TASK-21.7
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67160
workflow_history:
  - at: '2026-12-22T07:39:38Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Confirmed acceptance criteria are worth nothing if nobody checks that each one is met. Plan v3 maps every criterion to a check, a test or an explicit confirmation by a person, and blocks the gate while one is not mapped.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A table acceptance_criteria keeps text, the check it maps to and who confirmed it
- [ ] #2 A criterion without a test waits for a person in manual, and is listed as not shown in auto and plan
- [ ] #3 The approver sees each criterion with its check and result
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22, ADR-0039: needed for features, so it no longer waits for 21.14 [Intake]; a person can write the criteria. In auto, a criterion without a test does not block but is noted on the pull request as not shown. In manual a person confirms it.
<!-- SECTION:NOTES:END -->
