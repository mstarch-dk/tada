---
id: TASK-21.33
title: Signed definitions and tools for agents on the pilot
status: To Do
assignee: []
created_date: '2026-12-26T19:44:39Z'
labels:
  - phase-2
  - pilot
milestone: m-2
dependencies:
  - TASK-21.31
references:
  - docs/runbooks
  - docs/threat-model.md
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
parent_task_id: TASK-21
priority: high
type: task
ordinal: 142000
workflow_history:
  - at: '2026-12-26T19:44:40Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
21.4 [platform-config], 21.17 [MCP gateway] and the backlog tools of 29 [Shared backlog] are built, and the pilot has none of them. The owner decided on 2026-12-26 that the pages go first and alone (21.31 [Pages on the pilot]); this is the second roll-out, with a proof and a yes of its own.

What each part needs is in the notes of its task:
- 21.4: a signing key and a Forgejo account of the owner, the repository platform-config with its protection, the file of signers, signed version 1, an alert for refused versions
- 21.17: agentgateway and mcp-gateway, one more open port for sandboxes, the key between the two, the networks, a new proof
- 29.6 to 29.12: a new signed version of the definitions, and the approval of each backlog tool by an administrator

The yes of the owner to the first real run excludes tools for agents (docs/admin/security-review.md), so controls 1 and 2 need a new look before a real run has them.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The owner has said yes to the roll-out, with a list of what it opens, adds and costs
- [ ] #2 The signed definitions are synced on the pilot, and an unsigned version is refused there
- [ ] #3 A sandbox on the pilot reaches tools only through the gateway, and the backlog tools are approved and answer
- [ ] #4 make pilot-test passed before the deployment, and the proof of the pilot covers the new services after it
<!-- AC:END -->
