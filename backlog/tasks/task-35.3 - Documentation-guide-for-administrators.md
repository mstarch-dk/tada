---
id: TASK-35.3
title: 'Documentation: guide for administrators'
status: To Do
assignee: []
created_date: '2026-12-23T20:49:08Z'
labels:
  - documentation
dependencies:
  - TASK-35.1
parent_task_id: TASK-35
priority: medium
type: docs
ordinal: 115000
workflow_history:
  - at: '2026-12-23T20:49:08Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The knowledge is spread over 13 runbooks and package READMEs, without an order. These alerts have no instructions: BackupOld, CertificateEnds, ClockWrong, DiskFillsUp, Heartbeat, MemoryLow, MetricsOld, SandboxServerOpen, ServerDown and UnitFailed. The runbooks also call the person who runs the servers operator, which is a role in tada with other rights.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/admin has pages for access, connecting a repository, the routine work, and all alerts
- [ ] #2 A unit test fails when an alert of the pilot has no section in docs/admin/alerts.md
- [ ] #3 The runbooks say server administrator for the person who runs the servers, and their commands are unchanged
- [ ] #4 What was not tried on the pilot says so
<!-- AC:END -->
