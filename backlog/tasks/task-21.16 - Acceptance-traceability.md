---
id: TASK-21.16
title: Acceptance traceability
status: To Do
assignee: []
created_date: '2026-12-22T07:39:37Z'
labels:
  - phase-2
  - gates
  - intake
milestone: m-2
dependencies:
  - TASK-21.7
  - TASK-21.14
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-21
priority: medium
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
- [ ] #2 The gate blocks while a confirmed criterion has no test and no confirmation
- [ ] #3 The approver sees each criterion with its check and result
<!-- AC:END -->
