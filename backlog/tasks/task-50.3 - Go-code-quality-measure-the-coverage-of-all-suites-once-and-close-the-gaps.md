---
id: TASK-50.3
title: 'Go code quality: measure the coverage of all suites once, and close the gaps'
status: Done
assignee:
  - '@claude'
created_date: '2026-12-26T17:52:37Z'
updated_date: '2026-12-27T08:04:00Z'
field_updated_at:
  status: '2026-12-27T08:04:00.565Z'
  assignee: '2026-12-26T19:18:29.904Z'
  content: '2026-12-27T08:04:00.565Z'
labels:
  - go
dependencies:
  - TASK-50.2
parent_task_id: TASK-50
priority: medium
type: task
ordinal: 139000
workflow_history:
  - at: '2026-12-26T17:52:38Z'
    status: To Do
  - at: '2026-12-26T19:18:29Z'
    from: To Do
    status: In Progress
  - at: '2026-12-26T22:19:21Z'
    checked: {ac: [1, 2]}
  - at: '2026-12-27T08:04:00Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
make test skips the suites with a database or Forgejo, so the coverage that it shows for backlog, promotion, runcreds and runcontrol is far too low and nobody knows the real one. There is no percentage as a gate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The coverage per package over the unit tests and the suites on throwaway containers is known and noted here
- [x] #2 Uncovered error paths in auth, runcreds, promotion, runcontrol and sandbox that matter have a test
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured on 2dfb3d7, without generated code: 45 % with the unit tests alone, 67 % with ten database suites (auth, runcontrol, failures, scoreboard, backlog, gateway, mcp, recorded-data, overview, artifacts), which all passed. backlog went from 9 to 88 %, runcontrol from 1 to 85 %. The suites on Forgejo and in sandboxes were not measured: the owner prefers more review and tests to more measuring. So the numbers of promotion, runcreds, bugfix, gates, environment and sandbox are too low, and criteria 1 and 2 stay open for them.

Review of the uncovered code found three bugs, each with a test that fails without the fix. 1: the limit on what a sandbox prints did not count, because io.Copy used ReadFrom of the embedded buffer. 2: a change that was read was lost if the context ended at that moment. 3: Sweep never tried again to take away the access of a user who was blocked already.

Coverage on 1213f9a, without generated code, over the unit tests and all 21 suites that run the code in the test program: 82 % (internal 86 %, cmd 59 %). Unit tests alone: 46 %.
promotion 84, runcreds 86, runcontrol 89, auth 90, sandbox/docker 88, sandbox/kubernetes 86, sandbox/sandboxtest 93, gates 91, gates/integrity 91, bugfix 81, backlog 88, environment 87, protection 88, platformconfig 83, evals 62.
Not measured: dev-e2e, kind-e2e and pilot-test, whose services run in containers. So cmd is too low, and evals too, which costs money to run.

Second review (promotion, sandboxes, messages to an agent) found three bugs, each with a test that failed before: a Caused-by that somebody adds to a revert later never counted; one pull request whose branch was replaced by another history stopped the whole row of its repository; an interrupt just after the end of an agent was confirmed and logged as if it had worked. No bug in the sandboxes. New tests for them: a daemon without limits or without gVisor is refused, and what Exec says when the connection breaks or the pod is gone. What is still uncovered are mostly errors that are passed on.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Coverage is measured and noted: 82 % over the unit tests and the 21 suites that can be measured. Two reviews of what no test reached found six bugs, all fixed with a test (pull requests 168 and 176), and the safety checks around them have tests now.
<!-- SECTION:FINAL_SUMMARY:END -->
