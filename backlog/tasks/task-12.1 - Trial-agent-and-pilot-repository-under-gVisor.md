---
id: TASK-12.1
title: 'Trial: agent and pilot repository under gVisor'
status: To Do
assignee: []
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-19T21:32:00Z'
labels:
  - phase-1
  - sandbox
milestone: m-1
dependencies: []
references:
  - docs/adr/0003-run-agents-with-the-openhands-agent-server.md
  - docs/adr/0005-run-pilot-sandboxes-with-gvisor-on-a-separate-server.md
  - docs/adr/0014-market-radar-is-the-pilot-repository.md
parent_task_id: TASK-12
priority: high
type: spike
ordinal: 42000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0005 requires gVisor and has no fallback, but neither the OpenHands image nor the tests of market-radar have run under it. The trials so far used runc. If it does not work, the plan for the sandbox server changes, so this comes before the code that depends on it. The trial of ADR-0003 must be repeated under gVisor. Runs with real models cost money: ask the owner first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The agent fixes the seeded bug in at least two of three runs under gVisor, with a model that the owner chose, and no request is rejected for its format
- [ ] #2 The full test suite of market-radar passes under gVisor, or each difference to runc is listed with its cause
- [ ] #3 The duration and memory of both are compared with runc
- [ ] #4 It is recorded which way the worker reaches the agent server in the isolated network: docker exec or a forwarder
- [ ] #5 The owner has decided how to go on if one of the first two fails
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Does not depend on TASK-6 as a whole, which stays open until the check for reverts on 2027-01-18. It only needs the runner in dev/baseline, which is on the branch task-6-baseline.

2026-12-19: the runner in dev/baseline is now on main.
<!-- SECTION:NOTES:END -->
