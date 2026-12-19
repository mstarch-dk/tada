---
id: TASK-12.4
title: 'model-gateway: fake, record and replay'
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
labels:
  - phase-1
  - gateway
  - testing
milestone: m-1
dependencies:
  - TASK-12.3
references:
  - plans/01-platform-plan-v3.md
  - >-
    docs/adr/0004-model-providers-api-keys-only-and-a-data-level-per-repository.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 45000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Tests with real models are slow, cost money and give another answer each time. The inner loop must work without spending anything (principle 11 of the plan). Recorded runs are also what later evaluations are built from.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The whole flow runs without network and without a provider key in the mode fake
- [ ] #2 A recorded run replays with the same answers, and a request that was not recorded fails clearly
- [ ] #3 Recorded data is redacted before it is stored, shown with a canary secret
- [ ] #4 A repository with the data level none works in fake and replay and in nothing else
<!-- AC:END -->
