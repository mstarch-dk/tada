---
id: TASK-12.5
title: Sandbox provider for Docker, with network isolation
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:57:00Z'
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

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. internal/sandbox: a provider interface in neutral terms (create, exec, state, remove, list), checks of the specification, and one clean-up for all providers (Sweep). Permitted services are named by a run; their addresses are configuration. The package mirror is a separate option, off by default.
2. internal/forwarder and cmd/forwarder: passes TCP connections from fixed ports to fixed addresses, in the image of tada's services.
3. internal/sandbox/docker: drives the docker command line, so a remote host is only DOCKER_HOST=ssh://. One isolated network per run, read-only root, every writable directory a tmpfs with a size (ext4 and overlay2 have no quota), memory limit = processes + files. Refuse images that declare a volume, a missing runtime, and a runtime that is not gVisor when gVisor is required.
4. Sidecars: containers in the network of the run, with the same settings and runtime.
5. internal/sandbox/sandboxtest: the contract test, which names no Docker, for TASK-12.6. make sandbox-test runs it with stand-ins, with runc or runsc; make dev-e2e runs the network part against the real services of compose.
6. Crash test: kill a process that creates sandboxes, then Sweep from a new one.
7. SSH: the same contract against a Docker daemon in a container, reached through an SSH server in it, with keys and configuration of its own.
8. Documents, diagrams, protected paths; notes for 12.6, 12.7 and 12.15.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.1 (docs/research/gvisor.md): under gVisor the limit on processes counts about two per process in the sandbox, and reaching it ends the container with exit code 2. docker top shows nothing of the sandbox. The delay of docker exec over SSH is not measured yet.

2026-12-20, from TASK-2 and ADR-0021: whether a run may pull new packages depends on the role of the person who started it. So the forwarder must lead to package-mirror only for runs that may, and the provider needs this as an option per run. The client settings are in deploy/package-mirror/client.env.

2026-12-20, built in internal/sandbox (README there), internal/forwarder and cmd/forwarder.

- Writable directories are tmpfs with a size, because ext4 and overlay2 have no quota. Files count as memory: a container gets Memory plus all Writable. The sandbox server must have room for that sum.
- Criterion 5: sidecars are possible; tested with a real Postgres under runc and gVisor.
- Criterion 6: shown with a second Docker daemon in a privileged container on this machine, reached over SSH (SSH=1 make sandbox-test). Not shown on a real second machine.
<!-- SECTION:NOTES:END -->
