---
id: TASK-21.13
title: Risk tiers
status: To Do
assignee: []
created_date: '2026-12-22T07:39:36Z'
labels:
  - phase-2
  - gates
milestone: m-2
dependencies:
  - TASK-21.3
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67130
workflow_history:
  - at: '2026-12-22T07:39:36Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Not every change needs the same attention. Plan v3 section 6.2 gives each change a tier from path and diff rules, which sets the required reviewers. Skipping a human review needs a track record and audit sampling, which come in phase 4, so in this phase the tier only informs and raises requirements.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each change gets a tier, docs/test-only, low, medium or high, from rules in a definition
- [ ] #2 The approver sees the tier and the rule that set it
- [ ] #3 A tier can require more reviewers, and no tier skips the approval of a person in this phase
<!-- AC:END -->
