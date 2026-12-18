---
id: TASK-1
title: 'Phase 0: Foundations & decisions (epic)'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-17T20:31:00Z'
updated_date: '2026-12-18T07:21:00Z'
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
- [ ] #1 All child tasks are Done
- [ ] #2 Every ADR listed in plan v3 section 16 phase 0 exists in docs/adr with status Accepted
- [ ] #3 make dev-up, make dev-seed and make kind-up succeed from a clean checkout in CI
- [ ] #4 docs/threat-model.md v1 has been reviewed and its open items are tracked as tasks
<!-- AC:END -->
