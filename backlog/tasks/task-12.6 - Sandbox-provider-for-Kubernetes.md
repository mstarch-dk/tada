---
id: TASK-12.6
title: Sandbox provider for Kubernetes
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T15:16:00Z'
labels:
  - phase-1
  - sandbox
milestone: m-1
dependencies:
  - TASK-12.5
  - TASK-12.10
references:
  - plans/01-platform-plan-v3.md
  - docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md
parent_task_id: TASK-12
priority: medium
type: feature
ordinal: 47000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The pilot uses Docker, so this is not needed for the first pull request. It keeps the interface honest: with only one implementation, it would take on the habits of Docker, and the later move to a cluster would become expensive. Plan v3, section 15, wants at least two.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The same contract test passes for both providers
- [ ] #2 In kind, Cilium blocks the same destinations as the Docker provider does
- [ ] #3 A pod that is deleted during a run leads to a new attempt
- [ ] #4 docs/dev-parity.md says what kind does not prove about gVisor
- [ ] #5 The whole flow of TASK-12.10 [Fixed bug-fix flow] runs on kind with the fake model, from a work item to a change in staging whose gates passed
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.5: run sandboxtest.Run (internal/sandbox/sandboxtest) against the Kubernetes provider; it names nothing of Docker. Then set SANDBOX_NETWORK or an equal setting in dev/kind/e2e.sh, where TestSandboxNetwork is skipped now.

The user decided on 2026-12-20 to move the whole flow on kind from TASK-12.10 [Fixed bug-fix flow] to TASK-12.6 [Sandbox provider for Kubernetes], because the cluster has no sandboxes before TASK-12.6. TestFlow in dev/e2e has the place: on kind it expects the message for a person today. The worker image needs git, which the production image does not have yet.
<!-- SECTION:NOTES:END -->
