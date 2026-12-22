---
id: TASK-21.7
title: Gates as definitions, with CEL policy and evidence
status: To Do
assignee: []
created_date: '2026-12-22T07:39:32Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - docs/adr/0023-seven-gates-in-phase-1-and-three-tries-for-the-agent.md
  - internal/gates/README.md
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 67070
workflow_history:
  - at: '2026-12-22T07:39:33Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The seven gates of ADR-0023 are code. Phase 2 adds at least five more, and plan v3 section 6.1 wants gates as definitions whose pass rule is CEL over typed results, with stored evidence. This task moves the existing gates without changing what they decide, so that the new gates (21.8 [Test integrity], 21.11 [Coverage], 21.12 [Dependencies], 21.16 [Traceability]) plug in. Plan v3 also wants a flaky test to be a distinct outcome from a real failure, with a quarantine list per repository; today a known failure of main may fail again, but nothing names a test as flaky.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The seven gates of ADR-0023 are gate definitions, and their pass rules are CEL expressions over typed results
- [ ] #2 Each result keeps its evidence, the tree hash and what was not checked, as today
- [ ] #3 On the fixture scenarios the gates decide exactly as before, shown by make gates-test or its successor
- [ ] #4 A quarantine list per repository makes a failure of a listed test a distinct outcome, shown to the approver, and only a person changes the list
<!-- AC:END -->
