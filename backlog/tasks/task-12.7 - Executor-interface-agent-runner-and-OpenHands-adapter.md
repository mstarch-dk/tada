---
id: TASK-12.7
title: Executor interface, agent-runner and OpenHands adapter
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T12:14:00Z'
labels:
  - phase-1
  - runtime
milestone: m-1
dependencies:
  - TASK-12.3
  - TASK-12.5
references:
  - docs/adr/0003-run-agents-with-the-openhands-agent-server.md
  - docs/threat-model.md
parent_task_id: TASK-12
priority: high
type: feature
ordinal: 48000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The agent loop is adopted and changes several times a week; everything behind it must not notice. ADR-0003 lists ten rules for the interface. The baseline adds one: OpenHands reports finished even when the last answer was cut off or no file was changed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A fake agent and OpenHands pass the same contract test, which covers the ten rules of ADR-0003
- [x] #2 Starting the same run twice gives one agent, and a worker that restarts continues from the last stored event
- [x] #3 Settings, hooks and context files in the repository have no effect; AGENTS.md comes from main of the product
- [x] #4 A run without a patch, or with a cut-off last answer, is a failure and not finished
- [x] #5 A person can send a message to a running agent and interrupt it
- [x] #6 The manifest records the versions of the agent, its tools, the image and the model
- [x] #7 OpenHands is pinned by digest, and its image contains no command-line tools of other vendors
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Interface in internal/executor with the five operations of ADR-0003, events in tada's own schema, and the reasons why an agent stops. Run id = step id = sandbox id, because a step is one attempt with one sandbox.
2. cmd/agent-runner, a static binary in every agent image: main process of the sandbox, prepares the workspace, passes calls to the agent server, and has the scripted fake agent. Context files of the workspace are made equal to those of the product's main before the agent starts.
3. Two executors: openhands (HTTP server) and fake (a process that writes a file, as a CLI would).
4. internal/agentrun runs one attempt and can be repeated after a crash: sandbox, prepare, start, events with their position in one transaction, result, manifest. It decides that no patch or a cut-off last answer is a failure; model-gateway records why an answer ended. Credentials come through an interface (TASK-10), the environment as a value (TASK-12.8).
5. images/agent/Dockerfile: the OpenHands binary from the pinned image, unchanged, without the rest of that image.
6. Docker access in compose: cmd/docker-proxy holds the socket, has no network, and checks the body of each request (T06). orchestrator-worker sweeps sandboxes at the start and every minute.
7. Contract test for both executors with the real model-gateway in the mode fake, under runc and gVisor.
8. Documents, diagrams, checks of CLAUDE.md, pull request.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.1 (docs/research/gvisor.md): reach the agent server with docker exec and curl -q. Report a sandbox that gVisor ended at the limit on processes as such, not as a failure of the agent.

From TASK-12.5 (internal/sandbox/README.md): Create never returns an existing sandbox, so after ErrExists ask State and attach to the running agent. Use a new id for each attempt. orchestrator-worker must call sandbox.Sweep when it starts and every few minutes with the active runs; without that, sandboxes stay after a crash. Its image has neither docker nor ssh yet, and how it gets access to Docker in compose is open (plan 15.2 and T06 want a proxy that checks create requests). OpenHands 1.73.1 starts with a read-only root if /tmp has room for 320 MB; a complete run was not tried. State reports the limits on processes and memory.

Docker access in compose: orchestrator-worker has no Docker socket. cmd/docker-proxy holds it, has no network, and reads the body of each request; it refuses, for example, a privileged container, a mount of the host, builds and docker cp (T06, internal/dockerproxy/README.md). In the deployed setup (TASK-12.15) the same proxy belongs on the sandbox server.

Evidence. 1, 2, 4, 5: dev/agentrun TestExecutors, the same cases for the fake agent and OpenHands, with the real model-gateway in mode fake, under runc and gVisor (work, steer, lost_sandbox, no-patch, cut-off, long, asks), and internal/agentrun for crashes of the worker. 3: internal/agentrunner TestPrepareAndPatch, and the case work. 6: the case work reads run_manifests. 7: TestExecutors/image, and images/agent/Dockerfile, which copies only the OpenHands binary from the pinned image.

For TASK-12.10: connect agentrun.Issuer to internal/runcreds, push the branch of the run, start agentrun.Runner from a workflow. For TASK-12.8: Environment.Copy = /workspace/repo keeps what Prepare has unpacked there; Prepare is called again after a crash.

Migration is 00006, because pull request 37 (TASK-9) has 00005.

A host without free inotify instances reports a sandbox that ran out of memory as exited; the limit holds. Seen on the development machine (docs/dev-setup.md).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
orchestrator-worker can run one agent in a sandbox: start it once, follow it, steer it, interrupt it, and continue after a crash. The fake agent and OpenHands 1.73.1 pass the same tests under runc and gVisor. tada judges the end itself: no patch or a cut-off last answer is a failure. The worker reaches Docker only through docker-proxy. No workflow starts an agent yet (TASK-12.10). Open for TASK-12.15: docker and ssh in the deployed worker image, and docker-proxy on the sandbox server.
<!-- SECTION:FINAL_SUMMARY:END -->
