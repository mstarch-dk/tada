---
id: TASK-57
title: A login lasts 7 days without use, also for approvals
status: Done
assignee:
  - '@claude'
created_date: '2026-12-28T19:57:22Z'
updated_date: '2026-12-28T20:31:07Z'
field_updated_at:
  status: '2026-12-28T20:31:07.505Z'
  content: '2026-12-28T20:31:07.505Z'
labels:
  - security
dependencies: []
references:
  - https://github.com/mstarch-dk/tada/pull/205
priority: medium
type: enhancement
ordinal: 156000
workflow_history:
  - at: '2026-12-28T19:57:22Z'
    status: In Progress
  - at: '2026-12-28T20:31:07Z'
    from: In Progress
    status: Done
    checked: {ac: [1, 2, 3, 4]}
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
People had to log in again after 1 hour without use, and always after 12 hours. That is excessive for a server that is reached only through a VPN. The limit is in the sessions of tada, not in Dex. The owner decided on 2026-12-28: a session ends 30 days after the login or after 7 days without use, and an approval needs no newer login. They accept that a stolen session can approve until it ends.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A session ends 30 days after the login or after 7 days without use, in the browser and on the command line
- [x] #2 An approval, a tool and work without an approval need only a session that has not ended
- [x] #3 Sessions that ended under the old limits do not come back to life
- [x] #4 The guides, the map of limits, the threat model and the ADRs match
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Limits as constants in internal/auth/sessions.go, for the queries and the cookie. 2. Remove the rule about the age of the login. 3. Migration that deletes sessions which ended under the old limits. 4. Tests, documentation, and the ADR texts that the owner accepted with the plan. 5. The pilot gets it with its next update, which the owner decides.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
A session ends 30 days after the login or after 7 days without use, and is enough for an approval. The limits are constants in internal/auth/sessions.go, for the queries and the cookie. Migration 00060 deletes sessions that ended under the old limits. ADR-0004, 0019, 0035 and 0046, the guides, the map of limits and the threat model match. Seen: make check passed on b2176010; with the real api on a throwaway database, a session of 6 days without use and a login of 29 days work, one of 8 days without use does not, and one that ended before the migration stays ended. Left over: a stolen session can approve until it ends (threat T27). The pilot gets this with its next update.
<!-- SECTION:FINAL_SUMMARY:END -->
