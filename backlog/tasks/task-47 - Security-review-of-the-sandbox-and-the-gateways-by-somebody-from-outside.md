---
id: TASK-47
title: Security review of the sandbox and the gateways by somebody from outside
status: To Do
assignee: []
created_date: '2026-12-26T11:02:31Z'
labels:
  - security
  - phase-6
dependencies: []
references:
  - docs/threat-model.md
priority: low
type: task
ordinal: 134000
workflow_history:
  - at: '2026-12-26T11:02:31Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Threats T06 and T09, and the accepted risk that a new flaw in gVisor lets code escape. Tests show that the barriers are switched on, not that a specialist cannot get past them. Plan and threat model put this review into phase 6. This task keeps it from being forgotten.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has chosen who reviews, what is in scope and what it may cost
- [ ] #2 Each finding has a task or a recorded decision of the owner
- [ ] #3 The accepted risks of docs/threat-model.md were looked at again with the result
<!-- AC:END -->
