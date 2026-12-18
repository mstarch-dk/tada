---
id: TASK-1.5
title: 'Preflight: make doctor'
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
labels:
  - env
  - dx
milestone: m-0
dependencies:
  - TASK-1.1
parent_task_id: TASK-1
priority: high
type: feature
ordinal: 6000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The plan assumes 8 GB of Docker memory for the core stack and 12 GB with observability and kind, and the open question of whether this machine (WSL2) can provide that has not been answered. A preflight check turns that question into a fact and saves every later task from cryptic failures.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 make doctor checks: Docker daemon reachable, Docker Compose v2, kubectl, kind and helm versions, memory available to Docker, CPU count, free disk, and port conflicts for every port the stack will use
- [ ] #2 Under WSL2 it detects the environment and prints recommended .wslconfig memory and CPU values when limits are too low
- [ ] #3 Hard failures exit non-zero with an actionable message; soft failures (for example 8 to 12 GB) print a warning that names the profile affected
- [ ] #4 Output from this machine is recorded in docs/dev-setup.md and the memory-budget open question in plan v3 is answered there
<!-- AC:END -->
