---
id: TASK-21.12
title: Dependency and licence gate
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:35Z'
updated_date: '2026-12-24T07:35:28Z'
field_updated_at:
  content: '2026-12-24T07:35:28.172Z'
  status: '2026-12-24T07:35:28.172Z'
  assignee: '2026-12-24T07:35:28.172Z'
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
  - at: '2026-12-24T07:35:28Z'
    from: To Do
    status: In Progress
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Read the dependencies of both commits from go.mod, npm, pnpm and Python lock files, without a sandbox
2. Ask deps.dev through the package mirror for licence, advisories and age
3. A gate "dependencies" with a rule in CEL, and an allowlist in definitions/licences that the owner decides
4. The list in the evidence of a change, on the page and in the command line
5. ADR, ADR-0021, threat model, diagrams, supply chain
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: the owner decided that this gate is required before the mode auto, because there the checks decide about a new package (ADR-0040). So 30.2 depends on it, and 21.23 no longer does.
<!-- SECTION:NOTES:END -->
