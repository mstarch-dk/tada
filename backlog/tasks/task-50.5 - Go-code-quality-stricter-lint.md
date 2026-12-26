---
id: TASK-50.5
title: 'Go code quality: stricter lint'
status: To Do
assignee: []
created_date: '2026-12-26T17:52:40Z'
labels:
  - go
dependencies:
  - TASK-50.4
parent_task_id: TASK-50
priority: low
type: chore
ordinal: 141000
workflow_history:
  - at: '2026-12-26T17:52:41Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Only the default linters run. 59 nolint comments name gosec, which is not enabled.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 errorlint, nilerr, unparam, sqlclosecheck, rowserrcheck, modernize, noctx, gosec and gocognit run in make lint, without noisy rules
- [ ] #2 make lint passes
<!-- AC:END -->
