---
id: TASK-1
title: 'Phase 0: Foundations & decisions (epic)'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:31:00Z'
updated_date: '2026-12-19T21:32:00Z'
labels:
  - phase-0
  - epic
milestone: m-0
dependencies: []
references:
  - plans/01-platform-plan-v3.md
  - plans/03-adversarial-review.md
priority: high
type: feature
ordinal: 1000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Epic for phase 0 of plans/01-platform-plan-v3.md. Before any platform code is written, tada needs a reproducible local environment (so every later feature can be tested on a laptop), a first threat model (the platform holds keys and reads untrusted text), and decisions on the questions that would otherwise be answered by accident: adopt/wrap/build the runtime, MCP gateway, provider terms, scope, auth and protected paths. Phase 0.5 (baseline run on the pilot repo) can start as soon as the pilot repo is chosen and needs no tada code.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 All child tasks are Done
- [x] #2 Every ADR listed in plan v3 section 16 phase 0 exists in docs/adr with status Accepted
- [x] #3 make dev-up, make dev-seed and make kind-up succeed from a clean checkout in CI
- [x] #4 docs/threat-model.md v1 has been reviewed and its open items are tracked as tasks
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Criterion 3: the run https://github.com/mstarch-dk/tada/actions/runs/50541335463 starts and seeds both stacks from a clean checkout. The seed runs inside make dev-e2e and make kind-e2e.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Phase 0 is done: the ADRs are accepted, the threat model is signed off and tracked in tasks, and the local stack runs end to end on compose and kind. The exit review is TASK-1.28. Phase 1 is TASK-12, milestone m-1.
<!-- SECTION:FINAL_SUMMARY:END -->
