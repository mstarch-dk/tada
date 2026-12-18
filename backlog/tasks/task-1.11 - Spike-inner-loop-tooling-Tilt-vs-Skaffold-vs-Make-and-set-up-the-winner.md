---
id: TASK-1.11
title: 'Spike: inner-loop tooling (Tilt vs Skaffold vs Make) and set up the winner'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - env
  - tooling
milestone: m-0
dependencies:
  - TASK-1.2
  - TASK-1.7
  - TASK-1.10
parent_task_id: TASK-1
priority: medium
type: spike
ordinal: 12000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Edit-to-running time decides how pleasant the inner loop is for months. The plan leaves Tilt, Skaffold or plain Make open; a short measured comparison beats a guess.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Time-box of one day is respected; time spent is noted in the task
- [ ] #2 The three options are compared on: edit-to-running time for a trivial Go service in kind, resource use, WSL2 behaviour and setup complexity, with measurements in the ADR
- [ ] #3 Decision is recorded as an accepted ADR
- [ ] #4 The chosen tool live-updates the sample service into kind in under 15 seconds after a code edit (measured)
- [ ] #5 Compose-side hot reload (air or equivalent) is configured for the same sample service
<!-- AC:END -->
