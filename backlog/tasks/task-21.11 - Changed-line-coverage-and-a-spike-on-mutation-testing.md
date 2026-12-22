---
id: TASK-21.11
title: Changed-line coverage, and a spike on mutation testing
status: To Do
assignee: []
created_date: '2026-12-22T07:39:34Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.7
references:
  - plans/01-platform-plan-v3.md
  - docs/readiness/market-radar.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67110
workflow_history:
  - at: '2026-12-22T07:39:35Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A fix whose new lines no test executes is not tested, whatever the total coverage. Plan v3 wants coverage of changed lines and mutation testing on changed code where the cost allows. The tests of market-radar take about 7 minutes and run three times per try already, so the cost decides. The owner decided on 2026-12-22 that mutation testing is a spike in this phase.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A gate measures the coverage of changed lines for Python and Go, with a threshold per repository
- [ ] #2 Its extra time on market-radar is measured and recorded
- [ ] #3 The spike measures time and caught defects of mutation testing on changed code on the replay set, and an ADR recommends a gate or not
<!-- AC:END -->
