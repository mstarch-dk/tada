---
id: TASK-1.20
title: 'ADR: MCP gateway choice'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - adr
  - mcp
milestone: m-0
dependencies:
  - TASK-1.19
  - TASK-1.2
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 21000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Records which gateway tada adopts behind its own policy layer, and what that layer must add.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The decision cites the test-matrix results and lists the gaps the policy layer must close
- [ ] #2 Consequences cover egress rules, run-scoped token issuance and audit-log mapping to tool_calls
- [ ] #3 Status is Accepted with the owner as decider
<!-- AC:END -->
