---
id: TASK-56.4
title: 'Knowledge: measure whether notes and reasons help'
status: To Do
assignee: []
created_date: '2026-12-28T16:20:58Z'
labels:
  - evals
  - spend
dependencies:
  - TASK-56.1
  - TASK-56.3
  - TASK-21.28
references:
  - docs/research/agent-orchestration.md
  - docs/research/success-criteria.md
parent_task_id: TASK-56
priority: low
type: spike
ordinal: 151000
workflow_history:
  - at: '2026-12-28T16:21:00Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Others found that memory often does not help: in VibeMemBench, 11 of 12 combinations of model and memory system were no better than no memory. Notes also cost tokens in every run that reads them. So tada should know whether its own notes help before more is built on them.

The tasks of the baseline were mostly independent of each other, and a note cannot help there. The test needs pairs in which the second item builds on the first, or an item that was rejected once. There will be few of them, so only a large difference can be seen. Runs cost money: ask the owner before the first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The items, the measure and the rule for the decision are written down before the first run, and the owner has said yes to the cost
- [ ] #2 The same items ran with and without notes and reasons, with the same model and at least three times each
- [ ] #3 Accepted work, wrong results, model calls and cost are compared, with the number of items and how sure the result is
- [ ] #4 The owner has decided whether notes stay as they are, get shorter or go, and whether the task about rules begins
<!-- AC:END -->
