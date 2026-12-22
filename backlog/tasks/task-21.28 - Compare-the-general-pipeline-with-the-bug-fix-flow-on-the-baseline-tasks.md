---
id: TASK-21.28
title: Compare the general pipeline with the bug-fix flow on the baseline tasks
status: To Do
assignee: []
created_date: '2026-12-22T21:07:54Z'
labels:
  - evals
milestone: m-2
dependencies:
  - TASK-21.23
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
More freedom can suit one model and confuse another. ADR-0039 keeps the bug-fix flow until the general pipeline is at least about as good. Runs cost money: ask the owner before the first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Both ran on the ten bug-fix tasks of the baseline with the same model: usable patches, wrong results, cost and time
- [ ] #2 The general pipeline ran on the six other tasks, with result per type
- [ ] #3 The owner decided whether the bug-fix flow goes, with the reason in ADR-0039
- [ ] #4 It is said how many tasks are behind each figure
<!-- AC:END -->
