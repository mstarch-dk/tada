---
id: TASK-1.5
title: 'Preflight: make doctor'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-18T08:29:00Z'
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
- [x] #1 make doctor checks: Docker daemon reachable, Docker Compose v2, kubectl, kind and helm versions, memory available to Docker, CPU count, free disk, and port conflicts for every port the stack will use
- [x] #2 Under WSL2 it detects the environment and prints recommended .wslconfig memory and CPU values when limits are too low
- [x] #3 Hard failures exit non-zero with an actionable message; soft failures (for example 8 to 12 GB) print a warning that names the profile affected
- [x] #4 Output from this machine is recorded in docs/dev-setup.md and the memory-budget open question in plan v3 is answered there
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Write dev/doctor as a small Go program run by make doctor, so its rules are unit-tested by make test. Commands, port binding and disk lookups sit behind a struct that tests replace.
2. Checks: Docker daemon, Compose v2, kubectl/kind/helm versions, memory and CPUs reported by Docker, free disk (including the Windows drive under WSL2), and every planned port.
3. Severity: what core needs is a hard failure (exit 1); what only obs, auth or kind needs is a warning naming the profile. Memory: below 8 GB fails, 8 to 12 GB warns.
4. Keep the port table in dev/doctor/ports.go as the port plan for TASK-1.7, 1.9 and 1.10; a test fails if compose.yaml publishes a port missing from it. Ports held by tada's own containers are not conflicts.
5. Under WSL2 with too little memory or CPU, print recommended .wslconfig values.
6. Create docs/dev-setup.md with this machine's output and the answer to the memory-budget question; TASK-1.14 completes that document.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verified with the real program: this machine (exit 0), unreachable daemon (exit 1), ports 7233 and 9090 taken (core fails, obs warns), tada's own Postgres holding 5432 (no conflict). Low memory (10 GB warns, 6 GB fails) and the .wslconfig advice were verified with a stand-in docker command. Unit tests cover these cases plus old or missing tools, a full Windows drive and Docker Desktop.
Choices: limits are decimal GB so that a WSL2 VM set to 8GB or 12GB passes. CPU, disk and tool version limits are estimates, since the plan gives none. Port numbers in dev/doctor/ports.go are the proposed plan for TASK-1.7, 1.9 and 1.10.
Known limit: in WSL2 a port used by a Windows program may not be detected.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added make doctor (dev/doctor, Go): checks Docker, Compose v2, kubectl/kind/helm, memory, CPUs, disk and all 23 planned ports. Exits 1 when core cannot run, warns and names the profile otherwise, and prints .wslconfig advice under WSL2. docs/dev-setup.md records this machine's output and answers the plan's memory question: yes, Docker has 16.7 GB. kubectl, kind and helm are not installed here and are needed for TASK-1.10.
<!-- SECTION:FINAL_SUMMARY:END -->
