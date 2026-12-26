---
id: TASK-21.24
title: Security review of the general pipeline before its real runs
status: To Do
assignee: []
created_date: '2026-12-22T07:39:43Z'
updated_date: '2026-12-26T19:45:15Z'
field_updated_at:
  content: '2026-12-26T19:45:15.085Z'
labels:
  - phase-2
  - security
  - pilot
milestone: m-2
dependencies:
  - TASK-21.23
  - TASK-21.31
  - TASK-12.17
  - TASK-21.33
references:
  - docs/threat-model.md
  - >-
    docs/adr/0039-one-general-pipeline-the-agent-chooses-how-to-work-tada-chooses-the-checks.md
parent_task_id: TASK-21
priority: high
type: task
ordinal: 67240
workflow_history:
  - at: '2026-12-22T07:39:44Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-12.17 [Security review] checks the minimum controls for one agent without tools. Since then there are more roles (reviewer, planner, reworker), tools for the backlog, assistants with a token of their own, pages, and definitions that steer everything. Before real runs with the general pipeline on the pilot, somebody checks them together there.

Not here: pull requests without an approval in tada (T11, T26) belong to 30.2, and 21.15 [Clarification] and 21.19 [PR follow-up] bring their own part of the threat model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The threat model covers the reviewer, the planner and the reworker, the MCP gateway with the backlog tools, the assistants, the pages and platform-config, and its lethal trifecta table matches the definitions
- [ ] #2 The validator passes every definition in use
- [ ] #3 Prompt injection fixtures through the text of an item, a closing note, a plan, AGENTS.md and the output of a tool pass with a fake agent that obeys
- [ ] #4 The canary test passes on the pilot servers for the new services
- [ ] #5 Open items have a task, and the owner has approved real runs with the general pipeline
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-23: roles and dependencies changed. There is no reproducer and no requirements-analyst now, and the review no longer waits for 21.15 and 21.19.
<!-- SECTION:NOTES:END -->
