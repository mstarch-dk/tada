---
id: TASK-33.3
title: >-
  Limits: the sandboxes that run at the same time fit into the memory of the
  server
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-23T18:39:34Z'
updated_date: '2026-12-24T08:44:43Z'
field_updated_at:
  status: '2026-12-24T08:44:43.555Z'
  assignee: '2026-12-24T08:44:43.555Z'
  content: '2026-12-24T08:44:43.555Z'
labels:
  - limits
  - sandbox
dependencies: []
references:
  - internal/sandbox/docker/docker.go
  - deploy/pilot/terraform/variables.tf
  - docs/adr/0026-limits-of-runs-from-the-baseline-and-three-stops.md
  - docs/limits/README.md
parent_task_id: TASK-33
priority: medium
type: bug
ordinal: 105000
workflow_history:
  - at: '2026-12-23T18:39:34Z'
    status: To Do
  - at: '2026-12-24T08:44:43Z'
    from: To Do
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
A sandbox for an agent on market-radar may use 10 GiB: 4 GiB of memory, 4 GiB of workspace, 1 GiB of /tmp and 1 GiB of the home directory, because its files are kept in memory. Two runs may work at the same time, on a server with 16 GB. ADR-0026 reckons with 8 GB for each sandbox and leaves the home directory and /tmp out. If both use what they may, the server runs out, and the run perhaps only says that its sandbox ended. How that looks is an assumption; nobody has tried it. Entries in the map: server-memory, sandbox-memory, runs-at-once.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 It is measured how much memory a sandbox of market-radar really uses, from runs that were done anyway and without an extra full test run
- [ ] #2 What all sandboxes together may use fits into the memory of the server with a reserve, or tada starts the second one only when it fits
- [ ] #3 Any choice that costs money, such as a larger server, is put to the owner with the measurement
- [ ] #4 A run that ends for lack of memory says so, and says whether its own limit or the server was the cause
- [ ] #5 ADR-0026 and the map of limits have the right numbers
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Measure from what exists: tests of market-radar (gvisor.md), agent server (openhands.md), and an unpacked snapshot under gVisor without tests.
2. The Docker provider adds up what its sandboxes may use, with their files, sidecars and forwarder, and makes a new one only when it fits into the memory of the server less a reserve. Otherwise it waits up to an hour. One that can never fit goes to a person at once.
3. Lower the limits of market-radar to the measurement, so that two still fit on the server of today. No larger server.
4. The sandbox server records from the kernel log whose limit ended a container; docker-proxy tells the provider, and the run says it. The server as the cause counts as a lost sandbox and is tried again.
5. The peak of each sandbox becomes a metric, so that the next real runs check the numbers.
6. ADR-0026, the map of limits, READMEs, alerts and diagrams.
<!-- SECTION:PLAN:END -->
