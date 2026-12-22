---
id: TASK-21.25
title: 'Phase 2 decision: tada against one second-model review'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:44Z'
updated_date: '2026-12-22T21:08:20Z'
field_updated_at:
  content: '2026-12-22T21:08:20.468Z'
labels:
  - phase-2
  - eval
  - spend
milestone: m-2
dependencies:
  - TASK-21.2
  - TASK-21.23
  - TASK-21.24
  - TASK-12.18
references:
  - docs/research/success-criteria.md
parent_task_id: TASK-21
priority: high
type: task
ordinal: 67250
workflow_history:
  - at: '2026-12-22T07:39:44Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The second decision of the success criteria: is tada better than something simpler? tada runs on the replay set as 21.2 [Simpler competitor] did, and new real tasks on market-radar check that the limits 3 to 7 still hold. Runs cost money: ask the owner before the first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The bug-fix pipeline v2 ran on the replay set with k = 3, and its result is compared with that of 21.2 [Simpler competitor]
- [ ] #2 It is recorded whether criterion 1 is met: at least 4 of 5 wrong patches and at most 2 of 8 right ones stopped
- [ ] #3 New tasks chosen by the owner ran on market-radar, with result, cost, time of the owner and class of failure
- [ ] #4 The report names the number of tasks behind each figure
- [ ] #5 New faults that tests missed are added to the private replay set
- [ ] #6 The owner has recorded the decision to go on, change course or stop, with the reason
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: 21.23 is now the general pipeline of ADR-0039, so that is what this measures.
<!-- SECTION:NOTES:END -->
