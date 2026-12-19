---
id: TASK-12.2
title: Core database schema for phase 1
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
labels:
  - phase-1
  - data
milestone: m-1
dependencies: []
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0018-tada-ends-at-the-merged-product-pull-request.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 43000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Every other part stores something: work items, runs, model calls, gate results, promotions. If each part adds its own tables, the links between them will not fit, and the manifest that makes a run explainable is missing from the first runs on. Plan v3, section 2, lists far more than phase 1 needs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Tables exist for repositories with their data level, work items, runs and steps, model calls, run manifests, recorded activities, artifacts, gate results, approvals, promotions, outcome metrics, role bindings and events, and for nothing that phase 1 does not use
- [ ] #2 Migrations run up and down on an empty and on a filled database
- [ ] #3 A gate result and an approval belong to a tree hash
- [ ] #4 Large contents are references to object storage, not columns
- [ ] #5 The schema diagram is generated from the migrations and checked by make generate-check
<!-- AC:END -->
