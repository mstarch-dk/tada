---
id: TASK-1.18
title: 'ADR: adopt, wrap or build the agent runtime layer'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - adr
  - runtime
milestone: m-0
dependencies:
  - TASK-1.16
  - TASK-1.17
  - TASK-1.15
  - TASK-1.2
parent_task_id: TASK-1
priority: high
type: docs
ordinal: 19000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 1 scope depends on whether tada writes its own sandbox and executor layer, wraps OpenHands or Optio as an executor, or borrows patterns only. Deciding with evidence now avoids rebuilding a commodity part.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The ADR compares the options against explicit criteria (security model, control over credentials and egress, manifest and recording hooks, licence, maintenance risk, effort) using the two study documents
- [ ] #2 The decision states consequences for phase 1 scope and for the executor interface
- [ ] #3 A revisit trigger is stated
- [ ] #4 Status is Accepted with the owner as decider
<!-- AC:END -->
