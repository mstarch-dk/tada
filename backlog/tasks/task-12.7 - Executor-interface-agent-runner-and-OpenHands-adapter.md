---
id: TASK-12.7
title: Executor interface, agent-runner and OpenHands adapter
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T09:57:00Z'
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
- [ ] #1 A fake agent and OpenHands pass the same contract test, which covers the ten rules of ADR-0003
- [ ] #2 Starting the same run twice gives one agent, and a worker that restarts continues from the last stored event
- [ ] #3 Settings, hooks and context files in the repository have no effect; AGENTS.md comes from main of the product
- [ ] #4 A run without a patch, or with a cut-off last answer, is a failure and not finished
- [ ] #5 A person can send a message to a running agent and interrupt it
- [ ] #6 The manifest records the versions of the agent, its tools, the image and the model
- [ ] #7 OpenHands is pinned by digest, and its image contains no command-line tools of other vendors
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
From TASK-12.1 (docs/research/gvisor.md): reach the agent server with docker exec and curl -q. Report a sandbox that gVisor ended at the limit on processes as such, not as a failure of the agent.

From TASK-12.5 (internal/sandbox/README.md): Create never returns an existing sandbox, so after ErrExists ask State and attach to the running agent. Use a new id for each attempt. orchestrator-worker must call sandbox.Sweep when it starts and every few minutes with the active runs; without that, sandboxes stay after a crash. Its image has neither docker nor ssh yet, and how it gets access to Docker in compose is open (plan 15.2 and T06 want a proxy that checks create requests). OpenHands 1.73.1 starts with a read-only root if /tmp has room for 320 MB; a complete run was not tried. State reports the limits on processes and memory.
<!-- SECTION:NOTES:END -->
