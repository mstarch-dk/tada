---
id: TASK-1.27
title: Select pilot repo (feeds phase 0.5 baseline)
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - decision
  - pilot
milestone: m-0
dependencies:
  - TASK-1.21
  - TASK-1.23
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: task
ordinal: 28000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Phase 0.5 runs the pilot repo real backlog through an off-the-shelf agent to create the baseline tada must beat, and it needs no tada code. It is blocked only by choosing a repo, which requires the owner and should happen early.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 At least 3 candidate repos are scored on: tests runnable headlessly, CI present, languages, service dependencies, volume of recent issues (at least 20 closed bugs or small features usable as an eval task set), size and sensitivity (may code go to providers per the provider ADR)
- [ ] #2 One repo is chosen and the owner confirms
- [ ] #3 A readiness pre-check is recorded for it: builds, tests green, test duration, flaky rate, AGENTS.md present or drafted
- [ ] #4 The decision is recorded as an ADR and phase 0.5 can start
<!-- AC:END -->
