---
id: TASK-57
title: A login lasts 7 days without use, also for approvals
status: In Progress
assignee:
  - '@claude'
created_date: '2026-12-28T19:57:22Z'
labels:
  - security
dependencies: []
priority: medium
type: enhancement
ordinal: 156000
workflow_history:
  - at: '2026-12-28T19:57:22Z'
    status: In Progress
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
People had to log in again after 1 hour without use, and always after 12 hours. That is excessive for a server that is reached only through a VPN. The limit is in the sessions of tada, not in Dex. The owner decided on 2026-12-28: a session ends 30 days after the login or after 7 days without use, and an approval needs no newer login. They accept that a stolen session can approve until it ends.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A session ends 30 days after the login or after 7 days without use, in the browser and on the command line
- [ ] #2 An approval, a tool and work without an approval need only a session that has not ended
- [ ] #3 Sessions that ended under the old limits do not come back to life
- [ ] #4 The guides, the map of limits, the threat model and the ADRs match
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Limits as constants in internal/auth/sessions.go, for the queries and the cookie. 2. Remove the rule about the age of the login. 3. Migration that deletes sessions which ended under the old limits. 4. Tests, documentation, and the ADR texts that the owner accepted with the plan. 5. The pilot gets it with its next update, which the owner decides.
<!-- SECTION:PLAN:END -->
