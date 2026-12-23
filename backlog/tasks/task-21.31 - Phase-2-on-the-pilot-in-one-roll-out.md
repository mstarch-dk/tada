---
id: TASK-21.31
title: Phase 2 on the pilot, in one roll-out
status: To Do
assignee: []
created_date: '2026-12-23T20:38:47Z'
updated_date: '2026-12-23T20:45:05Z'
field_updated_at:
  content: '2026-12-23T20:45:05.281Z'
labels:
  - phase-2
  - pilot
milestone: m-2
dependencies:
  - TASK-12.17
references:
  - docs/runbooks
  - docs/threat-model.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
parent_task_id: TASK-21
priority: high
type: task
ordinal: 111000
workflow_history:
  - at: '2026-12-23T20:38:48Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
21.4 [platform-config], 21.17 [MCP gateway] and 21.20 [UI v1] are built, and only their criterion for the pilot was open. The backlog tools of TASK-29 [Shared backlog] are not on the pilot either. The owner decided on 2026-12-23 to do all of it in one roll-out, with one proof and one yes. It comes after 12.17 [Security review].

What each part needs is in the notes of its task:
- 21.4: a signing key and a Forgejo account of the owner, the repository platform-config with its protection, the file of signers, signed version 1, an alert for refused versions
- 21.17: agentgateway and mcp-gateway, one more open port for sandboxes, the key between the two, the networks, a new proof
- 21.20: https or a host name of its own for api first, because cookies ignore ports (ADR-0035)
- 29.6 to 29.12: a new signed version of the definitions, and the approval of each backlog tool by an administrator
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has said yes to the roll-out, with a list of what it opens, adds and costs
- [ ] #2 The signed definitions are synced on the pilot, and an unsigned version is refused there
- [ ] #3 A sandbox on the pilot reaches tools only through the gateway, and the backlog tools are approved and answer
- [ ] #4 The pages run on the platform server behind the login
- [ ] #5 make pilot-test passed before the deployment, and the proof of the pilot covers all new services after it
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: 12.18 [Pilot: ten tasks] is cancelled by the owner. The security review stays the condition.
<!-- SECTION:NOTES:END -->
