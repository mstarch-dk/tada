---
id: TASK-50
title: Go code quality (epic)
status: To Do
assignee: []
created_date: '2026-12-26T17:52:19Z'
updated_date: '2026-12-26T19:18:30Z'
field_updated_at:
  content: '2026-12-26T19:18:30.902Z'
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
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An assessment of the Go code on 2026-12-26 found good code without a need for a restructuring, and five improvements that are worth a pull request each: helpers that were copied and then drifted apart, a coverage that nobody can see, a few very complex functions, and a lenient linter.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every sub-task is done, or the owner has decided to drop it
- [ ] #2 One consolidated test on main after the last sub-task that changes code has passed: make check with every suite that the pull requests skipped
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decided by the owner on 2026-12-26: no slow checks for each pull request of this refactoring, and one consolidated test after it. Skipped so far: 50.1 (pull request 164): dev-e2e, kind-e2e, bugfix-test.

Skipped in 50.2: gateway-test, mcp-test, auth-test, runcontrol-test, failures-test, scoreboard-test, backlog-test, recorded-data-test, overview-test, artifacts-test, dev-e2e, kind-e2e, promotion-test, credentials-test, agentrun-test, bugfix-test, gates-test.

Skipped in 50.4: mcp-test, backlog-test, dev-e2e, promotion-test, bugfix-test, gates-test.

Skipped in 50.5: gateway-test, mcp-test, auth-test, failures-test, scoreboard-test, backlog-test, artifacts-test, dev-e2e, kind-e2e, promotion-test, protection-test, definitions-test, credentials-test, sandbox-test, kind-sandbox-test, kind-gvisor-test, agentrun-test, bugfix-test, gates-test, pilot-test, environment-test.

Passed on 2dfb3d7 (all of 50.1, 50.2, 50.4 and 50.5): auth, runcontrol, failures, scoreboard, backlog, gateway, mcp, recorded-data, overview and artifacts-test. The full test of the owner on 2026-12-26 was on 7dc4c65, which has only 50.1.
Skipped in 50.3: gateway-test, mcp-test, auth-test, backlog-test, recorded-data-test, artifacts-test, dev-e2e, agentrun-test, bugfix-test. Run in 50.3: credentials-test, runcontrol-test.
<!-- SECTION:NOTES:END -->
