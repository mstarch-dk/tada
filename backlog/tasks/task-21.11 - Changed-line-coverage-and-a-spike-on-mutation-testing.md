---
id: TASK-21.11
title: Changed-line coverage, and a spike on mutation testing
status: To Do
assignee: []
created_date: '2026-12-22T07:39:34Z'
updated_date: '2026-12-23T20:38:54Z'
field_updated_at:
  content: '2026-12-23T20:38:54.269Z'
labels:
  - phase-2
  - gates
dependencies:
  - TASK-21.7
references:
  - plans/01-platform-plan-v3.md
  - docs/readiness/market-radar.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: low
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: left phase 2 by decision of the owner. Until it exists, the pull request says for added tests and refactorings that the coverage was not checked (ADR-0039). The replay set is still a way to measure the spike.
<!-- SECTION:NOTES:END -->
