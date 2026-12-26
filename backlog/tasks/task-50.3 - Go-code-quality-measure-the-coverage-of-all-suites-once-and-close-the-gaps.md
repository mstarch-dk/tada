---
id: TASK-50.3
title: 'Go code quality: measure the coverage of all suites once, and close the gaps'
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-26T17:52:37Z'
updated_date: '2026-12-26T19:18:29Z'
field_updated_at:
  status: '2026-12-26T19:18:29.904Z'
  assignee: '2026-12-26T19:18:29.904Z'
  content: '2026-12-26T19:18:29.904Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
make test skips the suites with a database or Forgejo, so the coverage that it shows for backlog, promotion, runcreds and runcontrol is far too low and nobody knows the real one. There is no percentage as a gate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The coverage per package over the unit tests and the suites on throwaway containers is known and noted here
- [ ] #2 Uncovered error paths in auth, runcreds, promotion, runcontrol and sandbox that matter have a test
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Measured on 2dfb3d7, without generated code: 45 % with the unit tests alone, 67 % with ten database suites (auth, runcontrol, failures, scoreboard, backlog, gateway, mcp, recorded-data, overview, artifacts), which all passed. backlog went from 9 to 88 %, runcontrol from 1 to 85 %. The suites on Forgejo and in sandboxes were not measured: the owner prefers more review and tests to more measuring. So the numbers of promotion, runcreds, bugfix, gates, environment and sandbox are too low, and criteria 1 and 2 stay open for them.

Review of the uncovered code found three bugs, each with a test that fails without the fix. 1: the limit on what a sandbox prints did not count, because io.Copy used ReadFrom of the embedded buffer. 2: a change that was read was lost if the context ended at that moment. 3: Sweep never tried again to take away the access of a user who was blocked already.
<!-- SECTION:NOTES:END -->
