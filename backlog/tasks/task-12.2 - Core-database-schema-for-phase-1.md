---
id: TASK-12.2
title: Core database schema for phase 1
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T07:59:00Z'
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. One migration, 00003_core_schema.sql: people, role_bindings, repositories, work_items, runs, steps, run_manifests, model_calls, recorded_activities, artifacts, gate_results, approvals, promotions, outcome_metrics, events. Text with CHECK instead of enum types, uuidv7 keys, micro-euros for cost.
2. The database itself refuses the dangerous cases: a promotion of a tree that was not approved, a data level without name, date and reason, large JSON.
3. dev/schema: start a throwaway Postgres (the image of compose), migrate it, generate docs/architecture/schema.md from its catalogue. Part of make generate and generate-check.
4. make migrations-test: up, down and up again on an empty and on a filled database, and tests of the constraints, on the same throwaway Postgres.
5. Update the work item states in pipeline.md, the index of the diagrams, db/migrations/README.md and the README.
6. make test generate-check lint helm-lint diagrams-check, then dev-e2e and kind-e2e if the shared stack is free.
<!-- SECTION:PLAN:END -->
