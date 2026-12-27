---
id: TASK-50
title: Go code quality (epic)
status: Done
assignee: []
created_date: '2026-12-26T17:52:19Z'
updated_date: '2026-12-27T08:44:55Z'
field_updated_at:
  status: '2026-12-27T08:44:55.877Z'
  content: '2026-12-27T08:44:55.877Z'
labels:
  - go
  - epic
dependencies: []
priority: medium
type: task
ordinal: 136000
workflow_history:
  - at: '2026-12-26T17:52:19Z'
    status: To Do
  - at: '2026-12-27T08:04:01Z'
    from: To Do
    status: In Progress
    checked: {ac: [1, 2]}
  - at: '2026-12-27T08:44:55Z'
    from: In Progress
    status: Done
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An assessment of the Go code on 2026-12-26 found good code without a need for a restructuring, and five improvements that are worth a pull request each: helpers that were copied and then drifted apart, a coverage that nobody can see, a few very complex functions, and a lenient linter.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Every sub-task is done, or the owner has decided to drop it
- [x] #2 One consolidated test on main after the last sub-task that changes code has passed: make check with every suite that the pull requests skipped
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decided by the owner on 2026-12-26: no slow checks for each pull request of this refactoring, and one consolidated test after it. Skipped so far: 50.1 (pull request 164): dev-e2e, kind-e2e, bugfix-test.

Skipped in 50.2: gateway-test, mcp-test, auth-test, runcontrol-test, failures-test, scoreboard-test, backlog-test, recorded-data-test, overview-test, artifacts-test, dev-e2e, kind-e2e, promotion-test, credentials-test, agentrun-test, bugfix-test, gates-test.

Skipped in 50.4: mcp-test, backlog-test, dev-e2e, promotion-test, bugfix-test, gates-test.

Skipped in 50.5: gateway-test, mcp-test, auth-test, failures-test, scoreboard-test, backlog-test, artifacts-test, dev-e2e, kind-e2e, promotion-test, protection-test, definitions-test, credentials-test, sandbox-test, kind-sandbox-test, kind-gvisor-test, agentrun-test, bugfix-test, gates-test, pilot-test, environment-test.

Passed on 2dfb3d7 (all of 50.1, 50.2, 50.4 and 50.5): auth, runcontrol, failures, scoreboard, backlog, gateway, mcp, recorded-data, overview and artifacts-test. The full test of the owner on 2026-12-26 was on 7dc4c65, which has only 50.1.
Skipped in 50.3: gateway-test, mcp-test, auth-test, backlog-test, recorded-data-test, artifacts-test, dev-e2e, agentrun-test, bugfix-test. Run in 50.3: credentials-test, runcontrol-test.

Consolidated test, 2026-12-26, on main 1213f9a: every suite has passed.
All with coverage: unit tests, gateway, mcp, auth, runcontrol, failures, scoreboard, backlog, recorded-data, overview, artifacts, audit, agentrun, promotion, credentials, gates, protection, definitions, environment, sandbox, kind-sandbox. Without: pilot-test, kind-gvisor-test.
bugfix-test failed on two scripts that counted answers wrongly since TASK-44; pull request 173 repaired them, and the whole suite passed on 1417508.
kind-gvisor-test failed once on the memory limit under load (known from TASK-33.3) and passed when repeated.
dev-e2e and kind-e2e count from runs of the branch of TASK-30.4 that contain 1213f9a (fc93ae7 and 9669be9), because the local database already had its migration 50.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
The Go code was assessed as good, and its weak spots are repaired: one way to start and stop services, one place for shared helpers, the most complex functions split, a stricter lint. Coverage is known (82 % where it can be measured), and reviews of what no test reached found six bugs, all fixed with a test. The consolidated test passed on 1213f9a; the last three fixes (pull request 176) ran their own suites and dev-e2e.
<!-- SECTION:FINAL_SUMMARY:END -->
