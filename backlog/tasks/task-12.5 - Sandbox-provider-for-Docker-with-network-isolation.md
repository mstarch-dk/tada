---
id: TASK-12.5
title: Sandbox provider for Docker, with network isolation
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T08:42:00Z'
labels:
  - phase-1
  - sandbox
  - security
milestone: m-1
dependencies:
  - TASK-12.1
references:
  - docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 46000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Each run needs its own place where hostile code can do no harm. TASK-1.16 showed that an internal Docker network alone still reaches the host. ADR-0005 describes the design with a forwarder; the runner of the baseline in TASK-6 has a tested one for a single exit. Threats T06 and T10.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 From a sandbox only the permitted services answer; the internet, DNS, the metadata address, the host and another run do not, shown by a test in compose
- [ ] #2 The provider starts sandboxes with the configured runtime only, and fails when gVisor is required and missing
- [ ] #3 Limits for CPU, memory, processes and disk hold: a fork bomb and a full disk affect only their own sandbox
- [ ] #4 A sandbox is never used twice, and none is left after a crash of the worker
- [ ] #5 Service sidecars are possible, or it is recorded that phase 1 has none
- [ ] #6 The provider works over SSH on another machine as well
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.1 (docs/research/gvisor.md): under gVisor the limit on processes counts about two per process in the sandbox, and reaching it ends the container with exit code 2. docker top shows nothing of the sandbox. The delay of docker exec over SSH is not measured yet.

2026-12-20, from TASK-2 and ADR-0021: whether a run may pull new packages depends on the role of the person who started it. So the forwarder must lead to package-mirror only for runs that may, and the provider needs this as an option per run. The client settings are in deploy/package-mirror/client.env.
<!-- SECTION:NOTES:END -->
