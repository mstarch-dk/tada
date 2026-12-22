---
id: TASK-29.7
title: 'Backlog: agents read the backlog of their repository'
status: To Do
assignee: []
created_date: '2026-12-22T20:42:41Z'
labels:
  - backlog
  - mcp
  - security
dependencies:
  - TASK-29.1
  - TASK-21.17
  - TASK-21.26
references:
  - >-
    docs/adr/0038-a-shared-backlog-in-postgres-for-people-their-assistants-and-tada-s-agents.md
  - docs/user-stories.md
parent_task_id: TASK-29
priority: medium
type: feature
ordinal: 80000
workflow_history:
  - at: '2026-12-22T20:42:41Z'
    status: To Do
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
An agent knows the title and text of its item and nothing else: not the purpose, not what was decided before, not what comes next. The backlog is the first real tool behind the gateway of 21.17 [MCP gateway]. It is open how the identity of the run gets from agentgateway to the tools.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Every agent gets its item, the criteria, the parent and the results of what blocked it at the start, marked as data
- [ ] #2 It can search and read released and finished items of its repository; the repository comes from the token and never from the call
- [ ] #3 Items of another repository, drafts and notes that nobody approved cannot be reached, shown in a test
- [ ] #4 Each call is in tool_calls
- [ ] #5 A fixture with a hostile item and a hostile note leads to nothing outside the sandbox
- [ ] #6 The diagrams of services and of the agent run are updated
<!-- AC:END -->
