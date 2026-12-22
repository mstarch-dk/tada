---
id: TASK-21.24
title: Security review before real runs with the phase 2 roles
status: To Do
assignee: []
created_date: '2026-12-22T07:39:43Z'
labels:
  - phase-2
  - security
  - pilot
milestone: m-2
dependencies:
  - TASK-21.4
  - TASK-21.15
  - TASK-21.17
  - TASK-21.19
  - TASK-21.20
  - TASK-21.23
  - TASK-12.17
references:
  - docs/threat-model.md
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
Phase 2 adds new roles (reproducer, reviewer, requirements-analyst), tools, a UI and definitions that steer everything. TASK-12.17 checked the minimum controls for one agent without tools. Before real runs with the new roles, somebody checks them together on the pilot servers.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The threat model covers the new roles, the MCP gateway, the UI and platform-config, and its lethal trifecta table matches the definitions
- [ ] #2 The validator passes every definition in use
- [ ] #3 Prompt injection fixtures through issue text, AGENTS.md and tool output pass with a fake agent that obeys
- [ ] #4 The canary test passes on the pilot servers for the new services
- [ ] #5 Open items have a task, and the owner has approved real runs with the new roles
<!-- AC:END -->
