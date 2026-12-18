---
id: TASK-1.17
title: Study Optio (spike)
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - research
  - runtime
milestone: m-0
dependencies:
  - TASK-1.6
references:
  - plans/02-landscape-review.md
parent_task_id: TASK-1
priority: medium
type: spike
ordinal: 18000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Optio is the closest open-source analogue (Kubernetes-native, issue to merged PR, PR follow-up loop, multiple agent CLIs). It is small enough to read fully and may supply patterns or components for the PR follow-up and pod lifecycle designs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Time-box of one day is respected
- [ ] #2 Optio is run locally or in kind against a fixture repo; the outcome is recorded
- [ ] #3 docs/research/optio.md covers architecture, pod and worktree model, PR watch loop, agent adapters, licence, maintenance activity and bus factor, and what is reusable versus what to reimplement
- [ ] #4 The same fit table used for OpenHands is completed
<!-- AC:END -->
