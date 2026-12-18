---
id: TASK-1.23
title: 'ADR: supported and refused task types for the MVP'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - adr
  - scope
milestone: m-0
dependencies:
  - TASK-1.2
parent_task_id: TASK-1
priority: medium
type: docs
ordinal: 24000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Some work (database migrations, infrastructure apply, multi-repo changes, UI needing visual checks, security-sensitive code) needs gates that do not exist at MVP. Explicit refusal beats silent poor results.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A table lists supported types (bug fix, small feature, test addition, behaviour-preserving refactor, dependency upgrade) and refused types, with a reason for each refusal
- [ ] #2 Refusal message text for the requester is drafted for each refused type
- [ ] #3 Criteria for adding a type later are defined (required gates, eval coverage)
- [ ] #4 Status is Accepted with the owner as decider
<!-- AC:END -->
