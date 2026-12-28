---
id: TASK-55
title: 'Test on kind less often: Compose stays the main stack'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-28T08:18:41Z'
updated_date: '2026-12-28T08:19:17Z'
field_updated_at:
  content: '2026-12-28T08:19:17.962Z'
labels: []
dependencies: []
priority: medium
type: chore
ordinal: 146000
workflow_history:
  - at: '2026-12-28T08:18:42Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pilot runs on Docker Compose. Kubernetes is the final deployment target, but it does not have to work all the time (decision of the owner, 2026-12-28). The charts, the cluster scripts and the Kubernetes sandboxes stay. kind-e2e is required today for changes that are not about Kubernetes, such as the start-up code of api, and repeats on kind what Compose already shows. Accepted: a fault that shows only in the cluster can reach main and is found at the end of an epic.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A change of the start-up code of a service recommends kind-e2e and does not require it
- [ ] #2 A change of the charts, the cluster scripts, the Kubernetes sandboxes or a pinned security boundary still requires kind-e2e
- [ ] #3 TestReleasedWork runs on Compose and is skipped on kind, and the rest of kind-e2e passes
- [ ] #4 The end-to-end workflow on GitHub does not run kind, and says how to switch it on again
- [ ] #5 The documentation says when kind-e2e runs and that a green main does not prove that the cluster works
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. dev/affected/rules.go: move what is not about Kubernetes from paths to broad. 2. Skip TestReleasedWork on kind. 3. Switch off the job e2e-kind in e2e.yml. 4. docs/checks.md, dev-parity.md, dev-setup.md and a note in ADR-0013. 5. make check, and one local kind-e2e.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
TASK-53 [Suites on GitHub], draft pull request mstarch-dk/tada#184, rewrites the same workflow. In the conflict, kind stays switched off.
<!-- SECTION:NOTES:END -->
