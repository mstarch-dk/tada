---
id: TASK-1.2
title: Create ADR scaffold, template and index
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - adr
  - docs
milestone: m-0
dependencies:
  - TASK-1.1
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: docs
ordinal: 3000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 0 produces about ten decisions that later phases depend on. They must be recorded in one consistent, discoverable format, or they will live only in chat history.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/adr/0000-template.md has sections: status, date, deciders, context, decision, consequences, alternatives considered, revisit trigger
- [ ] #2 docs/adr/README.md is an index with the status values Proposed, Accepted, Superseded and Rejected
- [ ] #3 make adr NEW="title" creates the next numbered ADR file from the template
- [ ] #4 README states the rule: an accepted ADR that changes the plan must be reflected in a new plan version or a dated note in the plan
<!-- AC:END -->
