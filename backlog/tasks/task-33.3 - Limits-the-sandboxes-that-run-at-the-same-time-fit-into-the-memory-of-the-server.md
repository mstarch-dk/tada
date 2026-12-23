---
id: TASK-33.3
title: >-
  Limits: the sandboxes that run at the same time fit into the memory of the
  server
status: To Do
assignee: []
created_date: '2026-12-23T18:39:34Z'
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
