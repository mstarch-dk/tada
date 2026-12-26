---
id: TASK-43
title: >-
  The audit log has a copy outside the platform server, and promotion stops when
  it cannot be written
status: To Do
assignee: []
created_date: '2026-12-26T11:02:29Z'
labels:
  - security
dependencies: []
references:
  - docs/threat-model.md
priority: medium
type: feature
ordinal: 129000
workflow_history:
  - at: '2026-12-26T11:02:29Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threat T28. The write-once copy of the audit log is on the same server as the database, so whoever takes over that server, or loses it, can lose both. The nightly backup contains it, but a backup is not write-once. The threat model also names a test that does not exist yet: stop the log and try to promote. Outside the pilot nothing tells when the copying stops.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Entries also reach a write-once place that no credential on the platform server can delete from, and the runbook says how to compare it
- [ ] #2 A test shows that nothing is promoted while an entry cannot be written
- [ ] #3 Costs and the period for which the copy is kept are decided by the owner
<!-- AC:END -->
