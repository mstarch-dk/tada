---
id: TASK-12
title: 'Phase 1: Walking skeleton and first real pull request (epic)'
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
labels:
  - phase-1
  - epic
milestone: m-1
dependencies: []
references:
  - plans/01-platform-plan-v3.md
  - docs/threat-model.md
priority: high
type: feature
ordinal: 41000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tada has a tested local environment and its decisions, but no code that does its job. Phase 1 builds the shortest path from a work item to a merged pull request, so that the plan is tested on a real repository before more is built on it. Only bug fixes, with a fixed flow in code; definitions in YAML, the full gates, the independent reviewer and the UI are phase 2. TASK-2, TASK-3, TASK-4, TASK-9, TASK-10 and TASK-11 belong to this phase as well. Work starts after the owner's go in TASK-1.28.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All tasks of milestone m-1 are Done
- [ ] #2 A bug fix made by tada is merged in market-radar, approved by a person
- [ ] #3 The same flow is green with the fake model on compose and on kind
- [ ] #4 The owner has recorded the decision to go on, change course or stop
<!-- AC:END -->
