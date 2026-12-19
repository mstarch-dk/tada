---
id: TASK-1.28
title: Phase 0 exit review
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-19T20:42:00Z'
labels:
  - phase-0
  - review
milestone: m-0
dependencies:
  - TASK-1.2
  - TASK-1.3
  - TASK-1.4
  - TASK-1.5
  - TASK-1.6
  - TASK-1.7
  - TASK-1.8
  - TASK-1.9
  - TASK-1.10
  - TASK-1.11
  - TASK-1.12
  - TASK-1.13
  - TASK-1.14
  - TASK-1.15
  - TASK-1.16
  - TASK-1.17
  - TASK-1.18
  - TASK-1.19
  - TASK-1.20
  - TASK-1.21
  - TASK-1.22
  - TASK-1.23
  - TASK-1.24
  - TASK-1.25
  - TASK-1.26
  - TASK-1.27
  - TASK-1.29
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: task
ordinal: 29000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 0 exists to remove unknowns before platform code is written. The exit review checks that it did, and that decisions which changed the plan are reflected in it before phase 1 starts building on them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every child task is Done and each task acceptance criteria are checked
- [ ] #2 All ADRs listed in plan v3 section 16 phase 0 are Accepted
- [ ] #3 The hello-path test is green in CI on a clean runner for compose and kind
- [ ] #4 Threat model open items are triaged into tasks or explicitly accepted
- [ ] #5 Plan v3 is updated (or a v3.1 note added) for every decision that changed it
- [ ] #6 Draft task outlines for phase 0.5 and phase 1 exist in the backlog
- [ ] #7 The owner records a go or no-go decision for phase 1
- [ ] #8 The diagrams in docs/architecture match the accepted ADRs, and what they mark as built or planned is correct
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-19: phase 1 is outlined for criterion 6: milestone m-1 with the epic TASK-12, its 19 subtasks, and TASK-2, 3, 4, 9, 10 and 11. The owner has not reviewed the outlines yet. TASK-5 is not in the milestone, because the threat model needs it before staging; decide in this review whether the pilot needs it.
<!-- SECTION:NOTES:END -->
