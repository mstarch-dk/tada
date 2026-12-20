---
id: TASK-12.1
title: 'Trial: agent and pilot repository under gVisor'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-19T20:42:00Z'
updated_date: '2026-12-20T08:14:00Z'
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
- [x] #1 The agent fixes the seeded bug in at least two of three runs under gVisor, with a model that the owner chose, and no request is rejected for its format
- [x] #2 The full test suite of market-radar passes under gVisor, or each difference to runc is listed with its cause
- [x] #3 The duration and memory of both are compared with runc
- [x] #4 It is recorded which way the worker reaches the agent server in the isolated network: docker exec or a forwarder
- [x] #5 The owner has decided how to go on if one of the first two fails
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Install gVisor as an extra Docker runtime, pinned, without changing the default.
2. Let the baseline runner choose the runtime of the sandbox.
3. Run the isolation tests with the fake model under gVisor: does the agent server work at all?
4. Run the full checks of market-radar under runc and gVisor with the same limits, three times each, and compare results, time and memory.
5. Compare docker exec and a forwarder as the way from the worker to the agent server.
6. Report. Ask the owner for a model and a budget before the three runs of criterion 1.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Does not depend on TASK-6 as a whole, which stays open until the check for reverts on 2027-01-18. It only needs the runner in dev/baseline, which is on the branch task-6-baseline.

2026-12-19: the runner in dev/baseline is now on main.

2026-12-20: the owner chose Mistral 5 Flash; three runs cost EUR 0.02. Criterion 5: not needed, because neither of the first two failed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
gVisor works for the agent and for market-radar, so ADR-0005 stays as it is. Results: docs/research/gvisor.md.

The agent fixed the seeded bug in three of three runs under gVisor, without rejected requests. Two rounds of all checks of market-radar gave the same results as runc, with similar memory. Short commands and the start of the agent server are 1.3 to 2.5 times slower; the test suite is not.

For the next tasks: the worker uses docker exec with curl -q in phase 1; at the limit on processes gVisor ends the whole sandbox; the pilot server must repeat the trial, because this one ran in WSL2.
<!-- SECTION:FINAL_SUMMARY:END -->
