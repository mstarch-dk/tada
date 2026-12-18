---
id: TASK-1.21
title: 'ADR: provider terms, credentials and data handling'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - adr
  - compliance
milestone: m-0
dependencies:
  - TASK-1.2
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: docs
ordinal: 22000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The plan wraps vendor CLIs and sends source code to third-party model providers from automated, parallel runs. Whether that use is permitted under the terms, which credential types must be used, and what data may leave must be settled before real code is processed. This has external lead time, so it starts early.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The current commercial and API terms of Anthropic, OpenAI and Google are read from primary sources; relevant clauses on automated use, wrapped CLIs and gateways are cited with URL and date
- [ ] #2 Decision on credential type is recorded (API or enterprise credentials; consumer-subscription logins not used in sandboxes)
- [ ] #3 Per provider: data-retention options (including zero-retention availability) and EU-region endpoint availability are recorded
- [ ] #4 A per-repo flag policy for whether code may be sent to providers is defined
- [ ] #5 Anything that needs legal or account-manager confirmation is listed separately and marked unresolved until confirmed
- [ ] #6 Status is Accepted by the owner, or Proposed with the unresolved items tracked as tasks
<!-- AC:END -->
