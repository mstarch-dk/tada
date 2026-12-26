---
id: TASK-50.2
title: 'Go code quality: one place for redaction, text cleaning and database values'
status: To Do
assignee: []
created_date: '2026-12-26T17:52:36Z'
labels:
  - go
dependencies:
  - TASK-50.1
parent_task_id: TASK-50
priority: medium
type: chore
ordinal: 138000
workflow_history:
  - at: '2026-12-26T17:52:37Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Small helpers exist up to 13 times, and the copies that clean or shorten a text have different rules. Packages import modelgateway only to redact secrets.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 backlog, gates, promotion and mcpgateway do not import modelgateway for redaction
- [ ] #2 pgUUID, the cleaning of a text for Postgres and the answer to an internal error exist once each
- [ ] #3 Variants of shorten that differ on purpose stay, and say why
<!-- AC:END -->
