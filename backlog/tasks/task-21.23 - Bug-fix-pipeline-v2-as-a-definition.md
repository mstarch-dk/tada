---
id: TASK-21.23
title: Bug-fix pipeline v2 as a definition
status: To Do
assignee: []
created_date: '2026-12-22T07:39:42Z'
labels:
  - phase-2
  - definitions
  - gates
milestone: m-2
dependencies:
  - TASK-21.5
  - TASK-21.8
  - TASK-21.9
  - TASK-21.10
  - TASK-21.11
  - TASK-21.12
  - TASK-21.13
  - TASK-21.16
references:
  - plans/01-platform-plan-v3.md
  - docs/architecture/pipeline.md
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
The parts of phase 2 are measured one by one. This task puts them together in the bug-fix pipeline of plan v3: reproduce and freeze the test, fix in a loop, the full gates, the reviewer, approval and promotion, as one definition that replaces the fixed flow. It is what 21.25 [Phase 2 decision] measures.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The bug-fix pipeline is one definition: reproducer, fix loop, the full gate set, reviewer, approval and promotion
- [ ] #2 The fixed flow in internal/bugfix is gone or only replays old histories
- [ ] #3 The scenarios of plan v3 section 17 that apply are green with the fake model on compose and on kind
- [ ] #4 The cost of a run with all steps is estimated from replays and compared with criterion 7
- [ ] #5 docs/architecture/pipeline.md shows the new flow
<!-- AC:END -->
