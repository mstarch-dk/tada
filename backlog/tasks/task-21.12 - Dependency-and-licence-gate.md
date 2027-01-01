---
id: TASK-21.12
title: Dependency and licence gate
status: Done
assignee:
  - '@claude'
created_date: '2026-12-22T07:39:35Z'
updated_date: '2027-01-01T20:20:22Z'
field_updated_at:
  status: '2027-01-01T20:20:22.041Z'
  assignee: '2026-12-24T07:35:28.172Z'
  content: '2027-01-01T20:20:22.041Z'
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
  - at: '2026-12-24T08:54:52Z'
    checked: {ac: [1, 2, 3, 4]}
  - at: '2027-01-01T20:20:22Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A run may add dependencies, and ADR-0021 approves them only at promotion until a dependency gate exists (open item O2 of the threat model). The tools are there: make scan runs govulncheck and grype (TASK-12.19). Licences of new dependencies are not checked at all.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The gate lists every new or changed dependency of a diff, for Go, npm and Python
- [x] #2 A new dependency with a known vulnerability or a licence outside the allowlist fails the gate, shown with seeded examples
- [x] #3 The approver sees the list of new dependencies
- [x] #4 ADR-0021 and the threat model no longer name the missing gate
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

2026-12-24: built (ADR-0044), pull request 120. make check was stopped at the owner's request on feec1f7: ten required suites passed, pilot-test was interrupted and environment-test did not run. Both are still to do.

2027-01-01: the two suites that were still to do have passed on a commit with this gate: pilot-test and environment-test on 66db1da6 (2026-12-24), and again on adb0d85c and 198845f3 (2027-01-01).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The gate dependencies lists each new or changed package of a diff for Go, npm and Python, and fails for a known vulnerability or a licence outside the list (ADR-0044). The approver sees the packages. Pull request 120.
<!-- SECTION:FINAL_SUMMARY:END -->

## Questions & answers

<!-- SECTION:QUESTIONS:BEGIN -->
### Q1

Asked 2026-12-24T08:54:51Z by @claude

> Which licences may a new package have?

Answered 2026-12-24T08:54:52Z by @claude

> The owner on 2026-12-24: permissive licences plus MPL-2.0. Not LGPL, GPL or AGPL.
<!-- SECTION:QUESTIONS:END -->
