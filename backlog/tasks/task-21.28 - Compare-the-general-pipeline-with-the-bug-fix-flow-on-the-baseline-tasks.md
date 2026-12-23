---
id: TASK-21.28
title: Compare the general pipeline with the bug-fix flow on the baseline tasks
status: To Do
assignee: []
created_date: '2026-12-22T21:07:54Z'
updated_date: '2026-12-23T20:45:05Z'
field_updated_at:
  labels: '2026-12-23T20:38:50.273Z'
  content: '2026-12-23T20:45:05.607Z'
labels:
  - phase-2
  - evals
  - spend
milestone: m-2
dependencies:
  - TASK-21.23
  - TASK-21.25
  - TASK-12.17
references:
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
  - docs/research/baseline.md
parent_task_id: TASK-21
priority: medium
type: spike
ordinal: 92000
workflow_history:
  - at: '2026-12-22T21:07:55Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
More freedom can suit one model and confuse another. ADR-0039 keeps the bug-fix flow until the general pipeline is at least about as good. The same runs are the first fair comparison of models, because each gets the same items, and the first use of the reviewer with a real model. Runs cost money: ask the owner before the first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Both flows ran on the ten bug-fix tasks of the baseline with the same model: usable patches, wrong results, cost and time, against the threshold of ADR-0039
- [ ] #2 The general pipeline ran on the six other tasks, with result per type
- [ ] #3 The owner chose which further models run on the same items, and 21.25 shows all results by model
- [ ] #4 The findings of the reviewer are recorded with their cost, and which of them a person agreed with
- [ ] #5 The owner decided whether the bug-fix flow goes, with the reason in ADR-0039
- [ ] #6 It is said how many tasks are behind each figure
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: also the first comparison of models (see 21.25), and it takes over the real use of the reviewer from 21.10.

2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. The security review 12.17 stays a condition for real runs, and is now named here directly.
<!-- SECTION:NOTES:END -->
