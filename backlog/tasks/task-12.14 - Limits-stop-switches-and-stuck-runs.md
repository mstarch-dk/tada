---
id: TASK-12.14
title: Limits, stop switches and stuck runs
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T16:23:00Z'
labels:
  - phase-1
  - operations
  - security
milestone: m-1
dependencies:
  - TASK-12.3
  - TASK-12.10
references:
  - docs/threat-model.md
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 55000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent that loops spends money until something stops it. In the baseline, one run reached its cost limit after 27 minutes, and others ended with cut-off answers. A stop switch that was never tried is no control (threat T29).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A run ends at its limit for cost, time or steps, and work that is already done stays available
- [ ] #2 There is a limit per day and for runs at the same time, and further runs wait
- [ ] #3 Stopping one run, one repository or everything takes effect within 30 seconds, also when the API is down
- [ ] #4 Several failures in a row, or an unusual cost, pause the repository and tell the owner
- [ ] #5 A run without progress is found and ended
- [ ] #6 The limits are set from the costs measured in the baseline
<!-- AC:END -->
