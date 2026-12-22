---
id: TASK-21.14
title: 'Intake: definition of ready, triage and cost estimate'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:36Z'
labels:
  - phase-2
  - intake
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-21.6
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0006-supported-and-refused-task-types-for-the-mvp.md
  - docs/threat-model.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67140
workflow_history:
  - at: '2026-12-22T07:39:37Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Today a maintainer writes a work item that is ready at once and picks the type by hand. Plan v3 section 3.1 wants an intake: a check that the item is ready, duplicates, triage into run, split, decline or human-only, acceptance criteria proposed by an agent and confirmed by a person, and a cost estimate against the budget for the type. The requirements-analyst is the most exposed role of the lethal trifecta: it returns questions as an artifact and cannot post.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A new work item starts as draft, and a fixed check of the definition of ready names what is missing
- [ ] #2 Refused types of ADR-0006 are declined by rules with their fixed message
- [ ] #3 The requirements-analyst proposes type, split, acceptance criteria and questions as an artifact, and has no way to post
- [ ] #4 Likely duplicates among open and recent items are shown
- [ ] #5 A cost estimate by type is compared with the budget, and an item above it is held
- [ ] #6 Only a person confirming the criteria makes the item ready, shown on compose with the fake model
<!-- AC:END -->
