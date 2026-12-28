---
id: TASK-21.35
title: A real model in the general pipeline, for repositories that the owner names
status: Done
assignee:
  - '@claude'
created_date: '2026-12-28T16:58:02Z'
updated_date: '2026-12-28T18:38:06Z'
field_updated_at:
  status: '2026-12-28T18:38:06.847Z'
  assignee: '2026-12-28T17:21:34.713Z'
  content: '2026-12-28T18:38:06.847Z'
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
  - at: '2026-12-28T17:21:34Z'
    from: To Do
    status: In Progress
  - at: '2026-12-28T17:52:44Z'
    checked: {ac: [1, 2, 3, 4, 5]}
  - at: '2026-12-28T18:38:06Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pipeline work refuses a real model everywhere (Settings.check). The canary test on the pilot (criterion 4 of TASK-21.24) needs one on tada-rehearsal, because the pilot has no made-up model. The owner agreed to this task on 2026-12-28. That is no yes to real runs: each repository needs its own, and market-radar stays refused until the owner names it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Without a decision, every repository refuses a real model in the pipeline work, by hand and when tada begins by itself
- [x] #2 Only an administrator can allow it for a repository, with a reason, and take it back; no agent and no assistant can
- [x] #3 The refusal says what is missing, and the audit log has each decision
- [x] #4 The data level, the budgets and the rule of two model families count as before
- [x] #5 The steps in docs/admin/security-review.md name the command
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Migration 00058: repositories.real_model_in_work with who, when and why. Only tada_api may change it.
2. tada repositories real-model <owner/name> allow|refuse <reason>: RPC SetRealModel, action ChangeRepositories (administrator, not for assistants), audit entry repository.real_model_changed.
3. Settings.check and Obstacle ask for the decision, by hand, at auto-start, and again when tada begins an item. Data level, budgets and families stay as they are.
4. Tests, docs, the steps in security-review.md. Propose the change of ADR-0039 to the owner.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: tada repositories real-model, migration 00059 (00058 belongs to TASK-21.19, which should merge first). make check passed at bf0153d6. Taking the decision back stops new runs only; queued and active ones go on. Open: the line 'Not built' of ADR-0039 becomes untrue, and its change waits for the yes of the owner. Nothing is allowed for any repository.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
tada repositories real-model <owner/name> allow|refuse <reason> decides for each repository whether a real model may work in the general pipeline. Without it, every start is refused: by hand, a released item, and the follow-up of a pull request. Merged as e537e8b0 (pull request 201), with tests for the decision, the refusals, the rights and the audit log. No repository is allowed yet, and the pilot does not have this version yet. The matching line of ADR-0039 is changed separately, from the coordinating session.
<!-- SECTION:FINAL_SUMMARY:END -->
