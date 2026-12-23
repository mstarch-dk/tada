---
id: TASK-21.2
title: 'The simpler competitor: one review by a second model on the replay set'
status: To Do
assignee: []
created_date: '2026-12-22T07:39:29Z'
updated_date: '2026-12-23T20:38:58Z'
field_updated_at:
  content: '2026-12-23T20:38:58.372Z'
labels:
  - phase-2
  - eval
  - spend
milestone: m-2
dependencies:
  - TASK-21.1
  - TASK-12.18
references:
  - docs/research/success-criteria.md
parent_task_id: TASK-21
priority: high
type: task
ordinal: 67020
workflow_history:
  - at: '2026-12-22T07:39:30Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The second decision of the success criteria compares tada with something simpler: the same agent followed by one review with a second model, without tada. If that finds as many faults, the gates are not worth their effort. This task measures the simpler side once, so that 21.25 [Phase 2 decision] has a fixed bar. It spends money on real models, so it runs after the go of TASK-12.18 and with the owner's yes.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The review uses one plain prompt, a model of another family than the one that wrote the patches, and nothing else of tada's gates
- [ ] #2 Each of the 17 cases is reviewed k = 3 times without internet and on the old version, and the majority counts
- [ ] #3 The calls are recorded, so that a rerun replays without cost
- [ ] #4 Stopped wrong patches, stopped right patches and the cost are in a research document, without details of hidden checks
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: archived by decision of the owner. The question whether one review by a second model is as good as tada no longer decides anything (see 21.25).
<!-- SECTION:NOTES:END -->
