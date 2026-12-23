---
id: TASK-21.12
title: Dependency and licence gate
status: To Do
assignee: []
created_date: '2026-12-22T07:39:35Z'
updated_date: '2026-12-23T20:38:53Z'
field_updated_at:
  content: '2026-12-23T20:38:53.613Z'
labels:
  - phase-2
  - gates
  - security
milestone: m-2
dependencies:
  - TASK-21.7
references:
  - >-
    docs/adr/0021-one-package-mirror-that-fetches-on-demand-from-fixed-registries.md
  - docs/supply-chain.md
parent_task_id: TASK-21
priority: medium
type: feature
ordinal: 67120
workflow_history:
  - at: '2026-12-22T07:39:36Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A run may add dependencies, and ADR-0021 approves them only at promotion until a dependency gate exists (open item O2 of the threat model). The tools are there: make scan runs govulncheck and grype (TASK-12.19). Licences of new dependencies are not checked at all.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The gate lists every new or changed dependency of a diff, for Go, npm and Python
- [ ] #2 A new dependency with a known vulnerability or a licence outside the allowlist fails the gate, shown with seeded examples
- [ ] #3 The approver sees the list of new dependencies
- [ ] #4 ADR-0021 and the threat model no longer name the missing gate
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the owner decided that this gate is required before the mode auto, because there the checks decide about a new package (ADR-0040). So 30.2 depends on it, and 21.23 no longer does.
<!-- SECTION:NOTES:END -->
