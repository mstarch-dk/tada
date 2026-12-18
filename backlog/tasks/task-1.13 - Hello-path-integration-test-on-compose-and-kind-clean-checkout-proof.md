---
id: TASK-1.13
title: Hello-path integration test on compose and kind (clean-checkout proof)
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - env
  - testing
  - ci
milestone: m-0
dependencies:
  - TASK-1.3
  - TASK-1.4
  - TASK-1.8
  - TASK-1.12
references:
  - plans/01-platform-plan-v3.md
parent_task_id: TASK-1
priority: high
type: feature
ordinal: 14000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The inner-loop environment is only real if one thin end-to-end path runs on it from a clean checkout. A trivial API plus Temporal worker that touches every backing service proves the wiring, becomes the skeleton phase 1 builds on, and is the CI proof for the clean-checkout requirement.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 cmd/api accepts a request that starts a Temporal workflow; cmd/orchestrator-worker runs an activity that writes a Postgres row, writes an object to MinIO and creates a branch in the staging Forgejo
- [ ] #2 A test asserts all three side effects, run against compose (make dev-e2e) and against kind
- [ ] #3 A CI job runs both from a clean runner with no manual steps and passes
- [ ] #4 A Temporal replay test for the workflow is in CI
- [ ] #5 End-to-end run time is recorded for both tiers
<!-- AC:END -->
