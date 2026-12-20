---
id: TASK-12.5
title: Sandbox provider for Docker, with network isolation
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T10:29:00Z'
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
- [x] #1 From a sandbox only the permitted services answer; the internet, DNS, the metadata address, the host and another run do not, shown by a test in compose
- [x] #2 The provider starts sandboxes with the configured runtime only, and fails when gVisor is required and missing
- [x] #3 Limits for CPU, memory, processes and disk hold: a fork bomb and a full disk affect only their own sandbox
- [x] #4 A sandbox is never used twice, and none is left after a crash of the worker
- [x] #5 Service sidecars are possible, or it is recorded that phase 1 has none
- [x] #6 The provider works over SSH on another machine as well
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

2026-12-20, evidence on commit 7d38581, all passed:
- 1: make dev-e2e (TestSandboxNetwork, real services of compose) and TestContract/Network, OtherRun, TestHostInItsNetwork. Each blocked address of the host and the services answered from a normal container first. DNS is shown by a lookup that works outside; no name server of a test domain was watched.
- 2: TestRuntime: a missing runtime, and runc when gVisor is required, are refused.
- 3: TestContract/Limits under runc and gVisor. At the limit on processes or memory, gVisor ends the sandbox, and State says why.
- 4: TestContract/NeverTwice and Crash: a worker killed at six moments left something each time, and Sweep removed it. orchestrator-worker does not call Sweep yet (TASK-12.7).
- 5: sidecars work, with a real Postgres.
- 6: open, see above. The contract passed over SSH with runc and gVisor, but only against a daemon in a container on this machine.

2026-12-20: the owner accepted the stand-in for criterion 6, a second Docker daemon in a container on the same machine. A real second machine was not tried; TASK-12.15 repeats the test on the sandbox server.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Each run can have an isolated Docker sandbox: only permitted services answer, through a forwarder; the package mirror is an option per run, off by default; gVisor can be required and is checked; CPU, memory, processes and files are limited; nothing is used twice, and Sweep cleans up after a crash. The contract test in internal/sandbox/sandboxtest is ready for TASK-12.6. Passed with runc, with gVisor and over SSH to a second daemon on the same machine, and against the real services of compose. Not shown: a real second machine, the firewalls and the metadata address of the pilot (TASK-12.15). No run uses it yet; TASK-12.7 connects it and must call Sweep.
<!-- SECTION:FINAL_SUMMARY:END -->
