---
id: TASK-21.35
title: A real model in the general pipeline, for repositories that the owner names
status: To Do
assignee: []
created_date: '2026-12-28T16:58:02Z'
labels: []
dependencies:
  - TASK-21.24
references:
  - docs/admin/security-review.md
  - internal/bugfix/bugfix.go
parent_task_id: TASK-21
priority: high
type: feature
ordinal: 153000
workflow_history:
  - at: '2026-12-28T16:58:04Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pipeline work refuses a real model everywhere (Settings.check). The canary test on the pilot (criterion 4 of TASK-21.24) needs one on tada-rehearsal, because the pilot has no made-up model. The owner agreed to this task on 2026-12-28. That is no yes to real runs: each repository needs its own, and market-radar stays refused until the owner names it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Without a decision, every repository refuses a real model in the pipeline work, by hand and when tada begins by itself
- [ ] #2 Only an administrator can allow it for a repository, with a reason, and take it back; no agent and no assistant can
- [ ] #3 The refusal says what is missing, and the audit log has each decision
- [ ] #4 The data level, the budgets and the rule of two model families count as before
- [ ] #5 The steps in docs/admin/security-review.md name the command
<!-- AC:END -->
