---
id: TASK-35.3
title: 'Documentation: guide for administrators'
status: Done
assignee: []
created_date: '2026-12-23T20:49:08Z'
updated_date: '2026-12-23T21:18:36Z'
field_updated_at:
  status: '2026-12-23T21:18:36.494Z'
  content: '2026-12-23T21:18:36.495Z'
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
  - at: '2026-12-23T21:18:36Z'
    from: To Do
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The knowledge is spread over 13 runbooks and package READMEs, without an order. These alerts have no instructions: BackupOld, CertificateEnds, ClockWrong, DiskFillsUp, Heartbeat, MemoryLow, MetricsOld, SandboxServerOpen, ServerDown and UnitFailed. The runbooks also call the person who runs the servers operator, which is a role in tada with other rights.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/admin has pages for access, connecting a repository, the routine work, and all alerts
- [x] #2 A unit test fails when an alert of the pilot has no section in docs/admin/alerts.md
- [x] #3 The runbooks say server administrator for the person who runs the servers, and their commands are unchanged
- [x] #4 What was not tried on the pilot says so
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
docs/admin has pages for access, connecting a repository, the routine work and all 18 alerts. A test finds an alert without a section, and a mail that names a missing place. The mails of the pilot name the section after the next deployment. Not tried on the servers: the first commands in alerts.md and the order in repositories.md, and both say so. There is no command to register a repository or to set its data level, so the page shows the SQL, tried in the local stack only.
<!-- SECTION:FINAL_SUMMARY:END -->
